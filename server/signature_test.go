package main

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

var runloom = signing{Content: "id_timestamp_body", Encoding: "hex", Header: "Webhook-Signature", Prefix: "sha256=", EventHeader: "Webhook-Id", TimeHeader: "Webhook-Timestamp", Tolerance: 5}

const sampleKey = "sample-key-for-preview-only"
const rawBody = `{"amount":500}`

func signedHeaders(options signing, input string) http.Header {
	mac := hmac.New(sha256.New, []byte(sampleKey))
	mac.Write([]byte(input))
	digest := hex.EncodeToString(mac.Sum(nil))
	if options.Encoding == "base64" {
		digest = base64.StdEncoding.EncodeToString(mac.Sum(nil))
	}
	headers := http.Header{"Webhook-Id": {"evt_123"}, "Webhook-Timestamp": {"1797465600"}}
	headers.Set(options.Header, options.Prefix+digest)
	return headers
}

func TestSignatureFormats(t *testing.T) {
	now := time.Unix(1797465600, 0)
	for content, prefix := range map[string]string{"id_timestamp_body": "evt_123.1797465600.", "timestamp_body": "1797465600.", "body": ""} {
		for _, enc := range []string{"hex", "base64"} {
			o := runloom
			o.Content, o.Encoding = content, enc
			o.Header, o.Prefix = "X-Custom", ""
			headers := signedHeaders(o, prefix+rawBody)
			if !o.valid() || o.verify(headers, []byte(rawBody), sampleKey, now).Result != "verified" {
				t.Fatalf("failed %s %s", content, enc)
			}
			if o.verify(headers, []byte(rawBody+" "), sampleKey, now).Result != "mismatch" {
				t.Error("accepted modified body")
			}
			headers.Add(o.Header, "second")
			if o.verify(headers, []byte(rawBody), sampleKey, now).Result != "duplicate_signature" {
				t.Error("accepted duplicate signature")
			}
		}
	}
}

func TestSignatureWindowAndMetadata(t *testing.T) {
	now := time.Unix(1797465600, 0)
	h := signedHeaders(runloom, "evt_123.1797465600."+rawBody)
	check := func(headers http.Header, offset time.Duration, want string) {
		t.Helper()
		report := runloom.verify(headers, []byte(rawBody), sampleKey, now.Add(offset))
		if report.Result != want {
			t.Fatalf("got %s, want %s", report.Result, want)
		}
		if want != "verified" && (report.EventID != "" || report.Timestamp != "") {
			t.Error("rejection exposed metadata")
		}
	}
	check(h, 5*time.Minute, "verified")
	check(h, -5*time.Minute, "verified")
	check(h, -301*time.Second, "outside_window")
	check(h, 301*time.Second, "outside_window")
	for name, reason := range map[string]string{"Webhook-Id": "invalid_id", "Webhook-Timestamp": "invalid_timestamp", "Webhook-Signature": "missing_signature"} {
		headers := h.Clone()
		headers.Del(name)
		check(headers, 0, reason)
		if name != "Webhook-Signature" {
			headers = h.Clone()
			headers.Add(name, h.Get(name))
			check(headers, 0, reason)
		}
	}
	h.Set("Webhook-Id", "another")
	check(h, 0, "mismatch")
}

func TestVerificationHistory(t *testing.T) {
	dir := t.TempDir()
	h := handler(dir)
	endpoint := inbox(t, h).Endpoint
	save := func(o signing, want int) {
		payload, _ := json.Marshal(map[string]any{"mode": "hmac", "secret": sampleKey, "signing": o})
		if w := call(h, "PUT", "/api/auth", key, string(payload)); w.Code != want {
			t.Fatalf("save status %d", w.Code)
		}
	}
	for _, header := range []string{"Host", "X-Inbox-Key", "Authorization", "Bad Header", "webhook-ID", "Content-Length"} {
		invalid := runloom
		invalid.Header = header
		save(invalid, 400)
	}
	bad := runloom
	bad.Tolerance = 0
	save(bad, 400)
	bad = runloom
	bad.Prefix = "a\rb"
	save(bad, 400)
	custom := bodySigning
	custom.Header = "X-My-Signature"
	save(custom, 204)
	h = handler(dir)
	send := func(value string, want int) {
		req := httptest.NewRequest("POST", endpoint+"?token=private", strings.NewReader(rawBody))
		req.Header.Set("X-Other", "private")
		req.Header.Set(custom.Header, value)
		w := httptest.NewRecorder()
		h.ServeHTTP(w, req)
		if w.Code != want {
			t.Fatalf("got %d", w.Code)
		}
	}
	signature := signedHeaders(custom, rawBody).Get(custom.Header)
	send(signature, 200)
	for range 103 {
		send("private", 401)
	}
	var list struct{ Events, Rejected []summary }
	index := call(h, "GET", "/api", key, "").Body.String()
	if strings.Contains(index, sampleKey) || json.Unmarshal([]byte(index), &list) != nil || len(list.Events) != 1 || len(list.Rejected) != 100 {
		t.Fatal("bad diagnostic retention or secret in list")
	}
	detail := call(h, "GET", "/api/"+list.Events[0].ID, key, "").Body.String()
	if strings.Contains(detail, signature) || !strings.Contains(detail, "[redacted]") || !strings.Contains(detail, "verified") {
		t.Fatal("missing redaction or verification")
	}
	path := "/api/" + list.Rejected[0].ID
	raw := call(h, "GET", path, key, "").Body.String()
	var rejected event
	if json.Unmarshal([]byte(raw), &rejected) != nil || rejected.Result != "mismatch" || rejected.URL != "" || len(rejected.Body) > 0 || len(rejected.Headers) > 0 || strings.Contains(raw, "private") || strings.Contains(raw, sampleKey) {
		t.Fatal("retained rejected data")
	}
	if call(h, "GET", path, strings.Repeat("b", 32), "").Code != 404 {
		t.Fatal("cross-inbox access")
	}
	call(h, "DELETE", "/api", key, "")
	if call(h, "GET", path, key, "").Code != 404 {
		t.Fatal("rejection survived clear")
	}
}

func TestLegacyBodyPolicy(t *testing.T) {
	dir := t.TempDir()
	h := handler(dir)
	url := inbox(t, h).Endpoint
	path := filepath.Join(dir, strings.TrimPrefix(url, "/h/")+".json")
	if err := os.WriteFile(path, []byte(`{"mode":"hmac","value":"sample-key-for-preview-only"}`), 0600); err != nil {
		t.Fatal(err)
	}
	r := httptest.NewRequest("POST", url, strings.NewReader(rawBody))
	r.Header = signedHeaders(bodySigning, rawBody)
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	if w.Code != 200 {
		t.Fatal(w.Code)
	}
}
