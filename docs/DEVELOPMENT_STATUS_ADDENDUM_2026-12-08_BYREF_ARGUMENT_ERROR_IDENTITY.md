# 2026-12-08 — ByRef argument error identity

- [x] Preserve the original lvalue-resolution cause when a ByRef argument cannot be bound.
- [x] Keep `ErrUnsupportedArgument` discoverable for compatibility.
- [x] Add regression coverage for `ErrUnknownVariable` propagation.
- [ ] Run focused interpreter tests.
- [ ] Run full Go suite, race detector, and vet.

Implementation: `86857853`.
Regression: `f07dfc02`.
Devlog: [DEVLOG_2026-12-08_BYREF_ARGUMENT_ERROR_IDENTITY.md](DEVLOG_2026-12-08_BYREF_ARGUMENT_ERROR_IDENTITY.md).

Execution remains unverified.
