# 2026-12-06 — Indexed UDT array fields in With

## Change

Implicit indexed members such as `.Items(0)` inside `With record` now use the same stable storage path as ordinary UDT fields.

- Indexed assignment resolves the active With UDT's field cell with `udtFieldCell`.
- The array element proxy is created from that field cell, so writes flow back through the UDT's declared field validation.
- Indexed reads obtain the field from the live UDT variable cell, not the receiver Variant captured when entering With.
- Object With indexed properties retain their existing registered external property / indexed-member dispatch path.

## Regression

Added `TestWithUDTImplicitArrayFieldElementReadWriteUsesLiveStorage`. It ReDims a UDT array field, assigns an element through `.Items(0)`, reads it again through the implicit With member, and verifies the original UDT field and the observed scalar both contain the updated value. It also checks that both With stacks are empty after execution.

## Validation

The code and test are committed to main. The repository's recent Actions jobs still fail before runner allocation (runner_id=0, steps=0); no test pass is claimed.
