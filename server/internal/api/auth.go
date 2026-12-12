package api

import (
	"errors"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"inverterhub/internal/crypto"
	"inverterhub/internal/httpx"
	"inverterhub/internal/profile"

	"github.com/jackc/pgx/v5"
)

func sha256Hex(s string) string { return crypto.SHA256Hex(s) }

func parseProfileDoc(b []byte) (*profile.Profile, error) { return profile.Parse(b) }

type loginRequest struct {
	Email    string `json:"email"`
	Password string `json:"password"`
}

func (s *Server) handleLogin(w http.ResponseWriter, r *http.Request) {
	ip := httpx.ClientIP(r, s.cfg.TrustedProxy)
	var req loginRequest
	if err := httpx.DecodeJSON(w, r, &req); err != nil {
		httpx.Error(w, http.StatusBadRequest, "invalid_body", err.Error())
		return
	}
	email := strings.ToLower(strings.TrimSpace(req.Email))
	if email == "" || req.Password == "" {
		httpx.Error(w, http.StatusBadRequest, "missing_fields", "email dan password wajib diisi")
		return
	}
	if ok, retry := s.loginLimiter.Allow(ip + "|" + email); !ok {
		w.Header().Set("Retry-After", itoa(retry))
		httpx.Error(w, http.StatusTooManyRequests, "rate_limited", "terlalu banyak percobaan login")
		return
	}

	var (
		id, name, role, hash string
		active               bool
		createdAt            time.Time
	)
	err := s.store.Pool.QueryRow(r.Context(), `
		SELECT id, name, role, password_hash, is_active, created_at
		FROM users WHERE lower(email) = $1`, email,
	).Scan(&id, &name, &role, &hash, &active, &createdAt)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			httpx.Error(w, http.StatusUnauthorized, "invalid_credentials", "email atau password salah")
			return
		}
		slog.Error("login: query user gagal", "err", err)
		httpx.Error(w, http.StatusInternalServerError, "internal", "gagal memproses login")
		return
	}
	if !active {
		httpx.Error(w, http.StatusForbidden, "user_inactive", "akun dinonaktifkan")
		return
	}
	if !crypto.CheckPassword(hash, req.Password) {
		httpx.Error(w, http.StatusUnauthorized, "invalid_credentials", "email atau password salah")
		return
	}

	token := crypto.NewSessionToken()
	expires := time.Now().Add(s.cfg.SessionTTL)
	if _, err := s.store.Pool.Exec(r.Context(), `
		INSERT INTO sessions(id, user_id, expires_at) VALUES ($1,$2,$3)`,
		sha256Hex(token), id, expires); err != nil {
		slog.Error("login: simpan sesi gagal", "err", err)
		httpx.Error(w, http.StatusInternalServerError, "internal", "gagal membuat sesi")
		return
	}
	_, _ = s.store.Pool.Exec(r.Context(),
		`UPDATE users SET last_login_at = now() WHERE id = $1`, id)
	_, _ = s.store.Pool.Exec(r.Context(),
		`DELETE FROM sessions WHERE user_id = $1 AND (expires_at < now() OR id <> $2)`, id, sha256Hex(token))

	s.setSessionCookie(w, token)
	s.store.Audit(r.Context(), id, email, "login", id, "", "", ip)

	httpx.JSON(w, http.StatusOK, map[string]any{
		"user": authUser{ID: id, Name: name, Email: email, Role: role, CreatedAt: createdAt},
	})
}

func (s *Server) handleLogout(w http.ResponseWriter, r *http.Request) {
	if c, err := r.Cookie(s.cookieName()); err == nil && c.Value != "" {
		_, _ = s.store.Pool.Exec(r.Context(),
			`DELETE FROM sessions WHERE id = $1`, sha256Hex(c.Value))
	}
	s.clearSessionCookie(w)
	httpx.JSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) handleMe(w http.ResponseWriter, r *http.Request) {
	u := currentUser(r)
	var unread int
	_ = s.store.Pool.QueryRow(r.Context(),
		`SELECT count(*) FROM alerts WHERE read_at IS NULL`).Scan(&unread)
	var deviceCount int
	_ = s.store.Pool.QueryRow(r.Context(),
		`SELECT count(*) FROM devices`).Scan(&deviceCount)
	httpx.JSON(w, http.StatusOK, map[string]any{
		"user":         u,
		"unreadAlerts": unread,
		"deviceCount":  deviceCount,
		"version":      Version,
	})
}

type changePasswordRequest struct {
	OldPassword string `json:"oldPassword"`
	NewPassword string `json:"newPassword"`
}

func (s *Server) handleChangePassword(w http.ResponseWriter, r *http.Request) {
	u := currentUser(r)
	var req changePasswordRequest
	if err := httpx.DecodeJSON(w, r, &req); err != nil {
		httpx.Error(w, http.StatusBadRequest, "invalid_body", err.Error())
		return
	}
	if len(req.NewPassword) < 8 {
		httpx.Error(w, http.StatusBadRequest, "password_min", "password baru minimal 8 karakter")
		return
	}
	var hash string
	if err := s.store.Pool.QueryRow(r.Context(),
		`SELECT password_hash FROM users WHERE id=$1`, u.ID).Scan(&hash); err != nil {
		httpx.Error(w, http.StatusNotFound, "not_found", "user tidak ditemukan")
		return
	}
	if !crypto.CheckPassword(hash, req.OldPassword) {
		httpx.Error(w, http.StatusUnauthorized, "invalid_credentials", "password lama salah")
		return
	}
	newHash, err := crypto.HashPassword(req.NewPassword)
	if err != nil {
		httpx.Error(w, http.StatusInternalServerError, "internal", err.Error())
		return
	}
	if _, err := s.store.Pool.Exec(r.Context(),
		`UPDATE users SET password_hash=$1 WHERE id=$2`, newHash, u.ID); err != nil {
		httpx.Error(w, http.StatusInternalServerError, "internal", "gagal menyimpan password")
		return
	}
	currentHash := ""
	if c, err := r.Cookie(s.cookieName()); err == nil {
		currentHash = sha256Hex(c.Value)
	}
	_, _ = s.store.Pool.Exec(r.Context(),
		`DELETE FROM sessions WHERE user_id=$1 AND id <> $2`, u.ID, currentHash)
	s.store.Audit(r.Context(), u.ID, u.Email, "password_change", u.ID, "", "", "")
	httpx.JSON(w, http.StatusOK, map[string]any{"ok": true})
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	neg := n < 0
	if neg {
		n = -n
	}
	var b [20]byte
	i := len(b)
	for n > 0 {
		i--
		b[i] = byte('0' + n%10)
		n /= 10
	}
	if neg {
		i--
		b[i] = '-'
	}
	return string(b[i:])
}
