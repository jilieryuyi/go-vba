# Development status addendum — recovery lease panic causes

Date: 2026-12-09

## Completed

- [x] Introduced a typed internal error for recovery lease acquisition/release panics.
- [x] Preserved error-valued panic payloads through `Unwrap`.
- [x] Added acquisition panic `errors.Is` / `errors.As` regression coverage.
- [x] Added release panic `errors.Is` / `errors.As` regression coverage.
- [x] Kept acquisition panic ownership semantics unchanged: adapters must clean resources not transferred through a returned release callback.

Runtime commit: `996d2f6`.
Test commit: `3c65ed4`.

## Validation pending

- [ ] gofmt
- [ ] focused tests
- [ ] race detector
- [ ] full tests
- [ ] vet
- [ ] Windows native Automation
