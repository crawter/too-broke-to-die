//go:build linux && cgo && !nocgo && !rgfw && !drm && !sdl && !sdl3 && !android && !memory

// Copyright (C) 2026 crawter
// All rights reserved.

#include <stdlib.h>
#include "events_glfw.h"
#include "_cgo_export.h"

// These are GLFW's public opaque handle and callback declarations, matching
// the GLFW bundled with raylib-go. No GLFW or raylib internal layout is used.
typedef struct GLFWwindow GLFWwindow;
typedef void (*GLFWkeyfun)(GLFWwindow *, int, int, int, int);
typedef void (*GLFWmousebuttonfun)(GLFWwindow *, int, int, int);

extern GLFWwindow *glfwGetCurrentContext(void);
extern void *glfwGetWindowUserPointer(GLFWwindow *);
extern void glfwSetWindowUserPointer(GLFWwindow *, void *);
extern GLFWkeyfun glfwSetKeyCallback(GLFWwindow *, GLFWkeyfun);
extern GLFWmousebuttonfun glfwSetMouseButtonCallback(GLFWwindow *, GLFWmousebuttonfun);

enum ReceiptDevice { RECEIPT_KEYBOARD = 0, RECEIPT_MOUSE = 1 };

struct ReceiptInput {
    GLFWwindow *window;
    uintptr_t handle;
    GLFWkeyfun key;
    GLFWmousebuttonfun mouse;
};

static void receipt_key(GLFWwindow *window, int key, int scancode, int action, int mods)
{
    ReceiptInput *input = glfwGetWindowUserPointer(window);
    lastReceiptButtonEvent(input->handle, RECEIPT_KEYBOARD, key, action);
    if (input->key != NULL) input->key(window, key, scancode, action, mods);
}

static void receipt_mouse(GLFWwindow *window, int button, int action, int mods)
{
    ReceiptInput *input = glfwGetWindowUserPointer(window);
    lastReceiptButtonEvent(input->handle, RECEIPT_MOUSE, button, action);
    if (input->mouse != NULL) input->mouse(window, button, action, mods);
}

ReceiptInput *receipt_input_attach(uintptr_t handle)
{
    GLFWwindow *window = glfwGetCurrentContext();
    // Raylib's GLFW backend leaves the user pointer unused. Refuse another
    // owner rather than overwrite it or install a second callback chain.
    if (window == NULL || glfwGetWindowUserPointer(window) != NULL) return NULL;
    ReceiptInput *input = calloc(1, sizeof(*input));
    if (input == NULL) return NULL;
    input->window = window;
    input->handle = handle;
    glfwSetWindowUserPointer(window, input);
    input->key = glfwSetKeyCallback(window, receipt_key);
    input->mouse = glfwSetMouseButtonCallback(window, receipt_mouse);
    return input;
}

void receipt_input_detach(ReceiptInput *input)
{
    // The owning Go sampler calls this on the window thread before destroying
    // the window, and deletes the cgo handle only after detaching callbacks.
    glfwSetKeyCallback(input->window, input->key);
    glfwSetMouseButtonCallback(input->window, input->mouse);
    glfwSetWindowUserPointer(input->window, NULL);
    free(input);
}
