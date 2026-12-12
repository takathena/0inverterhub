package store

import (
	"context"
	"fmt"
	"time"

	"inverterhub/internal/util"
)

// RollupHourly menghitung ulang ringkasan per jam dari data mentah pada
// rentang [from, to) lalu meng-upsert-nya. Idempotent: aman dijalankan
// berulang untuk jam yang sama.
func (s *Store) RollupHourly(ctx context.Context, deviceID string, from, to time.Time) error {
	_, err := s.Pool.Exec(ctx, `
		INSERT INTO readings_hourly (
			device_id, hour, pv_avg_w, load_avg_w, batt_avg_w, soc_avg, grid_avg_w,
			pv_peak_w, load_peak_w, soc_min, soc_max, temp_max_c,
			pv_wh, load_wh, batt_charge_wh, batt_discharge_wh,
			grid_import_wh, grid_export_wh, room_temp_avg, room_humidity_avg,
			samples, updated_at)
		SELECT device_id,
		       to_timestamp(floor(extract(epoch FROM ts) / 3600) * 3600),
		       avg(pv_w), avg(load_w), avg(batt_w), avg(soc), avg(grid_w),
		       max(pv_w), max(load_w), min(soc), max(soc), max(temp_c),
		       sum(pv_wh), sum(load_wh), sum(batt_charge_wh), sum(batt_discharge_wh),
		       sum(grid_import_wh), sum(grid_export_wh),
		       avg(room_temp_c), avg(room_humidity), count(*), now()
		FROM readings
		WHERE device_id=$1 AND ts >= $2 AND ts < $3
		GROUP BY 1, 2
		ON CONFLICT (device_id, hour) DO UPDATE SET
			pv_avg_w = EXCLUDED.pv_avg_w,
			load_avg_w = EXCLUDED.load_avg_w,
			batt_avg_w = EXCLUDED.batt_avg_w,
			soc_avg = EXCLUDED.soc_avg,
			grid_avg_w = EXCLUDED.grid_avg_w,
			pv_peak_w = EXCLUDED.pv_peak_w,
			load_peak_w = EXCLUDED.load_peak_w,
			soc_min = EXCLUDED.soc_min,
			soc_max = EXCLUDED.soc_max,
			temp_max_c = EXCLUDED.temp_max_c,
			pv_wh = EXCLUDED.pv_wh,
			load_wh = EXCLUDED.load_wh,
			batt_charge_wh = EXCLUDED.batt_charge_wh,
			batt_discharge_wh = EXCLUDED.batt_discharge_wh,
			grid_import_wh = EXCLUDED.grid_import_wh,
			grid_export_wh = EXCLUDED.grid_export_wh,
			room_temp_avg = EXCLUDED.room_temp_avg,
			room_humidity_avg = EXCLUDED.room_humidity_avg,
			samples = EXCLUDED.samples,
			updated_at = now()`,
		deviceID, from.UTC(), to.UTC())
	return err
}

// FinalizeDaily menghitung ulang total & puncak satu hari lokal dari data
// mentah, lalu menimpa baris daily_energy. Dipakai untuk koreksi akhir hari
// dan backfill. Tidak melakukan apa pun bila tidak ada data mentah.
func (s *Store) FinalizeDaily(ctx context.Context, deviceID, timezone string, day time.Time) error {
	loc, err := time.LoadLocation(timezone)
	if err != nil || loc == nil {
		loc = time.FixedZone("WIB", 7*3600)
	}
	startLocal := time.Date(day.Year(), day.Month(), day.Day(), 0, 0, 0, 0, loc)
	endLocal := startLocal.AddDate(0, 0, 1)

	_, err = s.Pool.Exec(ctx, `
		INSERT INTO daily_energy(
			device_id, day, pv_kwh, load_kwh, batt_charge_kwh, batt_discharge_kwh,
			grid_import_kwh, grid_export_kwh, pv_peak_w, load_peak_w,
			soc_min, soc_max, temp_max_c, samples)
		SELECT $1, $2::date,
		       COALESCE(sum(pv_wh), 0) / 1000,
		       COALESCE(sum(load_wh), 0) / 1000,
		       COALESCE(sum(batt_charge_wh), 0) / 1000,
		       COALESCE(sum(batt_discharge_wh), 0) / 1000,
		       COALESCE(sum(grid_import_wh), 0) / 1000,
		       COALESCE(sum(grid_export_wh), 0) / 1000,
		       COALESCE(max(pv_w), 0), COALESCE(max(load_w), 0),
		       COALESCE(min(soc), 0), COALESCE(max(soc), 0),
		       COALESCE(max(temp_c), 0), count(*)
		FROM readings
		WHERE device_id=$1 AND ts >= $3 AND ts < $4
		HAVING count(*) > 0
		ON CONFLICT (device_id, day) DO UPDATE SET
			pv_kwh = EXCLUDED.pv_kwh,
			load_kwh = EXCLUDED.load_kwh,
			batt_charge_kwh = EXCLUDED.batt_charge_kwh,
			batt_discharge_kwh = EXCLUDED.batt_discharge_kwh,
			grid_import_kwh = EXCLUDED.grid_import_kwh,
			grid_export_kwh = EXCLUDED.grid_export_kwh,
			pv_peak_w = EXCLUDED.pv_peak_w,
			load_peak_w = EXCLUDED.load_peak_w,
			soc_min = EXCLUDED.soc_min,
			soc_max = EXCLUDED.soc_max,
			temp_max_c = EXCLUDED.temp_max_c,
			samples = EXCLUDED.samples,
			updated_at = now()`,
		deviceID, day, startLocal.UTC(), endLocal.UTC())
	return err
}

// BackfillRollups mengisi ringkasan per jam dan harian dari data mentah yang
// sudah ada. Pada startup pertama (tabel jam masih kosong) seluruh data mentah
// diringkas; berikutnya hanya jam terakhir dan hari yang masih ada.
func (s *Store) BackfillRollups(ctx context.Context) error {
	rows, err := s.Pool.Query(ctx, `SELECT id, timezone FROM devices`)
	if err != nil {
		return err
	}
	type dev struct{ id, tz string }
	devices := make([]dev, 0, 8)
	for rows.Next() {
		var d dev
		if err := rows.Scan(&d.id, &d.tz); err != nil {
			rows.Close()
			return err
		}
		devices = append(devices, d)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}

	for _, d := range devices {
		var minRaw, maxRaw *time.Time
		if err := s.Pool.QueryRow(ctx,
			`SELECT min(ts), max(ts) FROM readings WHERE device_id=$1`, d.id,
		).Scan(&minRaw, &maxRaw); err != nil {
			return err
		}
		if minRaw == nil || maxRaw == nil {
			continue
		}

		var maxHour *time.Time
		_ = s.Pool.QueryRow(ctx,
			`SELECT max(hour) FROM readings_hourly WHERE device_id=$1`, d.id).Scan(&maxHour)

		start := *minRaw
		if maxHour != nil {
			if candidate := maxHour.Add(-time.Hour); candidate.After(start) {
				start = candidate
			}
		}
		end := maxRaw.Add(time.Second)
		const chunk = 7 * 24 * time.Hour
		for from := start; from.Before(end); from = from.Add(chunk) {
			to := from.Add(chunk)
			if to.After(end) {
				to = end
			}
			if err := s.RollupHourly(ctx, d.id, from, to); err != nil {
				return fmt.Errorf("ringkas per jam %s: %w", d.id, err)
			}
		}

		// Finalize semua hari lokal yang masih punya data mentah.
		dayRows, err := s.Pool.Query(ctx, `
			SELECT DISTINCT (ts AT TIME ZONE $2)::date
			FROM readings WHERE device_id=$1 ORDER BY 1`, d.id, d.tz)
		if err != nil {
			return err
		}
		days := make([]time.Time, 0, 32)
		for dayRows.Next() {
			var day time.Time
			if err := dayRows.Scan(&day); err != nil {
				dayRows.Close()
				return err
			}
			days = append(days, day)
		}
		dayRows.Close()
		if err := dayRows.Err(); err != nil {
			return err
		}
		for _, day := range days {
			if err := s.FinalizeDaily(ctx, d.id, d.tz, day); err != nil {
				return fmt.Errorf("finalisasi harian %s %s: %w", d.id, day.Format("2006-01-02"), err)
			}
		}
	}
	return nil
}

// RollupRecent menjalankan ringkasan untuk jam-jam terakhir dan menutup dua
// hari terakhir untuk semua perangkat. Dipanggil berkala oleh job server.
func (s *Store) RollupRecent(ctx context.Context) error {
	rows, err := s.Pool.Query(ctx, `SELECT id, timezone FROM devices`)
	if err != nil {
		return err
	}
	type dev struct{ id, tz string }
	devices := make([]dev, 0, 8)
	for rows.Next() {
		var d dev
		if err := rows.Scan(&d.id, &d.tz); err != nil {
			rows.Close()
			return err
		}
		devices = append(devices, d)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}

	now := time.Now().UTC()
	from := now.Add(-3 * time.Hour)
	to := now.Add(time.Hour)
	for _, d := range devices {
		if err := s.RollupHourly(ctx, d.id, from, to); err != nil {
			return fmt.Errorf("ringkas per jam %s: %w", d.id, err)
		}
		today := util.DayInLocation(now, d.tz)
		for i := 1; i <= 2; i++ {
			if err := s.FinalizeDaily(ctx, d.id, d.tz, today.AddDate(0, 0, -i)); err != nil {
				return fmt.Errorf("finalisasi harian %s: %w", d.id, err)
			}
		}
	}
	return nil
}

// PurgeOldHourly menghapus ringkasan per jam lebih tua dari retentionDays.
// Agregat harian tidak tersentuh.
func (s *Store) PurgeOldHourly(ctx context.Context, retentionDays int) (int64, error) {
	if retentionDays <= 0 {
		return 0, nil
	}
	const batch = 5000
	var total int64
	for {
		tag, err := s.Pool.Exec(ctx, `
			DELETE FROM readings_hourly
			WHERE (device_id, hour) IN (
				SELECT device_id, hour FROM readings_hourly
				WHERE hour < now() - ($1 || ' days')::interval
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
