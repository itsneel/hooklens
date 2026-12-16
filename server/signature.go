package main

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// Only these non-secret parameters are returned to the dashboard.
type signing struct {
	Content     string `json:"content"`
	Encoding    string `json:"encoding"`
	Header      string `json:"header"`
	Prefix      string `json:"prefix"`
	EventHeader string `json:"eventHeader,omitempty"`
	TimeHeader  string `json:"timeHeader,omitempty"`
	Tolerance   int    `json:"tolerance,omitempty"` // minutes
}

var bodySigning = signing{Content: "body", Encoding: "hex", Header: "X-Signature-256", Prefix: "sha256="}
var headerName = regexp.MustCompile(`^[a-zA-Z][a-zA-Z0-9-]{0,99}$`)
var headerPrefix = regexp.MustCompile(`^[!-~]{0,32}$`)

func (s signing) valid() bool {
	if (s.Encoding != "hex" && s.Encoding != "base64") || !headerPrefix.MatchString(s.Prefix) {
		return false
	}
	names := []string{s.Header}
	switch s.Content {
	case "id_timestamp_body":
		names = append(names, s.EventHeader)
		fallthrough
	case "timestamp_body":
		if s.Tolerance < 1 || s.Tolerance > 60 {
			return false
		}
		names = append(names, s.TimeHeader)
	case "body":
	default:
		return false
	}
	seen := map[string]bool{}
	for _, name := range names {
		k := strings.ToLower(name)
		if !headerName.MatchString(name) || seen[k] || strings.HasPrefix(k, "sec-") || strings.HasPrefix(k, "proxy-") {
			return false
		}
		switch k {
		case "host", "content-type", "content-length", "cookie", "set-cookie", "connection", "authorization", "x-inbox-key", "transfer-encoding", "user-agent", "upgrade", "expect", "te", "trailer", "accept-encoding", "referer", "origin":
			return false
		}
		seen[k] = true
	}
	return true
}

// A rejected request records a reason and the expected format, never supplied values.
type verification struct {
	Signing   signing `json:"signing"`
	Result    string  `json:"result"`
	EventID   string  `json:"eventId,omitempty"`
	Timestamp string  `json:"timestamp,omitempty"`
}

func (s signing) verify(headers http.Header, body []byte, secret string, now time.Time) *verification {
	report := &verification{Signing: s}
	fail := func(reason string) *verification { report.Result = reason; return report }
	value := headers.Get(s.Header)
	if value == "" {
		return fail("missing_signature")
	}
	if len(headers.Values(s.Header)) != 1 {
		return fail("duplicate_signature")
	}
	var id, stamp string
	var seconds int64
	mac := hmac.New(sha256.New, []byte(secret))
	if s.Content == "id_timestamp_body" {
		id = headers.Get(s.EventHeader)
		if len(headers.Values(s.EventHeader)) != 1 || id == "" || len(id) > 512 || strings.ContainsAny(id, "., \t") {
			return fail("invalid_id")
		}
		mac.Write([]byte(id + "."))
	}
	if s.Content != "body" {
		stamp = headers.Get(s.TimeHeader)
		n, err := strconv.ParseInt(stamp, 10, 64)
		if len(headers.Values(s.TimeHeader)) != 1 || err != nil || n < 0 || strconv.FormatInt(n, 10) != stamp {
			return fail("invalid_timestamp")
		}
		seconds = n
		mac.Write([]byte(stamp + "."))
	}
	mac.Write(body)
	digest := mac.Sum(nil)
	expected := hex.EncodeToString(digest)
	if s.Encoding == "base64" {
		expected = base64.StdEncoding.EncodeToString(digest)
	}
	if !hmac.Equal([]byte(value), []byte(s.Prefix+expected)) {
		return fail("mismatch")
	}
	if stamp != "" {
		window := int64(s.Tolerance) * 60
		if seconds < now.Unix()-window || seconds > now.Unix()+window {
			return fail("outside_window")
		}
	}
	report.EventID, report.Timestamp, report.Result = id, stamp, "verified"
	return report
}
