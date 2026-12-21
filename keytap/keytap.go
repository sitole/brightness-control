//go:build darwin

// Package keytap is a session event tap for brightness keys.
package keytap

/*
#cgo LDFLAGS: -framework Cocoa -framework ApplicationServices
#include "tap.h"
*/
import "C"

import "errors"

// Kind separates the two shapes a brightness press can arrive in.
type Kind int

const (
	// SysDefined is a media key: Code is an NX_KEYTYPE_* value.
	SysDefined Kind = 0
	// Key is a normal keystroke: Code is a keycode, Flags the modifiers.
	Key Kind = 1
)

// Event is one press or release.
type Event struct {
	Kind  Kind
	Code  uint16
	Down  bool
	Flags uint32
}

// Handler decides per event whether to swallow it.
type Handler func(Event) bool

var handler Handler

//export goKeyEvent
func goKeyEvent(kind, code C.uint32_t, down C.int32_t, flags C.uint32_t) C.int {
	if handler == nil {
		return 0
	}
	if handler(Event{Kind: Kind(kind), Code: uint16(code), Down: down != 0, Flags: uint32(flags)}) {
		return 1
	}
	return 0
}

// Trusted reports whether this signature may create a tap. With prompt set,
// macOS opens the pane holding the switch.
func Trusted(prompt bool) bool {
	p := C.int(0)
	if prompt {
		p = 1
	}
	return C.tap_trusted(p) == 0
}

// Start installs the tap. The caller must run a CFRunLoop afterwards.
func Start(h Handler) error {
	handler = h
	if C.tap_run() != 0 {
		return errors.New("CGEventTapCreate refused")
	}
	return nil
}

// Stop disables the tap and leaves the run loop.
func Stop() {
	C.tap_stop()
	handler = nil
}

// Spin runs the tap on the calling thread until Stop. Lock the goroutine to its
// thread first.
func Spin() {
	C.tap_spin()
}
