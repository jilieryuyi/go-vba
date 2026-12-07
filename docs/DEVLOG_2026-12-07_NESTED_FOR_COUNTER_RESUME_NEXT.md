# 2026-12-07 — nested For counter advancement with Resume Next

## Change

Added an interpreter-level regression for a nested `For` loop where the inner control variable is declared as `Integer` and begins at its maximum value. The body completes, but the implicit increment performed by `Next` overflows.

The procedure handles the error with `On Error GoTo` and `Resume Next`. The test verifies that:

- the completed inner-loop body is not replayed;
- the failed inner `Next` operation is skipped and the inner loop terminates;
- execution continues with the statement after the inner loop;
- the enclosing `For` loop advances and executes its next iteration;
- each inner-loop overflow is handled exactly once;
- the final statement executes and no loop continuation or active handler state leaks.

## Scope

This is regression coverage for the existing resumable counter-advancement implementation. It does not change runtime behavior or claim complete VBA `For` semantics.

## Validation

The test has been committed but has not been executed in this session. The current environment has no checkout of this repository available for local Go commands. Recent Actions runs have repeatedly failed before job steps were assigned; check for an actual runner execution before reporting formatting, compilation, tests, race, vet, or Windows Automation as passed.

## Next

Run the focused interpreter test and the complete Go 1.23 Linux/Windows CI suite. If the test exposes a defect, preserve the distinction between the failed inner `Next` operation and the enclosing loop continuation.
