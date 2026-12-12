package profile

import (
	"encoding/json"
	"fmt"
	"math"
	"regexp"
	"sort"
	"strings"

	"inverterhub/internal/util"
)

// ---------------------------------------------------------------------------
// Skema profil inverter.
//
// Profil adalah "data, bukan kode": menambah inverter baru cukup menambah file
// JSON (atau mengimpor lewat UI) tanpa mengubah server/firmware.
// ---------------------------------------------------------------------------

type Profile struct {
	Key         string                     `json:"key"`
	Vendor      string                     `json:"vendor"`
	Model       string                     `json:"model"`
	Protocol    string                     `json:"protocol"`
	Baudrate    int                        `json:"baudrate"`
	Parity      string                     `json:"parity,omitempty"`
	StopBits    int                        `json:"stopBits,omitempty"`
	RatedW      float64                    `json:"ratedW,omitempty"`
	Description string                     `json:"description,omitempty"`
	Notes       string                     `json:"notes,omitempty"`
	Read        ReadSpec                   `json:"read"`
	Decoder     DecoderSpec                `json:"decoder"`
	Canonical   map[string]CanonicalRule   `json:"canonical,omitempty"`
	Writable    []WritableSpec             `json:"writable,omitempty"`
	Metrics     []MetricSpec               `json:"metrics,omitempty"`
	Detect      *DetectSpec                `json:"detect,omitempty"`
	Tags        []string                   `json:"tags,omitempty"`
	Extra       map[string]json.RawMessage `json:"extra,omitempty"`
}

type ReadSpec struct {
	Blocks       []ReadBlock `json:"blocks,omitempty"`
	SlaveDefault int         `json:"slaveDefault,omitempty"`
	GapMS        int         `json:"gapMs,omitempty"`
	TimeoutMS    int         `json:"timeoutMs,omitempty"`
}

type ReadBlock struct {
	FC     int    `json:"fc"`               // 3 = holding, 4 = input
	Start  int    `json:"start"`            // alamat awal (0-based)
	Count  int    `json:"count"`            // jumlah register
	Target string `json:"target,omitempty"` // input | holding | both
}

type DecoderSpec struct {
	Input     []MapEntry `json:"input,omitempty"`
	Holding   []MapEntry `json:"holding,omitempty"`
	WordOrder string     `json:"wordOrder,omitempty"` // big (default) | little
}

type MapEntry struct {
	I int      `json:"i"`
	K string   `json:"k"`
	T string   `json:"t,omitempty"`
	S *float64 `json:"s,omitempty"`
	O *float64 `json:"o,omitempty"`
}

type CanonicalRule struct {
	Field   string   `json:"field,omitempty"`
	Fields  []string `json:"fields,omitempty"`
	Scale   float64  `json:"scale,omitempty"`
	Offset  float64  `json:"offset,omitempty"`
	Default *float64 `json:"default,omitempty"`
	Min     *float64 `json:"min,omitempty"`
	Max     *float64 `json:"max,omitempty"`
	Int     bool     `json:"int,omitempty"`
}

type WritableSpec struct {
	ID         string   `json:"id"`
	Label      string   `json:"label"`
	Reg        int      `json:"reg"`
	Type       string   `json:"type,omitempty"` // bool | number | time | flags | options | choices
	Options    []string `json:"options,omitempty"`
	Choices    []Choice `json:"choices,omitempty"`
	Min        *float64 `json:"min,omitempty"`
	Max        *float64 `json:"max,omitempty"`
	Step       *float64 `json:"step,omitempty"`
	Scale      *float64 `json:"scale,omitempty"`
	Danger     bool     `json:"danger,omitempty"`
	DangerNote string   `json:"dangerNote,omitempty"`
	Hint       string   `json:"hint,omitempty"`
	Flags      []Flag   `json:"flags,omitempty"`
}

type Choice struct {
	Label string `json:"label"`
	Value int64  `json:"value"`
}

type Flag struct {
	Key   string `json:"key"`
	Label string `json:"label"`
	Bit   int    `json:"bit"`
}

type MetricSpec struct {
	Name     string `json:"name"`
	Register string `json:"register,omitempty"`
	Unit     string `json:"unit,omitempty"`
	Access   string `json:"access,omitempty"`
	Note     string `json:"note,omitempty"`
}

type DetectSpec struct {
	Source string `json:"source"` // input | holding
	Index  int    `json:"index"`
	Equals *int64 `json:"equals,omitempty"`
	Mask   *int64 `json:"mask,omitempty"`
}

// Kunci kanonik yang dipakai dashboard, alert, dan integrasi.
const (
	KeyPVW                = "pv_w"
	KeyLoadW              = "load_w"
	KeyBattW              = "batt_w"
	KeySOC                = "soc"
	KeyGridW              = "grid_w"
	KeyGridV              = "grid_v"
	KeyBatV               = "bat_v"
	KeyTempC              = "temp_c"
	KeyFault              = "fault"
	KeyWarning            = "warning"
	KeyPVToday            = "pv_today_kwh"
	KeyLoadToday          = "load_today_kwh"
	KeyGridImportToday    = "grid_import_today_kwh"
	KeyGridExportToday    = "grid_export_today_kwh"
	KeyBattChargeToday    = "batt_charge_today_kwh"
	KeyBattDischargeToday = "batt_discharge_today_kwh"
)

var keyPattern = regexp.MustCompile(`^[a-z0-9][a-z0-9._-]{1,63}$`)

func Parse(data []byte) (*Profile, error) {
	var p Profile
	if err := json.Unmarshal(data, &p); err != nil {
		return nil, fmt.Errorf("JSON profil tidak valid: %w", err)
	}
	if err := p.normalizeAndValidate(); err != nil {
		return nil, err
	}
	return &p, nil
}

func (p *Profile) normalizeAndValidate() error {
	p.Key = strings.TrimSpace(strings.ToLower(p.Key))
	if !keyPattern.MatchString(p.Key) {
		return fmt.Errorf("key profil harus 2-64 karakter huruf kecil/angka/titik/dash")
	}
	if strings.TrimSpace(p.Vendor) == "" {
		p.Vendor = "Generic"
	}
	if strings.TrimSpace(p.Model) == "" {
		return fmt.Errorf("model wajib diisi")
	}
	if p.Protocol == "" {
		p.Protocol = "modbus-rtu"
	}
	if p.Baudrate == 0 {
		p.Baudrate = 9600
	}
	if p.Read.SlaveDefault == 0 {
		p.Read.SlaveDefault = 1
	}
	if p.Read.GapMS <= 0 {
		p.Read.GapMS = 300
	}
	if p.Read.TimeoutMS <= 0 {
		p.Read.TimeoutMS = 700
	}
	if p.Decoder.WordOrder == "" {
		p.Decoder.WordOrder = "big"
	}
	if p.Decoder.WordOrder != "big" && p.Decoder.WordOrder != "little" {
		return fmt.Errorf("decoder.wordOrder harus big atau little")
	}
	for i := range p.Decoder.Input {
		if p.Decoder.Input[i].K == "" {
			return fmt.Errorf("decoder.input[%d] tanpa k", i)
		}
		if p.Decoder.Input[i].I < 0 {
			return fmt.Errorf("decoder.input[%d].i negatif", i)
		}
	}
	for i := range p.Decoder.Holding {
		if p.Decoder.Holding[i].K == "" {
			return fmt.Errorf("decoder.holding[%d] tanpa k", i)
		}
		if p.Decoder.Holding[i].I < 0 {
			return fmt.Errorf("decoder.holding[%d].i negatif", i)
		}
	}
	for i := range p.Writable {
		w := &p.Writable[i]
		if w.ID == "" || w.Label == "" {
			return fmt.Errorf("writable[%d] harus punya id dan label", i)
		}
		if w.Reg < 0 || w.Reg > 65535 {
			return fmt.Errorf("writable %s: reg tidak valid", w.ID)
		}
	}
	if len(p.Read.Blocks) == 0 {
		p.Read.Blocks = p.deriveBlocks()
	}
	for i := range p.Read.Blocks {
		b := &p.Read.Blocks[i]
		if b.FC != 3 && b.FC != 4 {
			return fmt.Errorf("read.blocks[%d].fc harus 3 atau 4", i)
		}
		if b.Start < 0 || b.Count < 1 || b.Count > 125 {
			return fmt.Errorf("read.blocks[%d]: start/count tidak valid (count maks 125)", i)
		}
		if b.Target == "" {
			if b.FC == 4 {
				b.Target = "input"
			} else {
				b.Target = "holding"
			}
		}
		if b.Target != "input" && b.Target != "holding" && b.Target != "both" {
			return fmt.Errorf("read.blocks[%d].target harus input/holding/both", i)
		}
	}
	return nil
}

func (p *Profile) deriveBlocks() []ReadBlock {
	inSize := maxDecoderSize(p.Decoder.Input)
	holdSize := maxDecoderSize(p.Decoder.Holding)
	blocks := make([]ReadBlock, 0, 2)
	if inSize > 0 {
		blocks = append(blocks, ReadBlock{FC: 4, Start: 0, Count: clampCount(inSize), Target: "input"})
	}
	if holdSize > 0 {
		blocks = append(blocks, ReadBlock{FC: 3, Start: 0, Count: clampCount(holdSize), Target: "holding"})
	}
	return blocks
}

func clampCount(n int) int {
	if n < 1 {
		return 1
	}
	if n > 125 {
		return 125
	}
	return n
}

func maxDecoderSize(entries []MapEntry) int {
	max := 0
	for _, e := range entries {
		w := entryWidth(e.T)
		if e.I+w > max {
			max = e.I + w
		}
	}
	return max
}

func entryWidth(t string) int {
	switch strings.ToLower(t) {
	case "u32", "s32", "u32r", "s32r", "f32", "f32r":
		return 2
	default:
		return 1
	}
}

// InputSize dan HoldingSize dipakai firmware untuk menyiapkan array dengan
// indeks absolut (penting untuk Deye yang memakai satu blok holding 0..279).
func (p *Profile) InputSize() int {
	n := maxDecoderSize(p.Decoder.Input)
	for _, b := range p.Read.Blocks {
		if b.Target == "input" || b.Target == "both" {
			if b.Start+b.Count > n {
				n = b.Start + b.Count
			}
		}
	}
	return n
}

func (p *Profile) HoldingSize() int {
	n := maxDecoderSize(p.Decoder.Holding)
	for _, b := range p.Read.Blocks {
		if b.Target == "holding" || b.Target == "both" {
			if b.Start+b.Count > n {
				n = b.Start + b.Count
			}
		}
	}
	return n
}

// Decoded adalah hasil decode mentah (sudah diskalakan) + nilai holding.
type Decoded struct {
	Fields  map[string]float64
	Holding map[string]int64
}

func (p *Profile) Decode(input, holding []int) Decoded {
	out := Decoded{
		Fields:  make(map[string]float64, len(p.Decoder.Input)),
		Holding: make(map[string]int64, len(p.Decoder.Holding)),
	}
	for _, m := range p.Decoder.Input {
		if v, ok := decodeEntry(m, input, p.Decoder.WordOrder); ok {
			out.Fields[m.K] = v
		}
	}
	for _, m := range p.Decoder.Holding {
		if v, ok := decodeEntry(m, holding, p.Decoder.WordOrder); ok {
			out.Holding[m.K] = int64(math.Round(v))
			// Holding juga tersedia sebagai field agar bisa dipakai canonical.
			out.Fields[m.K] = v
		}
	}
	return out
}

func decodeEntry(m MapEntry, regs []int, wordOrder string) (float64, bool) {
	t := strings.ToLower(strings.TrimSpace(m.T))
	if t == "" {
		t = "u16"
	}
	var raw float64
	switch t {
	case "u16", "s16":
		if m.I < 0 || m.I >= len(regs) {
			return 0, false
		}
		v := int64(regs[m.I]) & 0xffff
		if t == "s16" && v&0x8000 != 0 {
			v -= 0x10000
		}
		raw = float64(v)
	case "u32", "s32", "u32r", "s32r", "f32", "f32r":
		if m.I < 0 || m.I+1 >= len(regs) {
			return 0, false
		}
		a := int64(regs[m.I]) & 0xffff
		b := int64(regs[m.I+1]) & 0xffff
		reversed := strings.HasSuffix(t, "r")
		if !reversed && wordOrder == "little" {
			reversed = true
		}
		hi, lo := a, b
		if reversed {
			hi, lo = b, a
		}
		u := uint32(hi<<16 | lo)
		switch t {
		case "f32", "f32r":
			raw = float64(math.Float32frombits(u))
		case "s32", "s32r":
			raw = float64(int32(u))
		default:
			raw = float64(u)
		}
	default:
		return 0, false
	}
	scale := util.OrDefault(m.S, 1)
	offset := util.OrDefault(m.O, 0)
	v := raw*scale + offset
	if !util.IsFinite(v) {
		return 0, false
	}
	return util.Round(v, 3), true
}

// Canonicalize menghitung nilai kanonik dari field hasil decode.
func (p *Profile) Canonicalize(fields map[string]float64) map[string]float64 {
	out := make(map[string]float64, len(p.Canonical)+8)
	for key, rule := range p.Canonical {
		v, ok := evalRule(rule, key, fields)
		if !ok {
			continue
		}
		out[key] = v
	}
	// Fallback untuk profil lama yang belum punya rules: pakai nama field sama.
	for _, k := range []string{KeyPVW, KeyLoadW, KeyBattW, KeySOC, KeyGridW, KeyGridV, KeyBatV, KeyTempC, KeyFault, KeyWarning} {
		if _, exists := out[k]; exists {
			continue
		}
		if v, ok := fields[k]; ok {
			out[k] = util.Round(v, 3)
		}
	}
	// Beberapa field kanonik punya default aman agar UI tetap masuk akal.
	if _, ok := out[KeySOC]; !ok {
		out[KeySOC] = 50
	}
	if _, ok := out[KeyTempC]; !ok {
		out[KeyTempC] = 28
	}
	return out
}

func evalRule(rule CanonicalRule, key string, fields map[string]float64) (float64, bool) {
	var v float64
	found := false
	switch {
	case len(rule.Fields) > 0:
		for _, f := range rule.Fields {
			v += fields[f]
			if _, ok := fields[f]; ok {
				found = true
			}
		}
	case rule.Field != "":
		if x, ok := fields[rule.Field]; ok {
			v, found = x, true
		}
	default:
		if x, ok := fields[key]; ok {
			v, found = x, true
		}
	}
	if !found {
		if rule.Default == nil {
			return 0, false
		}
		v = *rule.Default
	}
	scale := rule.Scale
	if scale == 0 {
		scale = 1
	}
	v = v*scale + rule.Offset
	if rule.Min != nil && v < *rule.Min {
		v = *rule.Min
	}
	if rule.Max != nil && v > *rule.Max {
		v = *rule.Max
	}
	if rule.Int {
		v = math.Round(v)
	}
	if !util.IsFinite(v) {
		return 0, false
	}
	return util.Round(v, 3), true
}

// Canonical adalah bentuk siap pakai untuk kolom readings.
type Canonical struct {
	PVW     float64 `json:"pvW"`
	LoadW   float64 `json:"loadW"`
	BattW   float64 `json:"battW"`
	SOC     float64 `json:"soc"`
	GridW   float64 `json:"gridW"`
	GridV   float64 `json:"gridV"`
	BatV    float64 `json:"batV"`
	TempC   float64 `json:"tempC"`
	Fault   int     `json:"fault"`
	Warning int     `json:"warning"`
}

func ToCanonical(m map[string]float64) Canonical {
	get := func(k string, def float64) float64 {
		if v, ok := m[k]; ok && util.IsFinite(v) {
			return v
		}
		return def
	}
	temp := get(KeyTempC, 28)
	if temp < -40 || temp > 150 {
		temp = 28
	}
	return Canonical{
		PVW:     math.Max(0, get(KeyPVW, 0)),
		LoadW:   math.Max(0, get(KeyLoadW, 0)),
		BattW:   get(KeyBattW, 0),
		SOC:     util.Clamp(get(KeySOC, 50), 0, 100),
		GridW:   get(KeyGridW, 0),
		GridV:   get(KeyGridV, 0),
		BatV:    get(KeyBatV, 0),
		TempC:   util.Round(temp, 2),
		Fault:   int(math.Max(0, math.Round(get(KeyFault, 0)))),
		Warning: int(math.Max(0, math.Round(get(KeyWarning, 0)))),
	}
}

// DisplayValues mengubah holding mentah menjadi nilai yang ramah UI.
func (p *Profile) DisplayValues(raw map[string]int64) map[string]any {
	out := make(map[string]any, len(p.Writable))
	for _, w := range p.Writable {
		v, ok := raw[w.ID]
		if !ok {
			continue
		}
		switch {
		case w.Type == "bool":
			out[w.ID] = v != 0
		case len(w.Options) > 0:
			if v >= 0 && int(v) < len(w.Options) {
				out[w.ID] = w.Options[v]
			} else {
				out[w.ID] = v
			}
		case len(w.Choices) > 0:
			label := any(v)
			for _, c := range w.Choices {
				if c.Value == v {
					label = c.Label
					break
				}
			}
			out[w.ID] = label
		default:
			scale := util.OrDefault(w.Scale, 1)
			if scale == 0 {
				scale = 1
			}
			if w.Type == "time" || (scale == 1 && w.Step == nil && w.Type != "number") {
				out[w.ID] = v
			} else {
				out[w.ID] = util.Round(float64(v)*scale, 3)
			}
		}
	}
	return out
}

// ToRaw mengubah nilai dari UI menjadi nilai register mentah.
func (w WritableSpec) ToRaw(v any) (int64, error) {
	switch {
	case w.Type == "bool":
		switch x := v.(type) {
		case bool:
			return int64(util.BoolToInt(x)), nil
		case float64:
			if x == 0 || x == 1 {
				return int64(x), nil
			}
			return 0, fmt.Errorf("nilai boolean harus true/false")
		default:
			return 0, fmt.Errorf("nilai boolean tidak valid")
		}
	case len(w.Options) > 0:
		switch x := v.(type) {
		case string:
			for i, opt := range w.Options {
				if strings.EqualFold(opt, x) {
					return int64(i), nil
				}
			}
			return 0, fmt.Errorf("pilihan %q tidak dikenal", x)
		case float64:
			i := int(x)
			if i >= 0 && i < len(w.Options) {
				return int64(i), nil
			}
			return 0, fmt.Errorf("indeks pilihan di luar rentang")
		default:
			return 0, fmt.Errorf("nilai pilihan tidak valid")
		}
	case len(w.Choices) > 0:
		switch x := v.(type) {
		case string:
			for _, c := range w.Choices {
				if strings.EqualFold(c.Label, x) {
					return c.Value, nil
				}
			}
			return 0, fmt.Errorf("pilihan %q tidak dikenal", x)
		case float64:
			return int64(x), nil
		default:
			return 0, fmt.Errorf("nilai pilihan tidak valid")
		}
	}

	// number / time / flags
	var display float64
	switch x := v.(type) {
	case float64:
		display = x
	case int:
		display = float64(x)
	case int64:
		display = float64(x)
	case string:
		if _, err := fmt.Sscanf(strings.TrimSpace(x), "%f", &display); err != nil {
			return 0, fmt.Errorf("nilai angka tidak valid")
		}
	default:
		return 0, fmt.Errorf("nilai tidak valid")
	}
	if w.Min != nil && display < *w.Min {
		return 0, fmt.Errorf("nilai %.3f di bawah minimum %.3f", display, *w.Min)
	}
	if w.Max != nil && display > *w.Max {
		return 0, fmt.Errorf("nilai %.3f di atas maksimum %.3f", display, *w.Max)
	}
	scale := util.OrDefault(w.Scale, 1)
	if scale == 0 {
		scale = 1
	}
	return int64(math.Round(display / scale)), nil
}

// RawRange menghitung min/max register mentah untuk dikirim ke firmware.
func (w WritableSpec) RawRange() (min int64, max int64) {
	scale := util.OrDefault(w.Scale, 1)
	if scale == 0 {
		scale = 1
	}
	min, max = 0, 65535
	if w.Min != nil {
		min = int64(math.Round(*w.Min / scale))
	}
	if w.Max != nil {
		max = int64(math.Round(*w.Max / scale))
	}
	return
}

func (p *Profile) WritableByKey(key string) (WritableSpec, bool) {
	for _, w := range p.Writable {
		if w.ID == key {
			return w, true
		}
	}
	return WritableSpec{}, false
}

func (p *Profile) WritableByReg(reg int) (WritableSpec, bool) {
	for _, w := range p.Writable {
		if w.Reg == reg {
			return w, true
		}
	}
	return WritableSpec{}, false
}

// SortedWritable mengembalikan salinan yang aman diurutkan berdasarkan label.
func (p *Profile) SortedWritable() []WritableSpec {
	out := append([]WritableSpec(nil), p.Writable...)
	sort.SliceStable(out, func(i, j int) bool {
		return out[i].Label < out[j].Label
	})
	return out
}
