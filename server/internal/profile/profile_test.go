package profile

import "testing"

func TestBuiltinsValid(t *testing.T) {
	builtins, err := Builtins()
	if err != nil {
		t.Fatalf("Builtins() error: %v", err)
	}
	if len(builtins) < 3 {
		t.Fatalf("expected at least 3 builtin profiles, got %d", len(builtins))
	}
	for i, b := range builtins {
		if b.Profile == nil {
			t.Fatalf("builtin %d: nil profile", i)
		}
		for i, block := range b.Profile.Read.Blocks {
			if block.Count < 1 || block.Count > 125 {
				t.Errorf("%s: block %d count %d out of range", b.Profile.Key, i, block.Count)
			}
		}
		if b.Profile.InputSize() == 0 && b.Profile.HoldingSize() == 0 {
			t.Errorf("%s: profile has no readable registers", b.Profile.Key)
		}
	}
}

func TestDeyeAbsoluteSizes(t *testing.T) {
	builtins, err := Builtins()
	if err != nil {
		t.Fatal(err)
	}
	var found bool
	for _, b := range builtins {
		if b.Profile.Key != "deye-sun-og03lp1" {
			continue
		}
		found = true
		if got := b.Profile.HoldingSize(); got != 280 {
			t.Fatalf("holding size = %d, want 280", got)
		}
		if got := b.Profile.InputSize(); got != 280 {
			t.Fatalf("input size = %d, want 280", got)
		}
	}
	if !found {
		t.Fatal("deye-sun-og03lp1 not embedded")
	}
}

func TestDecodeWordOrders(t *testing.T) {
	p := &Profile{Decoder: DecoderSpec{
		Input: []MapEntry{
			{I: 0, K: "u32", T: "u32"},
			{I: 2, K: "u32r", T: "u32r"},
			{I: 4, K: "s16", T: "s16"},
			{I: 5, K: "scaled", T: "u16", S: floatPtr(0.1), O: floatPtr(-10)},
		},
	}}
	d := p.Decode([]int{0x0001, 0x0002, 0x0001, 0x0002, 0xFFFE, 500}, nil)
	if got := d.Fields["u32"]; got != 0x00010002 {
		t.Errorf("u32 = %v", got)
	}
	if got := d.Fields["u32r"]; got != 0x00020001 {
		t.Errorf("u32r = %v", got)
	}
	if got := d.Fields["s16"]; got != -2 {
		t.Errorf("s16 = %v", got)
	}
	if got := d.Fields["scaled"]; got != 40 {
		t.Errorf("scaled = %v, want 40", got)
	}
}

func TestWritableToRaw(t *testing.T) {
	spec := WritableSpec{
		ID: "x", Label: "X", Reg: 1, Type: "number",
		Min: floatPtr(0), Max: floatPtr(100), Scale: floatPtr(0.1),
	}
	raw, err := spec.ToRaw(25.0)
	if err != nil {
		t.Fatal(err)
	}
	if raw != 250 {
		t.Fatalf("raw = %d, want 250", raw)
	}

	opt := WritableSpec{ID: "o", Reg: 2, Options: []string{"A", "B", "C"}}
	raw, err = opt.ToRaw("C")
	if err != nil || raw != 2 {
		t.Fatalf("option raw = %d err=%v", raw, err)
	}
}

func floatPtr(v float64) *float64 { return &v }
