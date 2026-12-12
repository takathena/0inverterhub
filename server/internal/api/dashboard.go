package api

import (
	"context"
	"encoding/json"
	"net/http"
	"strconv"
	"time"

	"inverterhub/internal/httpx"
)

type seriesPoint struct {
	TS        time.Time `json:"ts"`
	PVW       float64   `json:"pvW"`
	LoadW     float64   `json:"loadW"`
	BattW     float64   `json:"battW"`
	SOC       float64   `json:"soc"`
	GridW     float64   `json:"gridW"`
	TempC     float64   `json:"tempC"`
	RoomTempC *float64  `json:"roomTempC,omitempty"`
}

func (s *Server) series(ctx context.Context, deviceID string, since time.Duration, bucketSec int) ([]seriesPoint, error) {
	if bucketSec < 60 {
		bucketSec = 60
	}
	rows, err := s.store.Pool.Query(ctx, `
		SELECT to_timestamp(floor(extract(epoch FROM ts) / $2) * $2) AS bucket,
		       avg(pv_w), avg(load_w), avg(batt_w), avg(soc), avg(grid_w), max(temp_c), avg(room_temp_c)
		FROM readings
		WHERE device_id = $1 AND ts >= now() - ($3 || ' seconds')::interval
		GROUP BY bucket ORDER BY bucket`, deviceID, bucketSec, int(since.Seconds()))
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

func (s *Server) dailyRows(ctx context.Context, deviceID string, days int) ([]dailyDTO, error) {
	if days < 1 {
		days = 30
	}
	if days > 365 {
		days = 365
	}
	rows, err := s.store.Pool.Query(ctx, `
		SELECT day::text, pv_kwh, load_kwh, batt_charge_kwh, batt_discharge_kwh,
		       grid_import_kwh, grid_export_kwh
		FROM daily_energy
		WHERE device_id=$1 AND day >= (now() - ($2 || ' days')::interval)::date
		ORDER BY day`, deviceID, days)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]dailyDTO, 0, days)
	for rows.Next() {
		var d dailyDTO
		if err := rows.Scan(&d.Day, &d.PVKWh, &d.LoadKWh, &d.BattChargeKWh,
			&d.BattDischargeKWh, &d.GridImportKWh, &d.GridExportKWh); err != nil {
			return nil, err
		}
		out = append(out, d)
	}
	return out, rows.Err()
}

type alertDTO struct {
	ID         string     `json:"id"`
	DeviceID   string     `json:"deviceId"`
	DeviceName string     `json:"deviceName,omitempty"`
	Type       string     `json:"type"`
	Severity   string     `json:"severity"`
	Message    string     `json:"message"`
	TS         time.Time  `json:"ts"`
	ReadAt     *time.Time `json:"readAt"`
}

func (s *Server) alertsFor(ctx context.Context, deviceID string, limit int, unreadOnly bool) ([]alertDTO, error) {
	if limit < 1 || limit > 200 {
		limit = 50
	}
	q := `SELECT a.id, a.device_id, COALESCE(d.name,''), a.type, a.severity, a.message,
	             a.ts, a.read_at
	      FROM alerts a LEFT JOIN devices d ON d.id = a.device_id`
	args := []any{}
	where := []string{}
	if deviceID != "" {
		args = append(args, deviceID)
		where = append(where, "a.device_id = $"+strconv.Itoa(len(args)))
	}
	if unreadOnly {
		where = append(where, "a.read_at IS NULL")
	}
	if len(where) > 0 {
		q += " WHERE " + joinAnd(where)
	}
	args = append(args, limit)
	q += " ORDER BY a.ts DESC LIMIT $" + strconv.Itoa(len(args))

	rows, err := s.store.Pool.Query(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]alertDTO, 0, limit)
	for rows.Next() {
		var a alertDTO
		if err := rows.Scan(&a.ID, &a.DeviceID, &a.DeviceName, &a.Type, &a.Severity,
			&a.Message, &a.TS, &a.ReadAt); err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

func joinAnd(parts []string) string {
	out := ""
	for i, p := range parts {
		if i > 0 {
			out += " AND "
		}
		out += p
	}
	return out
}

func (s *Server) handleOverview(w http.ResponseWriter, r *http.Request) {
	devices, err := s.listDevices(r.Context())
	if err != nil {
		httpx.Error(w, http.StatusInternalServerError, "internal", err.Error())
		return
	}
	totals := map[string]float64{}
	online := 0
	for _, d := range devices {
		if d.Status == "online" {
			online++
		}
		if d.Latest != nil {
			totals["pvW"] += d.Latest.PVW
			totals["loadW"] += d.Latest.LoadW
			totals["soc"] += d.Latest.SOC
			totals["gridW"] += d.Latest.GridW
			totals["tempC"] += d.Latest.TempC
		}
		if d.Today != nil {
			totals["pvTodayKwh"] += d.Today.PVKWh
			totals["loadTodayKwh"] += d.Today.LoadKWh
			totals["gridImportTodayKwh"] += d.Today.GridImportKWh
			totals["gridExportTodayKwh"] += d.Today.GridExportKWh
			totals["battChargeTodayKwh"] += d.Today.BattChargeKWh
			totals["battDischargeTodayKwh"] += d.Today.BattDischargeKWh
		}
	}
	if len(devices) > 0 {
		totals["soc"] = totals["soc"] / float64(len(devices))
		totals["tempC"] = totals["tempC"] / float64(len(devices))
	}
	alerts, _ := s.alertsFor(r.Context(), "", 8, true)

	httpx.JSON(w, http.StatusOK, map[string]any{
		"devices":       devices,
		"totals":        totals,
		"devicesTotal":  len(devices),
		"devicesOnline": online,
		"alerts":        alerts,
		"serverTime":    time.Now().UTC(),
	})
}

type deviceListItem struct {
	deviceFull
	Latest *readingDTO `json:"latest,omitempty"`
	Today  *dailyDTO   `json:"today,omitempty"`
}

func (s *Server) listDevices(ctx context.Context) ([]deviceListItem, error) {
	rows, err := s.store.Pool.Query(ctx, `
		SELECT d.id, d.name, COALESCE(d.serial,''), d.profile_key, d.location, d.timezone,
		       d.status, d.token_hint, d.last_seen_at, d.poll_interval_sec, d.rated_w,
		       d.tariff_per_kwh, d.export_tariff_per_kwh, d.wifi_ssid, d.device_ip,
		       d.created_at, p.vendor, p.model, p.protocol
		FROM devices d JOIN profiles p ON p.key = d.profile_key
		ORDER BY d.name`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]deviceListItem, 0, 8)
	for rows.Next() {
		var d deviceFull
		if err := rows.Scan(&d.ID, &d.Name, &d.Serial, &d.ProfileKey, &d.Location,
			&d.Timezone, &d.Status, &d.TokenHint, &d.LastSeenAt, &d.PollIntervalSec,
			&d.RatedW, &d.TariffPerKWh, &d.ExportTariffPerKWh, &d.WifiSSID, &d.DeviceIP,
			&d.CreatedAt, &d.Vendor, &d.Model, &d.Protocol); err != nil {
			return nil, err
		}
		latest, _ := s.latestReading(ctx, d.ID)
		today, _ := s.todayEnergy(ctx, d.ID, d.Timezone)
		out = append(out, deviceListItem{deviceFull: d, Latest: latest, Today: today})
	}
	return out, rows.Err()
}

func (s *Server) handleDashboard(w http.ResponseWriter, r *http.Request) {
	d, ok := deviceOr404(w, s, r)
	if !ok {
		return
	}
	ctx := r.Context()
	latest, _ := s.latestReading(ctx, d.ID)
	today, _ := s.todayEnergy(ctx, d.ID, d.Timezone)
	series24, _ := s.series(ctx, d.ID, 24*time.Hour, 300)
	series7d, _ := s.series(ctx, d.ID, 7*24*time.Hour, 3600)
	daily, _ := s.dailyRows(ctx, d.ID, 30)
	alerts, _ := s.alertsFor(ctx, d.ID, 20, false)

	var values, desired []byte
	var syncedAt *time.Time
	_ = s.store.Pool.QueryRow(ctx, `
		SELECT values, desired, synced_at FROM device_settings WHERE device_id=$1`, d.ID,
	).Scan(&values, &desired, &syncedAt)
	var pending int
	_ = s.store.Pool.QueryRow(ctx, `
		SELECT count(*) FROM commands WHERE device_id=$1 AND status IN ('pending','sent')`, d.ID,
	).Scan(&pending)

	settings := map[string]any{
		"values":    json.RawMessage(defaultJSON(values, "{}")),
		"desired":   json.RawMessage(defaultJSON(desired, "{}")),
		"syncedAt":  syncedAt,
		"pending":   pending,
		"available": publicProfile(d.Profile)["writable"],
	}

	// Statistik ringkas 24 jam dari data mentah.
	var minPV, maxPV, avgPV float64
	_ = s.store.Pool.QueryRow(ctx, `
		SELECT COALESCE(min(pv_w),0), COALESCE(max(pv_w),0), COALESCE(avg(pv_w),0)
		FROM readings WHERE device_id=$1 AND ts >= now() - interval '24 hours'`, d.ID,
	).Scan(&minPV, &maxPV, &avgPV)

	httpx.JSON(w, http.StatusOK, map[string]any{
		"device":   d,
		"profile":  publicProfile(d.Profile),
		"latest":   latest,
		"today":    today,
		"series24": series24,
		"series7d": series7d,
		"daily":    daily,
		"alerts":   alerts,
		"settings": settings,
		"stats": map[string]any{
			"pvMin24": minPV, "pvMax24": maxPV, "pvAvg24": avgPV,
			"points24": len(series24), "points7d": len(series7d),
		},
		"serverTime": time.Now().UTC(),
	})
}

func (s *Server) handleReadings(w http.ResponseWriter, r *http.Request) {
	d, ok := deviceOr404(w, s, r)
	if !ok {
		return
	}
	hours := queryInt(r, "hours", 24)
	if hours < 1 {
		hours = 1
	}
	if hours > 24*90 {
		hours = 24 * 90
	}
	bucket := r.URL.Query().Get("bucket")
	bucketSec := 300
	switch bucket {
	case "raw":
		bucketSec = 0
	case "1m":
		bucketSec = 60
	case "5m":
		bucketSec = 300
	case "15m":
		bucketSec = 900
	case "1h":
		bucketSec = 3600
	case "6h":
		bucketSec = 21600
	case "1d":
		bucketSec = 86400
	}
	if bucketSec == 0 {
		// Data mentah dibatasi agar respons tidak membengkak.
		rows, err := s.store.Pool.Query(r.Context(), `
			SELECT ts, pv_w, load_w, batt_w, soc, grid_w, temp_c, room_temp_c
			FROM readings WHERE device_id=$1 AND ts >= now() - ($2 || ' hours')::interval
			ORDER BY ts DESC LIMIT 3000`, d.ID, hours)
		if err != nil {
			httpx.Error(w, http.StatusInternalServerError, "internal", err.Error())
			return
		}
		defer rows.Close()
		out := make([]seriesPoint, 0, 512)
		for rows.Next() {
			var p seriesPoint
			if err := rows.Scan(&p.TS, &p.PVW, &p.LoadW, &p.BattW, &p.SOC, &p.GridW, &p.TempC, &p.RoomTempC); err != nil {
				httpx.Error(w, http.StatusInternalServerError, "internal", err.Error())
				return
			}
			out = append(out, p)
		}
		httpx.JSON(w, http.StatusOK, map[string]any{"series": out, "bucket": "raw"})
		return
	}
	series, err := s.series(r.Context(), d.ID, time.Duration(hours)*time.Hour, bucketSec)
	if err != nil {
		httpx.Error(w, http.StatusInternalServerError, "internal", err.Error())
		return
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"series": series, "bucket": bucket})
}

func (s *Server) handleEnergy(w http.ResponseWriter, r *http.Request) {
	d, ok := deviceOr404(w, s, r)
	if !ok {
		return
	}
	days := queryInt(r, "days", 30)
	daily, err := s.dailyRows(r.Context(), d.ID, days)
	if err != nil {
		httpx.Error(w, http.StatusInternalServerError, "internal", err.Error())
		return
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"daily": daily, "days": days})
}

func (s *Server) handleAlerts(w http.ResponseWriter, r *http.Request) {
	limit := queryInt(r, "limit", 50)
	unread := r.URL.Query().Get("unread") == "1"
	alerts, err := s.alertsFor(r.Context(), r.URL.Query().Get("deviceId"), limit, unread)
	if err != nil {
		httpx.Error(w, http.StatusInternalServerError, "internal", err.Error())
		return
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"alerts": alerts})
}

func (s *Server) handleReadAlert(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	tag, err := s.store.Pool.Exec(r.Context(),
		`UPDATE alerts SET read_at=now() WHERE id=$1 AND read_at IS NULL`, id)
	if err != nil {
		httpx.Error(w, http.StatusInternalServerError, "internal", err.Error())
		return
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"ok": true, "updated": tag.RowsAffected()})
}

func (s *Server) handleReadAllAlerts(w http.ResponseWriter, r *http.Request) {
	tag, err := s.store.Pool.Exec(r.Context(),
		`UPDATE alerts SET read_at=now() WHERE read_at IS NULL`)
	if err != nil {
		httpx.Error(w, http.StatusInternalServerError, "internal", err.Error())
		return
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"ok": true, "updated": tag.RowsAffected()})
}

func queryInt(r *http.Request, key string, fallback int) int {
	v := r.URL.Query().Get(key)
	if v == "" {
		return fallback
	}
	n, err := strconv.Atoi(v)
	if err != nil {
		return fallback
	}
	return n
}

func defaultJSON(b []byte, fallback string) []byte {
	if len(b) == 0 || string(b) == "null" {
		return []byte(fallback)
	}
	return b
}
