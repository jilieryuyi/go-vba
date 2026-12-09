# Development status addendum — Host ByRef panic causes

Date: 2026-12-09

## Completed

- [x] Preserved error-valued panic causes from Host ByRef recovery Write callbacks.
- [x] Added `Unwrap` to `HostByRefCompensationPanicError`.
- [x] Added regression coverage for `errors.Is`, `errors.As`, argument index, retained task state, and retry completion.
- [x] Kept the original retry/cleanup ownership behavior unchanged.

Runtime commit: `3de62a7`.
Test commit: `6fcc56e`.

## Validation pending

- [ ] gofmt
- [ ] focused interpreter tests
- [ ] race detector
- [ ] full test suite
- [ ] go vet
- [ ] Windows native Automation
