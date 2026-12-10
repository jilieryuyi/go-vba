# Nested UDT StageArray validation plan — 2026-12-10

- [x] Cover direct native object in an array element and metadata default.
- [x] Cover nested UDT object field ownership through StageArray.
- [x] Cover object-array nested inside a UDT nested inside the outer array.
- [x] Assert object identity is preserved at every graph depth.
- [x] Assert source and callback leases are independent and released exactly once.
- [ ] Run focused host adapter tests on an assigned Go 1.23 runner.
- [ ] Run full Go tests, race detector, vet, gofmt verification, and Windows Automation with actual step logs.
- [ ] Add failure injection for partial recursive retain (a later nested leaf fails to retain) and verify all earlier leaves are rolled back without losing retry obligations.
- [ ] Exercise the same nested graph through transactional ReadArray -> interpreter stage -> StageArray -> Commit/Rollback teardown.
