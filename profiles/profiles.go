// Package profiles holds the built-in EDID profiles, one set per panel model.
//
// A profile file names the panels it belongs to and carries the image to present
// in place of the panel's own. Files are selected by the panel's own vendor and
// product codes, so a display only ever gets a profile written for it. One model
// can ship several product codes, so a file lists all of them and the ones built
// for a panel are tried in file name order.
package profiles

import (
	"embed"
	"fmt"
	"strings"

	"ddcbright/edid"
)

//go:embed *.txt
var files embed.FS

// Profile is one candidate image for one panel model.
type Profile struct {
	File   string
	Native edid.PanelSet
	Target edid.Panel
	Image  []byte
	// Full profiles are applied as they are. The rest contribute only their
	// identity to a patch of the panel's own EDID, which keeps its timings.
	Full bool
}

// For returns the profiles built for a panel, in file name order. An empty slice
// means the panel has none and is left alone.
func For(vendor, product uint16) ([]Profile, error) {
	all, err := All()
	if err != nil {
		return nil, err
	}

	var out []Profile
	for _, p := range all {
		if p.Native.Matches(vendor, product) {
			out = append(out, p)
		}
	}
	return out, nil
}

// All returns every profile, in file name order.
func All() ([]Profile, error) {
	entries, err := files.ReadDir(".")
	if err != nil {
		return nil, err
	}

	var out []Profile
	for _, e := range entries {
		name := e.Name()
		if e.IsDir() || !strings.HasSuffix(name, ".txt") {
			continue
		}
		raw, err := files.ReadFile(name)
		if err != nil {
			return nil, err
		}
		image, native, full, err := edid.Parse(raw)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", name, err)
		}
		if len(native) == 0 {
			return nil, fmt.Errorf("%s has no native line", name)
		}
		targetVendor, targetProduct := edid.Identity(image)
		out = append(out, Profile{
			File:   name,
			Native: native,
			Target: edid.Panel{Vendor: targetVendor, Product: targetProduct},
			Image:  image,
			Full:   full,
		})
	}
	return out, nil
}
