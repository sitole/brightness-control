#ifndef TAP_H
#define TAP_H

// Prints system-defined and key-down events for the duration. 0 = tap created,
// 1 = refused (missing permission).
int tap_run(int seconds);
int tap_count(void);

// 0 when this binary may create a tap. With prompt set, macOS opens the pane
// that holds the switch.
int tap_trusted(int prompt);

#endif
