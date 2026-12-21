//go:build darwin

// brightd mirrors the brightness macOS holds for a display onto the panel over
// DDC/CI. macOS gets brightness controls from the spoofed EDID but has no way to
// send them, so the value is read back and written to the panel instead.
package main

import (
	"flag"
	"fmt"
	"math"
	"os"
	"time"

	"ddcbright/ddc"
	"ddcbright/edid"
)

// Reading the system value is a property read; 100 ms is fast enough to feel
// immediate and slow enough not to write the panel during every drag step.
const pollInterval = 100 * time.Millisecond

// How long to wait before looking for a display again, and before deciding that
// the current one is never going to get a brightness control.
const idleInterval = time.Second
const giveUpAfter = 10 * time.Second

var (
	display  uint32
	value    uint16
	max      uint16
	last     float32
	haveLast bool

	// Target identity from the profile. The image is rebuilt from the panel on
	// every apply, so a different unit of the model keeps its own serial.
	profile   *[]byte
	targetVnd uint16
	targetPrd uint16
)

// pick finds a display to work on, preferring one macOS already controls.
func pick() error {
	ddc.Refresh()

	displays, err := ddc.List()
	if err != nil {
		return err
	}

	for _, d := range displays {
		if !d.Readable {
			continue
		}
		if can, _, err := ddc.Brightness(d.ID); err == nil && can {
			use(d)
			return nil
		}
	}
	for _, d := range displays {
		if d.Readable {
			use(d)
			return nil
		}
	}
	return ddc.ErrNoDisplay
}

func use(d ddc.Display) {
	display, value, max, haveLast = d.ID, 0, 0, false
	fmt.Printf("%s (%s)\n", d.ProductName, d.ANSerial)
}

// applyEDID puts the spoof back after it was dropped by sleep, replug or reboot.
func applyEDID() error {
	if profile == nil {
		return nil
	}

	live, err := ddc.EDID(display)
	if err != nil {
		return err
	}
	if vendor, _ := edid.Identity(live); vendor == targetVnd {
		return nil
	}

	patched, err := edid.Patch(live, targetVnd, targetPrd)
	if err != nil {
		return err
	}
	if err := ddc.SetEDID(display, patched); err != nil {
		return err
	}
	fmt.Println("EDID reapplied")
	return nil
}

func ranges() error {
	cur, mx, err := ddc.Get(display, ddc.Luminance)
	if err != nil {
		return err
	}
	value, max = cur, mx
	fmt.Printf("luminance %d of %d\n", value, max)
	return nil
}

func write(v float32) {
	last, haveLast = v, true
	target := uint16(math.Round(float64(v) * float64(max)))
	if target > max {
		target = max
	}
	if target == value {
		return
	}
	if err := ddc.Set(display, ddc.Luminance, target); err != nil {
		fmt.Fprintf(os.Stderr, "write failed: %v\n", err)
		haveLast = false
		_ = ranges()
		return
	}
	value = target
	fmt.Printf("luminance %d\n", value)
}

func load(path string) error {
	raw, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	image, err := edid.Parse(raw)
	if err != nil {
		return fmt.Errorf("%s: %w", path, err)
	}
	vendor, product := edid.Identity(image)
	profile, targetVnd, targetPrd = &image, vendor, product
	return nil
}

func main() {
	profilePath := flag.String("edid", "", "EDID profile whose identity is kept applied")
	flag.Parse()

	if *profilePath != "" {
		if err := load(*profilePath); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
	}

	for {
		if display == 0 {
			if err := pick(); err != nil {
				time.Sleep(idleInterval)
				continue
			}
		}

		// A display that answers DDC but has no brightness control is one the
		// spoof has not reached yet, so apply it before giving up.
		waiting := time.Now()
		for {
			if err := applyEDID(); err != nil {
				fmt.Fprintf(os.Stderr, "edid: %v\n", err)
			}
			can, v, err := ddc.Brightness(display)
			if err == nil && can {
				if ranges() != nil {
					display = 0
					break
				}
				haveLast = false
				write(v)
				break
			}
			if time.Since(waiting) > giveUpAfter || err == ddc.ErrNoDisplay {
				fmt.Fprintln(os.Stderr, "no brightness control appeared, retrying")
				display = 0
				break
			}
			time.Sleep(idleInterval)
		}

		for display != 0 {
			can, v, err := ddc.Brightness(display)
			if err != nil || !can {
				break
			}
			if !haveLast || v != last {
				write(v)
			}
			time.Sleep(pollInterval)
		}
	}
}
