# Host transaction Close panic regression

## Change

Added `TestHostProcedureClosePanicPreservesCommittedValuesAndRestoresContext` to `internal/interpreter/host_procedure_transaction_test.go`.

The test runs a real Host ByRef procedure through the atomic transaction coordinator. Commit succeeds and publishes the new value; the adapter then panics from Close. Assertions verify:
- The returned error contains the structured transaction Close panic diagnostic.
- The committed Host value remains published.
- The lifecycle is exactly Begin=1, Commit=1, Rollback=0, Close=1.
- The previous `currentModule` is restored.
- The Host invocation reentrancy guard is cleared.

This distinguishes post-commit resource-close failure from a failed or unknown Commit outcome. A Close panic must not trigger Rollback after successful publication.

## CI investigation

The previous workflow run's job-log download returned a storage `BlobNotFound` response, and the job-steps endpoint returned empty step arrays. The failure root cause therefore remains undetermined; it is not classified as either a source failure or a runner-allocation failure.

## Verification

Test and documentation changes are committed to `main`. No successful local Go test output is confirmed.
