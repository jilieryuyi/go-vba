# Development Log: Property Get UDT Object Ownership

Date: 2026-12-06

## Scope

Extend Property Get aggregate-return ownership coverage from Variant arrays to user-defined types (UDTs) containing nested object references.

## Change

Added `internal/interpreter/property_get_udt_object_ownership_test.go`.

`TestPropertyGetUDTTransfersNestedObjectOwnership` stores a typed UDT with a scalar field and a host object field through Property Let, retrieves it through Property Get, releases the returned aggregate, and reads the property again. The final context teardown checks that nested object-reference clones and releases balance.

This is a regression test for the return-value ownership boundary. It does not establish real COM AddRef/Release behavior; the fixture uses the repository's deterministic host-owned object test double.

## Validation

Committed but not executed in this workflow. Do not report the test as passing until a Go runner provides actual output.

```sh
gofmt -w internal/interpreter/property_get_udt_object_ownership_test.go
go test ./internal/interpreter -run '^TestPropertyGetUDTTransfersNestedObjectOwnership$' -count=1
go test ./...
go test -race ./...
go vet ./...
```

## Next

Exercise UDT-valued Property Get across nested getter/setter error unwinding and repeated access. Then audit array-of-UDT and UDT-containing-array ownership so every aggregate boundary preserves declaration identity and independently owned object references.


## Follow-up: nested aggregates

Commit `a08247d7` expands the regression to verify object references inside a nested UDT and inside a one-based array of UDT elements, in addition to the direct object field. Both the initial and repeated Property Get results are traversed before release. Validation remains pending.


## Follow-up: partial retain rollback

Commit `6ec1b60a` adds a deterministic array test in which the first element is retained successfully and the second element fails. It asserts error identity via `errors.Is` and exactly one rollback release. Existing runtime code already attempts this rollback; the change closes a test-coverage gap. Execution remains unverified.


## Follow-up: retain and rollback failures remain observable

- Runtime fix `b8d5a000` joins array setup/element retain failures with rollback cleanup failures; UDT field rollback now collects contextual close errors for all prior fields.
- Regression `b93fc105` makes both the second retain and the first clone's rollback release fail, then asserts both sentinel errors survive through `errors.Is` and that release is attempted once.
- Validation has not yet been run in a Go environment.


## Follow-up: transaction-wide aggregate ownership

- `7aeb7445` changes recursive `CloneOwnedObjectReferences` to use a single top-level transaction. Successful leaf acquisitions are tracked immediately; any failure unwinds all prior acquisitions in reverse order.
- `5ffe4f3e` covers failure inside a nested UDT stored in an array after two prior UDT elements have acquired owned references.
- Cleanup errors are joined with the original failure. CI run `47642410259` has failed jobs with `steps:null`, so execution remains unverified.


## Follow-up: rollback ordering

Commit `fdf04ace` adds a regression proving aggregate ownership rollback releases acquired references in reverse acquisition order (`[2, 1]`) after a later acquisition fails. This validates the transaction manager's unwind ordering contract. CI execution remains unverified.


## Follow-up: array defaults and lease validity

- Added tests for independently retaining an unallocated array's object default and rolling that acquisition back if a later element fails (`2743c729`, `1fd9fef4`).
- Hardened the `ObjectReferenceOwner` contract: a successful retain must return a non-nil lease. Nil-success is now rejected (`94323bf2`) and tested (`d584fda7`, `cc0f0699`). This avoids manufacturing an owned object value with no deterministic release handle.
- Property Get execution was reviewed: `invokeBound` defers temporary ByRef argument-cell cleanup and joins cleanup errors. Existing result ownership tests cover object, array and nested UDT returns. No unverified dispatch rewrite was made.
- GitHub Actions run status: 47642869255 completed/failure. Job details remain unavailable, so execution is unverified.


## Follow-up: partial native lease acquisition

- `4e4bd71f` now closes any non-nil lease returned alongside a retain error, joining a possible cleanup error with the original retain error.
- `5e6d171f` adds a regression asserting both error identities and exactly one close of the partial lease.
- This completes the explicit retain-result contract cases: successful non-nil lease, nil lease without error (rejected), and lease plus error (lease closed).
- Workflow status: 47642982759 completed/failure. CI steps unavailable, execution unverified.


## Follow-up: UDT field assignment replacement

- `b4862e88` makes `Variant.SetField` use the same ownership-safe replacement sequence as array elements: declaration validation/coercion, transactional retain of the replacement tree, atomic field swap, then release of the old owned tree.
- `d028c867` tests successful object replacement and retain-failure atomicity. The old field remains live if retaining the replacement fails.
- A failure while releasing the old value is reported after commit, consistent with `SetArrayAt`; retry retention of failed-release resources remains a follow-up design item.
- Workflow status: 47643205113 completed/failure. Job step details unavailable; no test pass is claimed.


## Follow-up: committed field replacement errors and Environment ownership audit

- `f3df9abf` verifies `SetField` commits a successfully retained replacement even when releasing the old field fails, returns the release error, and leaves the replacement independently closable.
- Review of `internal/interpreter/environment.go` confirms variable assignment already has a pending cleanup queue: previous values whose release fails are retained in `pendingObjectCleanup`, retried on subsequent assignment, and retried again during `Environment.Close`.
- The corresponding retry queue does not yet exist for runtime-owned array elements and UDT fields. `SetArrayAt` and `SetField` therefore report post-commit release failures but cannot currently retry those old values later. This remains an explicit lifecycle gap.
- Workflow status: 47643336022 completed/failure. Steps unavailable; no pass claim.


## Follow-up: deferred cleanup state for runtime composites

- `e302932c` adds a shared deferred-cleanup state to owning Variant containers. A failed release of a replaced array element or UDT field is retained for later retry.
- The next SetArrayAt/SetField operation retries pending releases before continuing; `CloseOwnedObjectReferences` retries them during explicit owner cleanup. Successfully released entries are removed from the queue.
- `Variant.Clone()` clears the state so borrowed clones do not release resources belonging to the source owner. Direct Variant copies retain the shared state pointer.
- `ca0bbdb9` tests array retry on subsequent assignment, UDT retry during Close, no repeat release after successful retry, and clone isolation.
- Workflow: 47643595403 completed/failure. Job steps unavailable; test execution unverified.


## Follow-up: preserve partial progress during composite cleanup

- `7f9b1e0a` makes recursive cleanup update successful object leaves in place. Failed leaves retain their ownership metadata and remain eligible for retry; already released siblings are not released again.
- `e408765d` adds a nested Array → UDT → Array regression test proving the retry only repeats the failed release.
- Latest workflow for this test commit: 47643841466 completed/failure. Execution is not yet verified.


## Follow-up: container cleanup-state alias correctness

- `4f73c0fb` eagerly initializes the shared cleanup-state pointer at all Array/UDT construction and clone boundaries. This ensures direct value copies made before a cleanup failure still share the eventual pending-release queue.
- `b15915f8` adds a regression test that creates such an alias before mutation and verifies it can perform the later cleanup retry.
- Combined with `7f9b1e0a` / `e408765d`, cleanup retries now preserve partial progress through nested composites and avoid re-closing successful siblings.
- Latest workflow: 47644007196 completed/failure. Execution unverified because job step details are unavailable.


## Follow-up: mutation progress during deferred cleanup

- `59c4646c` lets valid array/UDT assignments proceed even when an earlier deferred release still fails. The cleanup error remains visible; replacement ownership is acquired before the new value is committed. Retain failure leaves the current value unchanged and joins any pending cleanup error.
- `0089dc2d` adds a regression test covering repeated transient release failures while assignments continue, followed by successful cleanup recovery.
- Latest workflow: 47644191319 completed/failure. Test execution remains unverified because job step output is unavailable.


- `884b567d` clarifies that a pending-cleanup error returned after a valid array/UDT assignment explicitly states that the replacement is already committed. This avoids callers mistaking a cleanup warning for an atomic assignment rollback.


## Follow-up: Environment cleanup order

- `73e60ccf` makes variable pending-object cleanup use reverse acquisition order, matching Runtime's composite cleanup policy. Failed entries remain queued in original order for the next reverse-order retry.
- `7ea39b6d` adds a regression test with two failed replacements and verifies retry order B then A.
- Audit confirmed that ByRef aliases are not released by the child Environment; only cells owned by the closing Environment are released. Property Let/Set and Host ByRef transaction cleanup were reviewed; no speculative ownership change was made without a reproducible defect.

- CI for test commit `7ea39b6d` completed with failure in both Linux `Test (Go 1.23)` and Windows `Windows native Automation (Go 1.23)` (run `47644687018`). GitHub returned `steps: null` for both jobs, so the failing step and test output cannot be identified from the available result. The workflow definition confirms formatting, Go tests, and vet are among the checks; no specific failing check is inferred.


## 2026-12-06 continuation — deterministic Environment teardown

- `4a212421` adds an explicit declaration-order registry to `Environment`. `Close()` now releases owned variable cells in reverse declaration order instead of relying on randomized Go map iteration.
- Bound ByRef aliases are excluded from the registry and remain borrowed. A deterministic reverse-key fallback handles any internally installed owned cell not registered through the normal declaration path.
- `36727d36` adds `TestEnvironmentCloseUsesReverseDeclarationOrderAndRetriesInThatOrder`, verifying both the initial cleanup and a later retry use C, B, A order after a transient failure.
- The latest CI result for this test commit is recorded separately after checking GitHub Actions; test execution is not assumed from commit creation.

- CI for `36727d36` (run `47645284639`) again reports both Linux and Windows jobs as failed. The dedicated job-steps endpoint returned empty arrays for both jobs, the run has no artifacts, and job logs are unavailable (404). This indicates no actionable step-level diagnostic is exposed; it does not establish that gofmt or Go tests ran or failed.
