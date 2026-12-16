package main

import (
	"crypto/hmac"
	"crypto/pbkdf2"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"strings"
)

type policy struct {
	Signing signing `json:"signing,omitzero"`
	Mode    string  `json:"mode"`
	Salt    string  `json:"salt,omitempty"`
	Value   string  `json:"value"`
}

func inboxID(r *http.Request) string {
	key := r.Header.Get("X-Inbox-Key")
	if !validID(key) {
		return ""
	}
	sum := sha256.Sum256([]byte(key))
	return hex.EncodeToString(sum[:16])
}

func digest(secret string) string {
	sum := sha256.Sum256([]byte(secret))
	return hex.EncodeToString(sum[:])
}

func basicDigest(user, password, salt string) string {
	key, err := pbkdf2.Key(sha256.New, user+":"+password, []byte(salt), 600000, 32)
	if err != nil {
		panic(err)
	} // Fixed, valid key length.
	return hex.EncodeToString(key)
}

func (p policy) accepts(r *http.Request) bool {
	var got string
	switch p.Mode {
	case "none":
		return true
	case "basic":
		user, password, ok := r.BasicAuth()
		if !ok || len(r.Header.Values("Authorization")) != 1 {
			return false
		}
		got = basicDigest(user, password, p.Salt)
	case "bearer":
		scheme, token, ok := strings.Cut(r.Header.Get("Authorization"), " ")
		if !ok || !strings.EqualFold(scheme, "Bearer") || len(r.Header.Values("Authorization")) != 1 {
			return false
		}
		got = digest(token)
	case "api-key":
		if len(r.Header.Values("X-API-Key")) != 1 {
			return false
		}
		got = digest(r.Header.Get("X-API-Key"))
	default:
		return false
	}
	return hmac.Equal([]byte(got), []byte(p.Value))
}

// Read and replace policies under the store lock. A missing entry means No Auth.
// An unreadable or invalid policy must never open a protected endpoint.
func (s *store) readPolicy(id string) (policy, error) {
	var p policy
	data, err := os.ReadFile(filepath.Join(s.dir, id+".json"))
	if errors.Is(err, os.ErrNotExist) {
		_, err = os.Stat(s.dir)
		return policy{Mode: "none"}, err
	}
	if err != nil {
		return p, err
	}
	if err = json.Unmarshal(data, &p); err != nil {
		return p, err
	}
	switch p.Mode {
	case "hmac":
		// Older policies signed only the raw body.
		if p.Signing == (signing{}) {
			p.Signing = bodySigning
		}
		if p.Value != "" && p.Signing.valid() {
			return p, nil
		}
	case "bearer", "api-key", "basic":
		if p.Value != "" {
			return p, nil
		}
	}
	return p, errors.New("invalid policy")
}

func (s *store) savePolicy(id string, p policy) error {
	path := filepath.Join(s.dir, id+".json")
	if p.Mode == "none" {
		err := os.Remove(path)
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
		return err
	}
	f, err := os.CreateTemp(s.dir, ".auth-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	err = json.NewEncoder(f).Encode(p)
	closeErr := f.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	return os.Rename(f.Name(), path)
}

func (s *store) configure(w http.ResponseWriter, r *http.Request) {
	id := inboxID(r)
	if id == "" {
		http.Error(w, "Invalid key", 401)
		return
	}
	var input struct {
		Mode, Username, Secret string
		Signing                *signing
	}
	if json.NewDecoder(http.MaxBytesReader(w, r.Body, 8192)).Decode(&input) != nil {
		http.Error(w, "Invalid settings", 400)
		return
	}
	p := policy{Mode: input.Mode}
	if p.Mode != "none" && strings.TrimSpace(input.Secret) == "" {
		http.Error(w, "Enter a secret", 400)
		return
	}
	switch p.Mode {
	case "none":
	case "basic":
		if strings.TrimSpace(input.Username) == "" || strings.Contains(input.Username, ":") {
			http.Error(w, "Enter a username without colons", 400)
			return
		}
		p.Salt = rand.Text()
		p.Value = basicDigest(input.Username, input.Secret, p.Salt)
	case "bearer", "api-key":
		for _, c := range input.Secret {
			if c < 33 || c > 126 {
				http.Error(w, "Use printable ASCII without spaces", 400)
				return
			}
		}
		p.Value = digest(input.Secret)
	case "hmac":
		p.Signing = bodySigning
		if input.Signing != nil {
			p.Signing = *input.Signing
		}
		if !p.Signing.valid() {
			http.Error(w, "Check signed content, encoding, header names and timestamp tolerance", 400)
			return
		}
		p.Value = input.Secret
	default:
		http.Error(w, "Unknown authentication method", 400)
		return
	}
	s.mu.Lock()
	err := s.savePolicy(id, p)
	s.mu.Unlock()
	if err != nil {
		http.Error(w, "Cannot save authentication settings", 500)
		return
	}
	w.WriteHeader(204)
}
