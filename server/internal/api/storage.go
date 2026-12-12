package api

import (
	"net/http"
	"time"

	"inverterhub/internal/httpx"
)

// handleStorage merangkum pemakaian penyimpanan agar retensi data terlihat
// di UI. Endpoint ini hanya membaca (read-only).
func (s *Server) handleStorage(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()

	var readings, readingsBytes, hourly, hourlyBytes, dailyRows, dedupeRows, dbBytes int64
	var oldest, newest *time.Time

	err := s.store.Pool.QueryRow(ctx, `
		SELECT count(*),
		       pg_total_relation_size('readings'),
		       min(ts),
		       max(ts)
		FROM readings`).Scan(&readings, &readingsBytes, &oldest, &newest)
	if err != nil {
		httpx.Error(w, http.StatusInternalServerError, "storage_error", "gagal membaca statistik penyimpanan")
		return
	}
	_ = s.store.Pool.QueryRow(ctx,
		`SELECT count(*), pg_total_relation_size('readings_hourly') FROM readings_hourly`,
	).Scan(&hourly, &hourlyBytes)
	_ = s.store.Pool.QueryRow(ctx, `SELECT count(*) FROM daily_energy`).Scan(&dailyRows)
	_ = s.store.Pool.QueryRow(ctx, `SELECT count(*) FROM ingest_dedupe`).Scan(&dedupeRows)
	_ = s.store.Pool.QueryRow(ctx, `SELECT pg_database_size(current_database())`).Scan(&dbBytes)

	httpx.JSON(w, http.StatusOK, map[string]any{
		"retentionDays":       s.cfg.ReadingRetentionDays,
		"hourlyRetentionDays": s.cfg.HourlyRetentionDays,
		"readings":            readings,
		"readingsBytes":       readingsBytes,
		"hourlyRows":          hourly,
		"hourlyBytes":         hourlyBytes,
		"dailyRows":           dailyRows,
		"dedupeRows":          dedupeRows,
		"dbBytes":             dbBytes,
		"oldestReading":       oldest,
		"newestReading":       newest,
	})
}
