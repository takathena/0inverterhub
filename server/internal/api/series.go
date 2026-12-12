package api

import (
	"errors"
	"net/http"
	"time"

	"inverterhub/internal/httpx"
)

// handleSeries mengembalikan deret waktu dengan resolusi otomatis:
// data mentah untuk rentang pendek, ringkasan per jam untuk rentang menengah,
// dan ringkasan harian untuk rentang sangat panjang.
func (s *Server) handleSeries(w http.ResponseWriter, r *http.Request) {
	d, ok := deviceOr404(w, s, r)
	if !ok {
		return
	}

	now := time.Now().UTC()
	to, err := parseTimeParam(r.URL.Query().Get("to"), now)
	if err != nil {
		httpx.Error(w, http.StatusBadRequest, "bad_value", "parameter to tidak valid")
		return
	}
	from, err := parseTimeParam(r.URL.Query().Get("from"), to.Add(-24*time.Hour))
	if err != nil {
		httpx.Error(w, http.StatusBadRequest, "bad_value", "parameter from tidak valid")
		return
	}
	if !from.Before(to) {
		httpx.Error(w, http.StatusBadRequest, "bad_value", "from harus lebih awal dari to")
		return
	}
	if to.Sub(from) > 5*365*24*time.Hour {
		from = to.Add(-5 * 365 * 24 * time.Hour)
	}

	duration := to.Sub(from)
	res := r.URL.Query().Get("res")
	if res == "" || res == "auto" {
		switch {
		case duration <= 8*24*time.Hour:
			res = "raw"
		case duration <= 420*24*time.Hour:
			res = "hour"
		default:
			res = "day"
		}
	}

	switch res {
	case "raw":
		bucket := 300
		switch {
		case duration <= 6*time.Hour:
			bucket = 60
		case duration <= 2*24*time.Hour:
			bucket = 300
		default:
			bucket = 900
		}
		out, err := s.seriesRange(r, d.ID, from, to, bucket)
		if err != nil {
			httpx.Error(w, http.StatusInternalServerError, "internal", err.Error())
			return
		}
		httpx.JSON(w, http.StatusOK, map[string]any{
			"series": out, "resolution": "raw", "bucketSec": bucket,
			"from": from, "to": to,
		})
	case "hour":
		bucket := 3600
		switch {
		case duration > 180*24*time.Hour:
			bucket = 86400
		case duration > 45*24*time.Hour:
			bucket = 21600
		}
		out, err := s.hourlyRange(r, d.ID, from, to, bucket)
		if err != nil {
			httpx.Error(w, http.StatusInternalServerError, "internal", err.Error())
			return
		}
		httpx.JSON(w, http.StatusOK, map[string]any{
			"series": out, "resolution": "hour", "bucketSec": bucket,
			"from": from, "to": to,
		})
	case "day":
		out, err := s.dailySeries(r, d.ID, from, to)
		if err != nil {
			httpx.Error(w, http.StatusInternalServerError, "internal", err.Error())
			return
		}
		httpx.JSON(w, http.StatusOK, map[string]any{
			"series": out, "resolution": "day", "bucketSec": 86400,
			"from": from, "to": to,
		})
	default:
		httpx.Error(w, http.StatusBadRequest, "bad_value", "res harus auto, raw, hour, atau day")
	}
}

func (s *Server) seriesRange(r *http.Request, deviceID string, from, to time.Time, bucketSec int) ([]seriesPoint, error) {
	rows, err := s.store.Pool.Query(r.Context(), `
		SELECT to_timestamp(floor(extract(epoch FROM ts) / $2) * $2) AS bucket,
		       avg(pv_w), avg(load_w), avg(batt_w), avg(soc), avg(grid_w), max(temp_c), avg(room_temp_c)
		FROM readings
		WHERE device_id=$1 AND ts >= $3 AND ts < $4
		GROUP BY bucket ORDER BY bucket`, deviceID, bucketSec, from, to)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]seriesPoint, 0, 512)
	for rows.Next() {
		var p seriesPoint
		if err := rows.Scan(&p.TS, &p.PVW, &p.LoadW, &p.BattW, &p.SOC, &p.GridW, &p.TempC, &p.RoomTempC); err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

func (s *Server) hourlyRange(r *http.Request, deviceID string, from, to time.Time, bucketSec int) ([]seriesPoint, error) {
	rows, err := s.store.Pool.Query(r.Context(), `
		SELECT to_timestamp(floor(extract(epoch FROM hour) / $2) * $2) AS bucket,
		       avg(pv_avg_w), avg(load_avg_w), avg(batt_avg_w),
		       avg(soc_avg), avg(grid_avg_w), max(temp_max_c), avg(room_temp_avg)
		FROM readings_hourly
		WHERE device_id=$1 AND hour >= $3 AND hour < $4
		GROUP BY bucket ORDER BY bucket`, deviceID, bucketSec, from, to)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]seriesPoint, 0, 512)
	for rows.Next() {
		var p seriesPoint
		if err := rows.Scan(&p.TS, &p.PVW, &p.LoadW, &p.BattW, &p.SOC, &p.GridW, &p.TempC, &p.RoomTempC); err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

func (s *Server) dailySeries(r *http.Request, deviceID string, from, to time.Time) ([]seriesPoint, error) {
	rows, err := s.store.Pool.Query(r.Context(), `
		SELECT day, pv_kwh, load_kwh, batt_charge_kwh, batt_discharge_kwh,
		       grid_import_kwh, grid_export_kwh, soc_min, soc_max, temp_max_c
		FROM daily_energy
		WHERE device_id=$1 AND day >= $2::date AND day <= $3::date
		ORDER BY day`, deviceID, from, to)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]seriesPoint, 0, 512)
	for rows.Next() {
		var (
			day                    time.Time
			pvKWh, loadKWh         float64
			battCharge, battDis    float64
			gridImport, gridExport float64
			socMin, socMax, temp   float64
		)
		if err := rows.Scan(&day, &pvKWh, &loadKWh, &battCharge, &battDis,
			&gridImport, &gridExport, &socMin, &socMax, &temp); err != nil {
			return nil, err
		}
		out = append(out, seriesPoint{
			TS:    day,
			PVW:   pvKWh * 1000 / 24,
			LoadW: loadKWh * 1000 / 24,
			BattW: (battDis - battCharge) * 1000 / 24,
			SOC:   (socMin + socMax) / 2,
			GridW: (gridImport - gridExport) * 1000 / 24,
			TempC: temp,
		})
	}
	return out, rows.Err()
}

func parseTimeParam(v string, fallback time.Time) (time.Time, error) {
	if v == "" {
		return fallback, nil
	}
	if t, err := time.Parse(time.RFC3339, v); err == nil {
		return t.UTC(), nil
	}
	if t, err := time.Parse("2006-01-02T15:04", v); err == nil {
		return t.UTC(), nil
	}
	if t, err := time.Parse("2006-01-02", v); err == nil {
		return t.UTC(), nil
	}
	return time.Time{}, errors.New("invalid time")
}
