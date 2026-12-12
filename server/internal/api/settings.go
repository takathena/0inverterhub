package api

import (
	"context"
	"encoding/json"
	"net/http"
	"time"

	"inverterhub/internal/crypto"
	"inverterhub/internal/httpx"
)

type setSettingRequest struct {
	Key           string `json:"key"`
	Value         any    `json:"value"`
	ConfirmDanger bool   `json:"confirmDanger"`
}

func (s *Server) handleGetSettings(w http.ResponseWriter, r *http.Request) {
	d, ok := deviceOr404(w, s, r)
	if !ok {
		return
	}
	ctx := r.Context()

	valuesMap := map[string]any{}
	desiredMap := map[string]any{}
	var syncedAt *time.Time
	var valuesRaw, desiredRaw []byte
	_ = s.store.Pool.QueryRow(ctx, `
		SELECT values, desired, synced_at FROM device_settings WHERE device_id=$1`, d.ID,
	).Scan(&valuesRaw, &desiredRaw, &syncedAt)
	if len(valuesRaw) > 0 {
		_ = json.Unmarshal(valuesRaw, &valuesMap)
	}
	if len(desiredRaw) > 0 {
		_ = json.Unmarshal(desiredRaw, &desiredMap)
	}

	writable := make([]map[string]any, 0, len(d.Profile.Writable))
	for _, spec := range d.Profile.SortedWritable() {
		item := map[string]any{
			"id":         spec.ID,
			"label":      spec.Label,
			"reg":        spec.Reg,
			"type":       spec.Type,
			"options":    spec.Options,
			"choices":    spec.Choices,
			"min":        spec.Min,
			"max":        spec.Max,
			"step":       spec.Step,
			"scale":      spec.Scale,
			"danger":     spec.Danger,
			"dangerNote": spec.DangerNote,
			"hint":       spec.Hint,
			"flags":      spec.Flags,
		}
		if v, ok := valuesMap[spec.ID]; ok {
			item["value"] = v
		}
		if v, ok := desiredMap[spec.ID]; ok {
			item["desired"] = v
		}
		writable = append(writable, item)
	}

	pending, _ := s.commandRows(ctx, d.ID, []string{"pending", "sent"}, 10)
	recent, _ := s.commandRows(ctx, d.ID, []string{"ack_ok", "ack_fail", "expired"}, 20)

	httpx.JSON(w, http.StatusOK, map[string]any{
		"values":   valuesMap,
		"desired":  desiredMap,
		"syncedAt": syncedAt,
		"writable": writable,
		"pending":  pending,
		"recent":   recent,
	})
}

func (s *Server) handleSetSetting(w http.ResponseWriter, r *http.Request) {
	d, ok := deviceOr404(w, s, r)
	if !ok {
		return
	}
	var req setSettingRequest
	if err := httpx.DecodeJSON(w, r, &req); err != nil {
		httpx.Error(w, http.StatusBadRequest, "invalid_body", err.Error())
		return
	}
	spec, found := d.Profile.WritableByKey(req.Key)
	if !found {
		httpx.Error(w, http.StatusBadRequest, "not_writable", "setting tidak tersedia untuk profil ini")
		return
	}
	if spec.Danger && !req.ConfirmDanger {
		httpx.Error(w, http.StatusPreconditionRequired, "danger_confirm_required",
			"setting ini berisiko. Kirim confirmDanger=true setelah membaca peringatan.")
		return
	}
	raw, err := spec.ToRaw(req.Value)
	if err != nil {
		httpx.Error(w, http.StatusBadRequest, "bad_value", err.Error())
		return
	}
	if raw < 0 || raw > 65535 {
		httpx.Error(w, http.StatusBadRequest, "out_of_range", "nilai register di luar 0..65535")
		return
	}

	var busy int
	_ = s.store.Pool.QueryRow(r.Context(), `
		SELECT count(*) FROM commands
		WHERE device_id=$1 AND key=$2 AND status IN ('pending','sent')`,
		d.ID, spec.ID).Scan(&busy)
	if busy > 0 {
		httpx.Error(w, http.StatusConflict, "queue_busy", "masih ada perintah untuk setting ini yang belum diakui")
		return
	}

	cmdID := crypto.RandomID()
	if _, err := s.store.Pool.Exec(r.Context(), `
		INSERT INTO commands(id, device_id, reg, value, label, key, status)
		VALUES ($1,$2,$3,$4,$5,$6,'pending')`,
		cmdID, d.ID, spec.Reg, raw, spec.Label, spec.ID); err != nil {
		httpx.Error(w, http.StatusInternalServerError, "internal", err.Error())
		return
	}
	valJSON, _ := json.Marshal(req.Value)
	if _, err := s.store.Pool.Exec(r.Context(), `
		INSERT INTO device_settings(device_id, desired)
		VALUES ($1, jsonb_build_object($2::text, $3::jsonb))
		ON CONFLICT (device_id) DO UPDATE SET
			desired = device_settings.desired || jsonb_build_object($2::text, $3::jsonb)`,
		d.ID, spec.ID, string(valJSON)); err != nil {
		// command sudah masuk; jangan gagalkan request hanya karena desired gagal.
		_ = err
	}

	u := currentUser(r)
	s.store.Audit(r.Context(), u.ID, u.Email, "setting_queue", d.ID, "",
		req.Key, string(valJSON))

	min, max := spec.RawRange()
	httpx.JSON(w, http.StatusOK, map[string]any{
		"ok":        true,
		"commandId": cmdID,
		"key":       spec.ID,
		"reg":       spec.Reg,
		"raw":       raw,
		"min":       min,
		"max":       max,
	})
}

func (s *Server) commandRows(ctx context.Context, deviceID string, statuses []string, limit int) ([]map[string]any, error) {
	rows, err := s.store.Pool.Query(ctx, `
		SELECT id, reg, value, label, key, status, detail, created_at, sent_at, result_at
		FROM commands
		WHERE device_id=$1 AND status = ANY($2::text[])
		ORDER BY created_at DESC LIMIT $3`, deviceID, statuses, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]map[string]any, 0, limit)
	for rows.Next() {
		var (
			id, label, key, status, detail string
			reg                            int
			value                          int64
			createdAt                      time.Time
			sentAt, resultAt               *time.Time
		)
		if err := rows.Scan(&id, &reg, &value, &label, &key, &status, &detail,
			&createdAt, &sentAt, &resultAt); err != nil {
			return nil, err
		}
		out = append(out, map[string]any{
			"id": id, "reg": reg, "value": value, "label": label, "key": key,
			"status": status, "detail": detail, "createdAt": createdAt,
			"sentAt": sentAt, "resultAt": resultAt,
		})
	}
	return out, rows.Err()
}
