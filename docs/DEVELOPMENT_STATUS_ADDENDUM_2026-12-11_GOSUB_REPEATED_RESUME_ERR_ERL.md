# Development status addendum — Err.Erl across repeated Resume in GoSub

Date: 2026-12-11

## Change

Added `internal/interpreter/gosub_repeated_resume_err_erl_reentry_test.go`.

The regression combines three recovery dimensions in one procedure:

- A numbered statement (line 100) inside a GoSub worker raises division-by-zero.
- The first handler invocation executes bare `Resume`, retrying the same statement and causing a second failure.
- The re-entered handler observes `Err.Erl` and `Err.Number`, repairs the divisor, and resumes successfully.

The test checks that the second handler activation still observes source line 100, that the worker tail and GoSub return execute exactly once after successful recovery, and that procedure, handler, continuation, and GoSub state are cleared.

## Commit

- `2bd6a9a0ec05129d27b97843269e6baaa24969ae` — add repeated-Resume Err.Erl regression coverage inside GoSub.

## Validation

The test was committed but has not been executed in this session. GitHub Actions runs have reported failed jobs without exposing step details (`steps: null`), so the failure cause cannot currently be attributed to this test or to a specific runner setup.

## Next

- Obtain actionable CI logs or reproduce the test with a local Go toolchain.
- If the regression passes, extend the same invariant to nested procedure calls and recursive activations.
