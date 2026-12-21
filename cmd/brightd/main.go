//go:build darwin

// brightd mirrors the brightness macOS holds for a display onto the panel over
// DDC/CI. macOS gets brightness controls from the spoofed EDID but has no way to
// send them, so the value is read back and written to the panel instead.
//
// Not every panel survives the spoof: the Apple identity brings Apple's own link
// and timing overrides with it. When the display does not come back with a
// brightness control, the spoof is dropped again and the panel is left native,
// so it keeps working without brightness instead of losing signal.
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

// How long to wait before looking for a display again, and before giving up on
// one that does not come back from a spoof.
const idleInterval = time.Second
const giveUpAfter = 6 * time.Second

var (
	display  uint32
	serial   string
	value    uint16
	max      uint16
	last     float32
	haveLast bool

	// Target identity from the profile. The image is rebuilt from the panel on
	// every apply, so a different unit of the model keeps its own serial.
	profile   *[]byte
	targetVnd uint16
	targetPrd uint16

	// Panels whose spoof did not survive, by their own serial.
	failed = map[string]bool{}
)

// pick finds a display to work on, preferring one macOS already controls.
func pick() error {
	ddc.Refresh()

	displays, err := ddc.List()
	if err != nil {
		return err
	}

	for _, d := range displays {
		if d.Readable && controls(d.ID) {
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
	display, serial, haveLast = d.ID, d.ANSerial, false
	fmt.Printf("%s (%s)\n", d.ProductName, d.ANSerial)
}

func controls(id uint32) bool {
	can, _, err := ddc.Brightness(id)
	return err == nil && can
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
	fmt.Println("EDID applied")
	return nil
}

// settle waits for the display to answer with a brightness control and loads the
// luminance range once it does.
func settle() bool {
	deadline := time.Now().Add(giveUpAfter)
	for time.Now().Before(deadline) {
		if !controls(display) {
			time.Sleep(idleInterval)
			continue
		}
		cur, mx, err := ddc.Get(display, ddc.Luminance)
		if err != nil {
			time.Sleep(idleInterval)
			continue
		}
		value, max = cur, mx
		fmt.Printf("luminance %d of %d\n", value, max)

		// Start from the brightness macOS already holds, so the panel matches the
		// slider instead of keeping whatever it had.
		if _, v, err := ddc.Brightness(display); err == nil {
			last, haveLast = v, true
			write(v)
		}
		return true
	}
	return false
}

// prepare gets the display ready to be mirrored onto, applying the profile when
// there is one and reporting whether a brightness control exists at all.
func prepare() bool {
	if profile == nil || failed[serial] {
		return settle()
	}
	if err := applyEDID(); err != nil {
		fmt.Fprintf(os.Stderr, "edid: %v\n", err)
		return false
	}
	if settle() {
		return true
	}

	fmt.Fprintln(os.Stderr, "spoof did not take, leaving the panel native")
	failed[serial] = true
	if err := ddc.ClearEDID(display); err != nil {
		fmt.Fprintf(os.Stderr, "edid clear: %v\n", err)
	}
	return settle()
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
		return
	}
	value = target
	fmt.Printf("luminance %d\n", value)
}

func mirror() {
	for {
		can, v, err := ddc.Brightness(display)
		if err != nil || !can {
			return
		}
		if !haveLast || v != last {
			write(v)
		}
		time.Sleep(pollInterval)
	}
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

		if prepare() {
			mirror()
		} else {
			// Nothing to mirror. The panel itself still works, so keep the
			// daemon idle rather than hammering the bus.
			fmt.Fprintln(os.Stderr, "no brightness control, waiting")
			time.Sleep(30 * time.Second)
		}
		display = 0
	}
}
