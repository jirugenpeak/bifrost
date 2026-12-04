//go:build cgo

#include "mac.h"
#include "_cgo_export.h"
#include <Carbon/Carbon.h>
#include <math.h>
#include <IOKit/hidsystem/IOLLEvent.h>

static CFMachPortRef port;
static CFRunLoopSourceRef source;
static int share_keyboard;

static int modifier_down(CGEventRef event, CGKeyCode key, CGEventFlags side, CGEventFlags both, CGEventFlags group) {
    CGEventFlags flags = CGEventGetFlags(event);
    if ((flags & both) != 0 || (flags & group) == 0) {
        return (flags & side) != 0;
    }
    return CGEventSourceKeyState(kCGEventSourceStateHIDSystemState, key);
}

static int handle_modifier(CGEventRef event) {
    CGKeyCode key = (CGKeyCode)CGEventGetIntegerValueField(event, kCGKeyboardEventKeycode);
    CGEventFlags side, both, group;
    switch (key) {
    case kVK_Shift: case kVK_RightShift:
        side = key == kVK_Shift ? NX_DEVICELSHIFTKEYMASK : NX_DEVICERSHIFTKEYMASK;
        both = NX_DEVICELSHIFTKEYMASK | NX_DEVICERSHIFTKEYMASK;
        group = kCGEventFlagMaskShift;
        break;
    case kVK_Control: case kVK_RightControl:
        side = key == kVK_Control ? NX_DEVICELCTLKEYMASK : NX_DEVICERCTLKEYMASK;
        both = NX_DEVICELCTLKEYMASK | NX_DEVICERCTLKEYMASK;
        group = kCGEventFlagMaskControl;
        break;
    case kVK_Option: case kVK_RightOption:
        side = key == kVK_Option ? NX_DEVICELALTKEYMASK : NX_DEVICERALTKEYMASK;
        both = NX_DEVICELALTKEYMASK | NX_DEVICERALTKEYMASK;
        group = kCGEventFlagMaskAlternate;
        break;
    case kVK_Command: case kVK_RightCommand:
        side = key == kVK_Command ? NX_DEVICELCMDKEYMASK : NX_DEVICERCMDKEYMASK;
        both = NX_DEVICELCMDKEYMASK | NX_DEVICERCMDKEYMASK;
        group = kCGEventFlagMaskCommand;
        break;
    default:
        return 0;
    }
    return cbHandle(CB_KEY, key, modifier_down(event, key, side, both, group), 0, 0);
}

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
        suppress = cbHandle(CB_MOVE, (int)floor(point.x), (int)floor(point.y), dx, dy);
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
    case kCGEventKeyDown: case kCGEventKeyUp: {
        CGKeyCode key = (CGKeyCode)CGEventGetIntegerValueField(event, kCGKeyboardEventKeycode);
        if (key == kVK_Escape) {
            suppress = cbHandle(CB_ESCAPE, type == kCGEventKeyDown, 0, 0, 0);
        } else if (share_keyboard) {
            suppress = cbHandle(CB_KEY, key, type == kCGEventKeyDown, 0, 0);
        }
        break;
    }
    case kCGEventFlagsChanged:
        if (share_keyboard) suppress = handle_modifier(event);
        break;
    case kCGEventTapDisabledByTimeout: case kCGEventTapDisabledByUserInput:
        cbHandle(CB_DISABLED, 0, 0, 0, 0);
        break;
    default:
        break;
    }
    return suppress ? NULL : event;
}

int cb_start(int keyboard) {
    CGEventMask mask =
        CGEventMaskBit(kCGEventMouseMoved) |
        CGEventMaskBit(kCGEventLeftMouseDragged) | CGEventMaskBit(kCGEventLeftMouseDown) | CGEventMaskBit(kCGEventLeftMouseUp) |
        CGEventMaskBit(kCGEventRightMouseDragged) | CGEventMaskBit(kCGEventRightMouseDown) | CGEventMaskBit(kCGEventRightMouseUp) |
        CGEventMaskBit(kCGEventOtherMouseDragged) | CGEventMaskBit(kCGEventOtherMouseDown) | CGEventMaskBit(kCGEventOtherMouseUp) |
        CGEventMaskBit(kCGEventScrollWheel) | CGEventMaskBit(kCGEventKeyDown) | CGEventMaskBit(kCGEventKeyUp);
    share_keyboard = keyboard;
    if (keyboard) mask |= CGEventMaskBit(kCGEventFlagsChanged);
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

int cb_approve_receiver(int keyboard) {
    CFOptionFlags response = kCFUserNotificationCancelResponse;
    SInt32 status = CFUserNotificationDisplayAlert(
        20, kCFUserNotificationNoteAlertLevel, NULL, NULL, NULL,
        CFSTR("Bifrost found your paired Windows PC"),
        keyboard
            ? CFSTR("Share this Mac's pointer and keyboard with the Windows desktop? Press Escape on the Mac to stop sharing.")
            : CFSTR("Share this Mac's pointer with the Windows desktop? Press Escape on the Mac to stop sharing."),
        CFSTR("Not Now"), keyboard ? CFSTR("Share Input") : CFSTR("Share Pointer"), NULL, &response
    );
    if (status != 0) return -1;
    return (response & 0x3) == kCFUserNotificationAlternateResponse;
}
