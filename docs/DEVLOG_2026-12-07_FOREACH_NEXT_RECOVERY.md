# For Each enumerator Next-error recovery

Date: 2026-12-07

## Defect

The interpreter preserved a host `For Each` enumerator when an error occurred in the loop body, but a failure returned directly by `Enumerator.Next()` escaped without installing a loop continuation. A subsequent `Resume` could therefore replay the For Each statement and call `VBAForEach` again, losing the original enumerator position.

The same gap existed when assigning a yielded element to the loop variable: the enumerator had advanced, but the yielded value was not retained for a retry.

## Implementation

- Refactored the host/array For Each iteration into an explicit element-processing phase.
- A failed `Next()` now registers a continuation that retains and resumes the exact enumerator instance.
- A failed loop-variable assignment retains the already-yielded element. `Resume` retries the assignment; `Resume Next` abandons that element and advances the same enumerator.
- Existing body-level Resume/Resume Next composition and Exit For handling remain in the element-processing phase.

## Regression tests

Added `internal/interpreter/foreach_resume_next_error_test.go`:

- `TestForEachResumeRetriesTransientEnumeratorNextWithoutRestart`
- `TestForEachResumeNextSkipsTransientEnumeratorNextWithoutRestart`

Both inject a one-shot failure from the first `Next()`, then assert all three values are visited, the total is correct, the handler runs once, and `VBAForEach` is called exactly once.

## Commits

- Runtime continuation fix: `4bc3f3a8a835569a46c314ad4924107d2adb9bfa`
- Regression tests: `e700e9ba770998d18b976cb042b29c81b94fd234`

## Verification

No local Go commands were run. No push workflow run or combined status was returned for the test commit at the time of this update. Formatting, compilation, focused tests, full tests, race, vet, and Windows native Automation remain unverified.

## CI follow-up

- Workflow run `47739698260` was created for the latest README push. Both Go 1.23 Linux and Windows jobs failed without job steps or downloadable logs (`steps: null`, `logs_url: null`). Re-running failed jobs (attempt 2) produced the same pre-step failure.
- This provides no evidence that the Go code failed or passed; the new implementation and tests remain unverified until Actions jobs actually execute.

## Follow-up source review

- A second source pass found that the For Each control-variable assignment call had no implementation in the interpreter package. Added `assignForEachValue` to apply `SetAssignment` for object elements and `LetAssignment` for scalar/Variant values, delegating to the normal variable assignment path.
- Corrected the new regression test to inspect the procedure-scoped `resumeState.handlerActive` field only; `EvaluationContext` has no top-level `handlerActive` field.
- Follow-up runtime commit: `f15853c9fa54a062c21515fc6188dcc5128ff705`; test assertion correction: `2a438c9b35307ca5c1ae960eada4fc471821e11d`.
- Latest Actions run `47740258501` again failed before steps/logs were available on both Linux and Windows jobs. No code-level test result is available.

- Follow-up continuation correction: when `Resume` successfully retries assignment of a previously yielded element, the continuation now advances through the rest of the enumerator. Without this, the loop could stop after the recovered element. Commit: `ca7d05d7101a89dfd206bd303fe100b16956c3e7`.

## Latest CI observation

- Workflow run `47740476046` for the latest documentation commit completed with both Linux and Windows jobs failed before any steps/logs (`steps: null`, `logs_url: null`). No compiler/test execution evidence is available.

## Object-reference assignment edge case

- Corrected `assignForEachValue`: both `ObjectKind` and `NothingKind` now use `SetAssignment`. In VBA, `Nothing` is an object-reference value and must not be sent through Let assignment.
- Added direct regression coverage for assigning both an object and `Nothing` to a For Each control variable.
- Commits: tests `23554b09de38ba0c8faee5586e5c7608f299f1fe`; runtime `bfac4f035e0e162d3ffcbfb7bae3735cb491eee8`.
- Tests have not been executed locally; CI result is pending.

- Added an integration regression that iterates an array containing `Nothing` followed by an object, confirming both elements are accepted and the final object reference is preserved. Test commit: `20efb3047abca52765323d97cf3a1dbdea11e442`.

## CI follow-up — latest run

- Run `47741064727` for the latest documentation push failed both Linux Go 1.23 and Windows native Automation jobs before any steps/logs (`steps: null`, `logs_url: null`). This is the same runner-startup failure pattern; no code-level result was produced.
