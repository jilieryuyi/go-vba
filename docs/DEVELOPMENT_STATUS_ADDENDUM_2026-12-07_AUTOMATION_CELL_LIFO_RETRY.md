# Development status addendum — Automation ByRef cell LIFO retry (2026-12-07)

- Runtime change: pending AutomationOwnedReferenceCell values are now released in reverse acquisition order; failed entries are restored to acquisition order before reentrant queue merging.
- Regression: automation_owned_reference_cell_lifo_retry_test.go covers sequential A/B/C failures, C/B/A retry, idempotency, and reentrant registration of newer D while older A/B remain failed; the next retry must release D/B/A.
- Commits: test a86764f1; runtime fix 2106d99c; reentrant test c4063f27; reentrant devlog fe2acecc; interpreter tests 070fa722, fb5fc7cc, febc82a2; interpreter devlog 2d6e3f91; current handoff 062703b5; README index b44d15a6.
- Interpreter coverage: For Each control-variable writeback failures now have regression cases for Resume retry, Resume Next element skip, repeated Resume faults, and nested inner/outer enumerator preservation.
- Verification: Actions run 47774351000 for the reentrant runtime test failed both Linux and Windows jobs before any steps were created (steps=null, logs_url=null). No Go command ran. No successful test, formatting, race, vet, or Windows Automation result is available for the new interpreter tests either.
- Next: combine assignment writeback faults with nested body continuations and GoSub frames; then continue exact Resume retry semantics for nested Property Get/Let and broaden Err object compatibility.

- Added `internal/interpreter/class_event_unsubscribe_concurrency_test.go` (commit `1ebe5e9d`): 64 goroutines concurrently invoke the same class-event unsubscribe closure, followed by a post-race repeated call; the test asserts the listener registry is empty. This complements the existing test for concurrent subscription/snapshot churn by exercising contention on one unsubscribe handle. Devlog: `docs/DEVLOG_2026-12-07_EVENT_UNSUBSCRIBE_CONCURRENCY.md`. No push workflow run was returned for the test commit, so validation remains unconfirmed.
