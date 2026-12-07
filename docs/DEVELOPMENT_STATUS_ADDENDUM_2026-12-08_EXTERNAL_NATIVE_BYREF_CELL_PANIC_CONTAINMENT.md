# 2026-12-08 — External native ByRef cell callback boundary

- [x] Route external AutomationReference writes through the panic-containing helper.
- [x] Add Windows/amd64 regression for a panicking external cell.
- [ ] Execute focused Windows/amd64 regression.
- [ ] Execute full Go suite, race detector, and vet.
- [ ] Inspect CI runner logs when available.

Production fix: `aaadb0ee`.
Regression: `91b38afb`.
Devlog: [DEVLOG_2026-12-08_EXTERNAL_NATIVE_BYREF_CELL_PANIC_CONTAINMENT.md](DEVLOG_2026-12-08_EXTERNAL_NATIVE_BYREF_CELL_PANIC_CONTAINMENT.md).

Execution remains unverified.
