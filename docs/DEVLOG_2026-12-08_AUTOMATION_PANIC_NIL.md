# 2026-12-08 — Detect panic(nil) during Automation clone

## Change

- Replaced the recover-result nil check with an explicit completion flag. A normal return sets the flag; any panic leaves it unset and is converted into AutomationPanicError, even when recover returns nil.
- Extended the clone test double to panic with arbitrary payloads, including structured non-error values and nil.
- Added a subprocess regression launched with GODEBUG=panicnil=1 to exercise the legacy runtime behavior where recover returns nil for panic(nil).
- Kept clone rollback semantics unchanged: earlier acquired references are still released in reverse order, and failed Release callbacks remain retryable.

## Validation state

Not run locally. GitHub Actions has continued to fail before runner allocation (runner_id=0 and no job steps). The subprocess test is committed but not yet verified by an executing Go runner.
