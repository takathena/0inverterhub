package config

import (
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"
)

// Config adalah seluruh konfigurasi runtime server.
type Config struct {
	Addr              string
	DatabaseURL       string
	AppSecret         string
	AdminEmail        string
	AdminPassword     string
	AdminName         string
	CookieName        string
	CookieSecure      bool
	SessionTTL        time.Duration
	IngestRatePerMin  int
	LoginRatePerMin   int
	CORSOrigin        string
	TrustedProxy      bool
	DisableJobs       bool
	OfflineAfterTicks float64
	PublicURL         string
	// ReadingRetentionDays membatasi umur data mentah di tabel readings.
	// 0 = nonaktif (simpan selamanya). Agregat harian tidak terpengaruh.
	ReadingRetentionDays int
	// HourlyRetentionDays membatasi umur ringkasan per jam. Default 400 hari
	// supaya perbandingan tahunan masih punya detail per jam.
	HourlyRetentionDays int
}

// Load membaca environment. APP_SECRET wajib diisi (minimal 16 karakter)
// supaya token device bisa dienkripsi dan sesi tidak memakai nilai default.
func Load() (Config, error) {
	cfg := Config{
		Addr:                 env("ADDR", ":8080"),
		DatabaseURL:          env("DATABASE_URL", "postgres://inverterhub:inverterhub@localhost:5432/inverterhub?sslmode=disable"),
		AppSecret:            os.Getenv("APP_SECRET"),
		AdminEmail:           env("ADMIN_EMAIL", "admin@inverterhub.local"),
		AdminPassword:        os.Getenv("ADMIN_PASSWORD"),
		AdminName:            env("ADMIN_NAME", "Administrator"),
		CookieName:           env("COOKIE_NAME", "ih_session"),
		CookieSecure:         envBool("COOKIE_SECURE", false),
		SessionTTL:           time.Duration(envInt("SESSION_TTL_HOURS", 168)) * time.Hour,
		IngestRatePerMin:     envInt("INGEST_RATE_PER_MIN", 120),
		LoginRatePerMin:      envInt("LOGIN_RATE_PER_MIN", 10),
		CORSOrigin:           strings.TrimRight(os.Getenv("CORS_ORIGIN"), "/"),
		TrustedProxy:         envBool("TRUSTED_PROXY", true),
		DisableJobs:          envBool("DISABLE_JOBS", false),
		OfflineAfterTicks:    envFloat("OFFLINE_AFTER_TICKS", 3),
		PublicURL:            env("PUBLIC_URL", "http://localhost"),
		ReadingRetentionDays: envInt("READING_RETENTION_DAYS", 7),
		HourlyRetentionDays:  envInt("HOURLY_RETENTION_DAYS", 400),
	}

	if len(cfg.AppSecret) < 16 {
		return cfg, errors.New("APP_SECRET wajib diisi minimal 16 karakter (contoh: openssl rand -hex 32)")
	}
	if cfg.IngestRatePerMin < 1 {
		cfg.IngestRatePerMin = 120
	}
	if cfg.SessionTTL <= 0 {
		cfg.SessionTTL = 7 * 24 * time.Hour
	}
	if cfg.OfflineAfterTicks < 1 {
		cfg.OfflineAfterTicks = 3
	}
	if cfg.ReadingRetentionDays < 0 {
		cfg.ReadingRetentionDays = 0
	}
	if cfg.ReadingRetentionDays > 3650 {
		cfg.ReadingRetentionDays = 3650
	}
	if cfg.HourlyRetentionDays < 0 {
		cfg.HourlyRetentionDays = 0
	}
	if cfg.HourlyRetentionDays > 3650 {
		cfg.HourlyRetentionDays = 3650
	}
	return cfg, nil
}

func env(key, fallback string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return v
	}
	return fallback
}

func envInt(key string, fallback int) int {
	v, err := strconv.Atoi(strings.TrimSpace(os.Getenv(key)))
	if err != nil {
		return fallback
	}
	return v
}

func envFloat(key string, fallback float64) float64 {
	v, err := strconv.ParseFloat(strings.TrimSpace(os.Getenv(key)), 64)
	if err != nil {
		return fallback
	}
	return v
}

func envBool(key string, fallback bool) bool {
	v := strings.ToLower(strings.TrimSpace(os.Getenv(key)))
	if v == "" {
		return fallback
	}
	return v == "1" || v == "true" || v == "yes" || v == "on"
}

func (c Config) String() string {
	return fmt.Sprintf("addr=%s db=%s admin=%s secureCookie=%v jobs=%v retentionRaw=%d retentionHourly=%d",
		c.Addr, redactDSN(c.DatabaseURL), c.AdminEmail, c.CookieSecure, !c.DisableJobs,
		c.ReadingRetentionDays, c.HourlyRetentionDays)
}

func redactDSN(dsn string) string {
	if i := strings.Index(dsn, "://"); i >= 0 {
		rest := dsn[i+3:]
		if at := strings.Index(rest, "@"); at >= 0 {
			return dsn[:i+3] + "***@" + rest[at+1:]
		}
	}
	return dsn
}
