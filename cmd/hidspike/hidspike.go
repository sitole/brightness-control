//go:build darwin

// A virtual HID brightness device: publish it, then log every report macOS
// sends to it.
package main

/*
#cgo LDFLAGS: -framework IOKit -framework CoreFoundation
#include <stdlib.h>
#include "spike.h"
*/
import "C"

import (
	"fmt"
	"unsafe"
)

func runSpike() error {
	if rc := C.spike_start(); rc != 0 {
		return fmt.Errorf("IOHIDUserDeviceCreate failed: 0x%x", int32(rc))
	}
	C.spike_run()
	return nil
}

//export goSetReport
func goSetReport(reportID C.uint32_t, data unsafe.Pointer, length C.int32_t) {
	bytes := unsafe.Slice((*byte)(data), int(length))
	fmt.Printf("set report id=%d len=%d data=% x\n", uint32(reportID), int(length), bytes)
}

//export goGetReport
func goGetReport(reportID C.uint32_t, data unsafe.Pointer, length C.int32_t) {
	fmt.Printf("get report id=%d len=%d\n", uint32(reportID), int(length))
}
