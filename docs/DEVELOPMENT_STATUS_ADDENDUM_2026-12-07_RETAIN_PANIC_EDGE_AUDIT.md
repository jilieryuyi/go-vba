# Development status addendum — Automation retain/rollback edge audit (2026-12-07)

## Scope

Continue the Automation ownership hardening work after the reverse-acquisition cleanup retry coverage. This addendum records the next bounded implementation slice; it does not claim that the cases below are implemented or verified.

## Next implementation slice

1. Audit every `RetainObjectReference` / AddRef acquisition boundary that can return both a non-nil lease and an error. Treat the lease as an acquired resource even when the accompanying error is non-nil; rollback must attempt its release and preserve a failed release as retryable cleanup.
2. Add a deterministic regression where acquisition of an earlier reference succeeds, a later retain returns a partial lease plus an error, and rollback of both references has independently injected failures. Assert reverse acquisition release order, no double release of successful leaves, and retry drainage.
3. Add the corresponding panic case: a later retain panics after earlier acquisition, while rollback release also panics. Preserve the original acquisition panic as the primary cause and keep every failed/unattempted cleanup obligation inspectable and retryable.
4. Audit nested Array/UDT cloning and ownership-scope construction to ensure they use the same partial-lease rule and do not lose cleanup state while wrapping errors.
5. Run focused tests, `go test ./...`, `go test -race ./...`, `go vet ./...`, and Windows native Automation tests on runners that actually execute steps. A workflow result with `runner_id=0`, no steps, or unavailable logs is infrastructure evidence only, not a passing or failing Go test result.

## Acceptance criteria

- Every successfully acquired lease is either transferred exactly once or represented by a cleanup obligation.
- A lease returned together with an error is never silently discarded.
- Rollback continues after an individual release error or panic.
- Original acquisition failures and rollback failures remain discoverable through `errors.Is` / `errors.As` or the documented panic error boundary.
- Retry does not repeat successfully completed releases and drains retained obligations in deterministic reverse-acquisition order.
- No Office document engine functionality is added to the language runtime; Office integration remains behind the Host Adapter boundary.

## Verification

Planning/status record only. No source implementation or test execution is claimed by this addendum.
