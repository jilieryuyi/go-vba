# 2026-12-08 — Native ByRef callback panic containment

- [x] Route native ByRef caller reads through the guarded dispatch callback boundary.
- [x] Route native ByRef caller writes through the guarded dispatch callback boundary.
- [x] Add Windows/amd64 regression coverage for both callback directions.
- [ ] Execute Windows/amd64 focused regressions.
- [ ] Execute full Go suite, race detector, and vet.
- [ ] Confirm CI runner logs and native Automation matrix.

Implementation: `2b9cd2ce`.
Tests: `7b5d0b3b`.
Devlog: [DEVLOG_2026-12-08_NATIVE_BYREF_CALLBACK_PANIC_CONTAINMENT.md](DEVLOG_2026-12-08_NATIVE_BYREF_CALLBACK_PANIC_CONTAINMENT.md).

Execution remains unverified.
