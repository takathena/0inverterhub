package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"runtime/debug"
	"strings"
	"time"

	"inverterhub/internal/config"
	"inverterhub/internal/events"
	"inverterhub/internal/httpx"
	"inverterhub/internal/ingest"
	"inverterhub/internal/store"

	"github.com/jackc/pgx/v5"
)

const Version = "0.1.0"

type Server struct {
	cfg          config.Config
	store        *store.Store
	hub          *events.Hub
	ingest       *ingest.Service
	loginLimiter *httpx.RateLimiter
	startedAt    time.Time
}

func New(cfg config.Config, st *store.Store, hub *events.Hub, ing *ingest.Service) *Server {
	return &Server{
		cfg:          cfg,
		store:        st,
		hub:          hub,
		ingest:       ing,
		loginLimiter: httpx.NewRateLimiter(cfg.LoginRatePerMin),
		startedAt:    time.Now(),
	}
}

func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()

	// Publik
	mux.HandleFunc("GET /api/health", s.handleHealth)
	mux.HandleFunc("POST /api/auth/login", s.handleLogin)
	mux.HandleFunc("POST /api/ingest", s.ingest.HandleIngest)
	mux.HandleFunc("GET /api/device/config", s.ingest.HandleDeviceConfig)

	// Sesi
	mux.Handle("POST /api/auth/logout", s.requireAuth(http.HandlerFunc(s.handleLogout)))
	mux.Handle("GET /api/auth/me", s.requireAuth(http.HandlerFunc(s.handleMe)))
	mux.Handle("POST /api/auth/password", s.requireAuth(http.HandlerFunc(s.handleChangePassword)))
	mux.Handle("GET /api/events", s.requireAuth(http.HandlerFunc(s.handleEvents)))
	mux.Handle("GET /api/storage", s.requireAuth(http.HandlerFunc(s.handleStorage)))
	mux.Handle("GET /api/compare", s.requireAuth(http.HandlerFunc(s.handleCompare)))

	// Profil
	mux.Handle("GET /api/profiles", s.requireAuth(http.HandlerFunc(s.handleProfiles)))
	mux.Handle("GET /api/profiles/{key}", s.requireAuth(http.HandlerFunc(s.handleProfile)))
	mux.Handle("POST /api/profiles", s.requireAdmin(http.HandlerFunc(s.handleImportProfile)))
	mux.Handle("DELETE /api/profiles/{key}", s.requireAdmin(http.HandlerFunc(s.handleDeleteProfile)))

	// Device & dashboard
	mux.Handle("GET /api/overview", s.requireAuth(http.HandlerFunc(s.handleOverview)))
	mux.Handle("GET /api/devices", s.requireAuth(http.HandlerFunc(s.handleDevices)))
	mux.Handle("POST /api/devices", s.requireAuth(http.HandlerFunc(s.handleCreateDevice)))
	mux.Handle("GET /api/devices/{id}", s.requireAuth(http.HandlerFunc(s.handleDevice)))
	mux.Handle("PATCH /api/devices/{id}", s.requireAuth(http.HandlerFunc(s.handleUpdateDevice)))
	mux.Handle("DELETE /api/devices/{id}", s.requireAuth(http.HandlerFunc(s.handleDeleteDevice)))
	mux.Handle("GET /api/devices/{id}/token", s.requireAuth(http.HandlerFunc(s.handleRevealToken)))
	mux.Handle("POST /api/devices/{id}/token", s.requireAuth(http.HandlerFunc(s.handleRegenerateToken)))
	mux.Handle("GET /api/devices/{id}/dashboard", s.requireAuth(http.HandlerFunc(s.handleDashboard)))
	mux.Handle("GET /api/devices/{id}/readings", s.requireAuth(http.HandlerFunc(s.handleReadings)))
	mux.Handle("GET /api/devices/{id}/series", s.requireAuth(http.HandlerFunc(s.handleSeries)))
	mux.Handle("GET /api/devices/{id}/energy", s.requireAuth(http.HandlerFunc(s.handleEnergy)))
	mux.Handle("GET /api/devices/{id}/settings", s.requireAuth(http.HandlerFunc(s.handleGetSettings)))
	mux.Handle("POST /api/devices/{id}/settings", s.requireAuth(http.HandlerFunc(s.handleSetSetting)))
	mux.Handle("GET /api/devices/{id}/commands", s.requireAuth(http.HandlerFunc(s.handleCommands)))

	// Alert
	mux.Handle("GET /api/alerts", s.requireAuth(http.HandlerFunc(s.handleAlerts)))
	mux.Handle("POST /api/alerts/{id}/read", s.requireAuth(http.HandlerFunc(s.handleReadAlert)))
	mux.Handle("POST /api/alerts/read-all", s.requireAuth(http.HandlerFunc(s.handleReadAllAlerts)))

	var h http.Handler = mux
	h = s.recoverer(h)
	h = s.requestLogger(h)
	h = s.securityHeaders(h)
	h = s.cors(h)
	h = s.sameOrigin(h)
	return h
}

func (s *Server) handleHealth(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 3*time.Second)
	defer cancel()
	db := "up"
	if err := s.store.Pool.Ping(ctx); err != nil {
		db = "down"
	}
	status := http.StatusOK
	if db != "up" {
		status = http.StatusServiceUnavailable
	}
	httpx.JSON(w, status, map[string]any{
		"ok":        db == "up",
		"service":   "inverterhub",
		"version":   Version,
		"db":        db,
		"time":      time.Now().UTC().Format(time.RFC3339),
		"uptimeSec": int(time.Since(s.startedAt).Seconds()),
		"events":    s.hub.Count(),
	})
}

// ---------------------------------------------------------------------------
// Middleware
// ---------------------------------------------------------------------------

func (s *Server) recoverer(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			if rec := recover(); rec != nil {
				slog.Error("panic di handler", "err", rec, "path", r.URL.Path, "stack", string(debug.Stack()))
				httpx.Error(w, http.StatusInternalServerError, "internal", "terjadi kesalahan server")
			}
		}()
		next.ServeHTTP(w, r)
	})
}

func (s *Server) requestLogger(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		sw := &statusWriter{ResponseWriter: w, status: 200}
		next.ServeHTTP(sw, r)
		if strings.HasPrefix(r.URL.Path, "/api/") {
			slog.Debug("http", "method", r.Method, "path", r.URL.Path,
				"status", sw.status, "durasi", time.Since(start).String())
		}
	})
}

type statusWriter struct {
	http.ResponseWriter
	status int
}

func (w *statusWriter) WriteHeader(code int) {
	w.status = code
	w.ResponseWriter.WriteHeader(code)
}

func (w *statusWriter) Flush() {
	if f, ok := w.ResponseWriter.(http.Flusher); ok {
		f.Flush()
	}
}

func (s *Server) securityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Referrer-Policy", "strict-origin-when-cross-origin")
		w.Header().Set("X-Frame-Options", "DENY")
		next.ServeHTTP(w, r)
	})
}

func (s *Server) cors(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		origin := r.Header.Get("Origin")
		if origin != "" && s.cfg.CORSOrigin != "" && strings.EqualFold(origin, s.cfg.CORSOrigin) {
			w.Header().Set("Access-Control-Allow-Origin", origin)
			w.Header().Set("Access-Control-Allow-Credentials", "true")
			w.Header().Set("Access-Control-Allow-Methods", "GET,POST,PATCH,DELETE,OPTIONS")
			w.Header().Set("Access-Control-Allow-Headers", "Content-Type,X-Device-Token")
			w.Header().Set("Vary", "Origin")
			if r.Method == http.MethodOptions {
				w.WriteHeader(http.StatusNoContent)
				return
			}
		}
		next.ServeHTTP(w, r)
	})
}

// sameOrigin mencegah CSRF sederhana: bila request cookie membawa Origin,
// host-nya harus sama dengan Host server. Request tanpa Origin (curl, device)
// tetap diizinkan.
func (s *Server) sameOrigin(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodGet, http.MethodHead, http.MethodOptions:
			next.ServeHTTP(w, r)
			return
		}
		if strings.HasPrefix(r.URL.Path, "/api/ingest") || strings.HasPrefix(r.URL.Path, "/api/device/") {
			next.ServeHTTP(w, r)
			return
		}
		if s.cfg.CORSOrigin != "" {
			next.ServeHTTP(w, r)
			return
		}
		origin := r.Header.Get("Origin")
		if origin != "" && !sameHost(origin, r.Host) {
			httpx.Error(w, http.StatusForbidden, "cross_origin", "origin request tidak diizinkan")
			return
		}
		next.ServeHTTP(w, r)
	})
}

func sameHost(origin, host string) bool {
	origin = strings.TrimSpace(origin)
	if i := strings.Index(origin, "://"); i >= 0 {
		origin = origin[i+3:]
	}
	origin = strings.TrimSuffix(origin, "/")
	return strings.EqualFold(origin, host)
}

// ---------------------------------------------------------------------------
// Auth & context
// ---------------------------------------------------------------------------

type contextKey string

const userContextKey contextKey = "user"

type authUser struct {
	ID        string    `json:"id"`
	Name      string    `json:"name"`
	Email     string    `json:"email"`
	Role      string    `json:"role"`
	CreatedAt time.Time `json:"createdAt"`
}

func (s *Server) cookieName() string {
	if s.cfg.CookieName == "" {
		return "ih_session"
	}
	return s.cfg.CookieName
}

func (s *Server) setSessionCookie(w http.ResponseWriter, token string) {
	http.SetCookie(w, &http.Cookie{
		Name:     s.cookieName(),
		Value:    token,
		Path:     "/",
		HttpOnly: true,
		Secure:   s.cfg.CookieSecure,
		SameSite: http.SameSiteLaxMode,
		MaxAge:   int(s.cfg.SessionTTL.Seconds()),
	})
}

func (s *Server) clearSessionCookie(w http.ResponseWriter) {
	http.SetCookie(w, &http.Cookie{
		Name:     s.cookieName(),
		Value:    "",
		Path:     "/",
		HttpOnly: true,
		Secure:   s.cfg.CookieSecure,
		SameSite: http.SameSiteLaxMode,
		MaxAge:   -1,
	})
}

func (s *Server) requireAuth(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		c, err := r.Cookie(s.cookieName())
		if err != nil || strings.TrimSpace(c.Value) == "" {
			httpx.Error(w, http.StatusUnauthorized, "unauthorized", "silakan login")
			return
		}
		hash := sha256Hex(c.Value)
		var u authUser
		var active bool
		err = s.store.Pool.QueryRow(r.Context(), `
			SELECT u.id, u.name, u.email, u.role, u.is_active, u.created_at
			FROM sessions s JOIN users u ON u.id = s.user_id
			WHERE s.id = $1 AND s.expires_at > now()`, hash,
		).Scan(&u.ID, &u.Name, &u.Email, &u.Role, &active, &u.CreatedAt)
		if err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				httpx.Error(w, http.StatusUnauthorized, "unauthorized", "sesi berakhir, silakan login")
				return
			}
			slog.Error("auth: query sesi gagal", "err", err)
			httpx.Error(w, http.StatusInternalServerError, "internal", "gagal memeriksa sesi")
			return
		}
		if !active {
			httpx.Error(w, http.StatusForbidden, "user_inactive", "akun dinonaktifkan")
			return
		}
		_, _ = s.store.Pool.Exec(r.Context(),
			`UPDATE sessions SET last_seen_at = now() WHERE id = $1`, hash)
		ctx := context.WithValue(r.Context(), userContextKey, u)
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

func (s *Server) requireAdmin(next http.Handler) http.Handler {
	return s.requireAuth(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		u := currentUser(r)
		if u.Role != "admin" {
			httpx.Error(w, http.StatusForbidden, "forbidden", "hanya admin yang boleh melakukan aksi ini")
			return
		}
		next.ServeHTTP(w, r)
	}))
}

func currentUser(r *http.Request) authUser {
	u, _ := r.Context().Value(userContextKey).(authUser)
	return u
}

// ---------------------------------------------------------------------------
// SSE
// ---------------------------------------------------------------------------

func (s *Server) handleEvents(w http.ResponseWriter, r *http.Request) {
	flusher, ok := w.(http.Flusher)
	if !ok {
		httpx.Error(w, http.StatusInternalServerError, "stream_unsupported", "server tidak mendukung streaming")
		return
	}
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")
	w.Header().Set("X-Accel-Buffering", "no")

	ch := s.hub.Subscribe()
	defer s.hub.Unsubscribe(ch)

	_, _ = fmt.Fprint(w, "event: hello\ndata: {\"ok\":true}\n\n")
	flusher.Flush()

	heartbeat := time.NewTicker(25 * time.Second)
	defer heartbeat.Stop()

	for {
		select {
		case <-r.Context().Done():
			return
		case b, ok := <-ch:
			if !ok {
				return
			}
			_, _ = fmt.Fprintf(w, "event: message\ndata: %s\n\n", b)
			flusher.Flush()
		case <-heartbeat.C:
			_, _ = fmt.Fprint(w, ": ping\n\n")
			flusher.Flush()
		}
	}
}

// ---------------------------------------------------------------------------
// Profil
// ---------------------------------------------------------------------------

type profileSummary struct {
	Key           string   `json:"key"`
	Vendor        string   `json:"vendor"`
	Model         string   `json:"model"`
	Protocol      string   `json:"protocol"`
	Baudrate      int      `json:"baudrate"`
	Description   string   `json:"description"`
	Builtin       bool     `json:"builtin"`
	MetricCount   int      `json:"metricCount"`
	WritableCount int      `json:"writableCount"`
	InputSize     int      `json:"inputSize"`
	HoldingSize   int      `json:"holdingSize"`
	Tags          []string `json:"tags,omitempty"`
}

func (s *Server) handleProfiles(w http.ResponseWriter, r *http.Request) {
	rows, err := s.store.Pool.Query(r.Context(), `
		SELECT key, vendor, model, protocol, baudrate, description, doc, builtin
		FROM profiles ORDER BY vendor, model`)
	if err != nil {
		httpx.Error(w, http.StatusInternalServerError, "internal", err.Error())
		return
	}
	defer rows.Close()

	out := make([]profileSummary, 0, 16)
	for rows.Next() {
		var ps profileSummary
		var doc []byte
		if err := rows.Scan(&ps.Key, &ps.Vendor, &ps.Model, &ps.Protocol,
			&ps.Baudrate, &ps.Description, &doc, &ps.Builtin); err != nil {
			httpx.Error(w, http.StatusInternalServerError, "internal", err.Error())
			return
		}
		if p, err := parseProfileDoc(doc); err == nil {
			ps.MetricCount = len(p.Metrics)
			ps.WritableCount = len(p.Writable)
			ps.InputSize = p.InputSize()
			ps.HoldingSize = p.HoldingSize()
			ps.Tags = p.Tags
		}
		out = append(out, ps)
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"profiles": out})
}

func (s *Server) handleProfile(w http.ResponseWriter, r *http.Request) {
	key := r.PathValue("key")
	var doc []byte
	var builtin bool
	err := s.store.Pool.QueryRow(r.Context(),
		`SELECT doc, builtin FROM profiles WHERE key=$1`, key).Scan(&doc, &builtin)
	if err != nil {
		httpx.Error(w, http.StatusNotFound, "not_found", "profil tidak ditemukan")
		return
	}
	var raw json.RawMessage = doc
	httpx.JSON(w, http.StatusOK, map[string]any{
		"profile": raw,
		"builtin": builtin,
	})
}

func (s *Server) handleImportProfile(w http.ResponseWriter, r *http.Request) {
	body, err := readBody(r, 1<<20)
	if err != nil {
		httpx.Error(w, http.StatusBadRequest, "invalid_body", err.Error())
		return
	}
	p, err := parseProfileDoc(body)
	if err != nil {
		httpx.Error(w, http.StatusBadRequest, "invalid_profile", err.Error())
		return
	}
	u := currentUser(r)
	_, err = s.store.Pool.Exec(r.Context(), `
		INSERT INTO profiles(key, vendor, model, protocol, baudrate, description, doc, builtin)
		VALUES ($1,$2,$3,$4,$5,$6,$7,FALSE)
		ON CONFLICT (key) DO UPDATE SET
			vendor=EXCLUDED.vendor, model=EXCLUDED.model, protocol=EXCLUDED.protocol,
			baudrate=EXCLUDED.baudrate, description=EXCLUDED.description,
			doc=EXCLUDED.doc, updated_at=now()
		WHERE profiles.builtin = FALSE`,
		p.Key, p.Vendor, p.Model, p.Protocol, p.Baudrate, p.Description, string(body))
	if err != nil {
		httpx.Error(w, http.StatusConflict, "profile_conflict", err.Error())
		return
	}
	s.store.Audit(r.Context(), u.ID, u.Email, "profile_import", p.Key, "", "", p.Model)
	httpx.JSON(w, http.StatusOK, map[string]any{"ok": true, "key": p.Key})
}

func (s *Server) handleDeleteProfile(w http.ResponseWriter, r *http.Request) {
	key := r.PathValue("key")
	u := currentUser(r)
	tag, err := s.store.Pool.Exec(r.Context(),
		`DELETE FROM profiles WHERE key=$1 AND builtin=FALSE`, key)
	if err != nil {
		httpx.Error(w, http.StatusConflict, "profile_in_use", "profil masih dipakai perangkat")
		return
	}
	if tag.RowsAffected() == 0 {
		httpx.Error(w, http.StatusNotFound, "not_found", "profil tidak ditemukan atau profil bawaan")
		return
	}
	s.store.Audit(r.Context(), u.ID, u.Email, "profile_delete", key, "", "", "")
	httpx.JSON(w, http.StatusOK, map[string]any{"ok": true})
}

// readBody membaca body mentah dengan batas ukuran.
func readBody(r *http.Request, limit int64) ([]byte, error) {
	if r.Body == nil {
		return nil, errors.New("body kosong")
	}
	defer r.Body.Close()
	buf := make([]byte, 0, 4096)
	tmp := make([]byte, 4096)
	var total int64
	for {
		n, err := r.Body.Read(tmp)
		if n > 0 {
			total += int64(n)
			if total > limit {
				return nil, fmt.Errorf("body melebihi %d byte", limit)
			}
			buf = append(buf, tmp[:n]...)
		}
		if err != nil {
			if errors.Is(err, io.EOF) {
				break
			}
			return nil, err
		}
	}
	return buf, nil
}
