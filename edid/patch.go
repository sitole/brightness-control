package edid

// Patch rewrites the vendor and product identity and repairs every block
// checksum. Everything else, including the panel's timings, name and serial,
// stays as the panel reports it, so two units of one model stay distinct.
func Patch(b []byte, vendor, product uint16) ([]byte, error) {
	if _, err := validate(b); err != nil {
		return nil, err
	}

	out := make([]byte, len(b))
	copy(out, b)
	out[8], out[9] = byte(vendor>>8), byte(vendor)
	out[10], out[11] = byte(product), byte(product>>8)

	for n := 0; n < len(out); n += 128 {
		var sum byte
		for _, c := range out[n : n+127] {
			sum += c
		}
		out[n+127] = -sum
	}
	return out, nil
}

// Identity returns the vendor and product codes of an image.
func Identity(b []byte) (vendor, product uint16) {
	return uint16(b[8])<<8 | uint16(b[9]), uint16(b[10]) | uint16(b[11])<<8
}
