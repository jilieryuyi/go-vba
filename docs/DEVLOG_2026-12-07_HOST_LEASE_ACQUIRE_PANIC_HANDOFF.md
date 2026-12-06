# Host lease acquisition panic cleanup handoff

Date: 2026-12-07

## Failure mode

`acquireHostArgumentLeases` already unwound previously acquired leases when a later adapter panicked. However, if one of those release callbacks failed, the function re-panicked a structured error containing the cleanup error but discarded the only closure capable of retrying the remaining release obligations.

## Implementation

- Extend `HostArgumentLeaseAcquirePanicError` with the exact retryable cleanup closure.
- Preserve the first cleanup error while retaining the closure's internal failed-only lease set.
- At the invocation boundary, catch only the structured acquisition panic, transfer its cleanup closure to `EvaluationContext`, then re-panic the same value.
- Context teardown retries the retained closure before class termination and other dependent resources.
- Document the adapter-side limitation: an acquisition callback that panics must not leave its currently attempted lease held without returning a release callback. The runtime can only clean up leases represented by a returned handle.

## Regression test

`TestHostProcedureTransfersFailedLeaseCleanupWhenLaterAcquirePanics` verifies a successful first acquisition, a panic in a later acquisition, a transient failure releasing the earlier lease, ownership transfer to the context, and successful retry during `Close`.

## Commits

- Panic cleanup handle: `d8d74e2a51046394bb6524f392fb4639e5e12f7d`
- Invocation ownership transfer: `0e2a7c07640b4576412c3c9ed022a0d40a405fb5`
- Integration regression: `b849ce2be5069d471a611545a4ccb141d46603ae`
- Public adapter contract: `ebfddd4dad51978f462152229b9fb6be94c4cbbc`

## Validation

No local Go toolchain verification is claimed. Inspect GitHub Actions for real runner assignment and test logs before treating this change as verified.

## CI result

Actions run `47686630287` for `main` head `312bbca4` completed with both Linux and Windows jobs unassigned (`runner_id=0`, empty steps). No Go compilation or tests ran. Local Go 1.23.2 is present, but the private repository is not checked out in the execution container; no local gofmt/test/race/vet result is claimed.
