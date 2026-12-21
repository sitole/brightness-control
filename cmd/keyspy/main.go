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
	"time"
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
		fmt.Fprintln(os.Stderr, "not trusted by this signature")
		fmt.Fprintln(os.Stderr, "System Settings -> Privacy & Security -> System & App Protection Override")
		fmt.Fprintln(os.Stderr, "switch keyspy on, waiting 60s")
		C.tap_trusted(1)
		for i := 0; ; i++ {
			time.Sleep(time.Second)
			if C.tap_trusted(0) == 0 {
				fmt.Fprintln(os.Stderr, "granted")
				break
			}
			if i >= 59 {
				fmt.Fprintln(os.Stderr, "still not granted, trying the tap anyway")
				break
			}
			if i%10 == 9 {
				fmt.Fprintf(os.Stderr, "%ds\n", 60-i-1)
			}
		}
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
