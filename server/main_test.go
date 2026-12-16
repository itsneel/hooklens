package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

const key = "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"

func call(h http.Handler, method, path, secret, body string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	if secret != "" {
		req.Header.Set("X-Inbox-Key", secret)
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, req)
	return w
}

type index struct {
	Endpoint string
	Events   []summary
}

func inbox(t *testing.T, h http.Handler) index {
	t.Helper()
	var data index
	if err := json.Unmarshal(call(h, "GET", "/api", key, "").Body.Bytes(), &data); err != nil {
		t.Fatal(err)
	}
	return data
}
func TestCapture(t *testing.T) {
	h := handler(t.TempDir())
	url := inbox(t, h).Endpoint + "?tag=a&tag=b"
	body := "hello\x00\xff"
	if call(h, "PATCH", url, "", body).Code != 200 {
		t.Fatal("capture")
	}
	list := inbox(t, h)
	if len(list.Events) != 1 {
		t.Fatal(list)
	}
	path := "/api/" + list.Events[0].ID
	var got event
	err := json.Unmarshal(call(h, "GET", path, key, "").Body.Bytes(), &got)
	if err != nil || string(got.Body) != body || got.URL != url || got.Method != "PATCH" || got.Headers.Get("Host") == "" {
		t.Fatal(got, err)
	}
	if call(h, "GET", path, strings.Repeat("b", 32), "").Code != 404 || call(h, "GET", "/api", "", "").Code != 401 {
		t.Fatal("isolation")
	}
	call(h, "DELETE", "/api", key, "")
	if len(inbox(t, h).Events) != 0 {
		t.Fatal("clear")
	}
	if call(h, "POST", url, "", strings.Repeat("a", 1<<20+1)).Code != 413 {
		t.Fatal("size limit")
	}
}
func TestConcurrentEviction(t *testing.T) {
	h := handler(t.TempDir())
	url := inbox(t, h).Endpoint
	var wg sync.WaitGroup
	for range 150 {
		wg.Go(func() {
			if call(h, "POST", url, "", "test").Code != 200 {
				t.Error("post")
			}
			call(h, "GET", "/api", key, "")
		})
	}
	wg.Wait()
	if len(inbox(t, h).Events) != 100 {
		t.Fatal("capacity")
	}
}

func TestEmbeddedDashboard(t *testing.T) {
	h := handler(t.TempDir())
	for path, contentType := range map[string]string{"/": "text/html", "/app.js": "text/javascript", "/signing.js": "text/javascript", "/style.css": "text/css", "/favicon.svg": "image/svg+xml"} {
		w := call(h, "GET", path, "", "")
		if w.Code != 200 || w.Body.Len() == 0 || !strings.HasPrefix(w.Header().Get("Content-Type"), contentType) {
			t.Errorf("%s: status %d, content type %q, size %d", path, w.Code, w.Header().Get("Content-Type"), w.Body.Len())
		}
	}
	if w := call(h, "GET", "/embed.go", "", ""); w.Code != 404 {
		t.Error("source file served")
	}
}

func TestAuthDirectoryUpgrade(t *testing.T) {
	home := t.TempDir()
	for _, name := range []string{"HOME", "XDG_CONFIG_HOME", "AppData"} {
		t.Setenv(name, home)
	}
	t.Setenv("HOOKGLOW_AUTH_DIR", "")
	t.Setenv("HOOKLENS_AUTH_DIR", "")
	base, err := os.UserConfigDir()
	if err != nil {
		t.Fatal(err)
	}
	old := filepath.Join(base, "hookglow", "auth")
	current := filepath.Join(base, "hooklens", "auth")
	check := func(want string) {
		t.Helper()
		if got, err := authDir(); err != nil || got != want {
			t.Fatalf("authDir() = %q, %v, want %q", got, err, want)
		}
	}
	check(current)
	for _, path := range []string{old, current} {
		if err := os.MkdirAll(path, 0700); err != nil {
			t.Fatal(err)
		}
		check(path)
	}
	t.Setenv("HOOKGLOW_AUTH_DIR", "previous")
	check("previous")
	t.Setenv("HOOKLENS_AUTH_DIR", "override")
	check("override")
}
