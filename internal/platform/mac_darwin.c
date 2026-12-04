//go:build cgo

#include "mac.h"
#include "_cgo_export.h"

static CFMachPortRef port;
static CFRunLoopSourceRef source;

static CGEventRef handle(CGEventTapProxy proxy, CGEventType type, CGEventRef event, void *info) {
    int suppress = 0;
    switch (type) {
    case kCGEventMouseMoved:
    case kCGEventLeftMouseDragged:
    case kCGEventRightMouseDragged:
    case kCGEventOtherMouseDragged: {
        CGPoint point = CGEventGetLocation(event);
        int dx = (int)CGEventGetIntegerValueField(event, kCGMouseEventDeltaX);
        int dy = (int)CGEventGetIntegerValueField(event, kCGMouseEventDeltaY);
        suppress = cbHandle(CB_MOVE, (int)point.x, (int)point.y, dx, dy);
        break;
    }
    case kCGEventLeftMouseDown: case kCGEventLeftMouseUp:
        suppress = cbHandle(CB_BUTTON, 0, type == kCGEventLeftMouseDown, 0, 0);
        break;
    case kCGEventRightMouseDown: case kCGEventRightMouseUp:
        suppress = cbHandle(CB_BUTTON, 1, type == kCGEventRightMouseDown, 0, 0);
        break;
    case kCGEventOtherMouseDown: case kCGEventOtherMouseUp:
        suppress = cbHandle(CB_BUTTON, 2, type == kCGEventOtherMouseDown, 0, 0);
        break;
    case kCGEventScrollWheel:
        suppress = cbHandle(CB_SCROLL, (int)CGEventGetIntegerValueField(event, kCGScrollWheelEventDeltaAxis1), 0, 0, 0);
        break;
    case kCGEventKeyDown: case kCGEventKeyUp:
        if (CGEventGetIntegerValueField(event, kCGKeyboardEventKeycode) == 53) {
            suppress = cbHandle(CB_ESCAPE, type == kCGEventKeyDown, 0, 0, 0);
        }
        break;
    case kCGEventTapDisabledByTimeout: case kCGEventTapDisabledByUserInput:
        cbHandle(CB_DISABLED, 0, 0, 0, 0);
        break;
    default:
        break;
    }
    return suppress ? NULL : event;
}

int cb_start(void) {
    CGEventMask mask =
        CGEventMaskBit(kCGEventMouseMoved) |
        CGEventMaskBit(kCGEventLeftMouseDragged) | CGEventMaskBit(kCGEventLeftMouseDown) | CGEventMaskBit(kCGEventLeftMouseUp) |
        CGEventMaskBit(kCGEventRightMouseDragged) | CGEventMaskBit(kCGEventRightMouseDown) | CGEventMaskBit(kCGEventRightMouseUp) |
        CGEventMaskBit(kCGEventOtherMouseDragged) | CGEventMaskBit(kCGEventOtherMouseDown) | CGEventMaskBit(kCGEventOtherMouseUp) |
        CGEventMaskBit(kCGEventScrollWheel) | CGEventMaskBit(kCGEventKeyDown) | CGEventMaskBit(kCGEventKeyUp);
    port = CGEventTapCreate(kCGSessionEventTap, kCGHeadInsertEventTap, kCGEventTapOptionDefault, mask, handle, NULL);
    if (!port) return 0;
    source = CFMachPortCreateRunLoopSource(kCFAllocatorDefault, port, 0);
    if (!source) {
        CFRelease(port);
        port = NULL;
        return 0;
    }
    CFRunLoopAddSource(CFRunLoopGetCurrent(), source, kCFRunLoopCommonModes);
    CGEventTapEnable(port, true);
    return 1;
}

void cb_tick(void) {
    CFRunLoopRunInMode(kCFRunLoopDefaultMode, 0.020, true);
}

void cb_stop(void) {
    CGEventTapEnable(port, false);
    CFRunLoopRemoveSource(CFRunLoopGetCurrent(), source, kCFRunLoopCommonModes);
    CFRelease(source);
    CFRelease(port);
    source = NULL;
    port = NULL;
}

void cb_warp(int x, int y) {
    CGWarpMouseCursorPosition(CGPointMake(x, y));
}

int cb_approve_receiver(void) {
    CFOptionFlags response = kCFUserNotificationCancelResponse;
    SInt32 status = CFUserNotificationDisplayAlert(
        20, kCFUserNotificationNoteAlertLevel, NULL, NULL, NULL,
        CFSTR("Bifrost found your paired Windows PC"),
        CFSTR("Share this Mac's pointer with the Windows desktop? Press Escape on the Mac to stop sharing."),
        CFSTR("Not Now"), CFSTR("Share Pointer"), NULL, &response
    );
    if (status != 0) return -1;
    return (response & 0x3) == kCFUserNotificationAlternateResponse;
}
