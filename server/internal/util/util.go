package util

import (
	"math"
	"strings"
	"time"
)

// Clamp membatasi v ke rentang [lo, hi].
func Clamp(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

// Round membulatkan ke n desimal.
func Round(v float64, n int) float64 {
	if math.IsNaN(v) || math.IsInf(v, 0) {
		return 0
	}
	p := math.Pow10(n)
	return math.Round(v*p) / p
}

func IsFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

// DayInLocation mengembalikan tanggal kalender (YYYY-MM-DD) pada zona waktu
// perangkat. timezone kosong / tidak valid → Asia/Jakarta.
func DayInLocation(t time.Time, timezone string) time.Time {
	loc := loadLocation(timezone)
	local := t.In(loc)
	y, m, d := local.Date()
	return time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
}

func loadLocation(name string) *time.Location {
	name = strings.TrimSpace(name)
	if name == "" {
		name = "Asia/Jakarta"
	}
	if loc, err := time.LoadLocation(name); err == nil {
		return loc
	}
	// Fallback tanpa database zona waktu: WIB.
	return time.FixedZone("WIB", 7*3600)
}

// DeviceTSValid memvalidasi epoch detik device. Nilai milidetik dikonversi.
func DeviceTSValid(v int64, now time.Time) (time.Time, bool) {
	if v > 1_000_000_000_000 { // milidetik
		v /= 1000
	}
	if v < 1_577_836_800 { // 2020-01-01
		return time.Time{}, false
	}
	t := time.Unix(v, 0).UTC()
	if diff := now.Sub(t); diff > 24*time.Hour || diff < -24*time.Hour {
		return time.Time{}, false
	}
	return t, true
}

func BoolToInt(v bool) int {
	if v {
		return 1
	}
	return 0
}

func IntToBool(v int) bool {
	return v != 0
}

func OrDefault(v *float64, def float64) float64 {
	if v == nil {
		return def
	}
	return *v
}

func StrOr(v, fallback string) string {
	if strings.TrimSpace(v) == "" {
		return fallback
	}
	return v
}
