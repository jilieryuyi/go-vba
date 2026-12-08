# Development plan addendum — DispatchReference lease adapter inventory

Date: 2026-12-09

## P10-3 — production caller-storage lease integration

- [x] Define the optional lease's exact scope and distinguish it from IDispatch pointer ownership and multi-argument transaction atomicity.
- [x] Specify adapter semantics for atomic acquisition versus invalidation, same-target writes, deterministic Close, COM apartment affinity, and partial-write reporting.
- [x] Record the current evidence boundary: Windows native callback routing is covered by a fixture, not a production adapter.
- [ ] Inventory every concrete production `DispatchReference` implementation and classify its backing storage and lifetime.
- [ ] For each eligible implementation, add lease acquisition/write/Close with apartment-safe synchronization and deterministic cleanup.
- [ ] Add native conformance tests for concurrent invalidation, rebinding, Write/Close failure, and compensation.
- [ ] For ineligible implementations, document why lifecycle validation plus legacy Write remains the correct contract.
- [ ] Run focused Windows/amd64 tests and the complete Go 1.23 Linux/Windows suites on functioning runners. A runner-allocation failure is not a test result.
