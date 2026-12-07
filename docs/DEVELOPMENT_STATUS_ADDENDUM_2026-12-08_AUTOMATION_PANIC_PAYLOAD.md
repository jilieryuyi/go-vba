# Development status addendum — Automation panic payload preservation (2026-12-08)

- [x] Preserve the original non-error panic payload from Automation clone providers in a typed error.
- [x] Keep error-valued panic payloads discoverable through errors.Is and errors.As.
- [x] Preserve reverse-order rollback when an earlier acquired COM reference panics during Release.
- [x] Retain failed rollback cleanup for explicit retry and verify successful retry is idempotent in regression coverage.
- [ ] Execute focused runtime tests and go test ./... on an allocated runner.
- [ ] Execute go test -race ./..., go vet ./..., and Windows native Automation tests.

Implementation: AutomationPanicError in internal/runtime/automation_value.go.
Regression: TestCloneOwnedAutomationValuePreservesNonErrorPanicPayloadAndRollbackRetry.

Commits: production 48e493d9f5eab1389b5758eead01e297da4c58d9; regression b230bce5b6108ba2c079d4133db3918c715eacb8.

## CI observation

The push workflow for the production commit (run 47868134279) failed before runner allocation. Both Linux and Windows jobs reported runner_id=0 and steps=[]. No Go formatting, compilation, tests, race detector, vet, or native Automation checks executed. This is an infrastructure startup failure and must not be represented as a source-level failure or a passing validation.
