// DDC/CI over the DCP AV service. Ported from waydabber/m1ddc (MIT).
#include <CoreFoundation/CoreFoundation.h>
#include <CoreGraphics/CoreGraphics.h>
#include <IOKit/IOKitLib.h>
#include <dlfcn.h>
#include <string.h>
#include <unistd.h>

#include "shim.h"

typedef CFTypeRef IOAVServiceRef;

extern IOAVServiceRef IOAVServiceCreateWithService(CFAllocatorRef allocator, io_service_t service);
extern IOReturn IOAVServiceReadI2C(IOAVServiceRef service, uint32_t chipAddress, uint32_t offset, void *buffer, uint32_t length);
extern IOReturn IOAVServiceWriteI2C(IOAVServiceRef service, uint32_t chipAddress, uint32_t offset, void *buffer, uint32_t length);
extern IOReturn IOAVServiceCopyEDID(IOAVServiceRef service, CFDataRef *edid);
extern IOReturn IOAVServiceSetVirtualEDIDMode(IOAVServiceRef service, uint32_t mode, CFDataRef edid);

#define DDC_CHIP_ADDRESS 0x37
#define DDC_CHIP_ADDRESS_MCDP29XX 0xB7
#define DDC_DEFAULT_INPUT_ADDRESS 0x51
#define DDC_ALTERNATE_INPUT_ADDRESS 0x50
#define DDC_REPLY_LEN 12
#define DDC_WRITE_WAIT_US 10000
#define DDC_RETRY_WAIT_US 50000

unsigned int ddc_read_wait_us = 50000;
unsigned int ddc_retries = 4;

typedef struct {
	uint32_t display_id;
	uint64_t registry_id;
	io_service_t proxy;
	IOAVServiceRef service;
	uint32_t chip_address;
	bool readable;
	uint16_t vendor;
	uint16_t model;
	uint32_t serial;
	char product_name[64];
	char an_serial[64];
} slot;

static slot slots[DDC_MAX_DISPLAYS];
static int slot_count = -1;

static uint8_t input_address_for(uint8_t vcp)
{
	return vcp == 0xF4 ? DDC_ALTERNATE_INPUT_ADDRESS : DDC_DEFAULT_INPUT_ADDRESS;
}

static bool edid_valid(const uint8_t *edid)
{
	static const uint8_t header[8] = {0x00, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0x00};
	uint8_t sum = 0;

	if (memcmp(edid, header, sizeof(header)) != 0)
		return false;
	for (int i = 0; i < DDC_EDID_LEN; i++)
		sum += edid[i];
	return sum == 0;
}

// Display descriptors are 18 bytes at 54, 72, 90, 108; tag 0xFC is the product name, 0xFF the serial.
static void edid_text(const uint8_t *edid, uint8_t tag, char *out, size_t out_size)
{
	for (int d = 54; d <= 108; d += 18) {
		if (edid[d] || edid[d + 1] || edid[d + 2] || edid[d + 3] != tag)
			continue;
		size_t len = 0;
		for (int k = 5; k < 18 && edid[d + k] != 0x0a && len + 1 < out_size; k++)
			out[len++] = (char)edid[d + k];
		while (len > 0 && out[len - 1] == ' ')
			len--;
		out[len] = '\0';
		return;
	}
}

static bool proxy_is_external(io_service_t proxy)
{
	CFTypeRef location = IORegistryEntryCreateCFProperty(proxy, CFSTR("Location"), kCFAllocatorDefault, 0);
	bool external = location && CFGetTypeID(location) == CFStringGetTypeID() &&
		CFStringCompare(CFSTR("External"), location, 0) == kCFCompareEqualTo;

	if (location)
		CFRelease(location);
	return external;
}

static bool proxy_is_mcdp29xx(io_service_t proxy)
{
	io_registry_entry_t parent = MACH_PORT_NULL;
	bool is_mcdp = false;

	if (IORegistryEntryGetParentEntry(proxy, kIOServicePlane, &parent) != KERN_SUCCESS)
		return false;

	CFTypeRef provider = IORegistryEntryCreateCFProperty(parent, CFSTR("EPICProviderClass"), kCFAllocatorDefault, 0);
	if (provider && CFGetTypeID(provider) == CFStringGetTypeID())
		is_mcdp = CFStringCompare(provider, CFSTR("AppleDCPMCDP29XX"), 0) == kCFCompareEqualTo;

	if (provider)
		CFRelease(provider);
	IOObjectRelease(parent);
	return is_mcdp;
}

static int read_edid(IOAVServiceRef service, uint8_t *edid)
{
	IOReturn err = IOAVServiceReadI2C(service, 0x50, 0x00, edid, DDC_EDID_LEN);
	if (err)
		return err;
	return edid_valid(edid) ? 0 : -1;
}

// cg_id_for finds the online display with that identity. 0 means none.
static uint32_t cg_id_for(uint16_t vendor, uint16_t model, uint32_t serial)
{
	CGDirectDisplayID ids[DDC_MAX_DISPLAYS];
	CGDisplayCount id_count = 0;
	uint32_t found = 0;

	if (CGGetOnlineDisplayList(DDC_MAX_DISPLAYS, ids, &id_count) != kCGErrorSuccess)
		return 0;

	for (CGDisplayCount i = 0; i < id_count; i++)
		if (CGDisplaySerialNumber(ids[i]) == serial &&
		    CGDisplayModelNumber(ids[i]) == model &&
		    CGDisplayVendorNumber(ids[i]) == vendor)
			found = ids[i];

	return found;
}

static void match_display_ids(ddc_display *sinks, int count)
{
	for (int i = 0; i < count; i++)
		if (sinks[i].readable)
			sinks[i].display_id = cg_id_for(sinks[i].vendor, sinks[i].model, sinks[i].serial);
}

static int build_slots(void)
{
	io_iterator_t iter = MACH_PORT_NULL;
	ddc_display sinks[DDC_MAX_DISPLAYS];
	int count = 0;

	slot_count = 0;
	if (IOServiceGetMatchingServices(kIOMainPortDefault, IOServiceMatching("DCPAVServiceProxy"), &iter) != KERN_SUCCESS)
		return -1;

	memset(sinks, 0, sizeof(sinks));

	io_service_t proxy;
	while (count < DDC_MAX_DISPLAYS && (proxy = IOIteratorNext(iter)) != MACH_PORT_NULL) {
		if (!proxy_is_external(proxy)) {
			IOObjectRelease(proxy);
			continue;
		}

		slot *s = &slots[count];
		memset(s, 0, sizeof(*s));
		s->proxy = proxy;
		s->chip_address = proxy_is_mcdp29xx(proxy) ? DDC_CHIP_ADDRESS_MCDP29XX : DDC_CHIP_ADDRESS;
		IORegistryEntryGetRegistryEntryID(proxy, &s->registry_id);

		uint8_t edid[DDC_EDID_LEN];
		memset(edid, 0, sizeof(edid));
		IOAVServiceRef probe = IOAVServiceCreateWithService(kCFAllocatorDefault, proxy);
		if (probe) {
			s->readable = read_edid(probe, edid) == 0;
			CFRelease(probe);
		}

		if (s->readable) {
			uint16_t mfg = (uint16_t)((edid[8] << 8) | edid[9]);
			s->vendor = mfg;
			s->model = (uint16_t)(edid[10] | (edid[11] << 8));
			s->serial = (uint32_t)edid[12] | ((uint32_t)edid[13] << 8) |
				     ((uint32_t)edid[14] << 16) | ((uint32_t)edid[15] << 24);
			edid_text(edid, 0xFC, s->product_name, sizeof(s->product_name));
			edid_text(edid, 0xFF, s->an_serial, sizeof(s->an_serial));
			sinks[count].readable = true;
			sinks[count].vendor = s->vendor;
			sinks[count].model = s->model;
			sinks[count].serial = s->serial;
		}
		count++;
	}
	IOObjectRelease(iter);

	match_display_ids(sinks, count);
	for (int i = 0; i < count; i++)
		slots[i].display_id = sinks[i].display_id;

	slot_count = count;
	return count;
}

static slot *find_slot(uint32_t display_id)
{
	if (slot_count < 0)
		build_slots();

	if (slot_count <= 0)
		return NULL;

	for (int i = 0; i < slot_count; i++)
		if (slots[i].display_id == display_id)
			return &slots[i];

	if (display_id == 0)
		return &slots[0];
	return NULL;
}

static IOAVServiceRef slot_service(slot *s)
{
	if (!s->readable)
		return NULL;
	if (!s->service)
		s->service = IOAVServiceCreateWithService(kCFAllocatorDefault, s->proxy);
	return s->service;
}

int ddc_list(ddc_display *out, int max)
{
	if (slot_count < 0 && build_slots() < 0)
		return -1;

	int n = slot_count < max ? slot_count : max;
	for (int i = 0; i < n; i++) {
		memset(&out[i], 0, sizeof(out[i]));
		out[i].display_id = slots[i].display_id;
		out[i].vendor = slots[i].vendor;
		out[i].model = slots[i].model;
		out[i].serial = slots[i].serial;
		out[i].readable = slots[i].readable;
		memcpy(out[i].product_name, slots[i].product_name, sizeof(out[i].product_name));
		memcpy(out[i].an_serial, slots[i].an_serial, sizeof(out[i].an_serial));
	}
	return n;
}

static size_t bytes_used(const uint8_t *data, size_t len)
{
	size_t used = 0;
	for (size_t i = 0; i < len; i++)
		if (data[i])
			used = i + 1;
	return used;
}

static IOReturn ddc_write(IOAVServiceRef service, uint32_t chip, uint32_t input_address, uint8_t *data, size_t len)
{
	IOReturn err = kIOReturnError;

	for (unsigned int attempt = 0; attempt < 2; attempt++) {
		usleep(DDC_WRITE_WAIT_US);
		err = IOAVServiceWriteI2C(service, chip, input_address, data, (uint32_t)bytes_used(data, len));
		if (!err)
			return kIOReturnSuccess;
	}
	return err;
}

int ddc_get(uint32_t display_id, uint8_t vcp, uint16_t *cur, uint16_t *max)
{
	slot *s = find_slot(display_id);
	if (!s)
		return -3;

	IOAVServiceRef service = slot_service(s);
	if (!service)
		return -1;

	uint8_t input_address = input_address_for(vcp);
	uint8_t request[4];

	request[0] = 0x82;
	request[1] = 0x01;
	request[2] = vcp;
	request[3] = (uint8_t)(0x6E ^ input_address ^ request[0] ^ request[1] ^ request[2]);

	IOReturn err = kIOReturnSuccess;
	bool got_reply = false;
	uint8_t reply[DDC_REPLY_LEN];

	for (unsigned int attempt = 0; attempt < ddc_retries; attempt++) {
		if (attempt > 0)
			usleep(DDC_RETRY_WAIT_US);

		err = ddc_write(service, s->chip_address, input_address, request, sizeof(request));
		if (err)
			continue;

		memset(reply, 0, sizeof(reply));
		usleep(ddc_read_wait_us);
		err = IOAVServiceReadI2C(service, s->chip_address, input_address, reply, DDC_REPLY_LEN);
		if (err)
			continue;

		// Get VCP Feature Reply: 0x6E, 0x88, 0x02, result, VCP, type, max(2), current(2), checksum.
		// Some displays echo the input address in place of the length byte.
		if (reply[0] != 0x6E || (reply[1] != 0x88 && reply[1] != input_address) ||
		    reply[2] != 0x02 || reply[4] != vcp)
			continue;

		uint8_t checksum = (uint8_t)(0x50 ^ 0x6E ^ 0x88);
		for (int i = 2; i < 10; i++)
			checksum ^= reply[i];
		if (checksum != reply[10])
			continue;

		if (reply[3] == 0x01)
			return 1;
		if (reply[3] != 0x00)
			continue;

		*max = (uint16_t)((reply[6] << 8) | reply[7]);
		*cur = (uint16_t)((reply[8] << 8) | reply[9]);
		got_reply = true;
		break;
	}

	if (got_reply)
		return 0;
	return err ? -1 : -2;
}

int ddc_set(uint32_t display_id, uint8_t vcp, uint16_t value)
{
	slot *s = find_slot(display_id);
	if (!s)
		return -3;

	IOAVServiceRef service = slot_service(s);
	if (!service)
		return -1;

	uint8_t input_address = input_address_for(vcp);
	uint8_t request[6];

	request[0] = 0x84;
	request[1] = 0x03;
	request[2] = vcp;
	request[3] = (uint8_t)(value >> 8);
	request[4] = (uint8_t)(value & 0xff);
	request[5] = (uint8_t)(0x6E ^ input_address ^ request[0] ^ request[1] ^ request[2] ^ request[3] ^ request[4]);

	return ddc_write(service, s->chip_address, input_address, request, sizeof(request)) ? -1 : 0;
}

// ddc_edid reads the raw EDID, the first block plus every extension the block
// count announces. Returns the byte count.
int ddc_edid(uint32_t display_id, uint8_t *out, int max)
{
	slot *s = find_slot(display_id);
	if (!s)
		return -3;

	IOAVServiceRef service = slot_service(s);
	if (!service)
		return -1;

	uint8_t block[DDC_EDID_LEN];
	if (IOAVServiceReadI2C(service, 0x50, 0x00, block, DDC_EDID_LEN))
		return -1;
	if (!edid_valid(block))
		return -2;

	memcpy(out, block, DDC_EDID_LEN);
	int len = DDC_EDID_LEN;
	int count = block[0x7E];

	for (int n = 1; n <= count && len + DDC_EDID_LEN <= max; n++) {
		if (IOAVServiceReadI2C(service, 0x50, (uint32_t)(0x80 * n), block, DDC_EDID_LEN))
			break;
		uint8_t sum = 0;
		for (int i = 0; i < DDC_EDID_LEN; i++)
			sum = (uint8_t)(sum + block[i]);
		if (sum != 0)
			break;
		memcpy(out + len, block, DDC_EDID_LEN);
		len += DDC_EDID_LEN;
	}
	return len;
}

// ddc_set_edid replaces what macOS believes the panel is. 0 on success.
int ddc_set_edid(uint32_t display_id, uint8_t *edid, int len)
{
	slot *s = find_slot(display_id);
	if (!s)
		return -3;
	if (len < DDC_EDID_LEN || len > DDC_EDID_MAX || len % DDC_EDID_LEN)
		return 1;

	IOAVServiceRef service = slot_service(s);
	if (!service)
		return -1;

	// The API takes CFData and reads it during the call, but it is cheap to
	// hold one reference and drop it on the next apply.
	static CFDataRef held;
	CFDataRef data = CFDataCreate(kCFAllocatorDefault, edid, len);
	if (!data)
		return -1;

	IOReturn err = IOAVServiceSetVirtualEDIDMode(service, 1, data);
	if (err) {
		CFRelease(data);
		return (int)err;
	}

	if (held)
		CFRelease(held);
	held = data;

	// Read the EDID back the way the display stack does. 2 means the call said
	// success but the DCP still answers with the panel's own bytes. The switch
	// is not instantaneous, so give the link a moment before asking.
	usleep(300000);
	CFDataRef now = NULL;
	if (IOAVServiceCopyEDID(service, &now) != kIOReturnSuccess || !now)
		return 0;

	int same = 1;
	if (CFDataGetLength(now) != len)
		same = 0;
	else
		same = memcmp(CFDataGetBytePtr(now), edid, (size_t)len) == 0;
	CFRelease(now);
	return same ? 0 : 2;
}

// ddc_identity reports what macOS currently believes the display is.
int ddc_identity(uint32_t display_id, uint32_t *vendor, uint32_t *model, uint32_t *serial)
{
	CGDirectDisplayID ids[DDC_MAX_DISPLAYS];
	CGDisplayCount count = 0;

	if (CGGetOnlineDisplayList(DDC_MAX_DISPLAYS, ids, &count) != kCGErrorSuccess)
		return -1;

	for (CGDisplayCount i = 0; i < count; i++) {
		if (ids[i] != display_id)
			continue;
		*vendor = CGDisplayVendorNumber(display_id);
		*model = CGDisplayModelNumber(display_id);
		*serial = CGDisplaySerialNumber(display_id);
		return 0;
	}
	return -1;
}

typedef bool (*ds_can_fn)(uint32_t);
typedef int (*ds_get_fn)(uint32_t, float *);
typedef int (*ds_set_fn)(uint32_t, float);

static ds_can_fn ds_can;
static ds_get_fn ds_get;
static ds_set_fn ds_set;
static bool ds_loaded;

// DisplayServices is what the system slider itself calls. It is private, so load
// it lazily and keep the binary free of a link dependency on it.
static bool load_display_services(void)
{
	if (ds_loaded)
		return ds_can != NULL;
	ds_loaded = true;

	void *lib = dlopen("/System/Library/PrivateFrameworks/DisplayServices.framework/DisplayServices", RTLD_LAZY);
	if (!lib)
		return false;

	ds_can = (ds_can_fn)dlsym(lib, "DisplayServicesCanChangeBrightness");
	ds_get = (ds_get_fn)dlsym(lib, "DisplayServicesGetBrightness");
	ds_set = (ds_set_fn)dlsym(lib, "DisplayServicesSetBrightness");
	return ds_can != NULL;
}

// ddc_brightness reports whether macOS drives brightness for the display and its
// current value, which says whether a slider is wired to anything.
int ddc_brightness(uint32_t display_id, int *can, float *value)
{
	if (!load_display_services())
		return -1;

	*can = ds_can(display_id) ? 1 : 0;
	*value = -1;
	if (*can && ds_get && ds_get(display_id, value) != 0)
		*value = -1;
	return 0;
}

int ddc_set_brightness(uint32_t display_id, float value)
{
	if (!load_display_services() || !ds_set)
		return -1;
	return ds_set(display_id, value);
}

// ddc_relink re-resolves the CoreGraphics id of a slot after an override changed
// the identity macOS sees. The panel keeps its serial, so it stays findable.
// 0 on success, 1 while macOS has not published it yet.
int ddc_relink(uint32_t display_id, uint32_t *out)
{
	slot *s = find_slot(display_id);
	if (!s || !s->readable)
		return -3;

	IOAVServiceRef service = slot_service(s);
	if (!service)
		return -1;

	uint8_t edid[DDC_EDID_LEN];
	if (read_edid(service, edid) != 0)
		return 1;

	s->vendor = (uint16_t)((edid[8] << 8) | edid[9]);
	s->model = (uint16_t)(edid[10] | (edid[11] << 8));
	s->serial = (uint32_t)edid[12] | ((uint32_t)edid[13] << 8) |
		    ((uint32_t)edid[14] << 16) | ((uint32_t)edid[15] << 24);

	uint32_t id = cg_id_for(s->vendor, s->model, s->serial);
	if (!id)
		return 1;

	s->display_id = id;
	*out = id;
	return 0;
}

// ddc_clear_edid drops the override and makes macOS read the panel again. An id
// of 0 clears every panel, so a spoof can be dropped without knowing which
// display it sits on.
int ddc_clear_edid(uint32_t display_id)
{
	if (slot_count < 0)
		build_slots();

	int cleared = 0;
	for (int i = 0; i < slot_count; i++) {
		if (display_id && slots[i].display_id != display_id)
			continue;

		IOAVServiceRef service = slot_service(&slots[i]);
		if (!service)
			continue;
		if (!IOAVServiceSetVirtualEDIDMode(service, 0, NULL))
			cleared++;
	}

	if (display_id && !cleared)
		return -3;
	return cleared ? 0 : -3;
}

void ddc_close(void)
{
	for (int i = 0; i < slot_count; i++) {
		if (slots[i].service)
			CFRelease(slots[i].service);
		if (slots[i].proxy)
			IOObjectRelease(slots[i].proxy);
		memset(&slots[i], 0, sizeof(slots[i]));
	}
	slot_count = -1;
}
