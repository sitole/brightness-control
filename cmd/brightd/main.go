//go:build darwin

// brightd mirrors the brightness macOS holds for a display onto the panel over
// DDC/CI. macOS gets brightness controls from the spoofed EDID but has no way to
// send them, so the value is read back and written to the panel instead.
//
// Not every panel survives a spoof: an Apple identity brings Apple's link and
// timing overrides with it. The profiles built for one panel model are tried in
// order, and when none of them holds the spoof is dropped again and the panel is
// left native, so it keeps working without brightness instead of losing signal.
package main

import (
	"errors"
	"flag"
	"fmt"
	"math"
	"os"
	"os/signal"
	"syscall"
	"time"

	"ddcbright/ddc"
	"ddcbright/edid"
	"ddcbright/profiles"
)

// Reading the system value is a property read; 100 ms is fast enough to feel
// immediate and slow enough not to write the panel during every drag step.
const pollInterval = 100 * time.Millisecond

// How long to wait before looking for a display again, how long the panel gets to
// come back from an override, and how long a brightness control then gets to
// appear on it.
const idleInterval = time.Second
const linkAfter = 10 * time.Second
const giveUpAfter = 10 * time.Second

var (
	display  uint32
	panel    string
	value    uint16
	max      uint16
	last     float32
	haveLast bool

	// A profile given on the command line replaces the built-in ones.
	custom *profiles.Profile

	// Panels whose spoof did not survive, by their own identity.
	failed = map[string]bool{}
)

// pick finds a display to work on. A panel with a profile and no brightness
// control needs the most work, so it wins over one that already has a control
// and over one nothing is built for.
func pick() error {
	ddc.Refresh()

	displays, err := ddc.List()
	if err != nil {
		return err
	}

	var best *ddc.Display
	bestScore := 0
	for i, d := range displays {
		if !d.Readable {
			continue
		}
		live, err := ddc.EDID(d.ID)
		if err != nil {
			continue
		}
		vendor, product := edid.Identity(live)

		score := 1
		if list, err := tries(vendor, product); err == nil && len(list) > 0 {
			score += 4
		}
		if controls(d.ID) {
			score += 2
		}
		if score > bestScore {
			best, bestScore = &displays[i], score
		}
	}
	if best == nil {
		return ddc.ErrNoDisplay
	}
	return use(*best)
}

// keyOf names a display by data that survives an override: the name and serial
// macOS reports stay the panel's own.
func keyOf(d ddc.Display) (string, uint16, uint16, error) {
	live, err := ddc.EDID(d.ID)
	if err != nil {
		return "", 0, 0, err
	}
	vendor, product := edid.Identity(live)
	serial := uint32(live[12]) | uint32(live[13])<<8 | uint32(live[14])<<16 | uint32(live[15])<<24
	return fmt.Sprintf("%s:%08x", d.ProductName, serial), vendor, product, nil
}

func use(d ddc.Display) error {
	key, vendor, product, err := keyOf(d)
	if err != nil {
		return err
	}
	display, panel, haveLast = d.ID, key, false
	fmt.Printf("%s (%s) %04x:%04x\n", d.ProductName, d.ANSerial, vendor, product)
	return nil
}

// resolve finds the panel again after macOS gave it a fresh registry entry.
func resolve() bool {
	ddc.Refresh()

	displays, err := ddc.List()
	if err != nil {
		return false
	}
	for _, d := range displays {
		if !d.Readable {
			continue
		}
		if key, _, _, err := keyOf(d); err == nil && key == panel {
			display = d.ID
			return true
		}
	}
	return false
}

func controls(id uint32) bool {
	can, _, err := ddc.Brightness(id)
	return err == nil && can
}

// load reads a profile given on the command line.
func load(path string) error {
	raw, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	image, native, full, err := edid.Parse(raw)
	if err != nil {
		return fmt.Errorf("%s: %w", path, err)
	}
	vendor, product := edid.Identity(image)
	custom = &profiles.Profile{
		File:   path,
		Native: native,
		Target: edid.Panel{Vendor: vendor, Product: product},
		Image:  image,
		Full:   full,
	}
	return nil
}

// tries returns the profiles worth applying to the panel in hand.
func tries(vendor, product uint16) ([]profiles.Profile, error) {
	if custom != nil {
		if len(custom.Native) > 0 && !custom.Native.Matches(vendor, product) {
			return nil, nil
		}
		return []profiles.Profile{*custom}, nil
	}
	return profiles.For(vendor, product)
}

// relink waits for macOS to publish the display again after an override changed
// its identity, and points the display id at it. The id from before the override
// stops resolving, so this has to happen before the panel is used again.
func relink() bool {
	deadline := time.Now().Add(linkAfter)
	for time.Now().Before(deadline) {
		id, err := ddc.Relink(display)
		switch {
		case err == nil:
			display = id
			fmt.Printf("re-linked as display %d\n", id)
			return true
		case errors.Is(err, ddc.ErrNoDisplay):
			// The panel got a fresh registry entry, so the old slot is gone.
			if resolve() {
				fmt.Printf("panel found again as display %d\n", display)
				return true
			}
			return false
		}
		time.Sleep(idleInterval)
	}
	return false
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
			fmt.Fprintf(os.Stderr, "brightness control but no DDC reply: %v\n", err)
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

// drop removes the override and reloads the panel's own EDID. Removing the
// override changes the identity back, so the display is followed again.
func drop() ([]byte, uint16, uint16, error) {
	if err := ddc.ClearEDID(display); err != nil {
		fmt.Fprintf(os.Stderr, "edid clear: %v\n", err)
	}
	time.Sleep(idleInterval)
	if !relink() {
		return nil, 0, 0, ddc.ErrNoDisplay
	}
	return read()
}

// read loads the EDID the panel answers with right now.
func read() ([]byte, uint16, uint16, error) {
	live, err := ddc.EDID(display)
	if err != nil {
		return nil, 0, 0, err
	}
	vendor, product := edid.Identity(live)
	return live, vendor, product, nil
}

// apply presents the panel with the profile. A full profile brings its own
// timings; otherwise only the identity is patched in and the panel keeps its own
// timings, name and serial.
func apply(live []byte, p profiles.Profile) error {
	if vendor, product := edid.Identity(live); vendor == p.Target.Vendor && product == p.Target.Product {
		return nil
	}
	if p.Full {
		return ddc.SetEDID(display, p.Image)
	}
	patched, err := edid.Patch(live, p.Target.Vendor, p.Target.Product)
	if err != nil {
		return err
	}
	return ddc.SetEDID(display, patched)
}

// prepare gets the display ready to be mirrored onto and reports whether it has
// a brightness control.
func prepare() bool {
	if failed[panel] {
		return false
	}

	live, vendor, product, err := read()
	if err != nil {
		fmt.Fprintf(os.Stderr, "edid read: %v\n", err)
		return false
	}

	// Already spoofed, for example after a daemon restart, but macOS did not take
	// it. Drop the override and treat the panel as native.
	if vendor == 0x0610 {
		if settle() {
			return true
		}
		fmt.Fprintln(os.Stderr, "spoof present but not taken, dropping it")
		live, vendor, product, err = drop()
		if err != nil {
			fmt.Fprintf(os.Stderr, "edid read: %v\n", err)
			return false
		}
	}

	candidates, err := tries(vendor, product)
	if err != nil {
		fmt.Fprintf(os.Stderr, "profiles: %v\n", err)
	}
	if len(candidates) == 0 {
		fmt.Fprintf(os.Stderr, "no profile for %04x:%04x, leaving the panel alone\n", vendor, product)
		failed[panel] = true
		return settle()
	}

	for _, p := range candidates {
		if err := apply(live, p); err != nil {
			fmt.Fprintf(os.Stderr, "%s: %v\n", p.File, err)
			live, vendor, product, err = drop()
			if err != nil {
				fmt.Fprintf(os.Stderr, "edid read: %v\n", err)
				return false
			}
			continue
		}
		fmt.Printf("applied %s\n", p.File)
		if relink() && settle() {
			return true
		}
		fmt.Fprintf(os.Stderr, "%s did not take, dropping it\n", p.File)
		live, vendor, product, err = drop()
		if err != nil {
			fmt.Fprintf(os.Stderr, "edid read: %v\n", err)
			return false
		}
	}

	fmt.Fprintln(os.Stderr, "no spoof survived, leaving the panel native")
	failed[panel] = true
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

func main() {
	profilePath := flag.String("edid", "", "EDID profile to use instead of the built-in ones")
	flag.Parse()

	if *profilePath != "" {
		if err := load(*profilePath); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
	}

	// The override outlives the process, so say how to drop it.
	stop := make(chan os.Signal, 1)
	signal.Notify(stop, os.Interrupt, syscall.SIGTERM)
	go func() {
		<-stop
		fmt.Fprintln(os.Stderr, "\nstopped, the override stays; ./ddcbright edid-clear drops it")
		os.Exit(0)
	}()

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
