# Development status addendum — partial lease plus later retain panic (2026-12-07)

- [x] Add a UDT regression with an earlier successful lease, a later non-nil partial lease plus error, and a subsequent Retain panic.
- [x] Inject independent failures into both rollback Release callbacks.
- [x] Assert reverse acquisition rollback order (Beta, Alpha).
- [x] Assert original Retain panic identity remains discoverable with `errors.Is`.
- [x] Assert pending rollback handle remains discoverable with `errors.As`.
- [x] Assert retry drains both leases and repeated retry is idempotent.
- [ ] Execute focused runtime test and full Go suite on an allocated runner.
- [ ] Execute race detector, vet, and Windows native Automation suite.

Test: `internal/runtime/object_reference_transaction_partial_lease_panic_test.go`.

Commit: `94f04da0595b383e7203ff010c78c18b4a19b75a`.

This is regression coverage for existing safeguards, not a production runtime change. No test execution is claimed.

## CI observation

Push workflow run `47845657888` (#13943) was associated with the test commit. Both `Test (Go 1.23)` and `Windows native Automation (Go 1.23)` concluded failure, but GitHub returned `steps: null` and `logs_url: null` for both jobs. Therefore no Go test command or Windows test execution can be confirmed, and the failure cause remains undiagnosed. This is not evidence of a source-level test failure or a passing validation.
