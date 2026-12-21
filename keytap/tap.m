// Session tap for brightness keys. Reports every system-defined and key event
// to Go and swallows whatever Go claims, including the matching key-up so
// nothing is left holding a key down.
#import <Cocoa/Cocoa.h>
#import <ApplicationServices/ApplicationServices.h>

#include <stdio.h>

#include "tap.h"

// The SDK also defines these; local names keep them from clashing.
#define TAP_SYSDEFINED_TYPE 14
#define TAP_SUBTYPE_AUX_CONTROL_BUTTONS 8
#define TAP_KEY_STATE_DOWN 0x0a

#define KIND_SYSDEFINED 0
#define KIND_KEY 1

static CFMachPortRef tap;
static int swallowedUp = -1;

static CGEventRef on_event(CGEventTapProxy proxy, CGEventType type, CGEventRef event, void *context)
{
	(void)proxy;
	(void)context;

	if (type == kCGEventTapDisabledByTimeout || type == kCGEventTapDisabledByUserInput) {
		CGEventTapEnable(tap, true);
		return event;
	}

	NSEvent *ev = [NSEvent eventWithCGEvent:event];

	if ((int)type == TAP_SYSDEFINED_TYPE) {
		if (ev.subtype != TAP_SUBTYPE_AUX_CONTROL_BUTTONS)
			return event;
		int key = (int)((ev.data1 & 0xffff0000) >> 16);
		int state = (int)(ev.data1 & 0xff);
		int swallow = goKeyEvent(KIND_SYSDEFINED, (uint32_t)key, state == TAP_KEY_STATE_DOWN, 0);
		return swallow ? NULL : event;
	}

	if (type == kCGEventKeyDown) {
		int swallow = goKeyEvent(KIND_KEY, (uint32_t)ev.keyCode, 1,
					 (uint32_t)CGEventGetFlags(event));
		if (swallow) {
			swallowedUp = (int)ev.keyCode;
			return NULL;
		}
		return event;
	}

	if (type == kCGEventKeyUp) {
		if ((int)ev.keyCode == swallowedUp) {
			swallowedUp = -1;
			goKeyEvent(KIND_KEY, (uint32_t)ev.keyCode, 0, (uint32_t)CGEventGetFlags(event));
			return NULL;
		}
		goKeyEvent(KIND_KEY, (uint32_t)ev.keyCode, 0, (uint32_t)CGEventGetFlags(event));
		return event;
	}

	return event;
}

int tap_trusted(int prompt)
{
	CFStringRef key = kAXTrustedCheckOptionPrompt;
	CFBooleanRef value = prompt ? kCFBooleanTrue : kCFBooleanFalse;
	CFDictionaryRef options = CFDictionaryCreate(kCFAllocatorDefault, (const void **)&key,
						     (const void **)&value, 1,
						     &kCFTypeDictionaryKeyCallBacks,
						     &kCFTypeDictionaryValueCallBacks);
	Boolean trusted = AXIsProcessTrustedWithOptions(options);
	CFRelease(options);
	return trusted ? 0 : 1;
}

int tap_run(void)
{
	CGEventMask mask = CGEventMaskBit(TAP_SYSDEFINED_TYPE) |
			   CGEventMaskBit(kCGEventKeyDown) |
			   CGEventMaskBit(kCGEventKeyUp);

	tap = CGEventTapCreate(kCGSessionEventTap, kCGHeadInsertEventTap, kCGEventTapOptionDefault,
			       mask, on_event, NULL);
	if (!tap)
		return 1;

	CFRunLoopSourceRef source = CFMachPortCreateRunLoopSource(kCFAllocatorDefault, tap, 0);
	CFRunLoopAddSource(CFRunLoopGetCurrent(), source, kCFRunLoopCommonModes);
	CGEventTapEnable(tap, true);
	return 0;
}

void tap_stop(void)
{
	if (tap)
		CGEventTapEnable(tap, false);
	CFRunLoopStop(CFRunLoopGetMain());
}

void tap_spin(void)
{
	CFRunLoopRun();
}
