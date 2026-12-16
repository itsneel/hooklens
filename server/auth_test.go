package main

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestEndpointAuth(t *testing.T) {
	mac := hmac.New(sha256.New, []byte("secret"))
	mac.Write([]byte("payload"))
	for _, tc := range []struct{ mode, header, value string }{
		{"basic", "Authorization", "Basic dXNlcjpzZWNyZXQ="},
		{"bearer", "Authorization", "Bearer secret"},
		{"api-key", "X-Api-Key", "secret"},
		{"hmac", "X-Signature-256", "sha256=" + hex.EncodeToString(mac.Sum(nil))},
	} {
		t.Run(tc.mode, func(t *testing.T) {
			dir := t.TempDir()
			h := handler(dir)
			url := inbox(t, h).Endpoint
			input := fmt.Sprintf(`{"mode":%q,"username":"user","secret":"secret"}`, tc.mode)
			if w := call(h, "PUT", "/api/auth", key, input); w.Code != 204 {
				t.Fatal(w.Body)
			}
			h = handler(dir)
			index := call(h, "GET", "/api", key, "").Body.String()
			if !strings.Contains(index, `"auth":"`+tc.mode+`"`) || strings.Contains(index, "secret") {
				t.Fatal(index)
			}
			post := func(value, body string) int {
				req := httptest.NewRequest("POST", url, strings.NewReader(body))
				if value != "" {
					req.Header.Set(tc.header, value)
				}
				w := httptest.NewRecorder()
				h.ServeHTTP(w, req)
				return w.Code
			}
			if post("", "payload") != 401 || post(tc.value+"x", "payload") != 401 {
				t.Fatal("accepted invalid credentials")
			}
			if tc.mode == "hmac" && post(tc.value, "changed") != 401 {
				t.Fatal("accepted changed body")
			}
			if post(tc.value, "payload") != 200 {
				t.Fatal("rejected credentials")
			}
			events := inbox(t, h).Events
			if len(events) != 1 {
				t.Fatal(events)
			}
			detail := call(h, "GET", "/api/"+events[0].ID, key, "").Body.String()
			if strings.Contains(detail, tc.value) || !strings.Contains(detail, "[redacted]") {
				t.Fatal(detail)
			}
			call(h, "DELETE", "/api", key, "")
			call(h, "PUT", "/api/auth", strings.Repeat("b", 32), `{"mode":"none"}`)
			if post("", "payload") != 401 {
				t.Fatal("clearing or editing another inbox reset auth")
			}
			if call(h, "PUT", "/api/auth", key, `{"mode":"none"}`).Code != 204 || post("", "payload") != 200 {
				t.Fatal("reset")
			}
		})
	}
}

func TestAuthValidation(t *testing.T) {
	dir := t.TempDir()
	h := handler(dir)
	if call(h, "PUT", "/api/auth", "", `{"mode":"none"}`).Code != 401 {
		t.Fatal("missing key")
	}
	for _, body := range []string{`{}`, `{"mode":"bearer","secret":"a b"}`, `{"mode":"unknown","secret":"abc"}`, `{"mode":"basic","secret":"abc"}`, `{"mode":"api-key"}`, `{"mode":"hmac"}`} {
		if call(h, "PUT", "/api/auth", key, body).Code != 400 {
			t.Fatal(body)
		}
	}
	url := inbox(t, h).Endpoint
	if err := os.WriteFile(filepath.Join(dir, strings.TrimPrefix(url, "/h/")+".json"), []byte("{}"), 0600); err != nil {
		t.Fatal(err)
	}
	if call(h, "POST", url, "", "").Code != 503 {
		t.Fatal("corrupt policy failed open")
	}
}
