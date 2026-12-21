//go:build darwin

// Package ddc talks DDC/CI to external displays over the DCP AV service.
package ddc

/*
#cgo CFLAGS: -O2
#cgo LDFLAGS: -framework IOKit -framework CoreFoundation -framework CoreGraphics
#include <stdlib.h>
#include "shim.h"
*/
import "C"

import (
	"errors"
	"fmt"
	"unsafe"
)

var (
	ErrNoDisplay    = errors.New("no such display")
	ErrUnsupported  = errors.New("display does not support this control")
	ErrTransport    = errors.New("ddc communication failure")
	ErrNoValidReply = errors.New("no valid reply")
	ErrNotApplied   = errors.New("display stack still reports the old EDID")
	ErrNotLinked    = errors.New("display has not come back yet")
)

const (
	Luminance = C.DDC_VCP_LUMINANCE
	Contrast  = C.DDC_VCP_CONTRAST
	Volume    = C.DDC_VCP_VOLUME
)

type Display struct {
	ID           uint32
	Vendor       uint16
	Model        uint16
	SerialNumber uint32
	Readable     bool
	ProductName  string
	ANSerial     string
}

func List() ([]Display, error) {
	buf := C.malloc(C.size_t(C.DDC_MAX_DISPLAYS) * C.size_t(unsafe.Sizeof(C.ddc_display{})))
	if buf == nil {
		return nil, errors.New("out of memory")
	}
	defer C.free(buf)

	sinks := unsafe.Slice((*C.ddc_display)(buf), int(C.DDC_MAX_DISPLAYS))
	n := int(C.ddc_list(&sinks[0], C.DDC_MAX_DISPLAYS))
	if n < 0 {
		return nil, ErrTransport
	}

	out := make([]Display, 0, n)
	for _, s := range sinks[:n] {
		out = append(out, Display{
			ID:           uint32(s.display_id),
			Vendor:       uint16(s.vendor),
			Model:        uint16(s.model),
			SerialNumber: uint32(s.serial),
			Readable:     bool(s.readable),
			ProductName:  C.GoString(&s.product_name[0]),
			ANSerial:     C.GoString(&s.an_serial[0]),
		})
	}
	return out, nil
}

func Get(displayID uint32, vcp uint8) (cur, max uint16, err error) {
	var cCur, cMax C.uint16_t
	switch rc := C.ddc_get(C.uint32_t(displayID), C.uint8_t(vcp), &cCur, &cMax); rc {
	case 0:
		return uint16(cCur), uint16(cMax), nil
	case 1:
		return 0, 0, ErrUnsupported
	case -1:
		return 0, 0, ErrTransport
	case -2:
		return 0, 0, ErrNoValidReply
	case -3:
		return 0, 0, ErrNoDisplay
	default:
		return 0, 0, ErrTransport
	}
}

func Set(displayID uint32, vcp uint8, value uint16) error {
	switch rc := C.ddc_set(C.uint32_t(displayID), C.uint8_t(vcp), C.uint16_t(value)); rc {
	case 0:
		return nil
	case -1:
		return ErrTransport
	case -3:
		return ErrNoDisplay
	default:
		return ErrTransport
	}
}

// EDID returns the raw EDID, first block plus every announced extension.
func EDID(displayID uint32) ([]byte, error) {
	buf := make([]byte, int(C.DDC_EDID_MAX))
	n := int(C.ddc_edid(C.uint32_t(displayID), (*C.uint8_t)(&buf[0]), C.int(len(buf))))
	switch {
	case n > 0:
		return buf[:n], nil
	case n == -3:
		return nil, ErrNoDisplay
	case n == -2:
		return nil, ErrNoValidReply
	default:
		return nil, ErrTransport
	}
}

// SetEDID makes macOS treat the panel as the passed EDID describes.
func SetEDID(displayID uint32, edid []byte) error {
	if len(edid) < 128 || len(edid) > 1024 || len(edid)%128 != 0 {
		return errors.New("edid must be a multiple of 128 bytes, at most 1024")
	}
	switch rc := C.ddc_set_edid(C.uint32_t(displayID), (*C.uint8_t)(&edid[0]), C.int(len(edid))); rc {
	case 0:
		return nil
	case 2:
		return ErrNotApplied
	case -3:
		return ErrNoDisplay
	case 1:
		return errors.New("bad edid length")
	default:
		return fmt.Errorf("IOAVServiceSetVirtualEDIDMode: 0x%x", int32(rc))
	}
}

// Identity returns the vendor, model and serial macOS currently reports.
func Identity(displayID uint32) (vendor, model, serial uint32, err error) {
	var v, m, s C.uint32_t
	if C.ddc_identity(C.uint32_t(displayID), &v, &m, &s) != 0 {
		return 0, 0, 0, ErrNoDisplay
	}
	return uint32(v), uint32(m), uint32(s), nil
}

// Brightness reports whether macOS controls brightness for the display and the
// value it holds. -1 means the private framework is missing.
func Brightness(displayID uint32) (can bool, value float32, err error) {
	var c C.int
	var v C.float
	if C.ddc_brightness(C.uint32_t(displayID), &c, &v) != 0 {
		return false, -1, errors.New("DisplayServices framework not available")
	}
	return c == 1, float32(v), nil
}

// SetBrightness writes through the same path the system slider uses.
func SetBrightness(displayID uint32, value float32) error {
	if rc := C.ddc_set_brightness(C.uint32_t(displayID), C.float(value)); rc != 0 {
		return fmt.Errorf("DisplayServicesSetBrightness: %d", int(rc))
	}
	return nil
}

// Relink re-resolves the display id after an override changed the identity macOS
// sees, and returns the new id. macOS re-enumerates the display under a new
// CoreGraphics id, so the id from before the override stops resolving.
func Relink(displayID uint32) (uint32, error) {
	var id C.uint32_t
	switch rc := C.ddc_relink(C.uint32_t(displayID), &id); rc {
	case 0:
		return uint32(id), nil
	case 1:
		return 0, ErrNotLinked
	case -3:
		return 0, ErrNoDisplay
	default:
		return 0, ErrTransport
	}
}

// ClearAllEDID drops the override on every panel, for when the display that
// carries one is not known.
func ClearAllEDID() error {
	if C.ddc_clear_edid(0) == 0 {
		return nil
	}
	return ErrNoDisplay
}

// ClearEDID drops the override.
func ClearEDID(displayID uint32) error {
	switch rc := C.ddc_clear_edid(C.uint32_t(displayID)); rc {
	case 0:
		return nil
	case -3:
		return ErrNoDisplay
	default:
		return fmt.Errorf("IOAVServiceSetVirtualEDIDMode: 0x%x", int32(rc))
	}
}

// SetReadWait sets the delay before a reply is read, in microseconds.
func SetReadWait(us uint) { C.ddc_read_wait_us = C.uint(us) }

// SetRetries sets how often a read is retried before it fails.
func SetRetries(n uint) { C.ddc_retries = C.uint(n) }

// Close releases the retained registry entries. The process usually just exits.
func Close() { C.ddc_close() }

// Refresh drops the cached services so the next call re-enumerates, which is
// needed after a display is replugged or the bus re-enumerates.
func Refresh() { C.ddc_close() }
