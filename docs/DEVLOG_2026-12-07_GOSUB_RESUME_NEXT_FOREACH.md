# 2026-12-07 — Resume Next inside GoSub preserves For Each ownership

## Change

Added an interpreter regression for a procedure that owns a Host-backed `For Each` enumerator, enters a `GoSub` target for each item, raises a runtime division error inside that target, handles it with the procedure's `On Error GoTo` handler, and returns with `Resume Next`.

The test asserts that:

- each yielded item enters the GoSub target exactly once;
- the failed statement is skipped and the remaining GoSub statements execute;
- the GoSub `Return` resumes the statement after the GoSub call;
- all remaining enumerator items are visited without reacquiring the Host enumerator;
- the loop and GoSub continuation state and procedure activation stack are empty after completion.

## Scope

This is regression coverage for the interaction among procedure-local error handling, GoSub return frames, and Host-backed For Each continuation. It does not expand the public Host Adapter API or claim full VBA error-handler compatibility.

## Validation

The regression is committed, but it has not been executed in this session. No claim is made that gofmt, compilation, `go test ./...`, race, or vet passed. The current Actions history has returned failed jobs without usable step logs; a successful runner is still required.

## Next

Run the focused interpreter test and full Go 1.23 suite on a usable Linux runner, then add the corresponding native Windows verification. If the regression exposes a failure, fix the continuation ownership at the narrowest interpreter boundary and preserve the existing enumerator rather than restarting it.


## Follow-up correction

Commit `72476e49` corrects the Go test fixture's escaped newline sequences. The test now passes actual line breaks to the VBA source parser. The earlier failed Actions run was triggered by the pre-correction commit and is not evidence about this corrected revision. A fresh workflow run was not yet visible when this record was updated.


## Nested GoSub follow-up

The regression's arithmetic expectation was corrected: the first division fails and is skipped by Resume Next; the next two items contribute 2 and 3, yielding 5. The test now also observes `Err.Number` immediately after resumption and expects it to be cleared.

A second test, `TestForEachResumeNextInsideNestedGoSubPreservesAllReturnFrames`, exercises the same recovery from the inner of two nested GoSub targets. It verifies that the inner and outer tails both execute, both Return frames are consumed, the outer loop advances without reacquiring the Host enumerator, and procedure execution state is cleaned up.

Commits: `a71f3034`, `e0292ae7`. CI has not yet surfaced a run for these revisions, so the tests are committed but not reported as passing.


## Procedure recovery-state snapshot isolation

Procedure activation previously saved `resumeExecutionState` with a plain struct assignment. That copied slice headers without isolating their backing arrays or nested GoSub label maps. Added a dedicated `clone()` method and switched the procedure-boundary snapshot to use it.

The snapshot independently owns continuation and retry statement slices, GoSub return-frame statement slices and label maps, and saved With receiver/With-cell slices. The continuation callback remains the same function value, and With-cell pointers intentionally preserve variable identity.

`TestResumeExecutionStateCloneOwnsMutableRecoveryStorage` checks these ownership rules.

Commits: `db6325af`, `1b0bfdc0`. CI has not yet reported a run for these commits; no test-pass claim is made.


## Composite With receiver snapshot isolation

A follow-up inspection found that copying the `withStack` slice alone still shared the mutable internals of array and UDT Variants stored in that stack. The recovery-state clone now calls `Variant.Clone()` for each saved With receiver. Variable-cell pointers remain identity-preserving references, as required for leading-dot assignments.

The clone regression now mutates an array held by the source state after snapshot and verifies the saved state still reads the original element.

Commits: `fa4ee67e`, `b31c5908`. CI is pending lookup; tests are committed but not yet reported as passing.


## With stack snapshot consistency

Centralized mutable With receiver snapshotting in `cloneWithReceiverStack`. The helper now backs procedure recovery-state snapshots, nested error-continuation capture, GoSub handler-frame transfer, resumed continuation capture, and temporary With-context restoration. This removes the remaining shallow slice copies of `[]runtime.Variant` in the interpreter context.

The helper intentionally uses `Variant.Clone`: arrays and UDT payloads are detached, while ordinary Host objects retain language-level identity. COM reference acquisition is not silently added here; it needs an explicit paired release lifecycle.

Commit: `2dae4b83`. CI and local Go tests remain pending.


## Incoming With receiver isolation

A final aliasing boundary remained in `withWithContext`: it copied the previous caller stack, but appended the supplied receiver stack directly. A resumed continuation could therefore mutate composite receiver storage still held by its saved frame. The helper now applies `cloneWithReceiverStack` to incoming receivers as well.

Added a regression test that mutates an array receiver and an array nested in a UDT during the temporary context, then verifies both original values remain unchanged.

Commits: `bd0faa63` (implementation), `7c715c5c` (test). CI pending; local Go tests unavailable.


## With receiver ownership audit

The temporary With scope was examined as a possible AddRef/Release boundary. That approach is unsafe by itself: `resumeContinuationError` and GoSub return frames can retain the With receiver stack after the lexical helper exits. Releasing at that point can invalidate a suspended continuation; retaining the AddRef without explicit continuation teardown leaks it.

The short-lived AddRef implementation and its test were therefore reverted. `withWithContext` continues to install borrowed snapshots. Comments now make the distinction explicit: `cloneWithReceiverStack` detaches mutable Array/UDT storage but does not acquire Host object ownership. The next correct implementation must add explicit ownership transfer and cleanup to the continuation frame lifecycle, not the lexical With helper.

Commit: `aa1ad888`. No runtime behavior change is claimed from this audit.


## Nested UDT recovery snapshot regression test

Extended `TestResumeExecutionStateCloneOwnsMutableRecoveryStorage` with a UDT receiver whose `Items` field is an Array. The source array is mutated after the recovery state is cloned; the cloned With receiver must still expose the original element. This covers the nested UDT → Array value-storage isolation path without changing Host reference ownership semantics.

Commit: `a73df35b`. CI run `47747881282` failed and its logs were unavailable; local Go tests were not run. The result is therefore unverified.


## Nested continuation snapshot contract

Centralized the nested execution continuation copy contract in `resumeContinuationError.clone()`. It detaches statement tails, retry tails, GoSub return frame storage/maps, With receiver value storage, and the With-cell slice while preserving the original cause and source line. The regression test mutates every source collection and a nested UDT → Array receiver to verify the cloned recovery payload remains stable.

This remains a value-storage snapshot only; Host object identity is borrowed and COM reference ownership transfer is not implemented by this change.

Commits: `ae042cef`, `1bad5e35`. Test status is unverified until CI/local Go validation is available.
