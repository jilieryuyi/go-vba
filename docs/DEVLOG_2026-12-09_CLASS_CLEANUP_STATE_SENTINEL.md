# P10-15 — Class instance cleanup state sentinel

Date: 2026-12-09

## Change

Added exported `ErrClassInstanceCleanupPending` to distinguish incomplete VBA Class instance disposal from pre-class Host cleanup failures.

`EvaluationContext.Close` now joins this sentinel whenever registered Class instances remain after the disposal pass, or a Class instance is discovered after dependent context teardown callbacks run. Existing concrete errors remain discoverable through `errors.Is` / `errors.As`.

## Regression coverage

- Extended the pending ByRef recovery test to require both `ErrClassInstanceByRefRecoveryPending` and `ErrClassInstanceCleanupPending`.
- Extended the pre-class Host cleanup queue matrix to assert Host failures match `ErrHostCleanupPending` and do not match the Class instance sentinel.

These checks keep the recovery phases distinct for Host adapters and embedding applications.

## Commits

- Sentinel and Close classification: `88863c2`
- Formatting correction: `17573d2`
- Class recovery sentinel assertion: `99fcb2e`
- Host/class classification regression: `c1c18ff`

## Verification

GitHub file reads confirm the source and test updates are present on the default branch. No test runner or CI result is available for these commits in this session. Run `go test ./internal/interpreter`, `go test ./...`, `go test -race ./...`, and `go vet ./...` before treating the batch as verified.
