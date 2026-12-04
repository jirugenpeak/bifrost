#ifndef CURSORBRIDGE_MAC_H
#define CURSORBRIDGE_MAC_H

#include <ApplicationServices/ApplicationServices.h>

enum cb_event { CB_MOVE, CB_BUTTON, CB_SCROLL, CB_ESCAPE, CB_DISABLED };
int cb_start(void);
void cb_tick(void);
void cb_stop(void);
void cb_warp(int x, int y);

#endif
