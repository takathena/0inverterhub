package ingest

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"math"
	"net"
	"net/http"
	"strings"
	"sync"
	"time"

	"inverterhub/internal/crypto"
	"inverterhub/internal/events"
	"inverterhub/internal/httpx"
	"inverterhub/internal/profile"
	"inverterhub/internal/store"
	"inverterhub/internal/util"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

// Service menangani kontrak device: POST /api/ingest dan GET /api/device/config.
type Service struct {
	Store      *store.Store
	Hub        *events.Hub
	RatePerMin int

	mu sync.Mutex
	rl map[string]*rlWindow
}

type rlWindow struct {
	minute int64
	count  int
}

func New(st *store.Store, hub *events.Hub, ratePerMin int) *Service {
	if ratePerMin < 1 {
		ratePerMin = 120
	}
	return &Service{
		Store:      st,
		Hub:        hub,
		RatePerMin: ratePerMin,
		rl:         make(map[string]*rlWindow),
	}
}

type ingestRequest struct {
	PayloadID string `json:"payload_id"`
	DeviceTS  *int64 `json:"device_ts"`
	Slave     int    `json:"slave"`
	// Dikirim firmware sebagai diagnostik; tidak dipakai untuk decode karena
	// server selalu memakai profil yang tersimpan di database.
	ProfileKey   string             `json:"profile_key"`
	InputRaw     []float64          `json:"input_raw"`
	HoldingRaw   []float64          `json:"holding_raw"`
	IntervalSec  int                `json:"interval_sec"`
	RoomTempC    *float64           `json:"room_temp_c"`
	RoomHumidity *float64           `json:"room_humidity"`
	WifiSSID     *string            `json:"wifi_ssid"`
	DeviceIP     *string            `json:"device_ip"`
	OK           *bool              `json:"ok"`
	Error        *string            `json:"error"`
	CmdResults   []cmdResult        `json:"cmd_results"`
	Metrics      map[string]float64 `json:"metrics"`

	// Kontrak legacy (tanpa register mentah) — berguna untuk simulator/Uji.
	PVW   *float64 `json:"pvW"`
	LoadW *float64 `json:"loadW"`
	BattW *float64 `json:"battW"`
	SOC   *float64 `json:"soc"`
	GridW *float64 `json:"gridW"`
	TempC *float64 `json:"tempC"`
}

type cmdResult struct {
	ID       string `json:"id"`
	OK       bool   `json:"ok"`
	Readback *int64 `json:"readback"`
	Error    string `json:"error"`
}

type deviceRow struct {
	ID              string
	Name            string
	ProfileKey      string
	Timezone        string
	PollIntervalSec int
	RatedW          float64
	AlertConfig     []byte
	Doc             []byte
	Profile         *profile.Profile
}

func (s *Service) loadDevice(ctx context.Context, token string) (*deviceRow, error) {
	if strings.TrimSpace(token) == "" {
		return nil, errors.New("missing_token")
	}
	hash := crypto.SHA256Hex(token)
	var d deviceRow
	err := s.Store.Pool.QueryRow(ctx, `
		SELECT d.id, d.name, d.profile_key, d.timezone, d.poll_interval_sec,
		       d.rated_w, d.alert_config, p.doc
		FROM devices d
		JOIN profiles p ON p.key = d.profile_key
		WHERE d.token_hash = $1`, hash,
	).Scan(&d.ID, &d.Name, &d.ProfileKey, &d.Timezone, &d.PollIntervalSec,
		&d.RatedW, &d.AlertConfig, &d.Doc)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, errors.New("invalid_token")
		}
		return nil, err
	}
	p, err := profile.Parse(d.Doc)
	if err != nil {
		return nil, fmt.Errorf("profil %s rusak: %w", d.ProfileKey, err)
	}
	d.Profile = p
	return &d, nil
}

func (s *Service) allow(token string) (bool, int) {
	now := time.Now()
	minute := now.Unix() / 60
	s.mu.Lock()
	defer s.mu.Unlock()
	b := s.rl[token]
	if b == nil || b.minute != minute {
		b = &rlWindow{minute: minute}
		s.rl[token] = b
	}
	if b.count >= s.RatePerMin {
		sec := int(60 - (now.Unix() % 60))
		if sec < 1 {
			sec = 1
		}
		return false, sec
	}
	b.count++
	// Bersihkan entri lama sesekali.
	if len(s.rl) > 5000 {
		for k, v := range s.rl {
			if v.minute < minute-2 {
				delete(s.rl, k)
			}
		}
	}
	return true, 0
}

func (s *Service) HandleIngest(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	token := strings.TrimSpace(r.Header.Get("X-Device-Token"))
	if token == "" {
		httpx.Error(w, http.StatusUnauthorized, "missing_token", "header X-Device-Token wajib diisi")
		return
	}
	if ok, retry := s.allow(token); !ok {
		w.Header().Set("Retry-After", fmt.Sprintf("%d", retry))
		httpx.Error(w, http.StatusTooManyRequests, "rate_limited", "terlalu banyak request, coba lagi sebentar")
		return
	}

	dev, err := s.loadDevice(ctx, token)
	if err != nil {
		if err.Error() == "invalid_token" {
			httpx.Error(w, http.StatusUnauthorized, "invalid_token", "token device tidak dikenal")
			return
		}
		slog.Error("ingest: gagal memuat device", "err", err)
		httpx.Error(w, http.StatusInternalServerError, "internal", "gagal memuat perangkat")
		return
	}

	var req ingestRequest
	if err := httpx.DecodeJSON(w, r, &req); err != nil {
		httpx.Error(w, http.StatusBadRequest, "invalid_body", err.Error())
		return
	}

	now := time.Now().UTC()
	ts := now
	tsSource := "server"
	if req.DeviceTS != nil {
		if t, ok := util.DeviceTSValid(*req.DeviceTS, now); ok {
			ts = t
			tsSource = "device"
		}
	}

	// ---------- dedupe payload_id ----------
	payloadID := strings.TrimSpace(req.PayloadID)
	if payloadID != "" {
		var inserted bool
		err := s.Store.Pool.QueryRow(ctx, `
			INSERT INTO ingest_dedupe(device_id, payload_id, ts)
			VALUES ($1,$2,now())
			ON CONFLICT DO NOTHING
			RETURNING TRUE`, dev.ID, payloadID).Scan(&inserted)
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			slog.Warn("ingest: dedupe gagal", "err", err)
		}
		if err == nil && inserted {
			// lanjut simpan
		} else if errors.Is(err, pgx.ErrNoRows) {
			// Payload sudah pernah diterima (retry gateway), tetapi hasil command
			// tetap harus diproses supaya antrean tidak macet di status "sent".
			s.applyCmdResults(ctx, s.Store.Pool, dev, req.CmdResults)
			cmds, _ := s.pendingCommands(ctx, s.Store.Pool, dev)
			httpx.JSON(w, http.StatusOK, map[string]any{
				"ok":          true,
				"duplicate":   true,
				"intervalSec": dev.PollIntervalSec,
				"commands":    cmds,
			})
			return
		}
	}

	// ---------- decode ----------
	decoded := dev.Profile.Decode(ints(req.InputRaw), ints(req.HoldingRaw))
	canonMap := dev.Profile.Canonicalize(decoded.Fields)

	legacy := false
	if req.Metrics != nil {
		for k, v := range req.Metrics {
			canonMap[k] = v
		}
		legacy = true
	}
	if req.PVW != nil {
		canonMap[profile.KeyPVW] = *req.PVW
		legacy = true
	}
	if req.LoadW != nil {
		canonMap[profile.KeyLoadW] = *req.LoadW
		legacy = true
	}
	if req.BattW != nil {
		canonMap[profile.KeyBattW] = *req.BattW
		legacy = true
	}
	if req.SOC != nil {
		canonMap[profile.KeySOC] = *req.SOC
		legacy = true
	}
	if req.GridW != nil {
		canonMap[profile.KeyGridW] = *req.GridW
		legacy = true
	}
	if req.TempC != nil {
		canonMap[profile.KeyTempC] = *req.TempC
		legacy = true
	}
	if len(decoded.Fields) == 0 && !legacy {
		httpx.Error(w, http.StatusUnprocessableEntity, "no_readings",
			"payload tidak berisi input_raw/holding_raw yang bisa didecode profil")
		return
	}

	reading := profile.ToCanonical(canonMap)
	dataJSON, _ := json.Marshal(roundMap(decoded.Fields))
	readingID := crypto.RandomID()

	// Sensor ruangan DHT22 (opsional): validasi rentang, abaikan bila di luar.
	var roomTempArg, roomHumArg any
	if req.RoomTempC != nil && util.IsFinite(*req.RoomTempC) &&
		*req.RoomTempC >= -40 && *req.RoomTempC <= 80 {
		roomTempArg = util.Round(*req.RoomTempC, 2)
	}
	if req.RoomHumidity != nil && util.IsFinite(*req.RoomHumidity) &&
		*req.RoomHumidity >= 0 && *req.RoomHumidity <= 100 {
		roomHumArg = util.Round(*req.RoomHumidity, 1)
	}

	tx, err := s.Store.Pool.Begin(ctx)
	if err != nil {
		httpx.Error(w, http.StatusInternalServerError, "internal", "gagal memulai transaksi")
		return
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var insertedID string
	err = tx.QueryRow(ctx, `
		INSERT INTO readings(
			id, device_id, ts, ts_source, pv_w, load_w, batt_w, soc, grid_w, grid_v,
			bat_v, temp_c, fault, warning, data, room_temp_c, room_humidity)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15::jsonb,$16,$17)
		ON CONFLICT (device_id, ts) DO NOTHING
		RETURNING id`,
		readingID, dev.ID, ts, tsSource, reading.PVW, reading.LoadW, reading.BattW,
		reading.SOC, reading.GridW, reading.GridV, reading.BatV, reading.TempC,
		reading.Fault, reading.Warning, string(dataJSON), roomTempArg, roomHumArg,
	).Scan(&insertedID)

	inserted := err == nil
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		slog.Error("ingest: insert reading gagal", "err", err)
		httpx.Error(w, http.StatusInternalServerError, "internal", "gagal menyimpan reading")
		return
	}

	if inserted {
		// Integrasi energi dari daya sesaat. Dilewati bila timestamp datang
		// tidak berurutan (mis. buffer offline yang sangat lama).
		outOfOrder := false
		_ = tx.QueryRow(ctx, `
			SELECT EXISTS(SELECT 1 FROM readings WHERE device_id=$1 AND ts > $2)`,
			dev.ID, ts).Scan(&outOfOrder)
		if !outOfOrder {
			var prevTS *time.Time
			var prevPV, prevLoad, prevBatt, prevGrid float64
			err := tx.QueryRow(ctx, `
				SELECT ts, pv_w, load_w, batt_w, grid_w
				FROM readings WHERE device_id=$1 AND ts < $2
				ORDER BY ts DESC LIMIT 1`, dev.ID, ts,
			).Scan(&prevTS, &prevPV, &prevLoad, &prevBatt, &prevGrid)
			if err == nil && prevTS != nil {
				dt := ts.Sub(*prevTS).Seconds()
				if dt < 0 {
					dt = 0
				}
				if dt > 3600 {
					dt = 3600
				}
				pvWh := math.Max(0, (reading.PVW+prevPV)/2*dt/3600)
				loadWh := math.Max(0, (reading.LoadW+prevLoad)/2*dt/3600)
				chargeWh := math.Max(0, (-reading.BattW-prevBatt)/2*dt/3600)
				dischargeWh := math.Max(0, (reading.BattW+prevBatt)/2*dt/3600)
				importWh := math.Max(0, (reading.GridW+prevGrid)/2*dt/3600)
				exportWh := math.Max(0, (-reading.GridW-prevGrid)/2*dt/3600)

				if _, err := tx.Exec(ctx, `
					UPDATE readings SET pv_wh=$1, load_wh=$2, batt_charge_wh=$3,
					       batt_discharge_wh=$4, grid_import_wh=$5, grid_export_wh=$6
					WHERE id=$7`,
					pvWh, loadWh, chargeWh, dischargeWh, importWh, exportWh, insertedID,
				); err != nil {
					slog.Warn("ingest: update energi reading gagal", "err", err)
				}

				day := util.DayInLocation(ts, dev.Timezone)
				if _, err := tx.Exec(ctx, `
					INSERT INTO daily_energy(
						device_id, day, pv_kwh, load_kwh, batt_charge_kwh,
						batt_discharge_kwh, grid_import_kwh, grid_export_kwh,
						pv_peak_w, load_peak_w, soc_min, soc_max, temp_max_c, samples)
					VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,1)
					ON CONFLICT (device_id, day) DO UPDATE SET
						pv_kwh = daily_energy.pv_kwh + EXCLUDED.pv_kwh,
						load_kwh = daily_energy.load_kwh + EXCLUDED.load_kwh,
						batt_charge_kwh = daily_energy.batt_charge_kwh + EXCLUDED.batt_charge_kwh,
						batt_discharge_kwh = daily_energy.batt_discharge_kwh + EXCLUDED.batt_discharge_kwh,
						grid_import_kwh = daily_energy.grid_import_kwh + EXCLUDED.grid_import_kwh,
						grid_export_kwh = daily_energy.grid_export_kwh + EXCLUDED.grid_export_kwh,
						pv_peak_w = GREATEST(daily_energy.pv_peak_w, EXCLUDED.pv_peak_w),
						load_peak_w = GREATEST(daily_energy.load_peak_w, EXCLUDED.load_peak_w),
						soc_min = LEAST(daily_energy.soc_min, EXCLUDED.soc_min),
						soc_max = GREATEST(daily_energy.soc_max, EXCLUDED.soc_max),
						temp_max_c = GREATEST(daily_energy.temp_max_c, EXCLUDED.temp_max_c),
						samples = daily_energy.samples + 1,
						updated_at = now()`,
					dev.ID, day, pvWh/1000, loadWh/1000, chargeWh/1000,
					dischargeWh/1000, importWh/1000, exportWh/1000,
					reading.PVW, reading.LoadW, reading.SOC, reading.SOC, reading.TempC,
				); err != nil {
					slog.Warn("ingest: update daily_energy gagal", "err", err)
				}
			}
		}
	}

	// Nilai setting terlapor dari holding register.
	if len(decoded.Holding) > 0 {
		display := dev.Profile.DisplayValues(decoded.Holding)
		if len(display) > 0 {
			if b, err := json.Marshal(display); err == nil {
				_, _ = tx.Exec(ctx, `
					INSERT INTO device_settings(device_id, values, synced_at)
					VALUES ($1,$2::jsonb,now())
					ON CONFLICT (device_id) DO UPDATE SET
						values = EXCLUDED.values, synced_at = now()`,
					dev.ID, string(b))
			}
		}
	}

	// Hasil eksekusi command dari firmware.
	s.applyCmdResults(ctx, tx, dev, req.CmdResults)

	// Info jaringan gateway (SSID + IP) yang dilaporkan firmware.
	wifiSSID := ""
	if req.WifiSSID != nil {
		v := strings.TrimSpace(strings.Map(func(r rune) rune {
			if r == '\n' || r == '\r' || r == '\t' {
				return -1
			}
			return r
		}, *req.WifiSSID))
		if runes := []rune(v); len(runes) > 64 {
			v = string(runes[:64])
		}
		wifiSSID = v
	}
	deviceIP := ""
	if req.DeviceIP != nil {
		if ip := net.ParseIP(strings.TrimSpace(*req.DeviceIP)); ip != nil {
			deviceIP = ip.String()
		}
	}

	if _, err := tx.Exec(ctx, `
		UPDATE devices
		SET status='online',
		    last_seen_at=GREATEST(COALESCE(last_seen_at, to_timestamp(0)), $2),
		    wifi_ssid = CASE WHEN $3 <> '' THEN $3 ELSE wifi_ssid END,
		    device_ip = CASE WHEN $4 <> '' THEN $4 ELSE device_ip END,
		    updated_at=now()
		WHERE id=$1`, dev.ID, ts, wifiSSID, deviceIP); err != nil {
		slog.Warn("ingest: update device gagal", "err", err)
	}

	commands, cmdErr := s.pendingCommands(ctx, tx, dev)
	if cmdErr != nil {
		slog.Warn("ingest: ambil command gagal", "err", cmdErr)
	}

	if err := tx.Commit(ctx); err != nil {
		httpx.Error(w, http.StatusInternalServerError, "internal", "gagal commit data")
		return
	}

	// ---------- alert & realtime (setelah commit) ----------
	s.evaluateAlerts(ctx, dev, reading)
	s.publishReading(dev, reading, canonMap, roomTempArg, roomHumArg)

	httpx.JSON(w, http.StatusOK, map[string]any{
		"ok":          true,
		"readingId":   insertedID,
		"ts":          formatTS(ts),
		"intervalSec": dev.PollIntervalSec,
		"commands":    commands,
	})
}

func (s *Service) HandleDeviceConfig(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	dev, err := s.loadDevice(ctx, r.Header.Get("X-Device-Token"))
	if err != nil {
		if err.Error() == "invalid_token" || err.Error() == "missing_token" {
			httpx.Error(w, http.StatusUnauthorized, err.Error(), "token device tidak valid")
			return
		}
		httpx.Error(w, http.StatusInternalServerError, "internal", err.Error())
		return
	}
	p := dev.Profile
	out := map[string]any{
		"ok": true,
		"device": map[string]any{
			"id":          dev.ID,
			"name":        dev.Name,
			"profileKey":  dev.ProfileKey,
			"intervalSec": dev.PollIntervalSec,
			"timezone":    dev.Timezone,
		},
		"profile": map[string]any{
			"key":         p.Key,
			"vendor":      p.Vendor,
			"model":       p.Model,
			"protocol":    p.Protocol,
			"baudrate":    p.Baudrate,
			"parity":      p.Parity,
			"stopBits":    p.StopBits,
			"read":        p.Read,
			"decoder":     p.Decoder,
			"inputSize":   p.InputSize(),
			"holdingSize": p.HoldingSize(),
			"writable":    p.Writable,
		},
		"serverTime": time.Now().Unix(),
	}
	httpx.JSON(w, http.StatusOK, out)
}

type queryer interface {
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
	Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error)
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

type commandOut struct {
	ID    string `json:"id"`
	Reg   int    `json:"reg"`
	Value int64  `json:"value"`
	Label string `json:"label,omitempty"`
	Key   string `json:"key,omitempty"`
	Min   int64  `json:"min"`
	Max   int64  `json:"max"`
}

// applyCmdResults menandai command sebagai ack_ok/ack_fail dan menghapus nilai
// desired yang sudah dikonfirmasi gateway.
func (s *Service) applyCmdResults(ctx context.Context, q queryer, dev *deviceRow, results []cmdResult) {
	for _, res := range results {
		if strings.TrimSpace(res.ID) == "" {
			continue
		}
		status := "ack_fail"
		if res.OK {
			status = "ack_ok"
		}
		detail := res.Error
		if detail == "" && res.Readback != nil {
			detail = fmt.Sprintf("readback=%d", *res.Readback)
		}
		var key string
		err := q.QueryRow(ctx, `
			UPDATE commands
			SET status=$1, result_at=now(), detail=$2
			WHERE id=$3 AND device_id=$4 AND status IN ('pending','sent')
			RETURNING key`, status, detail, res.ID, dev.ID).Scan(&key)
		if err != nil {
			continue
		}
		if key != "" {
			_, _ = q.Exec(ctx, `
				UPDATE device_settings SET desired = desired - $2 WHERE device_id=$1`,
				dev.ID, key)
		}
	}
}

func (s *Service) pendingCommands(ctx context.Context, q queryer, dev *deviceRow) ([]commandOut, error) {
	rows, err := q.Query(ctx, `
		SELECT id, reg, value, label, key FROM commands
		WHERE device_id=$1 AND status='pending'
		ORDER BY created_at ASC LIMIT 5`, dev.ID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := make([]commandOut, 0, 5)
	ids := make([]string, 0, 5)
	for rows.Next() {
		var c commandOut
		if err := rows.Scan(&c.ID, &c.Reg, &c.Value, &c.Label, &c.Key); err != nil {
			return nil, err
		}
		c.Min, c.Max = 0, 65535
		if w, ok := dev.Profile.WritableByReg(c.Reg); ok {
			c.Min, c.Max = w.RawRange()
		}
		out = append(out, c)
		ids = append(ids, c.ID)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if len(ids) > 0 {
		if _, err := q.Exec(ctx, `
			UPDATE commands SET status='sent', sent_at=now()
			WHERE id = ANY($1::text[]) AND status='pending'`, ids); err != nil {
			return nil, err
		}
	}
	return out, nil
}

type alertConfig struct {
	LowSOC      float64
	HighTemp    float64
	OverloadW   float64
	HasOverload bool
}

func (s *Service) alertCfg(dev *deviceRow) alertConfig {
	cfg := alertConfig{LowSOC: 20, HighTemp: 55}
	if len(dev.AlertConfig) > 0 {
		var m map[string]float64
		if json.Unmarshal(dev.AlertConfig, &m) == nil {
			if v, ok := m["low_soc_pct"]; ok {
				cfg.LowSOC = v
			}
			if v, ok := m["high_temp_c"]; ok {
				cfg.HighTemp = v
			}
			if v, ok := m["overload_w"]; ok {
				cfg.OverloadW = v
				cfg.HasOverload = true
			}
		}
	}
	if !cfg.HasOverload && dev.RatedW > 0 {
		cfg.OverloadW = dev.RatedW * 1.05
		cfg.HasOverload = true
	}
	return cfg
}

func (s *Service) evaluateAlerts(ctx context.Context, dev *deviceRow, rd profile.Canonical) {
	cfg := s.alertCfg(dev)
	if rd.Fault > 0 {
		s.raiseAlert(ctx, dev, "fault", "critical",
			fmt.Sprintf("Inverter melaporkan fault code %d", rd.Fault), 1)
	}
	if rd.Warning > 0 {
		s.raiseAlert(ctx, dev, "warning", "warning",
			fmt.Sprintf("Inverter melaporkan warning code %d", rd.Warning), 6)
	}
	if rd.SOC < cfg.LowSOC {
		s.raiseAlert(ctx, dev, "low_soc", "warning",
			fmt.Sprintf("SOC baterai rendah: %.0f%% (ambang %.0f%%)", rd.SOC, cfg.LowSOC), 12)
	}
	if rd.TempC > cfg.HighTemp {
		s.raiseAlert(ctx, dev, "high_temp", "warning",
			fmt.Sprintf("Suhu inverter tinggi: %.1f°C (ambang %.1f°C)", rd.TempC, cfg.HighTemp), 6)
	}
	if cfg.HasOverload && rd.LoadW > cfg.OverloadW {
		s.raiseAlert(ctx, dev, "over_load", "warning",
			fmt.Sprintf("Beban melebihi kapasitas: %.0f W (ambang %.0f W)", rd.LoadW, cfg.OverloadW), 1)
	}
}

func (s *Service) raiseAlert(ctx context.Context, dev *deviceRow, typ, severity, message string, dedupHours int) {
	id := crypto.RandomID()
	tag, err := s.Store.Pool.Exec(ctx, `
		INSERT INTO alerts(id, device_id, type, severity, message)
		SELECT $1,$2,$3,$4,$5
		WHERE NOT EXISTS (
			SELECT 1 FROM alerts
			WHERE device_id=$2 AND type=$3
			  AND ts >= now() - ($6 || ' hours')::interval
		)`, id, dev.ID, typ, severity, message,
		fmt.Sprintf("%d", dedupHours))
	if err != nil {
		slog.Warn("alert: insert gagal", "err", err)
		return
	}
	if tag.RowsAffected() > 0 {
		s.Hub.Publish(map[string]any{
			"type":     "alert",
			"deviceId": dev.ID,
			"alert": map[string]any{
				"id": id, "type": typ, "severity": severity,
				"message": message, "ts": formatTS(time.Now().UTC()),
				"deviceName": dev.Name,
			},
		})
	}
}

func (s *Service) publishReading(dev *deviceRow, rd profile.Canonical, canon map[string]float64, roomTemp, roomHum any) {
	reading := map[string]any{
		"ts":      formatTS(time.Now().UTC()),
		"pvW":     rd.PVW,
		"loadW":   rd.LoadW,
		"battW":   rd.BattW,
		"soc":     rd.SOC,
		"gridW":   rd.GridW,
		"gridV":   rd.GridV,
		"batV":    rd.BatV,
		"tempC":   rd.TempC,
		"fault":   rd.Fault,
		"warning": rd.Warning,
		"fields":  canon,
	}
	if roomTemp != nil {
		reading["roomTempC"] = roomTemp
	}
	if roomHum != nil {
		reading["roomHumidity"] = roomHum
	}
	s.Hub.Publish(map[string]any{
		"type":     "reading",
		"deviceId": dev.ID,
		"reading":  reading,
	})
}

func ints(in []float64) []int {
	out := make([]int, len(in))
	for i, v := range in {
		if math.IsNaN(v) || math.IsInf(v, 0) {
			out[i] = 0
			continue
		}
		out[i] = int(math.Round(v))
	}
	return out
}

func roundMap(in map[string]float64) map[string]float64 {
	out := make(map[string]float64, len(in))
	for k, v := range in {
		if util.IsFinite(v) {
			out[k] = util.Round(v, 3)
		}
	}
	return out
}

func formatTS(t time.Time) string {
	return t.UTC().Format("2006-01-02T15:04:05.000Z")
}
