# Cross-project Class owner pin policy — 2026-12-10

## Decision

An Environment-owned reference to a Class instance declared by another EvaluationContext must pin the declaring Context's executable lifetime. The pin is released only when the receiving Environment successfully releases that exact object-reference lease.

The declaring Context does not block waiting for another project. Its Close operation must fail with a typed, retryable lifecycle error while foreign owner leases remain. After the receiving Environment releases its value (or successfully closes), the caller may retry the declaring Context.Close.

This policy is intentionally conservative: retaining the whole declaring Context is preferable to leaving a live Class allocation whose fields, procedures, Static storage, or runtime services have already been torn down.

## Why the existing owner token is not sufficient

The runtime now has an opt-in ObjectReferenceOwnerWithToken capability and CloneOwnedObjectReferencesFor. Environment storage uses a receiving Environment token, and Environment.Close closes admission and drains its own leases.

That protects the receiving Environment's cleanup accounting. It does not, by itself, tell the declaring EvaluationContext that a different Environment still owns a reference. In particular, classInstance.RetainObjectReferenceFor currently delegates to the generic instance retain path; the runtime wrapper tracks the receiving token, but the declaring Context has no foreign-owner registry to consult before disposing its Class instances.

The generic classInstance.references count must not be used as a substitute for this distinction: it includes internal clones, temporary values, and external references with different lifecycle meanings.

## Required lifecycle contract

1. Every successful owner-aware retain on a Class instance records the receiving owner token as a foreign-owner pin against the declaring Context.
2. The corresponding lease releases that pin exactly once, only after the underlying Class reference release succeeds. Failed or panicking release remains retryable and keeps the pin.
3. Interface projections forward the same receiving token to the concrete instance; they must not create a second, unrelated ownership identity.
4. Context teardown closes new operation/retain admission before inspecting pins.
5. Context.Close must first complete its own Environment and internal cleanup obligations. It then returns a typed retryable blocker if foreign owner pins remain; it must not run Class_Terminate or dispose pinned instances.
6. Releasing the final foreign lease and retrying Context.Close must dispose each instance and invoke Class_Terminate at most once.
7. No wait may occur while holding Context, Environment, or instance lifecycle locks. Release callbacks remain outside registry locks to preserve reentrancy.
8. A failed foreign lease release or Class disposal remains visible as a retryable cleanup obligation; no owner record is dropped on error or panic.

## Implementation sequence

### O2.3 — Foreign-owner registry

- Add a declaring-Context registry keyed by the exact receiving *runtime.ObjectReferenceOwnerToken.
- Make registration linearizable with Context teardown admission.
- Track in-flight retain callbacks separately from committed leases so a callback cannot publish a pin after teardown has passed its admission boundary.
- Make release idempotent and preserve the pin across failed/panicking underlying release.
- Keep legacy RetainObjectReference behavior unchanged for callers without a receiving token.

### O2.4 — Class and interface integration

- Make classInstance.RetainObjectReferenceFor acquire both the instance reference and declaring-Context foreign-owner pin as one rollback-safe operation.
- Ensure classInterfaceView forwards the exact token to its concrete instance.
- Ensure external Host interface wrappers preserve their existing ownership contract and are not reclassified as VBA Class instances.

### O2.5 — Context.Close barrier

- Locate the class registry disposal phase and insert the foreign-owner barrier after Context-owned Environment cleanup but before any Class disposal callback.
- Return a typed error that reports outstanding owner leases without exposing mutable internal maps.
- Preserve the Context's retryable close state; a later Close after foreign lease release resumes cleanup without repeating completed phases.

### O2.6 — Regression matrix

- Same-Context Environment ownership drains normally and does not block Context.Close.
- Cross-Context Environment ownership blocks declaring Context.Close without disposing the Class.
- Multiple receiving Environments pin independently; releasing one does not unblock the Context while another remains.
- Interface projection preserves the exact token and releases one underlying pin.
- Concurrent retain versus Context.Close has one deterministic admission winner.
- Failed Release and panic keep the foreign pin and are retryable.
- Reentrant Class_Terminate and Host Release callbacks do not deadlock or publish untracked pins.
- Final foreign release followed by Context.Close runs disposal exactly once.

## Validation gate

Do not claim this policy is implemented until the above regression matrix passes. Required checks on Go 1.23 are:

- gofmt -l .
- focused owner-token and Class lifecycle tests
- go test -count=1 ./...
- go test -race -count=1 ./...
- go vet ./...
- Windows native Automation CI with actual job steps and logs

Recent Actions attempts have failed before runner assignment (runner_id: 0, empty runner name, and no job steps). Those attempts are infrastructure failures, not evidence of a passing or failing Go test. The current tool runtime has no complete local checkout, so no local test result is claimed.

## Scope

This work changes only VBA runtime object lifetime and Host ownership boundaries. It does not implement Office object models and does not duplicate the existing Go Office document kernel.
## Implementation status — 2026-12-10

Implemented in the current branch:

- Receiving owner tokens can carry an opaque EvaluationContext identity.
- Root Variables, procedure activation Environments, and Class field Environments are tagged with their managing Context. The Context cleanup-token registration path also binds previously untagged managed Environments.
- Direct classInstance owner-aware retains register a foreign pin against the declaring Context. Same-Context tokens bypass the foreign registry.
- The foreign lease keeps its pin across failed or panicking underlying Release and clears it only after successful Release.
- EvaluationContext.Close checks the foreign-owner registry before taking the Class instance disposal snapshot and returns a typed retryable blocker.
- Focused unit tests cover owner identity, same/foreign classification, independent owner counts, failed Release retry, idempotence, and Close retry after the pin is cleared.

Not yet verified or complete:

- End-to-end project-reference tests with a real Class instance and Environment in a second EvaluationContext.
- An audit of every module/static Environment creation path and any distinct interface projection/adapter wrapper.
- Concurrency and panic injection tests for retain-versus-Close and release callbacks.
- gofmt, go test, go test -race, and go vet results. Current GitHub Actions attempts still fail before exposing job steps; no passing test result is claimed.
## Follow-up implementation — 2026-12-10

- Owner identity comparison now uses a typed *EvaluationContext assertion to avoid panics from non-comparable dynamic interface values.
- Module, module Static, context procedure Static, and Class procedure Static Environments are bound to their owning EvaluationContext at creation, before their first owner-aware clone.
- Tests now exercise a real two-Context Environment.Declare path, assert that the declaring Class stays alive while foreign-owned, and retry declaring Close after receiver Environment.Close. Additional tests cover Release panic retry and non-comparable owner identity.
- The interface implementation path inspected in class_runtime.go uses the concrete classInstance for Implements; no separate interface projection wrapper is present in that file.
- These tests are committed but not yet validated by Go execution. Actions currently exposes no job steps/logs for the relevant failed runs; do not treat this as a pass.
## Latest regression addition — 2026-12-10

- Added a deterministic concurrent-release test: while one foreign lease Release callback is blocked, a second Close is rejected as in-progress; the underlying Release executes exactly once and the foreign pin clears after successful completion.
- Test commit: 9fe888c.
- CI run 48437616279 again exposed no job steps or logs. Tests remain unverified; no pass is claimed.
## Retain-vs-Close regression — 2026-12-10

- Added deterministic admission-race coverage: Retain holds the Class reference mutex after entering the declaring Context operation gate; concurrent Context.Close must refuse teardown, after which Retain completes and its foreign pin is released before Close retry.
- The test also verifies new Retain calls are rejected after Context teardown.
- CI run 48437931172 returned both Go 1.23 jobs as failures with null steps/no logs. Test execution is unverified.
## Concurrent retain/release stress test — 2026-12-10

- Added a 64-goroutine test that concurrently retains one Class instance under distinct foreign owner tokens, checks the exact registry counts, releases every lease concurrently, and confirms all foreign pins are cleared before Context.Close.
- Commits: `dcd7738` plus import-order cleanup `fa3a011`.
- No Actions run was returned for the latest commit; execution and race validation remain outstanding.
## Interface and nested Variant audit — 2026-12-10

- Confirmed recursive owner-aware cloning passes the receiving token through Array default values, Array elements, and UDT fields.
- Confirmed `classInterfaceView` forwards token-aware retention to its concrete Class instance. `externalInterfaceView` forwards to token-aware Host owners, retaining compatibility for legacy owner/Automation-clone implementations.
- Added tests for both projection forwarding methods and for storing a Class object nested in an Array and UDT in a foreign Environment; each test asserts pin registration and release.
- Actions run 48438536123 returned both Go 1.23 jobs failed with null steps/no logs. Test execution is not verified.
## Assignment and projected interface storage tests — 2026-12-10

- Added replacement coverage proving Environment.Assign acquires a foreign Class pin and replacing the value with Nothing releases it.
- Added Environment.Declare coverage for both classInterfaceView and externalInterfaceView, proving their token-aware forwarding participates in generic owner-aware Variant cloning.
- Latest commit `0fea2a2`; no Actions run was returned for it. Prior run `48438536123` failed without job steps/logs. No test pass is claimed.
## ByRef and array mutation lifecycle — 2026-12-10

- ByRef storage aliasing does not create a second owner: writes reach the original variable cell and its `ownerEnvironment`; a regression test now checks that the receiving storage Context, not the borrowing Context, owns the foreign pin.
- ReDim Preserve and dynamic Erase produce temporary Variant trees; persistent writeback passes through Environment.Assign and the receiving Environment's owner-aware clone. Added a regression test that checks pin balance across snapshot, resize, replacement, and erase.
- Commit `c51c58c`. No Actions run was returned for this commit. The previous `c80f917` run was still in progress at inspection; no test pass is claimed.
## Host ByRef alias publication and multi-hop borrower lifetime — 2026-12-10

- Host ByRef alias publication previously attempted to reacquire the writer cell's `accessMu` from inside its `writeValue` callback, even though `assignValue` already holds that lock. `publishStagedAliasGroup` now skips the writer and publishes only sibling snapshots; writer revision is already advanced by `assignValue`.
- Regression test covers the locked-writer callback case and checks sibling snapshot/revision behavior.
- Multi-hop ByRef regression verifies the second borrower registers against the original storage Environment rather than depending on the intermediate alias Environment; original storage remains alive until all borrowers release.
- Commits `3aadd8e`, `3655825`, `b2503f1`. Runs 48439603829 and 48439644177 failed with null steps/no logs; run 48439687093 was queued. No test pass is claimed.
## Atomic Host ByRef alias snapshot publication — 2026-12-10

- Sibling alias snapshots are now published as a group: acquire all sibling lifecycle leases and non-blocking cell locks first, then mutate all values/revisions. The writer is skipped because its `assignValue` callback already holds its lock and advanced its revision.
- If any sibling cannot be admitted, all previously acquired sibling locks/leases are released and no sibling snapshot is changed. Duplicate cell pointers are de-duplicated.
- Added a regression test for a busy later sibling, asserting no partial value/revision change and successful retry.
- Commits `6e0a1e6` and `9cf70cf`. Actions run 48440068321 failed with null steps/no logs; run 48440104090 was queued at inspection. No test pass is claimed.
## Host ByRef stage rollback and synchronization — 2026-12-10

- `hostProcedureStage` now serializes alias-forwarded reads/writes. Failed atomic alias publication restores the previous staged Variant before returning the error, preventing later Host staging/write-back from committing an unpublished value.
- Write-back and transactional staging read a locked snapshot. A regression test verifies failed publication leaves both staged and sibling values unchanged, and a later retry publishes successfully.
- Important remaining audit item: object-bearing Variant clone/replace/rollback ownership and cleanup. Mutex protection alone does not establish Class reference pin balance.
- Commits `82a5b46`, `b3709dc`, `c1cbd75`, `83c57c4`, `39ef95f`. Actions run 48440660195 failed with null steps/no logs; earlier runs 48440394972, 48440454179, and 48440497714 were similarly opaque. No test pass is claimed.
## Host ByRef staged object ownership — 2026-12-10

- `Variant.Clone()` intentionally drops object ownership metadata. Host ByRef stages therefore must not treat it as a lifetime-owning copy.
- Each `hostProcedureStage` now owns a dedicated owner token and separate owned snapshots for the Host original and current value. Successful replacements retain prior values until invocation cleanup so rollback and alias publication cannot observe a prematurely released object.
- Candidate values are owner-aware cloned before alias publication. A failed publication releases the candidate; failed release is retained for retry. Invocation teardown closes owner admission and drains current/original/retired trees through retryable Context cleanup.
- Regression coverage includes nested Array-in-UDT object references, failed Release retry, and candidate release after a busy sibling blocks atomic alias publication.
- Commits: `2437679`, `e8c0065`, `c2257ba`, `58c6cc9`, `59b4fcc`, `c74fe3c`, `7f234ba`, `a4e75ee`.
- Actions run `48442209512` failed with both jobs returning null steps/no logs. The latest test commit had no run returned at inspection. No Go test, race, or vet pass is claimed.
- Follow-up gate: add end-to-end tests with a real VBA `classInstance` passed through Host ByRef, and verify Host transaction/legacy adapter commit ownership contracts before considering this lifecycle path complete.

### CI recheck — 2026-12-10

- Code/test commit `a4e75ee` run `48442307868` failed; documentation commit `946c517` run `48442452188` also failed. The latter's Go 1.23 and Windows jobs both expose null steps and no logs.
- No test execution or pass is established. Real Class-instance Host ByRef integration and adapter ownership conformance remain required.
