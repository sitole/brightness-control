#ifndef TAP_H
#define TAP_H

// Prints system-defined and key-down events for the duration. 0 = tap created,
// 1 = refused (missing permission).
int tap_run(int seconds);
int tap_count(void);

#endif
