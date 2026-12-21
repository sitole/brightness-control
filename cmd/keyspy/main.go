//go:build darwin

// Passive brightness-key spy: prints what the system actually delivers for
// F1/F2 bare, with Control, and in clamshell.
package main

/*
#cgo LDFLAGS: -framework Cocoa -framework ApplicationServices
#include "tap.h"
*/
import "C"

import (
	"fmt"
	"os"
	"runtime"
	"strconv"
)

func main() {
	seconds := 20
	if len(os.Args) > 1 {
		if n, err := strconv.Atoi(os.Args[1]); err == nil && n > 0 {
			seconds = n
		}
	}

	runtime.LockOSThread()

	if C.tap_trusted(0) != 0 {
		fmt.Fprintln(os.Stderr, "not trusted: granting now, then run this again")
		C.tap_trusted(1)
		os.Exit(1)
	}

	fmt.Printf("listening %ds, press keys now\n", seconds)
	if rc := C.tap_run(C.int(seconds)); rc != 0 {
		fmt.Fprintln(os.Stderr, "CGEventTapCreate failed: no permission for this binary")
		os.Exit(1)
	}

	count := int(C.tap_count())
	fmt.Printf("%d events seen\n", count)
	if count == 0 {
		os.Exit(2)
	}
}
