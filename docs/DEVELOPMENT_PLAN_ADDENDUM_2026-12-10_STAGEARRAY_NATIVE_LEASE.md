# StageArray native lease plan — 2026-12-10

- [x] Verify StageArray callback receives an independently retained object-bearing array snapshot.
- [x] Verify metadata ElementDefault receives a separate independently retained snapshot.
- [x] Verify callback success releases both temporary leases without releasing caller-owned values.
- [x] Verify callback error plus failed Release preserves both cleanup obligations.
- [x] Verify adapter Close retries pending callback snapshots before Host transaction Close.
- [x] Verify callback panic is contained and temporary leases are released.
- [ ] Run focused host adapter tests on an assigned Go 1.23 runner.
- [ ] Run full `go test ./...`, `go test -race ./...`, `go vet ./...`, repository-wide gofmt, and Windows Automation validation with actionable logs.
- [ ] Extend public StageArray coverage to nested UDT fields and mixed ordinary Host/native object arrays.
