// Virtual HID brightness device, shaped like the one an Apple XDR display
// publishes: Monitor page 0x80 / Monitor Control, with a VESA VCP 0x82
// Brightness feature field to set and an input field to report.
#include <CoreFoundation/CoreFoundation.h>
#include <IOKit/hid/IOHIDLib.h>
#include <IOKit/hid/IOHIDKeys.h>
#include <IOKit/IOKitLib.h>
#include <dlfcn.h>
#include <string.h>
#include <unistd.h>

#include "spike.h"

#define HAS_IOHIDUSERDEVICE 1
typedef struct __IOHIDUserDevice *IOHIDUserDeviceRef;
typedef void (*SetReportCallback)(void *context, IOReturn result, void *sender, IOHIDReportType type,
				  uint32_t reportID, uint8_t *report, CFIndex reportLength);
typedef IOHIDUserDeviceRef (*CreateWithOptionsFn)(CFAllocatorRef allocator, CFDictionaryRef properties,
						 IOOptionBits options);

static CFTypeRef dlsym_cf(const char *name)
{
	return (CFTypeRef)dlsym(RTLD_DEFAULT, name);
}

extern IOHIDUserDeviceRef IOHIDUserDeviceCreate(CFAllocatorRef allocator, CFDictionaryRef properties);
extern IOReturn IOHIDUserDeviceHandleReport(IOHIDUserDeviceRef device, uint8_t *report, CFIndex length);
extern void IOHIDUserDeviceScheduleWithRunLoop(IOHIDUserDeviceRef device, CFRunLoopRef runLoop, CFStringRef mode);
extern IOReturn IOHIDUserDeviceRegisterSetReportCallback(IOHIDUserDeviceRef device, SetReportCallback callback, void *context);

void goSetReport(uint32_t reportID, void *data, int length);
void goGetReport(uint32_t reportID, void *data, int length);

static const uint8_t descriptor[] = {
	0x05, 0x80,       // Usage Page (Monitor)
	0x09, 0x01,       // Usage (Monitor Control)
	0xA1, 0x01,       // Collection (Application)
	0x85, 0x01,       //   Report ID (1)
	0x05, 0x82,       //   Usage Page (Monitor VESA VCP)
	0x09, 0x10,       //   Usage (Brightness)
	0x16, 0x90, 0x01, //   Logical Minimum (400)
	0x26, 0x60, 0xEA, //   Logical Maximum (60000)
	0x75, 0x20,       //   Report Size (32)
	0x95, 0x01,       //   Report Count (1)
	0xB1, 0x02,       //   Feature (Data,Var,Abs)
	0x81, 0x02,       //   Input (Data,Var,Abs)
	0xC0,             // End Collection
};

static IOHIDUserDeviceRef device;
static uint16_t current = 2000;

static CFTypeRef num(int value)
{
	return CFNumberCreate(kCFAllocatorDefault, kCFNumberIntType, &value);
}

static void set_report_cb(void *context, IOReturn result, void *sender, IOHIDReportType type,
			  uint32_t reportID, uint8_t *report, CFIndex length)
{
	(void)context;
	(void)sender;
	(void)type;

	if (length >= 4) {
		current = (uint16_t)((report[2] << 8) | report[3]);
		uint8_t reply[4] = {0, 0, report[2], report[3]};
		IOHIDUserDeviceHandleReport(device, reply, sizeof(reply));
	}
	goSetReport(reportID, report, (int32_t)length);
}

int spike_start(void)
{
	CFMutableDictionaryRef props = CFDictionaryCreateMutable(kCFAllocatorDefault, 0,
		&kCFTypeDictionaryKeyCallBacks, &kCFTypeDictionaryValueCallBacks);
	if (!props)
		return 1;

	CFDataRef desc = CFDataCreate(kCFAllocatorDefault, descriptor, sizeof(descriptor));
	CFDictionarySetValue(props, CFSTR(kIOHIDReportDescriptorKey), desc);

	CFTypeRef vendor = num(0x05ac);
	CFTypeRef product = num(0x1114);
	CFTypeRef usagePage = num(0x80);
	CFTypeRef usage = num(0x01);
	CFTypeRef version = num(0x0001);
	CFTypeRef interval = num(1000);
	CFTypeRef timeout = num(5000000);

	CFDictionarySetValue(props, CFSTR(kIOHIDVendorIDKey), vendor);
	CFDictionarySetValue(props, CFSTR(kIOHIDProductIDKey), product);
	CFDictionarySetValue(props, CFSTR(kIOHIDVersionNumberKey), version);
	CFDictionarySetValue(props, CFSTR(kIOHIDReportIntervalKey), interval);
	CFDictionarySetValue(props, CFSTR(kIOHIDRequestTimeoutKey), timeout);
	CFDictionarySetValue(props, CFSTR(kIOHIDPrimaryUsagePageKey), usagePage);
	CFDictionarySetValue(props, CFSTR(kIOHIDPrimaryUsageKey), usage);
	CFDictionarySetValue(props, CFSTR(kIOHIDProductKey), CFSTR("DDC Brightness Device"));
	CFDictionarySetValue(props, CFSTR(kIOHIDManufacturerKey), CFSTR("ddcbright"));
	CFDictionarySetValue(props, CFSTR(kIOHIDSerialNumberKey), CFSTR("DCPHID0001"));
	CFDictionarySetValue(props, CFSTR(kIOHIDTransportKey), CFSTR("USB"));

	device = IOHIDUserDeviceCreate(kCFAllocatorDefault, props);
	if (!device) {
		// Newer SDKs expose an options-carrying variant; same device, explicit flags.
		CFTypeRef symbol = dlsym_cf("IOHIDUserDeviceCreateWithOptions");
		if (symbol) {
			CreateWithOptionsFn create = (CreateWithOptionsFn)symbol;
			device = create(kCFAllocatorDefault, props, 0);
		}
	}

	CFRelease(desc);
	CFRelease(props);
	CFRelease(vendor);
	CFRelease(product);
	CFRelease(usagePage);
	CFRelease(usage);
	CFRelease(version);
	CFRelease(interval);
	CFRelease(timeout);

	if (!device)
		return 2;

	IOHIDUserDeviceRegisterSetReportCallback(device, set_report_cb, NULL);
	IOHIDUserDeviceScheduleWithRunLoop(device, CFRunLoopGetCurrent(), kCFRunLoopDefaultMode);
	return 0;
}

void spike_run(void)
{
	CFRunLoopRun();
	(void)current;
	(void)goGetReport;
}
