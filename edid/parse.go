// Package edid reads EDID images from files, either as hex text or as raw bytes.
package edid

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
)

// Panel is the identity of a display. Monitors ship several product codes for
// one model, so a profile lists every code it belongs to.
type Panel struct {
	Vendor  uint16
	Product uint16
}

// PanelSet is one or more panel identities.
type PanelSet []Panel

// Matches reports whether the set holds the identity.
func (s PanelSet) Matches(vendor, product uint16) bool {
	for _, p := range s {
		if p.Vendor == vendor && p.Product == product {
			return true
		}
	}
	return false
}

// Parse accepts a raw binary EDID image or the same bytes as hex text. A header
// line `native vvpp[,vvpp...]` names the panels the image belongs to, `full` says
// to apply the image as it is instead of only its identity, and `#` starts a
// comment. All three are optional outside profiles.
func Parse(raw []byte) (image []byte, native PanelSet, full bool, err error) {
	if len(raw) >= 8 && raw[0] == 0 && raw[1] == 0xff && raw[2] == 0xff {
		image, err = validate(raw)
		return image, nil, false, err
	}

	var body strings.Builder
	for _, line := range strings.Split(string(raw), "\n") {
		line = strings.TrimSpace(line)
		switch {
		case line == "":
		case strings.HasPrefix(line, "#"):
		case line == "full":
			full = true
		case strings.HasPrefix(line, "native "):
			native, err = parsePanels(strings.TrimPrefix(line, "native "))
			if err != nil {
				return nil, nil, false, err
			}
		default:
			body.WriteString(line)
			body.WriteString(" ")
		}
	}

	image, err = ParseHex(body.String())
	return image, native, full, err
}

func parsePanels(s string) (PanelSet, error) {
	var out PanelSet
	for _, part := range strings.Split(s, ",") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		v, p, ok := strings.Cut(part, ":")
		if !ok {
			return nil, fmt.Errorf("native wants vv:pp, got %q", part)
		}
		vendor, err := strconv.ParseUint(v, 16, 16)
		if err != nil {
			return nil, fmt.Errorf("bad native vendor %q", v)
		}
		product, err := strconv.ParseUint(p, 16, 16)
		if err != nil {
			return nil, fmt.Errorf("bad native product %q", p)
		}
		out = append(out, Panel{Vendor: uint16(vendor), Product: uint16(product)})
	}
	if len(out) == 0 {
		return nil, errors.New("native line names no panel")
	}
	return out, nil
}

// ParseHex reads whitespace separated hex bytes.
func ParseHex(s string) ([]byte, error) {
	fields := strings.Fields(s)
	out := make([]byte, 0, len(fields))
	for _, f := range fields {
		v, err := strconv.ParseUint(f, 16, 8)
		if err != nil {
			return nil, fmt.Errorf("bad hex byte %q", f)
		}
		out = append(out, byte(v))
	}
	return validate(out)
}

func validate(b []byte) ([]byte, error) {
	if len(b) < 128 || len(b) > 1024 || len(b)%128 != 0 {
		return nil, errors.New("edid must be a multiple of 128 bytes, at most 1024")
	}
	if b[0] != 0 || b[1] != 0xff || b[2] != 0xff || b[3] != 0xff ||
		b[4] != 0xff || b[5] != 0xff || b[6] != 0xff || b[7] != 0 {
		return nil, errors.New("edid header is not valid")
	}
	for n := 0; n < len(b); n += 128 {
		var sum byte
		for _, c := range b[n : n+128] {
			sum += c
		}
		if sum != 0 {
			return nil, fmt.Errorf("block %d checksum is wrong", n/128)
		}
	}
	// The DCP accepts an image whose block count announces more blocks than are
	// present, and some panels ship exactly that, so only a file with fewer
	// blocks than its count is rejected.
	if int(b[0x7e]) < len(b)/128-1 {
		return nil, fmt.Errorf("block count says %d, file holds %d", b[0x7e], len(b)/128-1)
	}
	return b, nil
}
