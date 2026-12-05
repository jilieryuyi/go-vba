# Repeated Resume with nested loop exits

Date: 2026-12-05

## Coverage added

Added two interpreter-level integration regressions in `internal/interpreter/foreach_test.go`:

- `TestNestedForEachRepeatedResumeFaultHonorsInnerExitFor`: two nested For Each loops; the inner body faults twice at the same expression, then resumes successfully and reaches `Exit For`. Expected body count is 4, accumulated total is 9, and the handler runs twice. These values verify that the inner loop exits at the intended item while the outer enumerator continues.
- `TestDoContainingForEachRepeatedResumeFaultHonorsExitDo`: a Do loop contains a For Each; a repeated inner fault is repaired, then `Exit Do` must leave the enclosing Do rather than merely the For Each. Expected body count is 2, total is 3, and the handler runs twice.

Both tests also assert that no stale loop continuation remains after successful completion.

## Validation

Commits were pushed to `main`; no local test execution is available in this workflow. Check Actions for runner allocation. A job that fails with `runner_id=0` and zero steps has not run the Go tests.

## Next

Inspect Actions for an actual runner start. If tests run, address any failures. Then add Resume Next variants for these exit interactions and audit continuation cleanup on Resume label, procedure return, and normal loop completion.
