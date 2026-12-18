// Copyright (C) 2026 crawter
// All rights reserved.

#ifndef LAST_RECEIPT_INPUT_EVENTS_H
#define LAST_RECEIPT_INPUT_EVENTS_H

#include <stdint.h>

typedef struct ReceiptInput ReceiptInput;

ReceiptInput *receipt_input_attach(uintptr_t handle);
void receipt_input_detach(ReceiptInput *input);

#endif
