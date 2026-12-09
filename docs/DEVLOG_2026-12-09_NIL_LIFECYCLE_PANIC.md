# Nil lifecycle panic containment

Date: 2026-12-09

## Finding

Class_Initialize and Class_Terminate panic boundaries used recover() != nil to detect panics. Under legacy nil-panic behavior (GODEBUG=panicnil=1), panic(nil) can make recover return nil and bypass that check.

## Change

Both boundaries now use an explicit completion flag. The deferred handler converts every abnormal exit, including a nil panic payload, into classLifecyclePanicError. Normal callback returns set the completion flag and preserve the callback's returned error unchanged.

## Tests

Added nil-panic containment tests for both lifecycle stages and normal-return controls.

Runtime: 1c01bb89660bc92d2f19b5ebb0b01eaed6ab75af
Tests: 7b4422bbded56c0b027b4c39186baf0ecab193b5

Go formatting and tests were not executed in this session; validation remains pending.
