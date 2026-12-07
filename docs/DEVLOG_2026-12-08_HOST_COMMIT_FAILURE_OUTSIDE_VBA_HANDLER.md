# 2026-12-08 — Host Commit failure stays outside VBA On Error

## Regression

Added `TestHostCommitFailureIsNotSwallowedByCalleeResumeNext` to `internal/interpreter/host_procedure_transaction_error_handler_test.go`.

The public VBA procedure enables `On Error Resume Next`, mutates its Host ByRef parameter, and triggers an unknown-identifier error that it handles locally. After the VBA procedure returns successfully, the Host adapter rejects Commit.

The test asserts:

- The handled `ErrUnknownIdentifier` does not escape as the invocation result.
- The later Host Commit failure is still returned and discoverable with `errors.Is`.
- The result exposes `HostArgumentTransactionError` with a definite `commit-failed` outcome.
- Commit is attempted once; no automatic Rollback is issued after Commit dispatch; Close succeeds once.
- The Host value remains unchanged in the fixture because Commit rejected publication.

## Semantic boundary

VBA's procedure-local error handler governs errors raised while executing that procedure. Host transaction Commit is an invocation-finalization operation performed after the procedure has returned. A successful `On Error Resume Next` handler must not swallow an error from this later phase.

This also distinguishes a definite adapter Commit rejection from an unknown publication outcome (for example, a transport failure or panic after dispatch). The latter remains separately represented by `commit-outcome-unknown`.

## Commit and verification

- `b80fcb1c` — add public-invocation regression.
- Committed but not executed. No gofmt, focused/full tests, race, vet, or Windows/amd64 pass is claimed.

## Next

- Add the corresponding `On Error GoTo` + `Resume Next` procedure-level test with a Host Commit failure.
- Validate on Go 1.23 and Windows runners that publish actionable logs.

Added a second regression, `TestHostCommitFailureIsNotSwallowedAfterGoToResumeNextHandler`, covering `On Error GoTo Handler` followed by `Resume Next`. It confirms the same post-procedure Commit boundary: the handled VBA error is not returned, while the Host Commit failure remains visible. Code commit: `5ce379f6`.
