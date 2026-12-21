package main

import (
	"fmt"
	"os"
	"strconv"
	"strings"

	"ddcbright/ddc"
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
