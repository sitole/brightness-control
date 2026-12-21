package main

import (
	"fmt"
	"os"
	"runtime"

	"ddcbright/cmd/hidspike"
)

func main() {
	runtime.LockOSThread()

	fmt.Println("publishing virtual HID brightness device, ctrl-c to stop")
	if err := hidspike.Run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
