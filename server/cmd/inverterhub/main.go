package main

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"inverterhub/internal/api"
	"inverterhub/internal/config"
	"inverterhub/internal/events"
	"inverterhub/internal/ingest"
	"inverterhub/internal/store"
)

func main() {
	cfg, err := config.Load()
	if err != nil {
		slog.Error("konfigurasi tidak valid", "err", err)
		os.Exit(1)
	}
	setupLogger()

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	slog.Info("InverterHub mulai", "config", cfg.String())

	st, err := store.Open(ctx, cfg)
	if err != nil {
		slog.Error("gagal membuka database", "err", err)
		os.Exit(1)
	}
	defer st.Close()

	if err := st.Migrate(ctx); err != nil {
		slog.Error("migrasi gagal", "err", err)
		os.Exit(1)
	}
	if err := st.SyncBuiltinProfiles(ctx); err != nil {
		slog.Error("sinkron profil gagal", "err", err)
		os.Exit(1)
	}
	if err := st.EnsureAdmin(ctx); err != nil {
		slog.Error("bootstrap admin gagal", "err", err)
		os.Exit(1)
	}

	hub := events.NewHub()
	ing := ingest.New(st, hub, cfg.IngestRatePerMin)
	apiServer := api.New(cfg, st, hub, ing)

	if !cfg.DisableJobs {
		// Ringkas data mentah yang sudah ada SEBELUM retensi mentah
		// dipersingkat, supaya tidak ada detail yang hilang tanpa ringkasan.
		if err := st.BackfillRollups(ctx); err != nil {
			slog.Warn("backfill ringkasan gagal; retensi mentah akan ditunda", "err", err)
		}
		go runJobs(ctx, st, cfg)
		go runRollups(ctx, st)
		go runRetention(ctx, st, cfg)
	}

	srv := &http.Server{
		Addr:              cfg.Addr,
		Handler:           apiServer.Handler(),
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      0, // SSE butuh koneksi panjang
		IdleTimeout:       120 * time.Second,
	}

	go func() {
		slog.Info("HTTP server mendengarkan", "addr", cfg.Addr, "publicURL", cfg.PublicURL)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			slog.Error("HTTP server berhenti", "err", err)
			stop()
		}
	}()

	<-ctx.Done()
	slog.Info("mematikan server...")
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := srv.Shutdown(shutdownCtx); err != nil {
		slog.Warn("shutdown tidak bersih", "err", err)
	}
	slog.Info("selesai")
}

func runJobs(ctx context.Context, st *store.Store, cfg config.Config) {
	statusTick := time.NewTicker(30 * time.Second)
	defer statusTick.Stop()
	cleanupTick := time.NewTicker(1 * time.Hour)
	defer cleanupTick.Stop()

	// Jalankan sekali saat start supaya status langsung benar.
	runStatusJobs(ctx, st, cfg)

	for {
		select {
		case <-ctx.Done():
			return
		case <-statusTick.C:
			runStatusJobs(ctx, st, cfg)
		case <-cleanupTick.C:
			st.Cleanup(ctx)
		}
	}
}

func runStatusJobs(ctx context.Context, st *store.Store, cfg config.Config) {
	if n, err := st.MarkOffline(ctx, cfg.OfflineAfterTicks); err == nil && n > 0 {
		slog.Info("perangkat ditandai offline", "jumlah", n)
	}
	if n, err := st.ExpireCommands(ctx); err == nil && n > 0 {
		slog.Info("command kedaluwarsa", "jumlah", n)
	}
}

// runRollups meringkas data mentah menjadi per jam dan menutup hari
// sebelumnya. Dijalankan berkala; semua operasi idempotent.
func runRollups(ctx context.Context, st *store.Store) {
	tick := time.NewTicker(10 * time.Minute)
	defer tick.Stop()
	for {
		if err := st.RollupRecent(ctx); err != nil {
			slog.Warn("ringkasan per jam gagal", "err", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
		}
	}
}

// runRetention menghapus readings lama sekali sehari agar tabel tidak tumbuh
// tanpa batas. Backfill dijalankan lebih dulu; bila gagal, data mentah TIDAK
// dihapus. Agregat harian (daily_energy) tetap disimpan selamanya.
func runRetention(ctx context.Context, st *store.Store, cfg config.Config) {
	if cfg.ReadingRetentionDays <= 0 && cfg.HourlyRetentionDays <= 0 {
		slog.Info("retensi data nonaktif")
		return
	}
	slog.Info("retensi data aktif",
		"mentahHari", cfg.ReadingRetentionDays, "perJamHari", cfg.HourlyRetentionDays)
	// Beri jeda singkat agar server & database siap sebelum purge pertama.
	select {
	case <-ctx.Done():
		return
	case <-time.After(2 * time.Minute):
	}
	for {
		if cfg.ReadingRetentionDays > 0 {
			if err := st.BackfillRollups(ctx); err != nil {
				slog.Warn("retensi mentah ditunda: backfill gagal", "err", err)
			} else if n, err := st.PurgeOldReadings(ctx, cfg.ReadingRetentionDays); err != nil {
				slog.Warn("purge readings gagal", "err", err)
			} else if n > 0 {
				slog.Info("readings lama dihapus", "jumlah", n, "hari", cfg.ReadingRetentionDays)
			}
		}
		if cfg.HourlyRetentionDays > 0 {
			if n, err := st.PurgeOldHourly(ctx, cfg.HourlyRetentionDays); err != nil {
				slog.Warn("purge readings_hourly gagal", "err", err)
			} else if n > 0 {
				slog.Info("ringkasan per jam lama dihapus", "jumlah", n, "hari", cfg.HourlyRetentionDays)
			}
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(24 * time.Hour):
		}
	}
}

func setupLogger() {
	level := slog.LevelInfo
	switch os.Getenv("LOG_LEVEL") {
	case "debug":
		level = slog.LevelDebug
	case "warn":
		level = slog.LevelWarn
	case "error":
		level = slog.LevelError
	}
	handler := slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{Level: level})
	slog.SetDefault(slog.New(handler))
}
