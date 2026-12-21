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
	"unsafe"
)

var (
	ErrNoDisplay    = errors.New("no such display")
	ErrUnsupported  = errors.New("display does not support this control")
	ErrTransport    = errors.New("ddc communication failure")
	ErrNoValidReply = errors.New("no valid reply")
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

// SetReadWait sets the delay before a reply is read, in microseconds.
func SetReadWait(us uint) { C.ddc_read_wait_us = C.uint(us) }

// SetRetries sets how often a read is retried before it fails.
func SetRetries(n uint) { C.ddc_retries = C.uint(n) }

// Close releases the retained registry entries. The process usually just exits.
func Close() { C.ddc_close() }
