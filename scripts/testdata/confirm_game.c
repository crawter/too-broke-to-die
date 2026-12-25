// Copyright (C) 2026 crawter
// All rights reserved.

// Sends one menu-confirm tap to the game on the smoke test's private X server.
#include <stdio.h>
#include <string.h>
#include <X11/Xlib.h>
#include <X11/keysym.h>

static Window game_window(Display *display, Window root)
{
    Window returned_root, parent, *children = NULL;
    unsigned int count = 0;
    if (!XQueryTree(display, root, &returned_root, &parent, &children, &count)) return None;

    Window game = None;
    // Xvfb has no window manager in this test; the window is a root child.
    for (unsigned int i = 0; i < count && game == None; ++i) {
        char *name = NULL;
        if (XFetchName(display, children[i], &name) && name != NULL) {
            if (strcmp(name, "The Last Receipt") == 0) game = children[i];
            XFree(name);
        }
    }
    if (children != NULL) XFree(children);
    return game;
}

int main(void)
{
    Display *display = XOpenDisplay(NULL);
    if (display == NULL) {
        fputs("could not connect to smoke display\n", stderr);
        return 1;
    }
    Window root = DefaultRootWindow(display);
    Window game = game_window(display, root);
    KeyCode enter = XKeysymToKeycode(display, XK_Return);
    if (game == None || enter == 0) {
        fputs("smoke display has no game window or Return key\n", stderr);
        XCloseDisplay(display);
        return 1;
    }

    XSetInputFocus(display, game, RevertToParent, CurrentTime);
    XEvent key = {.xkey = {
        .type = KeyPress, .display = display, .window = game,
        .root = root, .same_screen = True, .keycode = enter,
    }};
    Status pressed = XSendEvent(display, game, False, NoEventMask, &key);
    key.xkey.type = KeyRelease;
    Status released = XSendEvent(display, game, False, NoEventMask, &key);
    XSync(display, False);
    XCloseDisplay(display);
    return !(pressed && released);
}
