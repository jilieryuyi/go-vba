# Development status addendum — Automation ByRef cell LIFO retry (2026-12-07)

- Runtime change: pending AutomationOwnedReferenceCell values are now released in reverse acquisition order; failed entries are restored to acquisition order before reentrant queue merging.
- Regression: automation_owned_reference_cell_lifo_retry_test.go covers three sequentially failed releases, the expected C/B/A retry order, complete queue drainage, and idempotency.
- Commits: test a86764f1; runtime fix 2106d99c; devlog 4ab0b98d; session handoff ca224b15; README devlog/handoff index 5c471185; status index bfa1644c.
- Verification: GitHub Actions run 47774023013 failed both Linux and Windows jobs before any steps were created (steps=null, logs_url=null). No Go command ran. Formatting, compilation, focused tests, full tests, race, vet, and Windows Automation remain unverified.
- Next: validate the retry-order fix on a functioning runner; then cover mixed failed owners plus reentrant registrations and resume the interpreter's nested For Each / Resume compatibility work.
