package httpx

import (
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"strings"
	"sync"
	"time"
)

const MaxBody = 2 << 20 // 2 MB

func JSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	if v == nil {
		return
	}
	enc := json.NewEncoder(w)
	enc.SetEscapeHTML(false)
	_ = enc.Encode(v)
}

func Error(w http.ResponseWriter, status int, code, message string) {
	body := map[string]any{"error": code}
	if message != "" {
		body["message"] = message
	}
	JSON(w, status, body)
}

func DecodeJSON(w http.ResponseWriter, r *http.Request, dst any) error {
	if r.Body == nil {
		return errors.New("body kosong")
	}
	defer r.Body.Close()
	dec := json.NewDecoder(io.LimitReader(r.Body, MaxBody))
	dec.DisallowUnknownFields()
	if err := dec.Decode(dst); err != nil {
		if errors.Is(err, io.EOF) {
			return errors.New("body JSON kosong")
		}
		return err
	}
	return nil
}

// ClientIP menghormati X-Forwarded-For hanya bila server berada di belakang
// reverse proxy (TRUSTED_PROXY). Dipakai untuk rate limit login.
func ClientIP(r *http.Request, trustedProxy bool) string {
	if trustedProxy {
		if xff := r.Header.Get("X-Forwarded-For"); xff != "" {
			if i := strings.IndexByte(xff, ','); i > 0 {
				return strings.TrimSpace(xff[:i])
			}
			return strings.TrimSpace(xff)
		}
		if xr := r.Header.Get("X-Real-IP"); xr != "" {
			return strings.TrimSpace(xr)
		}
	}
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}

// RateLimiter adalah limiter jendela per menit yang aman untuk goroutine.
type RateLimiter struct {
	mu        sync.Mutex
	limit     int
	window    map[string]*bucket
	lastSweep time.Time
}

type bucket struct {
	minute int64
	count  int
}

func NewRateLimiter(perMinute int) *RateLimiter {
	if perMinute < 1 {
		perMinute = 60
	}
	return &RateLimiter{limit: perMinute, window: make(map[string]*bucket), lastSweep: time.Now()}
}

// Allow mengembalikan (allowed, retryAfterDetik).
func (l *RateLimiter) Allow(key string) (bool, int) {
	now := time.Now()
	minute := now.Unix() / 60
	l.mu.Lock()
	defer l.mu.Unlock()

	if now.Sub(l.lastSweep) > 10*time.Minute {
		for k, b := range l.window {
			if b.minute < minute-2 {
				delete(l.window, k)
			}
		}
		l.lastSweep = now
	}

	b := l.window[key]
	if b == nil || b.minute != minute {
		b = &bucket{minute: minute}
		l.window[key] = b
	}
	if b.count >= l.limit {
		sec := int(60 - (now.Unix() % 60))
		if sec < 1 {
			sec = 1
		}
		return false, sec
	}
	b.count++
	return true, 0
}
