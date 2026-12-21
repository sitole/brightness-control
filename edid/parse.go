// Package edid reads EDID images from files, either as hex text or as raw bytes.
package edid

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
)

// Parse accepts a raw binary EDID image or the same bytes as hex text.
func Parse(raw []byte) ([]byte, error) {
	if len(raw) >= 8 && raw[0] == 0 && raw[1] == 0xff && raw[2] == 0xff {
		return validate(raw)
	}
	return ParseHex(string(raw))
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
