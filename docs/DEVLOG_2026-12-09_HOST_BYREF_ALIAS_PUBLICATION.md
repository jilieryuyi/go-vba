# Host ByRef alias publication — 2026-12-09

## Change

The Host procedure invocation path now publishes staged alias values through `variable.publishStagedAliasSnapshot` instead of assigning directly to each alias cell's internal `value` field.

- Host procedure parameter cells are associated with their owning `EvaluationContext`, so retained cells enforce the same closing/closed guard as other context-bound proxies.
- The cell that initiated an assignment does not advance its revision a second time; `assignValue` has already advanced it.
- Other cells representing the same staged Host location advance their own revision when the shared staged value changes.
- Publication errors are returned through the write callback rather than silently ignored.

Commit: `31d262428387e0f089b9649e143d6f0b11801cfe`.

## Verification status

The change was committed directly to `main`. No local Go test execution was available in this workflow. The commit currently has no reported status checks, and the push workflow lookup returned no runs. Do not describe the change as tested or CI-passing.

## Required follow-up

1. Add an end-to-end Host procedure test with two distinct reference wrappers sharing one stable identity; verify both aliases observe the staged value and each revision advances exactly once.
2. Verify the writer cell's revision advances once, not twice.
3. Verify a retained parameter cell rejects publication after its owning context begins closing.
4. Exercise transaction-coordinator and non-transaction write-back paths separately. Do not assume this local staged-cell synchronization is the same as coordinator commit publication.
5. Re-run `gofmt`, `go test ./...`, and `go vet ./...` in an actual Go runner before marking the change verified.

## Architecture boundary

GoVBA remains the VBA language runtime. Office document and application kernel functionality stays in the user's existing Go Office kernel and is integrated later through a Host Adapter.


## Follow-up regression coverage

Added `TestHostProcedureTransactionPreservesAliasesAcrossDistinctWrappers` to `internal/interpreter/host_procedure_transaction_alias_test.go`.

The test constructs two distinct reference wrapper instances that expose the same stable Host location identity, then forwards both through a VBA procedure that writes through each alias. It asserts that the shared Host location receives the combined final value, the version advances exactly once, and the coordinator sees one Begin, one Commit, no Rollback, one Close, and one canonical location.

This specifically guards against accidentally treating wrapper pointer identity as storage identity. The test has been committed but has not been executed in a Go test runner; CI/test status remains unverified.


## Revision accounting hardening

Refactored the production alias synchronization loop into `publishStagedAliasGroup` in `internal/interpreter/environment.go`. The Host procedure write callback now delegates to this shared helper, making the writer-vs-sibling revision rule explicit and directly testable.

Added `TestPublishStagedAliasGroupAdvancesEachRevisionExactlyOnce` in `internal/interpreter/context_proxy_revision_lifecycle_test.go`. It verifies that the writer revision (already advanced by `assignValue`) is not incremented again, while a sibling alias advances once, and both snapshots receive the staged value.

Commits:
- `db231437efe3cd0ea9e745eb7dbe8be6c435b63d` — extract shared alias publisher.
- `7435634ce28d45981d2b45e2e5ce40453c12949c` — use helper in Host procedure path.
- `d85ed04ce0d40a45281d7554bb0ec52b9de03554` — add exact revision accounting test.

## CI investigation

The push workflow for commit `1eb3760af57b2705e9524b227054b5700f8c0cc0` was reported as failed for both Ubuntu and Windows jobs, but both job records had no runner assigned, no steps, and completed in approximately two seconds. The job-log endpoint returned an unavailable artifact error. This does not establish a Go source/test failure; it establishes that the run did not provide usable test evidence. Later commits have not yet returned a workflow run in the available query.

The new helper and regression test are committed but remain unverified until a runner executes `gofmt`, `go test ./...`, `go test -race ./...`, and `go vet ./...`.


## Assignment-path and closed-context regression coverage

Strengthened `TestPublishStagedAliasGroupAdvancesEachRevisionExactlyOnce` so it no longer simulates the writer revision increment manually. The test now invokes the real `variable.assignValue` path, with a Host-style `writeValue` callback delegating to `publishStagedAliasGroup`. This verifies the actual ordering contract: `assignValue` advances the writer revision before callback publication, while the sibling alias advances once.

The same test now closes the owning `EvaluationContext` and verifies a retained alias group cannot publish afterward: publication returns `ErrEvaluationContextClosed`, neither revision changes, and neither stored snapshot is mutated.

Commit:
- `9b0a999290a373b4535650561950e67fdb5729ea` — exercise alias publication through the assignment lifecycle.

The push-run query has not yet returned a workflow run for this commit. The test remains committed but not executed in this environment.


## Three-frame ByRef forwarding regression

Extended `TestHostProcedureTransactionPreservesForwardedScalarAliasesAcrossFrames` with a third VBA procedure frame:

`RelayAliases -> ForwardAliases -> IncrementAliases`.

Both parameters continue to refer to the same Host storage location throughout the nested calls. The existing assertions still require the final Host value to be 12, exactly one Host version publication, one transaction Begin/Commit/Close, no rollback, and one canonical transaction location.

This extends coverage beyond a single forwarding boundary without changing runtime behavior.

Commit:
- `86fa1be7f7af00ebb488e31a80391dff27e1de7d` — add three-frame Host ByRef alias forwarding coverage.

The GitHub Actions query has not returned a workflow run for this commit; execution remains unverified.


CI follow-up for `86fa1be7f7af00ebb488e31a80391dff27e1de7d`:
- Workflow run `48197175412` completed with failure for both Ubuntu and Windows jobs.
- The job records did not expose step details, and the job-log endpoint returned a missing log artifact (404 BlobNotFound).
- Therefore this run does not identify a failing Go test or compiler diagnostic. The new three-frame regression remains unverified; do not interpret the red status as proof that the source change failed.


## Mixed ByVal / ByRef Host argument semantics

Added `TestHostProcedureMixedByValAndByRefSameReferenceKeepsValueSemantics` to cover one adapter reference supplied simultaneously to a ByVal parameter and a ByRef parameter.

The procedure first changes its local ByVal snapshot, then uses that local value to update the ByRef parameter. The regression asserts that:
- the ByVal and ByRef parameters begin with independent value semantics despite sharing the same adapter reference;
- only the ByRef parameter publishes a Host write;
- the final Host value is 110 from an initial value of 5;
- the adapter observes two reads (one ByVal snapshot and one ByRef staging snapshot) and exactly one write.

This is a regression test for the existing Host invocation binding path; no Office-kernel behavior is introduced.


## Host ByVal mutable-payload isolation

A code review of the Host invocation binder found that the ByVal branch called `ArgumentReference.Read()` and passed the returned Variant directly into the procedure frame. Unlike the ParamArray branch, it did not clone the result at the Host boundary. An adapter returning an Array Variant backed by shared mutable storage could therefore expose its own storage to callee mutation.

Fixed the ByVal binding path in `host_procedure.go` to clone the Variant before constructing `ProjectProcedureArgument`.

Added `TestHostProcedureByValArrayClonesHostReadSnapshot`, which supplies an adapter-owned array through a ByVal parameter and mutates the callee's array element. The test requires the adapter's original element to remain unchanged and verifies one Host read with no Host write.

Commits:
- `c6acd19723945de7f8456442e9d8caabe384f8ea` — add mutable Host ByVal payload regression.
- `022bf133f0e594b9dd8ec39efaf60e0b3b4d4a63` — clone Host ByVal payload at the binding boundary.

This is a runtime ownership fix, not only additional coverage.


### ByVal Object slot semantics

Extended the Host ByVal boundary regressions with `TestHostProcedureByValObjectCopiesSlotAndPreservesObjectIdentity`. The procedure replaces its ByVal Object parameter with `Nothing`; the Host-owned variable slot must remain unchanged, while the object value observed by the callee starts with the same underlying object identity. The test also asserts exactly one Host read and no Host write.

Commit:
- `4d2b630af6fbbf0f23ae18c2892d4e95e00bc543` — cover Host ByVal Object slot-copy semantics.




## Host ByVal object-reference activation lifetime

Extended the Host ByVal regressions to cover explicit object-reference ownership, not only object identity and slot isolation.

- `TestHostProcedureByValObjectRetainsAndReleasesFrameLease` verifies a Host-read Object remains a borrowed identity snapshot at the adapter boundary, while the procedure activation acquires one independent `ObjectReferenceOwner` lease and releases it when the frame closes. Rebinding the local ByVal parameter to `Nothing` does not change the Host slot.
- `TestHostProcedureByValVariantArrayOwnsNestedObjectLease` verifies the same activation-scoped retain/release behavior for an object nested inside a Variant array.
- Both tests require one Host read and zero Host writes.

This follows the runtime ownership contract: `Variant.Clone` copies language payloads and preserves object identity but intentionally drops ownership leases; the procedure activation's `Environment.Declare` path then calls `CloneOwnedObjectReferences` to acquire independent owned references for the frame. Frame teardown releases those references, including nested array/UDT leaves. No Office-kernel behavior is introduced.

Commits:
- `a8304c49762bbb513dfa33c415cf2b8baf518115` — verify scalar Host ByVal object lease lifecycle.
- `e7fdbcc7ca188b44eae578a68a711d82381ecde5` — cover nested Variant-array object lease cleanup.

Verification remains pending: this workflow cannot run Go tests locally. Query GitHub Actions for these commits and inspect job logs; a failed run without runner steps/log artifacts is not evidence of a source-level test failure.


## Correction: Host ByVal arguments are values, not Host references

A follow-up review of `invokePublicProcedureWithHostArgumentsContext` found that the public Host entry point deliberately rejects `HostCallArgument.Reference` for ByVal parameters. Host references represent caller storage for ByRef only. The earlier ByVal lifecycle tests incorrectly supplied `Reference` and therefore did not model the supported API contract; their CI failures may be explained by this invalid setup, although unavailable runner logs prevent confirming that as the cause.

Corrected the regression tests to pass `HostCallArgument.Value` for ByVal arrays and objects. The tests now verify:
- caller array storage is unchanged after the callee mutates its ByVal copy;
- replacing a scalar ByVal Object parameter does not change the caller's object Variant or object identity;
- activation-scoped object-reference leases are retained and released for scalar Object values and nested objects in Variant arrays.

The correct boundary is: Host ByRef uses `Reference`; Host ByVal uses `Value`. The earlier notes describing a Host `Read` for ByVal are superseded by this section.

Correction commits:
- `3aa18ce8af6a47c38bf396adbb706c0cc2ddd114` — change ByVal test inputs from Host references to values.
- `bc1e76d3f62c55edca7f70baff1431b25cbebd65` — remove obsolete Host-reference test helper and correct test descriptions.


The Host staging implementation was also simplified in `cccfe647b9cab98fb80b5c894858f0a53a0914be`: ParamArray and ByVal branches now consume `HostCallArgument.Value` directly. The previously present conditional `Reference.Read()` branches were unreachable after the preflight rule rejected Host references for non-ByRef parameters; removing them makes the API contract explicit and prevents future accidental adapter reads for value arguments.
