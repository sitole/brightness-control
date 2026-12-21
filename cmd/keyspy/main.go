//go:build darwin

// Passive brightness-key spy: prints what the system actually delivers for
// F1/F2 bare, with Control, and in clamshell.
package main

import (
	"fmt"
	"os"
	"runtime"
	"strconv"
	"time"

	"ddcbright/keytap"
)

func main() {
	seconds := 20
	if len(os.Args) > 1 {
		if n, err := strconv.Atoi(os.Args[1]); err == nil && n > 0 {
			seconds = n
		}
	}

	runtime.LockOSThread()

	if !keytap.Trusted(false) {
		fmt.Fprintln(os.Stderr, "not trusted by this signature")
		fmt.Fprintln(os.Stderr, "System Settings -> Privacy & Security -> System & App Protection Override")
		fmt.Fprintln(os.Stderr, "switch keyspy on, waiting 60s")
		keytap.Trusted(true)
		for i := 0; ; i++ {
			time.Sleep(time.Second)
			if keytap.Trusted(false) {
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

	seen := 0
	if err := keytap.Start(func(e keytap.Event) bool {
		seen++
		if e.Kind == keytap.SysDefined {
			state := "up"
			if e.Down {
				state = "down"
			}
			fmt.Printf("sysdefined key=%d %s\n", e.Code, state)
			return false
		}
		if e.Down {
			fmt.Printf("keydown keycode=%d flags=0x%x\n", e.Code, e.Flags)
		}
		return false
	}); err != nil {
		fmt.Fprintln(os.Stderr, "CGEventTapCreate failed: still no permission for this binary")
		os.Exit(1)
	}

	fmt.Printf("listening %ds, press keys now\n", seconds)
	time.AfterFunc(time.Duration(seconds)*time.Second, keytap.Stop)
	keytap.Spin()

	fmt.Printf("%d events seen\n", seen)
	if seen == 0 {
		os.Exit(2)
	}
}
