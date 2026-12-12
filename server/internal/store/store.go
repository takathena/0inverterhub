package store

import (
	"context"
	"embed"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"sort"
	"strings"
	"time"

	"inverterhub/internal/config"
	"inverterhub/internal/crypto"
	"inverterhub/internal/profile"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

//go:embed migrations/*.sql
var migrationsFS embed.FS

type Store struct {
	Pool *pgxpool.Pool
	Cfg  config.Config
}

// Open membuka pool dengan retry supaya nyaman dipakai di docker-compose
// (server bisa start sebelum PostgreSQL siap).
func Open(ctx context.Context, cfg config.Config) (*Store, error) {
	poolCfg, err := pgxpool.ParseConfig(cfg.DatabaseURL)
	if err != nil {
		return nil, fmt.Errorf("DATABASE_URL tidak valid: %w", err)
	}
	// Simple protocol memudahkan migrasi multi-statement dan query dinamis.
	poolCfg.ConnConfig.DefaultQueryExecMode = pgx.QueryExecModeSimpleProtocol
	poolCfg.MaxConns = 12
	poolCfg.MinConns = 2
	poolCfg.MaxConnLifetime = 30 * time.Minute

	var pool *pgxpool.Pool
	for attempt := 1; attempt <= 30; attempt++ {
		pool, err = pgxpool.NewWithConfig(ctx, poolCfg)
		if err == nil {
			pingCtx, cancel := context.WithTimeout(ctx, 3*time.Second)
			err = pool.Ping(pingCtx)
			cancel()
		}
		if err == nil {
			return &Store{Pool: pool, Cfg: cfg}, nil
		}
		if pool != nil {
			pool.Close()
			pool = nil
		}
		slog.Warn("database belum siap, coba lagi", "attempt", attempt, "err", err)
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(2 * time.Second):
		}
	}
	return nil, fmt.Errorf("tidak bisa terhubung ke database: %w", err)
}

func (s *Store) Close() {
	if s.Pool != nil {
		s.Pool.Close()
	}
}

// Migrate menjalankan file migrations/*.sql secara berurutan dan idempoten.
func (s *Store) Migrate(ctx context.Context) error {
	if _, err := s.Pool.Exec(ctx, `
		CREATE TABLE IF NOT EXISTS schema_migrations (
			version    TEXT PRIMARY KEY,
			applied_at TIMESTAMPTZ NOT NULL DEFAULT now()
		)`); err != nil {
		return fmt.Errorf("buat schema_migrations: %w", err)
	}

	entries, err := fs.ReadDir(migrationsFS, "migrations")
	if err != nil {
		return err
	}
	names := make([]string, 0, len(entries))
	for _, e := range entries {
		if !e.IsDir() && strings.HasSuffix(e.Name(), ".sql") {
			names = append(names, e.Name())
		}
	}
	sort.Strings(names)

	for _, name := range names {
		var exists bool
		if err := s.Pool.QueryRow(ctx,
			`SELECT EXISTS(SELECT 1 FROM schema_migrations WHERE version = $1)`, name,
		).Scan(&exists); err != nil {
			return err
		}
		if exists {
			continue
		}
		body, err := migrationsFS.ReadFile("migrations/" + name)
		if err != nil {
			return err
		}

		tx, err := s.Pool.Begin(ctx)
		if err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, string(body)); err != nil {
			_ = tx.Rollback(ctx)
			return fmt.Errorf("migrasi %s gagal: %w", name, err)
		}
		if _, err := tx.Exec(ctx,
			`INSERT INTO schema_migrations(version) VALUES ($1)`, name,
		); err != nil {
			_ = tx.Rollback(ctx)
			return err
		}
		if err := tx.Commit(ctx); err != nil {
			return err
		}
		slog.Info("migrasi diterapkan", "file", name)
	}
	return nil
}

// SyncBuiltinProfiles memasang/memperbarui profil bawaan. Profil kustom yang
// dibuat pengguna tidak pernah ditimpa.
func (s *Store) SyncBuiltinProfiles(ctx context.Context) error {
	builtins, err := profile.Builtins()
	if err != nil {
		return err
	}
	for _, b := range builtins {
		p := b.Profile
		_, err := s.Pool.Exec(ctx, `
			INSERT INTO profiles(key, vendor, model, protocol, baudrate, description, doc, builtin)
			VALUES ($1,$2,$3,$4,$5,$6,$7,TRUE)
			ON CONFLICT (key) DO UPDATE SET
				vendor = EXCLUDED.vendor,
				model = EXCLUDED.model,
				protocol = EXCLUDED.protocol,
				baudrate = EXCLUDED.baudrate,
				description = EXCLUDED.description,
				doc = EXCLUDED.doc,
				builtin = TRUE,
				updated_at = now()
			WHERE profiles.builtin = TRUE`,
			p.Key, p.Vendor, p.Model, p.Protocol, p.Baudrate, p.Description, string(b.Doc),
		)
		if err != nil {
			return fmt.Errorf("sinkron profil %s: %w", p.Key, err)
		}
	}
	slog.Info("profil bawaan disinkronkan", "jumlah", len(builtins))
	return nil
}

// EnsureAdmin membuat akun admin pertama bila tabel users masih kosong.
// Password sementara dicetak sekali ke log (atau diambil dari ADMIN_PASSWORD).
func (s *Store) EnsureAdmin(ctx context.Context) error {
	var count int
	if err := s.Pool.QueryRow(ctx, `SELECT count(*) FROM users`).Scan(&count); err != nil {
		return err
	}
	if count > 0 {
		return nil
	}

	email := strings.ToLower(strings.TrimSpace(s.Cfg.AdminEmail))
	if email == "" {
		email = "admin@inverterhub.local"
	}
	name := strings.TrimSpace(s.Cfg.AdminName)
	if name == "" {
		name = "Administrator"
	}
	password := s.Cfg.AdminPassword
	generated := false
	if password == "" {
		password = crypto.NewPassword()
		generated = true
	}
	if len(password) < 8 {
		return errors.New("ADMIN_PASSWORD minimal 8 karakter")
	}
	hash, err := crypto.HashPassword(password)
	if err != nil {
		return err
	}
	_, err = s.Pool.Exec(ctx, `
		INSERT INTO users(id, name, email, password_hash, role)
		VALUES ($1,$2,$3,$4,'admin')`,
		crypto.RandomID(), name, email, hash)
	if err != nil {
		return err
	}
	if generated {
		slog.Warn("AKUN ADMIN DIBUAT — SIMPAN SEKARANG, TIDAK AKAN DITAMPILKAN LAGI",
			"email", email, "password", password)
	} else {
		slog.Info("akun admin dibuat", "email", email)
	}
	return nil
}

// Cleanup menjalankan pembersihan berkala: sesi kedaluwarsa, dedupe ingest,
// dan audit log lama. Retensi readings dijalankan terpisah lewat
// PurgeOldReadings supaya tidak memblokir job status.
func (s *Store) Cleanup(ctx context.Context) {
	_, _ = s.Pool.Exec(ctx, `DELETE FROM sessions WHERE expires_at < now() - interval '1 day'`)
	_, _ = s.Pool.Exec(ctx, `DELETE FROM ingest_dedupe WHERE ts < now() - interval '48 hours'`)
	_, _ = s.Pool.Exec(ctx, `DELETE FROM audit_logs WHERE ts < now() - interval '365 days'`)
}

// PurgeOldReadings menghapus data mentah lebih tua dari retentionDays secara
// bertahap supaya tidak mengunci tabel terlalu lama. retentionDays <= 0
// berarti retensi nonaktif (data disimpan selamanya). Agregat harian di
// daily_energy tidak tersentuh.
func (s *Store) PurgeOldReadings(ctx context.Context, retentionDays int) (int64, error) {
	if retentionDays <= 0 {
		return 0, nil
	}
	const batch = 5000
	var total int64
	for {
		tag, err := s.Pool.Exec(ctx, `
			DELETE FROM readings
			WHERE id IN (
				SELECT id FROM readings
				WHERE ts < now() - ($1 || ' days')::interval
				LIMIT $2
			)`, retentionDays, batch)
		if err != nil {
			return total, err
		}
		n := tag.RowsAffected()
		total += n
		if n < batch {
			return total, nil
		}
		select {
		case <-ctx.Done():
			return total, ctx.Err()
		default:
		}
	}
}

// MarkOffline menandai perangkat yang tidak mengirim data melewati beberapa
// interval polling sebagai offline.
func (s *Store) MarkOffline(ctx context.Context, ticks float64) (int64, error) {
	tag, err := s.Pool.Exec(ctx, `
		UPDATE devices
		SET status = 'offline', updated_at = now()
		WHERE status = 'online'
		  AND (last_seen_at IS NULL OR last_seen_at < now() - (poll_interval_sec * $1 || ' seconds')::interval)`,
		ticks)
	if err != nil {
		return 0, err
	}
	return tag.RowsAffected(), nil
}

// ExpireCommands membatalkan command yang tidak diambil/diakui firmware.
func (s *Store) ExpireCommands(ctx context.Context) (int64, error) {
	tag, err := s.Pool.Exec(ctx, `
		UPDATE commands
		SET status = 'expired', result_at = now(), detail = 'timeout menunggu gateway'
		WHERE status IN ('pending', 'sent') AND created_at < now() - interval '2 minutes'`)
	if err != nil {
		return 0, err
	}
	return tag.RowsAffected(), nil
}

// Audit menulis audit log ringan. Kegagalan audit tidak boleh menggagalkan aksi.
func (s *Store) Audit(ctx context.Context, userID, actor, action, target, oldVal, newVal, detail string) {
	_, _ = s.Pool.Exec(ctx, `
		INSERT INTO audit_logs(id, user_id, actor, action, target, old_value, new_value, detail)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8)`,
		crypto.RandomID(), userID, actor, action, target, oldVal, newVal, detail)
}
