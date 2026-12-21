package profiles

import "testing"

func TestEveryProfileIsBuiltForAPanel(t *testing.T) {
	all, err := All()
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	if len(all) == 0 {
		t.Fatal("no profiles")
	}
	for _, p := range all {
		if len(p.Native) == 0 {
			t.Fatalf("%s names no panel", p.File)
		}
		if p.Target.Vendor != 0x0610 {
			t.Fatalf("%s target vendor %04x", p.File, p.Target.Vendor)
		}
		if p.Full && (p.Target.Product != 0xae42 || len(p.Image) < 256) {
			t.Fatalf("%s is not a usable full image", p.File)
		}
	}
}

func TestForSelectsByPanelOnly(t *testing.T) {
	hit, err := For(0x10ac, 0xa272)
	if err != nil {
		t.Fatalf("for: %v", err)
	}
	if len(hit) < 2 {
		t.Fatalf("got %d profiles for a known panel", len(hit))
	}
	// File name order is the try order, so the proven profile must sort first.
	if hit[0].Target.Product != 0xae42 {
		t.Fatalf("first profile is %s", hit[0].File)
	}

	missing, err := For(0x10ac, 0xffff)
	if err != nil {
		t.Fatalf("for: %v", err)
	}
	if len(missing) != 0 {
		t.Fatalf("%d profiles for an unknown panel", len(missing))
	}
}

func TestForMatchesEveryRevisionOfAModel(t *testing.T) {
	for _, product := range []uint16{0xa1ce, 0xa1d0, 0xa1d6, 0xa1e0} {
		hit, err := For(0x10ac, product)
		if err != nil {
			t.Fatalf("for %04x: %v", product, err)
		}
		// The XDR identity turns the picture green on this model, so the only
		// profile is the plain one.
		if len(hit) != 1 {
			t.Fatalf("%04x: got %d profiles", product, len(hit))
		}
		if hit[0].Target.Product != 0x9c01 || hit[0].Full {
			t.Fatalf("%04x: got %s, full %v", product, hit[0].File, hit[0].Full)
		}
	}
}
