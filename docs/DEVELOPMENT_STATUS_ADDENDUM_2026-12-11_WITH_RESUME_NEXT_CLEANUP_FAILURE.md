# With receiver cleanup failure under Resume Next

Date: 2026-12-11

- Added `TestWithReceiverCleanupFailureUnderResumeNextContinuesAndRetries`.
- Covers a Property Get-backed Host receiver whose temporary object-reference Release fails once while the enclosing procedure uses `On Error Resume Next`.
- Verifies continuation after the With statement, preservation of the pending cleanup obligation, balanced execution/With stacks, and successful retry during `EvaluationContext.Close`.
- Commit: `7b9135d0a6067304da375e61a5f7b5bab9b678da`.
- Validation is pending. No local gofmt, compile, test, race, vet, or CI pass is claimed.
- Next: inspect the workflow result; then add the complementary case where a With receiver cleanup failure occurs while a Resume continuation is being transferred, ensuring the borrowed continuation stack never outlives its tracked receiver owner.
