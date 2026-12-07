# 2026-12-07 — Resume and Resume Next in mixed GoSub loops

## Change

Extended `internal/interpreter/gosub_mixed_loop_resume_test.go` with
`TestResumeNextInsideGoSubNestedInMixedLoopsPreservesBothLoops`.

The test complements the existing retry test with the other VBA recovery
policy. A worker raises an error while executing under an outer numeric
`For`, an inner `Do While`, and a GoSub return frame. The handler uses
`Resume Next`, so only the faulting statement is skipped; the remaining
worker statements must execute and the GoSub must return to the correct loop
body location.

Assertions cover:
- four worker and handler visits;
- correct accumulation using both enclosing loop variables;
- all four GoSub returns and both loop completions;
- no leaked procedure frames, handler state, GoSub frames, or Resume
  continuations.

No production change was made because this pass adds a distinct semantic
regression case rather than assuming a runtime defect.

## Commits

- `e3f504edf866915de01590d2d98711597d6bf234` — add Resume Next mixed-loop test
- `af3ba78a1fe1f992b3c1367da5cade4da1cecc1c` — correct Go source string escapes
- `f27a24b43f4fa779b01193b84c93d543e05ac0fa` — formatting cleanup

## Verification

Not run locally. GitHub Actions must reach and complete the Go test steps
before this coverage can be considered verified.
