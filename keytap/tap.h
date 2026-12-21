#ifndef TAP_H
#define TAP_H

#include <stdint.h>

// 0 = tap created, 1 = refused.
int tap_run(void);
int tap_trusted(int prompt);
void tap_stop(void);
void tap_spin(void);

// Called for every event. Returns 1 to swallow it.
int goKeyEvent(uint32_t kind, uint32_t code, int down, uint32_t flags);

#endif
