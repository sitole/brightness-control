#ifndef DDCBRIGHT_SHIM_H
#define DDCBRIGHT_SHIM_H

#include <stdbool.h>
#include <stdint.h>

#define DDC_MAX_DISPLAYS 8
#define DDC_EDID_LEN 128
#define DDC_EDID_MAX 1024

#define DDC_VCP_LUMINANCE 0x10
#define DDC_VCP_CONTRAST 0x12
#define DDC_VCP_VOLUME 0x62

typedef struct {
	uint32_t display_id;
	uint16_t vendor;
	uint16_t model;
	uint32_t serial;
	bool readable;
	char product_name[64];
	char an_serial[64];
} ddc_display;

extern unsigned int ddc_read_wait_us;
extern unsigned int ddc_retries;

int ddc_list(ddc_display *out, int max);
int ddc_get(uint32_t display_id, uint8_t vcp, uint16_t *cur, uint16_t *max);
int ddc_set(uint32_t display_id, uint8_t vcp, uint16_t value);
int ddc_edid(uint32_t display_id, uint8_t *out, int max);
int ddc_set_edid(uint32_t display_id, uint8_t *edid, int len);
int ddc_relink(uint32_t display_id, uint32_t *out);
int ddc_clear_edid(uint32_t display_id);
int ddc_identity(uint32_t display_id, uint32_t *vendor, uint32_t *model, uint32_t *serial);
int ddc_brightness(uint32_t display_id, int *can, float *value);
int ddc_set_brightness(uint32_t display_id, float value);
void ddc_close(void);

#endif
