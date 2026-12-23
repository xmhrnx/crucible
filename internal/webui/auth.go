package webui

import (
	"crypto/pbkdf2"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"time"
)

const (
	sessionLife = 30 * 24 * time.Hour
	maxSessions = 256
)

// Separate cookie names let a browser return to HTTP without overwriting
// a Secure cookie. HTTPS cookies are host-only and restricted to TLS.
func sessionCookie(r *http.Request) string {
	if r.TLS != nil {
		return "__Host-crucible_session"
	}
	return "crucible_session"
}

// authenticator checks the password and remembers signed-in browsers.
// Sessions live in memory: restarting the app signs everyone out.
type authenticator struct {
	mu       sync.Mutex
	hash     string               // HashPassword's form; "" lets everyone in
	sessions map[string]time.Time // token → expiry
	changed  chan struct{}
	https    bool
}

// pbkdf2Iterations makes each guess cost tens of milliseconds.
const pbkdf2Iterations = 200_000

// HashPassword returns a salted PBKDF2-SHA256 hash of a password, to
// store instead of the password.
func HashPassword(pw string) (string, error) {
	salt := make([]byte, 16)
	if _, err := rand.Read(salt); err != nil {
		return "", err
	}
	key, err := pbkdf2.Key(sha256.New, pw, salt, pbkdf2Iterations, 32)
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("pbkdf2-sha256$%d$%x$%x", pbkdf2Iterations, salt, key), nil
}

// verifyPassword checks a password against HashPassword's result.
func verifyPassword(hash, pw string) bool {
	parts := strings.Split(hash, "$")
	if len(parts) != 4 || parts[0] != "pbkdf2-sha256" {
		return false
	}
	var iter int
	if _, err := fmt.Sscan(parts[1], &iter); err != nil || iter < 1 || iter > 10_000_000 {
		return false
	}
	salt, err1 := hex.DecodeString(parts[2])
	want, err2 := hex.DecodeString(parts[3])
	if err := errors.Join(err1, err2); err != nil || len(want) == 0 {
		return false
	}
	got, err := pbkdf2.Key(sha256.New, pw, salt, iter, len(want))
	return err == nil && subtle.ConstantTimeCompare(got, want) == 1
}

func newAuthenticator() *authenticator {
	return &authenticator{sessions: map[string]time.Time{}, changed: make(chan struct{})}
}

// changes wakes event streams immediately when access changes, even if
// the queue is idle. Subscribe before checking the current session.
func (a *authenticator) changes() <-chan struct{} {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.changed
}

func (a *authenticator) notifyLocked() {
	close(a.changed)
	a.changed = make(chan struct{})
}

func (a *authenticator) setAccess(hash string, https bool) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if hash != a.hash || https != a.https {
		clear(a.sessions)
		a.hash, a.https = hash, https
		a.notifyLocked()
	}
}

var errPassword = errors.New("wrong password")

// signIn verifies the password outside the lock. Recheck which password
// is active before issuing a session in case Settings changed meanwhile.
func (a *authenticator) signIn(pw string, https bool) (string, error) {
	a.mu.Lock()
	hash := a.hash
	a.mu.Unlock()
	if !verifyPassword(hash, pw) {
		return "", errPassword
	}
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	tok := hex.EncodeToString(b)
	a.mu.Lock()
	defer a.mu.Unlock()
	if hash != a.hash || https != a.https {
		return "", errPassword
	}
	now := time.Now()
	for t, exp := range a.sessions {
		if now.After(exp) {
			delete(a.sessions, t)
		}
	}
	if len(a.sessions) >= maxSessions {
		clear(a.sessions) // only a flood gets here; everyone signs in again
		a.notifyLocked()
	}
	a.sessions[tok] = now.Add(sessionLife)
	return tok, nil
}

func (a *authenticator) drop(tok string) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if _, ok := a.sessions[tok]; ok {
		delete(a.sessions, tok)
		a.notifyLocked()
	}
}

// allowed reports whether a request may use the API.
func (a *authenticator) allowed(r *http.Request) bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.hash == "" {
		return true
	}
	c, err := r.Cookie(sessionCookie(r))
	if err != nil {
		return false
	}
	exp, ok := a.sessions[c.Value]
	return ok && time.Now().Before(exp)
}

func (a *authenticator) isRequired() bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.hash != ""
}
