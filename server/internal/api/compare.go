package api

import (
	"context"
	"errors"
	"net/http"
	"time"

	"inverterhub/internal/httpx"
)

type compareDay struct {
	Day              string  `json:"day"`
	PVKWh            float64 `json:"pvKwh"`
	LoadKWh          float64 `json:"loadKwh"`
	BattChargeKWh    float64 `json:"battChargeKwh"`
	BattDischargeKWh float64 `json:"battDischargeKwh"`
	GridImportKWh    float64 `json:"gridImportKwh"`
	GridExportKWh    float64 `json:"gridExportKwh"`
	PVPeakW          float64 `json:"pvPeakW"`
	LoadPeakW        float64 `json:"loadPeakW"`
	SOCMin           float64 `json:"socMin"`
	SOCMax           float64 `json:"socMax"`
	TempMaxC         float64 `json:"tempMaxC"`
	Samples          int64   `json:"samples"`
	ImportCost       float64 `json:"importCost"`
	ExportValue      float64 `json:"exportValue"`
	NetCost          float64 `json:"netCost"`
	Savings          float64 `json:"savings"`
}

type compareTotals struct {
	PVKWh            float64 `json:"pvKwh"`
	LoadKWh          float64 `json:"loadKwh"`
	BattChargeKWh    float64 `json:"battChargeKwh"`
	BattDischargeKWh float64 `json:"battDischargeKwh"`
	GridImportKWh    float64 `json:"gridImportKwh"`
	GridExportKWh    float64 `json:"gridExportKwh"`
	PVPeakW          float64 `json:"pvPeakW"`
	LoadPeakW        float64 `json:"loadPeakW"`
	SOCAvg           float64 `json:"socAvg"`
	SOCMin           float64 `json:"socMin"`
	SOCMax           float64 `json:"socMax"`
	TempMaxC         float64 `json:"tempMaxC"`
	Samples          int64   `json:"samples"`
	Days             int     `json:"days"`
	CoveragePct      float64 `json:"coveragePct"`
	PVPerKW          float64 `json:"pvPerKw"`
	ImportCost       float64 `json:"importCost"`
	ExportValue      float64 `json:"exportValue"`
	NetCost          float64 `json:"netCost"`
	BaselineCost     float64 `json:"baselineCost"`
	Savings          float64 `json:"savings"`
}

type compareSide struct {
	DeviceID           string        `json:"deviceId"`
	DeviceName         string        `json:"deviceName"`
	From               string        `json:"from"`
	To                 string        `json:"to"`
	RatedW             float64       `json:"ratedW"`
	TariffPerKWh       float64       `json:"tariffPerKwh"`
	ExportTariffPerKWh float64       `json:"exportTariffPerKwh"`
	HasTariff          bool          `json:"hasTariff"`
	Totals             compareTotals `json:"totals"`
	Daily              []compareDay  `json:"daily"`
}

func (s *Server) handleCompare(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	aDevice := q.Get("aDevice")
	bDevice := q.Get("bDevice")
	if bDevice == "" {
		bDevice = aDevice
	}
	if aDevice == "" {
		httpx.Error(w, http.StatusBadRequest, "missing_fields", "aDevice wajib diisi")
		return
	}
	aFrom, err := parseDateParam(q.Get("aFrom"))
	if err != nil {
		httpx.Error(w, http.StatusBadRequest, "bad_value", "aFrom tidak valid (YYYY-MM-DD)")
		return
	}
	aTo, err := parseDateParam(q.Get("aTo"))
	if err != nil {
		httpx.Error(w, http.StatusBadRequest, "bad_value", "aTo tidak valid (YYYY-MM-DD)")
		return
	}
	bFrom := aFrom
	bTo := aTo
	if v := q.Get("bFrom"); v != "" {
		bFrom, err = parseDateParam(v)
		if err != nil {
			httpx.Error(w, http.StatusBadRequest, "bad_value", "bFrom tidak valid (YYYY-MM-DD)")
			return
		}
	}
	if v := q.Get("bTo"); v != "" {
		bTo, err = parseDateParam(v)
		if err != nil {
			httpx.Error(w, http.StatusBadRequest, "bad_value", "bTo tidak valid (YYYY-MM-DD)")
			return
		}
	}
	if aFrom.After(aTo) || bFrom.After(bTo) {
		httpx.Error(w, http.StatusBadRequest, "bad_value", "tanggal awal harus sebelum tanggal akhir")
		return
	}

	ctx := r.Context()
	a, err := s.compareSide(ctx, aDevice, aFrom, aTo)
	if err != nil {
		httpx.Error(w, http.StatusNotFound, "not_found", "perangkat A tidak ditemukan")
		return
	}
	b, err := s.compareSide(ctx, bDevice, bFrom, bTo)
	if err != nil {
		httpx.Error(w, http.StatusNotFound, "not_found", "perangkat B tidak ditemukan")
		return
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"a": a, "b": b})
}

func (s *Server) compareSide(ctx context.Context, deviceID string, from, to time.Time) (*compareSide, error) {
	side := &compareSide{DeviceID: deviceID, From: from.Format("2006-01-02"), To: to.Format("2006-01-02")}
	var tariff, exportTariff float64
	err := s.store.Pool.QueryRow(ctx, `
		SELECT name, rated_w, tariff_per_kwh, export_tariff_per_kwh
		FROM devices WHERE id=$1`, deviceID,
	).Scan(&side.DeviceName, &side.RatedW, &tariff, &exportTariff)
	if err != nil {
		return nil, err
	}
	side.TariffPerKWh = tariff
	side.ExportTariffPerKWh = exportTariff
	side.HasTariff = tariff > 0

	rows, err := s.store.Pool.Query(ctx, `
		SELECT day::text, pv_kwh, load_kwh, batt_charge_kwh, batt_discharge_kwh,
		       grid_import_kwh, grid_export_kwh, pv_peak_w, load_peak_w,
		       soc_min, soc_max, temp_max_c, samples
		FROM daily_energy
		WHERE device_id=$1 AND day >= $2::date AND day <= $3::date
		ORDER BY day`, deviceID, from, to)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	t := &side.Totals
	side.Daily = make([]compareDay, 0, 32)
	var socWeighted, socWeight float64
	for rows.Next() {
		var d compareDay
		if err := rows.Scan(&d.Day, &d.PVKWh, &d.LoadKWh, &d.BattChargeKWh, &d.BattDischargeKWh,
			&d.GridImportKWh, &d.GridExportKWh, &d.PVPeakW, &d.LoadPeakW,
			&d.SOCMin, &d.SOCMax, &d.TempMaxC, &d.Samples); err != nil {
			return nil, err
		}
		d.ImportCost = d.GridImportKWh * tariff
		d.ExportValue = d.GridExportKWh * exportTariff
		d.NetCost = d.ImportCost - d.ExportValue
		d.Savings = d.LoadKWh*tariff - d.NetCost

		t.PVKWh += d.PVKWh
		t.LoadKWh += d.LoadKWh
		t.BattChargeKWh += d.BattChargeKWh
		t.BattDischargeKWh += d.BattDischargeKWh
		t.GridImportKWh += d.GridImportKWh
		t.GridExportKWh += d.GridExportKWh
		t.Samples += d.Samples
		if d.PVPeakW > t.PVPeakW {
			t.PVPeakW = d.PVPeakW
		}
		if d.LoadPeakW > t.LoadPeakW {
			t.LoadPeakW = d.LoadPeakW
		}
		if d.TempMaxC > t.TempMaxC {
			t.TempMaxC = d.TempMaxC
		}
		if d.SOCMin < t.SOCMin || len(side.Daily) == 0 {
			t.SOCMin = d.SOCMin
		}
		if d.SOCMax > t.SOCMax || len(side.Daily) == 0 {
			t.SOCMax = d.SOCMax
		}
		mid := (d.SOCMin + d.SOCMax) / 2
		w := float64(d.Samples)
		if w <= 0 {
			w = 1
		}
		socWeighted += mid * w
		socWeight += w

		side.Daily = append(side.Daily, d)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if socWeight > 0 {
		t.SOCAvg = socWeighted / socWeight
	}
	t.Days = len(side.Daily)
	expected := int(to.Sub(from).Hours()/24) + 1
	if expected > 0 {
		t.CoveragePct = float64(t.Days) / float64(expected) * 100
		if t.CoveragePct > 100 {
			t.CoveragePct = 100
		}
	}
	if side.RatedW > 0 {
		t.PVPerKW = t.PVKWh / (side.RatedW / 1000)
	}
	t.ImportCost = t.GridImportKWh * tariff
	t.ExportValue = t.GridExportKWh * exportTariff
	t.NetCost = t.ImportCost - t.ExportValue
	t.BaselineCost = t.LoadKWh * tariff
	t.Savings = t.BaselineCost - t.NetCost
	return side, nil
}

func parseDateParam(v string) (time.Time, error) {
	if v == "" {
		return time.Time{}, errors.New("empty date")
	}
	return time.Parse("2006-01-02", v)
}
