package main

import (
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"

	"ddcbright/ddc"
	"ddcbright/edid"
	"ddcbright/profiles"
)

var controls = map[string]uint8{
	"luminance": ddc.Luminance, "l": ddc.Luminance,
	"contrast": ddc.Contrast, "c": ddc.Contrast,
	"volume": ddc.Volume, "v": ddc.Volume,
}

func usage() {
	fmt.Fprintf(os.Stderr, `usage: ddcbright [options] <command> [control] [value]

commands:
  list                          list external displays that answer DDC/CI
  get <control>                 print the current value of a control
  max <control>                 print the maximum of a control
  set <control> <value>         write a control
  chg <control> <delta>         add delta to the current value, clamped
  edid                          print the raw EDID as hex
  profiles                      list the built-in profiles
  edid-set <profile|file>       present the panel with that profile
  edid-clear                    drop every override and re-read the panels
  identity                      print what macOS vs the panel reports
  bright                        what macOS thinks the brightness is
  bright-set <0..1>             write brightness through the system path

controls: luminance, contrast, volume

options:
  -d <display id>               select a display (default: the first one)
  --read-wait <ms>              wait before reading a reply (default 50)
`)
}

func main() {
	displayFlag := uint32(0)
	readWait := uint(50)
	args := os.Args[1:]

	for len(args) > 0 {
		switch {
		case args[0] == "-d" && len(args) > 1:
			id, err := strconv.ParseUint(args[1], 10, 32)
			must(err)
			displayFlag = uint32(id)
			args = args[2:]
		case args[0] == "--read-wait" && len(args) > 1:
			ms, err := strconv.ParseUint(args[1], 10, 32)
			must(err)
			readWait = uint(ms * 1000)
			args = args[2:]
		default:
			goto parsed
		}
	}
parsed:

	if len(args) == 0 {
		usage()
		os.Exit(2)
	}
	ddc.SetReadWait(readWait)

	command := args[0]
	switch command {
	case "list":
		list()
		return
	case "edid":
		dumpEDID(displayFlag)
		return
	case "profiles":
		showProfiles()
		return
	case "edid-set":
		applyEDID(displayFlag, args)
		return
	case "edid-clear":
		clearEDID(displayFlag)
		return
	case "identity":
		showIdentity(displayFlag)
		return
	case "bright":
		showBrightness(displayFlag)
		return
	case "bright-set":
		setBrightness(displayFlag, args)
		return
	}

	control, ok := controls[argValue(args, 1)]
	if len(args) > 1 && !ok {
		fail("unknown control %q", args[1])
	}

	switch command {
	case "list":
		list()
	case "get", "max", "set", "chg":
		if !ok {
			usage()
			os.Exit(2)
		}
		run(command, displayFlag, control, args)
	default:
		usage()
		os.Exit(2)
	}
}

func run(command string, displayID uint32, control uint8, args []string) {
	cur, max, err := ddc.Get(displayID, control)
	must(err)

	switch command {
	case "get":
		fmt.Println(cur)
	case "max":
		fmt.Println(max)
	case "set":
		value := clamp(parseValue(args, 2), max)
		must(ddc.Set(displayID, control, value))
		fmt.Printf("Writing %d\n", value)
	case "chg":
		value := clamp(maxInt(0, int(cur)+parseValue(args, 2)), max)
		must(ddc.Set(displayID, control, value))
		fmt.Printf("Writing %d\n", value)
	}
}

func dumpEDID(displayID uint32) {
	image, err := ddc.EDID(displayID)
	must(err)
	if len(image)%128 != 0 || len(image) > 1024 {
		fail("unexpected EDID length %d", len(image))
	}
	fmt.Fprintf(os.Stderr, "%d bytes, %d blocks\n", len(image), len(image)/128)
	for i := 0; i < len(image); i += 16 {
		fmt.Printf("% x\n", image[i:i+16])
	}
}

// findProfile resolves a built-in profile name or a profile file.
func findProfile(arg string) (profiles.Profile, error) {
	all, err := profiles.All()
	if err != nil {
		return profiles.Profile{}, err
	}
	for _, p := range all {
		if p.File == arg || p.File == arg+".txt" {
			return p, nil
		}
	}

	raw, err := os.ReadFile(arg)
	if err != nil {
		return profiles.Profile{}, err
	}
	image, native, full, err := edid.Parse(raw)
	if err != nil {
		return profiles.Profile{}, fmt.Errorf("%s: %w", arg, err)
	}
	vendor, product := edid.Identity(image)
	return profiles.Profile{
		File:   arg,
		Native: native,
		Target: edid.Panel{Vendor: vendor, Product: product},
		Image:  image,
		Full:   full,
	}, nil
}

// panelFor finds the display a profile is built for, so the display does not
// have to be named.
func panelFor(native edid.PanelSet) (uint32, error) {
	displays, err := ddc.List()
	if err != nil {
		return 0, err
	}
	// A spoofed panel answers with the Apple identity and hides its own, so it is
	// only usable as a fallback.
	var spoofed uint32
	for _, d := range displays {
		if !d.Readable {
			continue
		}
		live, err := ddc.EDID(d.ID)
		if err != nil {
			continue
		}
		vendor, product := edid.Identity(live)
		if len(native) == 0 || native.Matches(vendor, product) {
			return d.ID, nil
		}
		if vendor == 0x0610 && spoofed == 0 {
			spoofed = d.ID
		}
	}
	if spoofed != 0 {
		return spoofed, nil
	}
	return 0, ddc.ErrNoDisplay
}

// applyEDID presents the panel with the profile. A partial profile only patches
// the identity in, so the panel keeps its timings, name and serial.
func applyEDID(displayID uint32, args []string) {
	if len(args) < 2 {
		fail("usage: edid-set <profile|file>")
	}

	profile, err := findProfile(args[1])
	if err != nil {
		fail("%v", err)
	}

	if displayID == 0 {
		displayID, err = panelFor(profile.Native)
		if err != nil {
			fail("no display for %s: %v", profile.File, err)
		}
	}

	live, err := ddc.EDID(displayID)
	must(err)

	// An applied spoof shadows the panel's own EDID, so drop it before the
	// profile can be checked against the panel.
	if vendor, _ := edid.Identity(live); vendor == 0x0610 {
		must(ddc.ClearEDID(displayID))
		time.Sleep(300 * time.Millisecond)
		live, err = ddc.EDID(displayID)
		must(err)
	}

	if vendor, product := edid.Identity(live); len(profile.Native) > 0 &&
		!profile.Native.Matches(vendor, product) {
		fail("%s is not built for this panel (%04x:%04x)", profile.File, vendor, product)
	}

	image := profile.Image
	if !profile.Full {
		image, err = edid.Patch(live, profile.Target.Vendor, profile.Target.Product)
		must(err)
	}

	if err := ddc.SetEDID(displayID, image); errors.Is(err, ddc.ErrNotApplied) {
		fmt.Println("applied, but macOS still answers with the panel EDID")
	} else {
		must(err)
		fmt.Printf("applied %s (%04x:%04x)\n", profile.File, profile.Target.Vendor, profile.Target.Product)
	}
}

// clearEDID drops the override, on every panel unless one is named.
func clearEDID(displayID uint32) {
	if displayID != 0 {
		must(ddc.ClearEDID(displayID))
		fmt.Println("override cleared")
		return
	}
	must(ddc.ClearAllEDID())
	fmt.Println("every override cleared")
}

// showProfiles lists the built-in profiles and the panel each one belongs to.
func showProfiles() {
	all, err := profiles.All()
	must(err)
	for _, p := range all {
		fmt.Printf("%-26s -> %04x:%04x  for", p.File, p.Target.Vendor, p.Target.Product)
		for _, n := range p.Native {
			fmt.Printf(" %04x:%04x", n.Vendor, n.Product)
		}
		fmt.Println()
	}
}

// showIdentity prints what macOS reports next to what the panel itself answers,
// so a spoofed EDID can be told apart from a dropped one.
func showIdentity(displayID uint32) {
	vendor, model, serial, err := ddc.Identity(displayID)
	if err != nil {
		fail("display %d: %v", displayID, err)
	}

	physical, err := ddc.EDID(displayID)
	if err != nil {
		fail("display %d: %v", displayID, err)
	}

	fmt.Printf("macOS    vendor 0x%04x product 0x%04x serial 0x%08x\n", vendor, model, serial)
	fmt.Printf("DCP      vendor 0x%04x product 0x%04x serial 0x%08x\n",
		uint16(physical[8])<<8|uint16(physical[9]),
		uint16(physical[10])|uint16(physical[11])<<8,
		uint32(physical[12])|uint32(physical[13])<<8|uint32(physical[14])<<16|uint32(physical[15])<<24)
	if vendor == 0x10ac {
		fmt.Println("macOS has not taken the override")
	}
}

func showBrightness(displayID uint32) {
	can, value, err := ddc.Brightness(displayID)
	must(err)
	fmt.Printf("macOS can change brightness: %v\n", can)
	if can {
		fmt.Printf("macOS brightness: %.3f\n", value)
	}
	fmt.Printf("luminance: ")
	run("get", displayID, ddc.Luminance, nil)
}

func setBrightness(displayID uint32, args []string) {
	if len(args) < 2 {
		fail("usage: bright-set <0..1>")
	}
	v, err := strconv.ParseFloat(args[1], 32)
	if err != nil || v < 0 || v > 1 {
		fail("brightness must be 0 to 1")
	}
	must(ddc.SetBrightness(displayID, float32(v)))
	fmt.Printf("macOS brightness %.3f\n", v)
}

func list() {
	displays, err := ddc.List()
	must(err)
	if len(displays) == 0 {
		fmt.Println("no external displays found")
		return
	}
	for _, d := range displays {
		fmt.Printf("[%d] %s (%s)\n", d.ID, orUnknown(d.ProductName), orUnknown(d.ANSerial))
		if !d.Readable {
			fmt.Println(" - EDID unreadable, DDC may not work")
			continue
		}
		if d.ID == 0 {
			fmt.Println(" - not driven by macOS")
			continue
		}
		cur, _, err := ddc.Get(d.ID, ddc.Luminance)
		if err != nil {
			fmt.Printf(" - luminance: %v\n", err)
			continue
		}
		fmt.Printf(" - luminance: %d\n", cur)
	}
}

func argValue(args []string, i int) string {
	if i >= len(args) {
		return ""
	}
	return args[i]
}

func parseValue(args []string, i int) int {
	if i >= len(args) {
		fail("missing value")
	}
	value, err := strconv.Atoi(strings.TrimSpace(args[i]))
	if err != nil {
		fail("bad value %q", args[i])
	}
	return value
}

func clamp(value int, max uint16) uint16 {
	if value < 0 {
		return 0
	}
	if uint16(value) > max {
		return max
	}
	return uint16(value)
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}

func orUnknown(s string) string {
	if s == "" {
		return "unknown"
	}
	return s
}

func must(err error) {
	if err != nil {
		fail("%v", err)
	}
}

func fail(format string, args ...any) {
	fmt.Fprintf(os.Stderr, format+"\n", args...)
	os.Exit(1)
}
