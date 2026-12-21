// Passive tap: prints brightness-key events and lets them pass through, so the
// same press can be compared bare, with Control, and with the lid closed.
#import <Cocoa/Cocoa.h>
#import <ApplicationServices/ApplicationServices.h>

#include <stdio.h>

#include "tap.h"

// The SDK also defines these; SPY_ names keep them from clashing.
#define SPY_SYSDEFINED_TYPE 14
#define SPY_SUBTYPE_AUX_CONTROL_BUTTONS 8
#define SPY_KEY_STATE_DOWN 0x0a

static CFMachPortRef tap;
static int count;

static CGEventRef on_event(CGEventTapProxy proxy, CGEventType type, CGEventRef event, void *context)
{
	(void)proxy;
	(void)context;

	if (type == kCGEventTapDisabledByTimeout || type == kCGEventTapDisabledByUserInput) {
		printf("tap disabled by the system, re-enabling\n");
		CGEventTapEnable(tap, true);
		return event;
	}

	NSEvent *ev = [NSEvent eventWithCGEvent:event];

	if ((int)type == SPY_SYSDEFINED_TYPE) {
		if (ev.subtype != SPY_SUBTYPE_AUX_CONTROL_BUTTONS)
			return event;
		int key = (int)((ev.data1 & 0xffff0000) >> 16);
		int state = (int)(ev.data1 & 0xff);
		printf("sysdefined key=%d %s\n", key, state == SPY_KEY_STATE_DOWN ? "down" : "up");
		count++;
		return event;
	}

	if (type == kCGEventKeyDown) {
		printf("keydown keycode=%d flags=0x%llx\n", (int)ev.keyCode, (unsigned long long)CGEventGetFlags(event));
		count++;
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

int tap_run(int seconds)
{
	CGEventMask mask = CGEventMaskBit(SPY_SYSDEFINED_TYPE) | CGEventMaskBit(kCGEventKeyDown);

	tap = CGEventTapCreate(kCGSessionEventTap, kCGHeadInsertEventTap, kCGEventTapOptionDefault,
			       mask, on_event, NULL);
	if (!tap)
		return 1;

	CFRunLoopSourceRef source = CFMachPortCreateRunLoopSource(kCFAllocatorDefault, tap, 0);
	CFRunLoopAddSource(CFRunLoopGetCurrent(), source, kCFRunLoopCommonModes);
	CGEventTapEnable(tap, true);

	CFTimeInterval deadline = CFAbsoluteTimeGetCurrent() + seconds;
	while (CFAbsoluteTimeGetCurrent() < deadline)
		CFRunLoopRunInMode(kCFRunLoopDefaultMode, 0.1, true);

	return 0;
}

int tap_count(void)
{
	return count;
}
