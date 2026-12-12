package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"inverterhub/internal/crypto"
	"inverterhub/internal/httpx"
	"inverterhub/internal/profile"
	"inverterhub/internal/util"

	"github.com/jackc/pgx/v5"
)

type deviceFull struct {
	ID                 string           `json:"id"`
	Name               string           `json:"name"`
	Serial             string           `json:"serial"`
	ProfileKey         string           `json:"profileKey"`
	Location           string           `json:"location"`
	Timezone           string           `json:"timezone"`
	Status             string           `json:"status"`
	TokenHint          string           `json:"tokenHint"`
	LastSeenAt         *time.Time       `json:"lastSeenAt"`
	PollIntervalSec    int              `json:"pollIntervalSec"`
	RatedW             float64          `json:"ratedW"`
	TariffPerKWh       float64          `json:"tariffPerKwh"`
	ExportTariffPerKWh float64          `json:"exportTariffPerKwh"`
	WifiSSID           string           `json:"wifiSsid"`
	DeviceIP           string           `json:"deviceIp"`
	CreatedAt          time.Time        `json:"createdAt"`
	Vendor             string           `json:"vendor"`
	Model              string           `json:"model"`
	Protocol           string           `json:"protocol"`
	Doc                []byte           `json:"-"`
	Profile            *profile.Profile `json:"-"`
}

type readingDTO struct {
	TS           time.Time       `json:"ts"`
	PVW          float64         `json:"pvW"`
	LoadW        float64         `json:"loadW"`
	BattW        float64         `json:"battW"`
	SOC          float64         `json:"soc"`
	GridW        float64         `json:"gridW"`
	GridV        float64         `json:"gridV"`
	BatV         float64         `json:"batV"`
	TempC        float64         `json:"tempC"`
	Fault        int             `json:"fault"`
	Warning      int             `json:"warning"`
	PVWh         float64         `json:"pvWh"`
	LoadWh       float64         `json:"loadWh"`
	RoomTempC    *float64        `json:"roomTempC,omitempty"`
	RoomHumidity *float64        `json:"roomHumidity,omitempty"`
	Data         json.RawMessage `json:"data,omitempty"`
	TSDisplay    string          `json:"tsDisplay,omitempty"`
}

type dailyDTO struct {
	Day              string  `json:"day"`
	PVKWh            float64 `json:"pvKwh"`
	LoadKWh          float64 `json:"loadKwh"`
	BattChargeKWh    float64 `json:"battChargeKwh"`
	BattDischargeKWh float64 `json:"battDischargeKWh"`
	GridImportKWh    float64 `json:"gridImportKwh"`
	GridExportKWh    float64 `json:"gridExportKwh"`
}

func (s *Server) getDevice(ctx context.Context, id string) (*deviceFull, error) {
	var d deviceFull
	err := s.store.Pool.QueryRow(ctx, `
		SELECT d.id, d.name, COALESCE(d.serial,''), d.profile_key, d.location, d.timezone,
		       d.status, d.token_hint, d.last_seen_at, d.poll_interval_sec, d.rated_w,
		       d.tariff_per_kwh, d.export_tariff_per_kwh, d.wifi_ssid, d.device_ip,
		       d.created_at, p.vendor, p.model, p.protocol, p.doc
		FROM devices d JOIN profiles p ON p.key = d.profile_key
		WHERE d.id = $1`, id,
	).Scan(&d.ID, &d.Name, &d.Serial, &d.ProfileKey, &d.Location, &d.Timezone,
		&d.Status, &d.TokenHint, &d.LastSeenAt, &d.PollIntervalSec, &d.RatedW,
		&d.TariffPerKWh, &d.ExportTariffPerKWh, &d.WifiSSID, &d.DeviceIP,
		&d.CreatedAt, &d.Vendor, &d.Model, &d.Protocol, &d.Doc)
	if err != nil {
		return nil, err
	}
	p, err := profile.Parse(d.Doc)
	if err != nil {
		return nil, fmt.Errorf("profil %s rusak: %w", d.ProfileKey, err)
	}
	d.Profile = p
	return &d, nil
}

func (s *Server) latestReading(ctx context.Context, deviceID string) (*readingDTO, error) {
	var rd readingDTO
	var data []byte
	err := s.store.Pool.QueryRow(ctx, `
		SELECT ts, pv_w, load_w, batt_w, soc, grid_w, grid_v, bat_v, temp_c,
		       fault, warning, pv_wh, load_wh, room_temp_c, room_humidity, data
		FROM readings WHERE device_id=$1 ORDER BY ts DESC LIMIT 1`, deviceID,
	).Scan(&rd.TS, &rd.PVW, &rd.LoadW, &rd.BattW, &rd.SOC, &rd.GridW,
		&rd.GridV, &rd.BatV, &rd.TempC, &rd.Fault, &rd.Warning,
		&rd.PVWh, &rd.LoadWh, &rd.RoomTempC, &rd.RoomHumidity, &data)
	if err != nil {
		return nil, err
	}
	rd.Data = json.RawMessage(data)
	return &rd, nil
}

func (s *Server) todayEnergy(ctx context.Context, deviceID, timezone string) (*dailyDTO, error) {
	day := util.DayInLocation(time.Now().UTC(), timezone)
	var d dailyDTO
	err := s.store.Pool.QueryRow(ctx, `
		SELECT day::text, pv_kwh, load_kwh, batt_charge_kwh, batt_discharge_kwh,
		       grid_import_kwh, grid_export_kwh
		FROM daily_energy WHERE device_id=$1 AND day=$2`, deviceID, day,
	).Scan(&d.Day, &d.PVKWh, &d.LoadKWh, &d.BattChargeKWh, &d.BattDischargeKWh,
		&d.GridImportKWh, &d.GridExportKWh)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return &dailyDTO{Day: day.Format("2006-01-02")}, nil
		}
		return nil, err
	}
	return &d, nil
}

func (s *Server) handleDevices(w http.ResponseWriter, r *http.Request) {
	rows, err := s.store.Pool.Query(r.Context(), `
		SELECT d.id, d.name, COALESCE(d.serial,''), d.profile_key, d.location, d.timezone,
		       d.status, d.token_hint, d.last_seen_at, d.poll_interval_sec, d.rated_w,
		       d.tariff_per_kwh, d.export_tariff_per_kwh, d.wifi_ssid, d.device_ip,
		       d.created_at, p.vendor, p.model, p.protocol
		FROM devices d JOIN profiles p ON p.key = d.profile_key
		ORDER BY d.name`)
	if err != nil {
		httpx.Error(w, http.StatusInternalServerError, "internal", err.Error())
		return
	}
	defer rows.Close()

	type item struct {
		deviceFull
		Latest *readingDTO `json:"latest,omitempty"`
		Today  *dailyDTO   `json:"today,omitempty"`
	}
	out := make([]item, 0, 8)
	for rows.Next() {
		var d deviceFull
		if err := rows.Scan(&d.ID, &d.Name, &d.Serial, &d.ProfileKey, &d.Location,
			&d.Timezone, &d.Status, &d.TokenHint, &d.LastSeenAt, &d.PollIntervalSec,
			&d.RatedW, &d.TariffPerKWh, &d.ExportTariffPerKWh, &d.WifiSSID, &d.DeviceIP,
			&d.CreatedAt, &d.Vendor, &d.Model, &d.Protocol); err != nil {
			httpx.Error(w, http.StatusInternalServerError, "internal", err.Error())
			return
		}
		latest, _ := s.latestReading(r.Context(), d.ID)
		today, _ := s.todayEnergy(r.Context(), d.ID, d.Timezone)
		out = append(out, item{deviceFull: d, Latest: latest, Today: today})
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"devices": out})
}

func (s *Server) handleDevice(w http.ResponseWriter, r *http.Request) {
	d, err := s.getDevice(r.Context(), r.PathValue("id"))
	if err != nil {
		httpx.Error(w, http.StatusNotFound, "not_found", "perangkat tidak ditemukan")
		return
	}
	latest, _ := s.latestReading(r.Context(), d.ID)
	today, _ := s.todayEnergy(r.Context(), d.ID, d.Timezone)
	httpx.JSON(w, http.StatusOK, map[string]any{
		"device":  d,
		"latest":  latest,
		"today":   today,
		"profile": publicProfile(d.Profile),
	})
}

type createDeviceRequest struct {
	Name               string  `json:"name"`
	ProfileKey         string  `json:"profileKey"`
	Serial             string  `json:"serial"`
	Location           string  `json:"location"`
	Timezone           string  `json:"timezone"`
	PollIntervalSec    int     `json:"pollIntervalSec"`
	RatedW             float64 `json:"ratedW"`
	TariffPerKWh       float64 `json:"tariffPerKwh"`
	ExportTariffPerKWh float64 `json:"exportTariffPerKwh"`
}

func (s *Server) handleCreateDevice(w http.ResponseWriter, r *http.Request) {
	var req createDeviceRequest
	if err := httpx.DecodeJSON(w, r, &req); err != nil {
		httpx.Error(w, http.StatusBadRequest, "invalid_body", err.Error())
		return
	}
	req.Name = strings.TrimSpace(req.Name)
	req.ProfileKey = strings.TrimSpace(req.ProfileKey)
	if req.Name == "" {
		httpx.Error(w, http.StatusBadRequest, "missing_fields", "nama perangkat wajib diisi")
		return
	}
	if req.ProfileKey == "" {
		httpx.Error(w, http.StatusBadRequest, "missing_fields", "profil inverter wajib dipilih")
		return
	}
	if req.Timezone == "" {
		req.Timezone = "Asia/Jakarta"
	}
	if req.PollIntervalSec < 2 {
		req.PollIntervalSec = 30
	}
	if req.PollIntervalSec > 3600 {
		req.PollIntervalSec = 3600
	}

	var doc []byte
	if err := s.store.Pool.QueryRow(r.Context(),
		`SELECT doc FROM profiles WHERE key=$1`, req.ProfileKey).Scan(&doc); err != nil {
		httpx.Error(w, http.StatusBadRequest, "profile_not_found", "profil inverter tidak ditemukan")
		return
	}
	p, err := profile.Parse(doc)
	if err != nil {
		httpx.Error(w, http.StatusInternalServerError, "profile_invalid", err.Error())
		return
	}
	if req.RatedW <= 0 {
		req.RatedW = p.RatedW
	}
	if req.TariffPerKWh < 0 {
		req.TariffPerKWh = 0
	}
	if req.ExportTariffPerKWh < 0 {
		req.ExportTariffPerKWh = 0
	}

	token := crypto.NewDeviceToken()
	enc, err := crypto.EncryptToken(s.cfg.AppSecret, token)
	if err != nil {
		httpx.Error(w, http.StatusInternalServerError, "internal", err.Error())
		return
	}
	id := crypto.RandomID()
	hint := tokenHint(token)
	var serial *string
	if req.Serial = strings.TrimSpace(req.Serial); req.Serial != "" {
		serial = &req.Serial
	}
	_, err = s.store.Pool.Exec(r.Context(), `
		INSERT INTO devices(id, name, serial, token_hash, token_enc, token_hint,
		                    profile_key, location, timezone, poll_interval_sec, rated_w,
		                    tariff_per_kwh, export_tariff_per_kwh)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13)`,
		id, req.Name, serial, crypto.SHA256Hex(token), enc, hint,
		req.ProfileKey, strings.TrimSpace(req.Location), req.Timezone,
		req.PollIntervalSec, req.RatedW, req.TariffPerKWh, req.ExportTariffPerKWh)
	if err != nil {
		if strings.Contains(err.Error(), "uq_devices_serial") {
			httpx.Error(w, http.StatusConflict, "serial_exists", "nomor seri sudah dipakai perangkat lain")
			return
		}
		httpx.Error(w, http.StatusInternalServerError, "internal", err.Error())
		return
	}
	u := currentUser(r)
	s.store.Audit(r.Context(), u.ID, u.Email, "device_create", id, "", req.Name, req.ProfileKey)

	d, _ := s.getDevice(r.Context(), id)
	httpx.JSON(w, http.StatusCreated, map[string]any{
		"ok":     true,
		"device": d,
		"token":  token,
	})
}

type updateDeviceRequest struct {
	Name               *string          `json:"name"`
	Serial             *string          `json:"serial"`
	Location           *string          `json:"location"`
	Timezone           *string          `json:"timezone"`
	PollIntervalSec    *int             `json:"pollIntervalSec"`
	RatedW             *float64         `json:"ratedW"`
	TariffPerKWh       *float64         `json:"tariffPerKwh"`
	ExportTariffPerKWh *float64         `json:"exportTariffPerKwh"`
	AlertConfig        *json.RawMessage `json:"alertConfig"`
}

func (s *Server) handleUpdateDevice(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	var req updateDeviceRequest
	if err := httpx.DecodeJSON(w, r, &req); err != nil {
		httpx.Error(w, http.StatusBadRequest, "invalid_body", err.Error())
		return
	}
	if req.Name != nil {
		v := strings.TrimSpace(*req.Name)
		if v == "" {
			httpx.Error(w, http.StatusBadRequest, "bad_value", "nama tidak boleh kosong")
			return
		}
		req.Name = &v
	}
	if req.PollIntervalSec != nil {
		v := *req.PollIntervalSec
		if v < 2 {
			v = 2
		}
		if v > 3600 {
			v = 3600
		}
		req.PollIntervalSec = &v
	}
	var serial *string
	if req.Serial != nil {
		v := strings.TrimSpace(*req.Serial)
		if v != "" {
			serial = &v
		}
	}
	var alertJSON *string
	if req.AlertConfig != nil {
		var tmp map[string]any
		if err := json.Unmarshal(*req.AlertConfig, &tmp); err != nil {
			httpx.Error(w, http.StatusBadRequest, "bad_value", "alertConfig harus objek JSON")
			return
		}
		str := string(*req.AlertConfig)
		alertJSON = &str
	}
	tag, err := s.store.Pool.Exec(r.Context(), `
		UPDATE devices SET
			name = COALESCE($2, name),
			serial = CASE WHEN $3::text IS NULL THEN serial ELSE NULLIF($3,'') END,
			location = COALESCE($4, location),
			timezone = COALESCE($5, timezone),
			poll_interval_sec = COALESCE($6, poll_interval_sec),
			rated_w = COALESCE($7, rated_w),
			tariff_per_kwh = COALESCE($8, tariff_per_kwh),
			export_tariff_per_kwh = COALESCE($9, export_tariff_per_kwh),
			alert_config = COALESCE($10::jsonb, alert_config),
			updated_at = now()
		WHERE id = $1`,
		id, req.Name, serial, req.Location, req.Timezone,
		req.PollIntervalSec, req.RatedW, req.TariffPerKWh,
		req.ExportTariffPerKWh, alertJSON)
	if err != nil {
		if strings.Contains(err.Error(), "uq_devices_serial") {
			httpx.Error(w, http.StatusConflict, "serial_exists", "nomor seri sudah dipakai")
			return
		}
		httpx.Error(w, http.StatusInternalServerError, "internal", err.Error())
		return
	}
	if tag.RowsAffected() == 0 {
		httpx.Error(w, http.StatusNotFound, "not_found", "perangkat tidak ditemukan")
		return
	}
	u := currentUser(r)
	s.store.Audit(r.Context(), u.ID, u.Email, "device_update", id, "", "", "")
	d, _ := s.getDevice(r.Context(), id)
	httpx.JSON(w, http.StatusOK, map[string]any{"ok": true, "device": d})
}

func (s *Server) handleDeleteDevice(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	tag, err := s.store.Pool.Exec(r.Context(), `DELETE FROM devices WHERE id=$1`, id)
	if err != nil {
		httpx.Error(w, http.StatusInternalServerError, "internal", err.Error())
		return
	}
	if tag.RowsAffected() == 0 {
		httpx.Error(w, http.StatusNotFound, "not_found", "perangkat tidak ditemukan")
		return
	}
	u := currentUser(r)
	s.store.Audit(r.Context(), u.ID, u.Email, "device_delete", id, "", "", "")
	httpx.JSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) handleRevealToken(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	var enc string
	if err := s.store.Pool.QueryRow(r.Context(),
		`SELECT token_enc FROM devices WHERE id=$1`, id).Scan(&enc); err != nil {
		httpx.Error(w, http.StatusNotFound, "not_found", "perangkat tidak ditemukan")
		return
	}
	token, err := crypto.DecryptToken(s.cfg.AppSecret, enc)
	if err != nil {
		httpx.Error(w, http.StatusUnprocessableEntity, "decrypt_failed",
			"token tidak bisa ditampilkan (APP_SECRET berubah). Regenerasi token baru.")
		return
	}
	u := currentUser(r)
	s.store.Audit(r.Context(), u.ID, u.Email, "device_token_reveal", id, "", "", "")
	httpx.JSON(w, http.StatusOK, map[string]any{"token": token})
}

func (s *Server) handleRegenerateToken(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	token := crypto.NewDeviceToken()
	enc, err := crypto.EncryptToken(s.cfg.AppSecret, token)
	if err != nil {
		httpx.Error(w, http.StatusInternalServerError, "internal", err.Error())
		return
	}
	tag, err := s.store.Pool.Exec(r.Context(), `
		UPDATE devices SET token_hash=$2, token_enc=$3, token_hint=$4, updated_at=now()
		WHERE id=$1`, id, crypto.SHA256Hex(token), enc, tokenHint(token))
	if err != nil {
		httpx.Error(w, http.StatusInternalServerError, "internal", err.Error())
		return
	}
	if tag.RowsAffected() == 0 {
		httpx.Error(w, http.StatusNotFound, "not_found", "perangkat tidak ditemukan")
		return
	}
	u := currentUser(r)
	s.store.Audit(r.Context(), u.ID, u.Email, "device_token_regenerate", id, "", "", "")
	httpx.JSON(w, http.StatusOK, map[string]any{"ok": true, "token": token})
}

func tokenHint(token string) string {
	if len(token) <= 4 {
		return "****"
	}
	return token[len(token)-4:]
}

// publicProfile mengembalikan ringkasan profil yang aman dikirim ke UI.
func publicProfile(p *profile.Profile) map[string]any {
	if p == nil {
		return nil
	}
	return map[string]any{
		"key":           p.Key,
		"vendor":        p.Vendor,
		"model":         p.Model,
		"protocol":      p.Protocol,
		"baudrate":      p.Baudrate,
		"parity":        p.Parity,
		"stopBits":      p.StopBits,
		"ratedW":        p.RatedW,
		"description":   p.Description,
		"notes":         p.Notes,
		"tags":          p.Tags,
		"read":          p.Read,
		"inputSize":     p.InputSize(),
		"holdingSize":   p.HoldingSize(),
		"writable":      p.Writable,
		"metrics":       p.Metrics,
		"canonicalKeys": canonicalKeys(p),
	}
}

func canonicalKeys(p *profile.Profile) []string {
	out := make([]string, 0, len(p.Canonical))
	for k := range p.Canonical {
		out = append(out, k)
	}
	return out
}

func (s *Server) handleCommands(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	rows, err := s.store.Pool.Query(r.Context(), `
		SELECT id, reg, value, label, key, status, detail, created_at, sent_at, result_at
		FROM commands WHERE device_id=$1 ORDER BY created_at DESC LIMIT 50`, id)
	if err != nil {
		httpx.Error(w, http.StatusInternalServerError, "internal", err.Error())
		return
	}
	defer rows.Close()
	out := make([]map[string]any, 0, 16)
	for rows.Next() {
		var (
			cid, label, key, status, detail string
			reg                             int
			value                           int64
			createdAt                       time.Time
			sentAt, resultAt                *time.Time
		)
		if err := rows.Scan(&cid, &reg, &value, &label, &key, &status, &detail,
			&createdAt, &sentAt, &resultAt); err != nil {
			httpx.Error(w, http.StatusInternalServerError, "internal", err.Error())
			return
		}
		out = append(out, map[string]any{
			"id": cid, "reg": reg, "value": value, "label": label, "key": key,
			"status": status, "detail": detail, "createdAt": createdAt,
			"sentAt": sentAt, "resultAt": resultAt,
		})
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"commands": out})
}

func deviceOr404(w http.ResponseWriter, s *Server, r *http.Request) (*deviceFull, bool) {
	d, err := s.getDevice(r.Context(), r.PathValue("id"))
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			httpx.Error(w, http.StatusNotFound, "not_found", "perangkat tidak ditemukan")
		} else {
			slog.Error("device: query gagal", "err", err)
			httpx.Error(w, http.StatusInternalServerError, "internal", err.Error())
		}
		return nil, false
	}
	return d, true
}
