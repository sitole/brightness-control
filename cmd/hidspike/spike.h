#ifndef SPIKE_H
#define SPIKE_H

#include <stdint.h>

int spike_start(void);
void spike_run(void);
void goSetReport(uint32_t reportID, void *data, int32_t length);
void goGetReport(uint32_t reportID, void *data, int32_t length);

#endif
