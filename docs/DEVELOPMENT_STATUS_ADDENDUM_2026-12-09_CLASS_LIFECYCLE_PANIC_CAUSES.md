# Development status addendum — class lifecycle panic causes

Date: 2026-12-09

## Completed

- [x] Typed panic errors for Class_Initialize and Class_Terminate.
- [x] Original error-valued panic causes preserved through Unwrap.
- [x] Safe panic payload formatting retained.
- [x] Regression tests for both lifecycle callback boundaries.
- [x] Existing one-shot Terminate and independent cleanup retry behavior left unchanged.

Runtime commit: `188bf42`.
Test commit: `add71f8`.

## Validation pending

- [ ] gofmt
- [ ] focused lifecycle tests
- [ ] interpreter race tests
- [ ] full test suite
- [ ] go vet
- [ ] Windows native Automation
