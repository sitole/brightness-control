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

// Apple vendor code, as patched into the EDID. When the display answers with it
// the override is already in place and only the mirror loop is needed.
const appleVendor = 0x0610

var (
	display  uint32
	value    uint16
	max      uint16
	last     float32
	haveLast bool
	profile  *[]byte
)

// applyEDID puts the profile back after the spoof was dropped by sleep, replug
// or reboot.
func applyEDID() error {
	if profile == nil {
		return nil
	}
	if vendor, _, _, err := ddc.Identity(display); err == nil && vendor == appleVendor {
		return nil
	}
	if err := ddc.SetEDID(display, *profile); err != nil {
		return err
	}
	fmt.Println("EDID reapplied")
	return nil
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
		cur, mx, err := ddc.Get(d.ID, ddc.Luminance)
		if err != nil {
			continue
		}
		if can, _, err := ddc.Brightness(d.ID); err != nil || !can {
			continue
		}
		display, value, max = d.ID, cur, mx
		fmt.Printf("%s (%s), luminance %d of %d\n", d.ProductName, d.ANSerial, value, max)
		return nil
	}
	return fmt.Errorf("no display with both DDC and a macOS brightness control: %w", ddc.ErrNoDisplay)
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
		if cur, _, err := ddc.Get(display, ddc.Luminance); err == nil {
			value = cur
		}
		haveLast = false
		return
	}
	value = target
	fmt.Printf("luminance %d\n", value)
}

func main() {
	edidPath := flag.String("edid", "", "EDID profile to keep applied")
	flag.Parse()

	if *edidPath != "" {
		raw, err := os.ReadFile(*edidPath)
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		image, err := edid.Parse(raw)
		if err != nil {
			fmt.Fprintf(os.Stderr, "%s: %v\n", *edidPath, err)
			os.Exit(1)
		}
		profile = &image
	}

	if err := resolve(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}

	// The spoof is dropped on sleep, replug and reboot, so the display can vanish
	// under us. Reapply and re-resolve instead of exiting.
	for {
		if err := applyEDID(); err != nil {
			fmt.Fprintf(os.Stderr, "edid: %v\n", err)
		}

		can, v, err := ddc.Brightness(display)
		if err != nil || !can {
			time.Sleep(time.Second)
			if err := resolve(); err == nil {
				haveLast = false
			}
			continue
		}
		if !haveLast || v != last {
			write(v)
		}
		time.Sleep(pollInterval)
	}
}
