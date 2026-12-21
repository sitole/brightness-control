package edid

import (
	"strings"
	"testing"
)

// dell is a real 256-byte EDID that announces more extension blocks than it
// carries. It comes from a Dell S2725QC.
const dell = "00 ff ff ff ff ff ff 00 10 ac 72 a2 42 34 45 30 04 24 01 04 " +
	"b5 3c 22 78 3b e1 b5 ac 52 4d 9d 23 0e 50 54 a5 4b 00 71 4f " +
	"81 80 a9 c0 a9 40 d1 c0 e1 00 01 01 01 01 4d d0 00 a0 f0 70 " +
	"3e 80 30 20 35 00 55 50 21 00 00 1a 00 00 00 ff 00 33 39 5a " +
	"4a 53 38 34 0a 20 20 20 20 20 00 00 00 fc 00 44 45 4c 4c 20 " +
	"53 32 37 32 35 51 43 0a 00 00 00 fd 0c 30 78 0f 0f 77 01 0a " +
	"20 20 20 20 20 20 02 c3 02 03 41 f1 51 61 01 03 02 04 10 12 " +
	"11 13 1f 20 21 3f 5d 5e 5f 76 23 09 07 07 83 01 00 00 e3 05 " +
	"c3 01 e6 06 05 01 62 62 27 74 1a 00 00 03 01 30 78 00 00 00 " +
	"00 00 00 78 00 00 00 00 89 00 e2 00 ea 56 5e 00 a0 a0 a0 29 " +
	"50 30 20 35 00 55 50 21 00 00 1a 00 00 00 00 00 00 00 00 00 " +
	"00 00 00 00 00 00 00 00 00 00 00 00 00 00 00 00 00 00 00 00 " +
	"00 00 00 00 00 00 00 00 00 00 00 00 00 00 00 d8 "

func parse(t *testing.T, s string) []byte {
	t.Helper()
	image, err := ParseHex(s)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	return image
}

func TestParseRejectsBadHeader(t *testing.T) {
	_, err := ParseHex("00 11 22")
	if err == nil {
		t.Fatal("short image accepted")
	}
}

func TestParseAcceptsBlockCountAboveBlocks(t *testing.T) {
	image := parse(t, dell)
	if len(image) != 256 {
		t.Fatalf("got %d bytes", len(image))
	}
}

func TestParseRejectsBlockCountBelowBlocks(t *testing.T) {
	image := parse(t, dell)
	image[0x7e] = 0
	image[127] = checksum(image[:127])

	_, err := ParseHex(hex(image))
	if err == nil {
		t.Fatal("missing block accepted")
	}
}

func TestParseReadsNativePanels(t *testing.T) {
	image, native, full, err := Parse([]byte("native 10ac:a1ce, 10ac:a1d0\n" + hex(parse(t, dell))))
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if full {
		t.Fatal("image taken as full")
	}
	if len(image) != 256 {
		t.Fatalf("body lost, got %d bytes", len(image))
	}
	if !native.Matches(0x10ac, 0xa1d0) || !native.Matches(0x10ac, 0xa1ce) {
		t.Fatalf("codes missing: %v", native)
	}
	if native.Matches(0x10ac, 0xa272) {
		t.Fatal("foreign code matched")
	}
}

func TestParseReadsFullMarker(t *testing.T) {
	image, _, full, err := Parse([]byte("full\n" + hex(parse(t, dell))))
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if !full {
		t.Fatal("marker not read")
	}
	if len(image) != 256 {
		t.Fatalf("body lost, got %d bytes", len(image))
	}
}

func TestPatchKeepsEverythingButTheIdentity(t *testing.T) {
	image := parse(t, dell)
	patched, err := Patch(image, 0x0610, 0xae42)
	if err != nil {
		t.Fatalf("patch: %v", err)
	}

	if vendor, product := Identity(patched); vendor != 0x0610 || product != 0xae42 {
		t.Fatalf("identity %04x:%04x", vendor, product)
	}
	for i := range patched {
		// The identity bytes and the per-block checksums are the only ones the
		// patch may touch.
		if i >= 8 && i < 12 || i%128 == 127 {
			continue
		}
		if patched[i] != image[i] {
			t.Fatalf("byte %d changed from %02x to %02x", i, image[i], patched[i])
		}
	}
	for n := 0; n < len(patched); n += 128 {
		if checksum(patched[n:n+128]) != 0 {
			t.Fatalf("block %d checksum", n/128)
		}
	}
	if string(image[8:12]) == string(patched[8:12]) {
		t.Fatal("source was modified")
	}
}

func TestPatchIsIdempotent(t *testing.T) {
	image := parse(t, dell)
	once, err := Patch(image, 0x0610, 0x9c01)
	if err != nil {
		t.Fatalf("patch: %v", err)
	}
	twice, err := Patch(once, 0x0610, 0x9c01)
	if err != nil {
		t.Fatalf("repatch: %v", err)
	}
	if string(once) != string(twice) {
		t.Fatal("second patch changed the image")
	}
}

func checksum(b []byte) byte {
	var sum byte
	for _, c := range b {
		sum += c
	}
	return -sum
}

func hex(b []byte) string {
	var s strings.Builder
	for _, c := range b {
		s.WriteString(strings.ToLower(string("0123456789abcdef"[c>>4])))
		s.WriteString(strings.ToLower(string("0123456789abcdef"[c&15])))
		s.WriteString(" ")
	}
	return s.String()
}
