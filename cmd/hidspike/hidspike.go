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
	rc := C.spike_start()
	switch rc {
	case 0:
	case 2:
		return fmt.Errorf("IOHIDUserDeviceCreate refused the device (entitlement or property problem)")
	default:
		return fmt.Errorf("spike_start failed: %d", int(rc))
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
