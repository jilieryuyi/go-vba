# 2026-12-08 — Direct native ByRef writeback panic containment

- [x] Add a panic boundary around callbacks installed through public `SetWriteback`.
- [x] Apply the boundary to single-argument `Sync`.
- [x] Apply the boundary to coordinated `SyncByReferences`.
- [x] Add Windows/amd64 regressions for both paths.
- [ ] Execute focused Windows/amd64 tests.
- [ ] Execute full Go suite, race detector, and vet.
- [ ] Inspect CI step logs when available.

Implementation: `be1590c5`, `af87449f`, `9920102d`.
Regression tests: `fd6a933b`.
Devlog: [DEVLOG_2026-12-08_DIRECT_NATIVE_BYREF_WRITEBACK_PANIC_CONTAINMENT.md](DEVLOG_2026-12-08_DIRECT_NATIVE_BYREF_WRITEBACK_PANIC_CONTAINMENT.md).

Execution remains unverified.
