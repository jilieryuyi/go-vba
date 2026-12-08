# Development plan addendum — Static alias handoff and Class_Terminate reset boundary

Date: 2026-12-09

- [x] Ensure successful shared Module Static Environment cleanup removes all aliases before a callback-enqueued cleanup handoff returns.
- [x] Verify shared aliases are removed exactly once and no duplicate Environment close is required on retry.
- [x] Verify Class_Terminate cannot recursively reset Module Static scopes during context teardown.
- [ ] Audit aliases shared between moduleRuntime.staticLocals and EvaluationContext.staticLocals.
- [ ] Cover mixed shared-scope release failures plus callback-enqueued cleanup across multiple modules.
- [ ] Run focused tests, `go test ./...`, `go vet ./...`, and race validation with accessible CI logs.

Acceptance: a successfully closed shared Static Environment has no stale registry aliases, even when a callback transfers new cleanup work; failed environments retain every alias needed for retry.
