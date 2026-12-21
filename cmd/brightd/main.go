//go:build darwin

// brightd turns the brightness keys into DDC/CI writes on the built-in display's
// behalf. It swallows only the keys it handles, so nothing else sees them.
package main

import (
	"fmt"
	"os"
	"runtime"
	"sync/atomic"
	"time"

	"ddcbright/ddc"
	"ddcbright/keytap"
)

// Pseudo-keycodes macOS uses for the media brightness keys.
const (
	keyUp   = 144
	keyDown = 145
)

// NX key types, in case a press ever arrives as a media event instead.
const (
	nxBrightnessUp   = 2
	nxBrightnessDown = 3
)

// DDC writes are slow and a held key repeats, so writes are coalesced to at
// most one per interval and the intermediate steps are merged.
const writeInterval = 150 * time.Millisecond

// The keys fire a press per step, so one step per press is what a user expects.
const step = 5

var (
	pending int32
	wake    = make(chan struct{}, 1)
	display uint32
	value   uint16
	max     uint16
)

func enqueue(delta int) {
	atomic.AddInt32(&pending, int32(delta))
	select {
	case wake <- struct{}{}:
	default:
	}
}

func clamp(v int) uint16 {
	if v < 0 {
		return 0
	}
	if uint16(v) > max {
		return max
	}
	return uint16(v)
}

func apply(delta int) {
	next := clamp(int(value) + delta)
	if next == value {
		return
	}
	if err := ddc.Set(display, ddc.Luminance, next); err != nil {
		fmt.Fprintf(os.Stderr, "write failed: %v\n", err)
		if cur, _, err := ddc.Get(display, ddc.Luminance); err == nil {
			value = cur
		}
		return
	}
	value = next
	fmt.Printf("luminance %d\n", value)
}

func worker() {
	for range wake {
		time.Sleep(writeInterval)
		delta := int(atomic.SwapInt32(&pending, 0))
		if delta != 0 {
			apply(delta)
		}
	}
}

func resolve() error {
	displays, err := ddc.List()
	if err != nil {
		return err
	}
	for _, d := range displays {
		if !d.Readable {
			continue
		}
		display = d.ID
		cur, mx, err := ddc.Get(display, ddc.Luminance)
		if err != nil {
			return fmt.Errorf("%s does not answer luminance: %w", d.ProductName, err)
		}
		value, max = cur, mx
		fmt.Printf("%s (%s), luminance %d of %d\n", d.ProductName, d.ANSerial, value, max)
		return nil
	}
	return ddc.ErrNoDisplay
}

func main() {
	runtime.LockOSThread()

	if err := resolve(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}

	if err := keytap.Start(func(e keytap.Event) bool {
		if !e.Down {
			return false
		}
		if e.Kind == keytap.SysDefined {
			switch e.Code {
			case nxBrightnessUp:
				enqueue(step)
				return true
			case nxBrightnessDown:
				enqueue(-step)
				return true
			}
			return false
		}
		switch e.Code {
		case keyUp:
			enqueue(step)
			return true
		case keyDown:
			enqueue(-step)
			return true
		}
		return false
	}); err != nil {
		fmt.Fprintf(os.Stderr, "%v, needs the accessibility grant\n", err)
		os.Exit(1)
	}

	go worker()
	fmt.Println("brightd ready, ctrl-c to stop")
	keytap.Spin()
}
