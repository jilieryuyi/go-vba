# 2026-12-08 — Mixed VT_UNKNOWN / VT_DISPATCH cleanup regression

- [x] Add a two-cell transaction regression mixing `VT_UNKNOWN` and `VT_DISPATCH`.
- [x] Inject one independent Release failure for each interface family.
- [x] Assert both failures remain discoverable through `errors.Is`.
- [x] Assert commit publication is retained and cleanup retry does not republish.
- [x] Assert both cleanup obligations are retried and transaction lifecycle reaches committed/complete.
- [ ] Run focused regression on Go 1.23.
- [ ] Run `gofmt -l .`, `go test ./...`, `go test -race ./...`, and `go vet ./...`.
- [ ] Run Windows/amd64 native Automation matrix.

Test commit: `cd0e43c5`.
Devlog: [DEVLOG_2026-12-08_MIXED_DISPATCH_UNKNOWN_COMMIT_CLEANUP.md](DEVLOG_2026-12-08_MIXED_DISPATCH_UNKNOWN_COMMIT_CLEANUP.md).

Execution remains unverified; source presence is not a passing test result.
