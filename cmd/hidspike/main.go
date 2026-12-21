package main

import (
	"fmt"
	"os"
	"runtime"
)

func main() {
	runtime.LockOSThread()

	fmt.Println("publishing virtual HID brightness device, ctrl-c to stop")
	if err := runSpike(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
