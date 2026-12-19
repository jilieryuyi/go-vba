# DBCS Random String Put/Get integration — 2026-12-19

- [x] Added source-level Random String Put/Get integration coverage using the existing DBCS test codec.
- [x] Verified the current byte-level contract in the regression: descriptor `02 00`, payload `81 40`, record length 8, zero-initialized provider extension, and cursor at the next record.
- [x] Added malformed DBCS Get integration case; destination remains unchanged on decode failure.
- [x] Kept both cases in `internal/interpreter/get_put_file_test.go`; no new test file.
- [ ] Execute focused regression and `go test ./...` on a functioning runner.
- [ ] Obtain reference-runtime evidence for Random String descriptor units under DBCS; current encoded-byte-length behavior remains provisional.
- Test commit: `40679aae535eba83ddd38d7278cfcdf91187e7fd`.
- CI run associated with the test commit has not yet been confirmed. Do not claim passing tests.
- Scope: closes a source-level integration-test gap only. LP-02/LP-03/LP-06 remain in progress; overall protocol coverage is not yet quantified.
