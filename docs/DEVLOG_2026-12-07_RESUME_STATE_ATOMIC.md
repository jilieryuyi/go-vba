# 2026-12-07 — Atomic Resume recovery-state coverage

## Change

Extended `internal/interpreter/resume_state_atomic_test.go` so the invalid
and valid named-Resume cases also cover the suspended GoSub return-frame stack
and saved With receiver stack.

The invalid-label case now verifies that label resolution happens before any
recovery state is consumed: nested continuation, retry continuation, loop
continuation, GoSub return frames, and With receivers all remain available.

The valid-label case verifies that jumping to an explicit Resume target
discards those suspended recovery resources rather than retaining stale
procedure-local state.

This is regression coverage for the state lifecycle; it does not change
production behavior.

## Commits

- `cb941db9a4bca3ec55d343570d79f1a2552b6064` — extend atomic state assertions
- `b7b0b016cf9c1d5f7d15be41b7376258a0a54ed3` — formatting cleanup

## Verification

Not run locally. GitHub Actions status is tracked separately; a job that
fails before runner allocation provides no Go test result.
