# External event object-argument ownership — 2026-12-11

## Problem

`EvaluationContext.SubscribeEvent` previously copied each callback argument with `Variant.Clone()`. That is a value/borrowed copy: it deliberately drops owned-object lease metadata. Nested arrays and UDT values were isolated, but object leaves could still depend on the event source's borrowed reference lifetime while the handler was executing.

## Implementation

- Replaced the borrowed clone at the public external EventSource boundary with `cloneEnvironmentOwnedObjectReferences(c.Variables, argument)`.
- Each object leaf, including leaves nested in arrays and UDT values, is now retained against the receiving Context's root Environment owner token.
- The copied event payload remains callback-scoped. `invokeExternalEventHandler` releases the copied Variant graphs in reverse acquisition order after the handler returns; its defer also runs while a handler panic unwinds.
- Failed callback-argument releases transfer the exact Variant graph to `pendingVariantCleanup` with a tracked cleanup token. Context.Close retries that release before Environment teardown.
- Failed partial clone rollback is transferred through the existing `retainPendingCloneCleanup` path.

## Regression coverage

Added to `internal/interpreter/context_event_callback_admission_test.go`:

1. Direct object event argument is retained by the receiving Environment token and released once after the callback.
2. Object references nested inside a Variant array receive the same ownership treatment.
3. A failed callback-argument Release is retained and successfully retried by Context.Close.
4. An object nested in a UDT field is retained and released.
5. If the handler panics while argument Release also fails, the failed release remains queued and Context.Close retries it.

Commits:
- Implementation: `d5601103ddedf26591eb09c1bdb62a35cc221f31`.
- Regression tests: `1ac901b06dcc710eed51aa32060379c0c3a4167c`.

## Validation status

The push workflow for test commit `1ac901b06dcc710eed51aa32060379c0c3a4167c` created run `48703038016` (#22713). Both Go 1.23 jobs completed as failed, but the Jobs API returned empty step lists; job-log downloads returned `BlobNotFound` (404). This is not evidence that the Go source or tests failed, and it is not a passing validation result.

No local Go execution was available in this session. Therefore gofmt, compilation, focused tests, `go test ./...`, `go test -race ./...`, `go vet ./...`, and Windows native Automation remain unverified.

## Next

- Restore actionable GitHub Actions runner assignment/logs and run the full required validation matrix.
- Audit AutomationEventSource's metadata-rich argument path separately. Its DispatchReference values are callback-scoped borrows by contract; verify that the adapter keeps them apartment-accessible until synchronous dispatch returns and that the interpreter never stores them beyond the callback.
- Add panic-path and nested UDT object-argument regressions, including release failure during panic unwinding.

## Latest validation attempt after expanded regressions

- Test commit: `3aabb468cd0a377dc260593cebc560f64a491396`.
- Actions run: `48703367255` (#22719), completed with both Go 1.23 jobs failed.
- The Jobs API returned empty step lists for both jobs. No checkout, setup, formatting, compilation, tests, race, vet, or Windows test execution is evidenced. Validation remains unverified.
