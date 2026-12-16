package main

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"time"

	"github.com/itsneel/hooklens/ui"
)

type summary struct {
	ID     string
	Method string
	Time   time.Time
	Size   int
	Result string `json:"result,omitempty"`
}

type event struct {
	summary
	URL          string
	Headers      http.Header
	Body         []byte
	Verification *verification `json:"verification,omitempty"`
	inbox        string
}

type store struct {
	dir      string
	mu       sync.Mutex
	events   []*event
	rejected []*event
}

func validID(s string) bool {
	if len(s) != 32 {
		return false
	}
	_, err := hex.DecodeString(s)
	return err == nil
}

func (s *store) receive(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if !validID(id) {
		http.NotFound(w, r)
		return
	}
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 1<<20))
	if err != nil {
		http.Error(w, "Unreadable body or exceeded 1 MiB", 413)
		return
	}
	s.mu.Lock()
	p, err := s.readPolicy(id)
	s.mu.Unlock()
	if err != nil {
		http.Error(w, "Authentication unavailable", 503)
		return
	}
	now := time.Now().UTC()
	e := &event{summary: summary{ID: rand.Text(), Method: r.Method, Time: now}, inbox: id}
	if p.Mode == "hmac" {
		e.Verification = p.Signing.verify(r.Header, body, p.Value, now)
		e.Result = e.Verification.Result
	} else if !p.accepts(r) {
		http.Error(w, "Unauthorized", 401)
		return
	}
	rejected := e.Verification != nil && e.Result != "verified"
	if !rejected {
		e.URL, e.Body, e.Size = r.RequestURI, body, len(body)
		headers := r.Header.Clone()
		switch p.Mode {
		case "basic", "bearer":
			headers.Set("Authorization", "[redacted]")
		case "api-key":
			headers.Set("X-API-Key", "[redacted]")
		case "hmac":
			headers.Set(p.Signing.Header, "[redacted]")
		}
		headers.Set("Host", r.Host)
		if r.ContentLength > 0 {
			headers.Set("Content-Length", fmt.Sprint(r.ContentLength))
		}
		e.Headers = headers
	}
	s.mu.Lock()
	// Authentication may have changed while checking the password.
	if latest, err := s.readPolicy(id); err != nil || latest != p {
		s.mu.Unlock()
		http.Error(w, "Authentication changed, retry", 503)
		return
	}
	if rejected {
		// Separate, bounded diagnostics cannot evict accepted requests.
		s.rejected = append(s.rejected, e)
		if len(s.rejected) > 100 {
			s.rejected = slices.Delete(s.rejected, 0, 1)
		}
		s.mu.Unlock()
		http.Error(w, "Unauthorized", 401)
		return
	}
	s.events = append(s.events, e)
	if len(s.events) > 100 {
		s.events = slices.Delete(s.events, 0, 1)
	}
	s.mu.Unlock()
	w.Header().Set("Content-Type", "application/json")
	io.WriteString(w, `{"received":true}`)
}

func (s *store) inspect(w http.ResponseWriter, r *http.Request) {
	id := inboxID(r)
	if id == "" {
		http.Error(w, "Invalid key", 401)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	s.mu.Lock()
	if r.Method == "DELETE" {
		s.rejected = slices.DeleteFunc(s.rejected, func(e *event) bool { return e.inbox == id })
		s.events = slices.DeleteFunc(s.events, func(e *event) bool { return e.inbox == id })
		s.mu.Unlock()
		w.WriteHeader(204)
		return
	}
	p, err := s.readPolicy(id)
	if err != nil {
		s.mu.Unlock()
		http.Error(w, "Authentication unavailable", 503)
		return
	}
	// Events are immutable after insertion. Encode the snapshot outside the lock.
	var selected *event
	collect := func(rows []*event) []summary {
		list := []summary{}
		for _, e := range slices.Backward(rows) {
			if e.inbox != id {
				continue
			}
			list = append(list, e.summary)
			if e.ID == r.PathValue("event") {
				selected = e
			}
		}
		return list
	}
	list, rejected := collect(s.events), collect(s.rejected)
	s.mu.Unlock()
	if r.PathValue("event") != "" {
		if selected == nil {
			http.NotFound(w, r)
			return
		}
		json.NewEncoder(w).Encode(selected)
		return
	}
	json.NewEncoder(w).Encode(map[string]any{"endpoint": "/h/" + id, "events": list, "rejected": rejected, "auth": p.Mode, "signing": p.Signing})
}

func handler(dir string) http.Handler {
	s := &store{dir: dir}
	mux := http.NewServeMux()
	mux.HandleFunc("/h/{id}", s.receive)
	mux.HandleFunc("PUT /api/auth", s.configure)
	mux.HandleFunc("GET /api", s.inspect)
	mux.HandleFunc("DELETE /api", s.inspect)
	mux.HandleFunc("GET /api/{event}", s.inspect)
	for _, name := range []string{"index.html", "style.css", "app.js", "signing.js", "favicon.svg"} {
		route := "/" + name
		if name == "index.html" {
			route = "/{$}"
		}
		mux.HandleFunc("GET "+route, func(w http.ResponseWriter, r *http.Request) { http.ServeFileFS(w, r, ui.Assets, name) })
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Content-Security-Policy", "default-src 'self'; object-src 'none'; base-uri 'none'; frame-ancestors 'none'")
		mux.ServeHTTP(w, r)
	})
}

// Prefer current settings while keeping existing deployments protected on upgrade.
func setting(name string) string {
	if value := os.Getenv("HOOKLENS_" + name); value != "" {
		return value
	}
	return os.Getenv("HOOKGLOW_" + name)
}

func authDir() (string, error) {
	if dir := setting("AUTH_DIR"); dir != "" {
		return dir, nil
	}
	base, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	dir := filepath.Join(base, "hooklens", "auth")
	if _, err := os.Stat(dir); os.IsNotExist(err) {
		legacy := filepath.Join(base, "hookglow", "auth")
		if _, err := os.Stat(legacy); err == nil {
			return legacy, nil
		} else if !os.IsNotExist(err) {
			return "", err
		}
	}
	return dir, nil
}

func main() {
	dir, err := authDir()
	if err != nil {
		log.Fatal(err)
	}
	if err := os.MkdirAll(dir, 0700); err != nil {
		log.Fatal(err)
	}
	addr := setting("ADDR")
	if addr == "" {
		addr = ":8080"
	}
	server := http.Server{Addr: addr, Handler: handler(dir), ReadTimeout: 15 * time.Second, WriteTimeout: 20 * time.Second, IdleTimeout: 60 * time.Second, MaxHeaderBytes: 64 << 10}
	log.Print("Hooklens listening on ", addr)
	log.Fatal(server.ListenAndServe())
}
