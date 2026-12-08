# P10 — WithEvents source ownership

## Scope

Verify that a VBA WithEvents variable participates in normal object lifetime management and does not behave as a detached callback token.

## Acceptance criteria

- [x] Bind a live class object to a typed WithEvents field.
- [x] Drop the caller's ordinary alias while retaining the WithEvents binding.
- [x] Invoke the source through the bound field and observe a subscriber callback.
- [x] Prove the source has not terminated while the WithEvents field remains bound.
- [x] Detach the field and prove source termination occurs once.
- [x] Prove context teardown does not repeat termination.
- [ ] Execute the focused regression and full validation matrix on a runner with actionable logs.

## Compatibility rationale

VBA object variables own references to their assigned objects. A WithEvents field is still an object variable; its event subscription lifecycle is coupled to assignment and detachment, but the event registration must not replace or bypass ordinary object-reference ownership.

Implementation evidence: `internal/interpreter/with_events_ownership_test.go`.

Detailed record: `docs/DEVLOG_2026-12-08_WITH_EVENTS_SOURCE_OWNERSHIP.md`.
