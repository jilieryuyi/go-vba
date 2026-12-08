# Optional ByRef accessor error unwinding

Date: 2026-12-08

## Change

Added `internal/interpreter/procedure_optional_byref_accessor_nested_error_test.go`.

The regression matrix covers Property Get, Property Let, and Property Set. Each accessor forwards an Optional Variant ByRef index through a nested procedure. The nested procedure increments the argument, records the value in the class instance, and then raises error 721. The caller handles the error with `On Error Resume Next`.

Each accessor checks both storage modes independently:

- Omitted Optional argument with default 10: the nested mutation is visible inside the accessor-owned storage (captured value 11), while the unrelated caller variable remains 30.
- Explicit caller variable: the nested mutation writes through the ByRef alias (caller and captured values become 31).

The test also checks Err metadata and procedure/execution-frame restoration for all three accessor kinds.

## Validation

The test source has been committed but has not been compiled or executed locally. Actions run #16107 (run ID `48017270358`) failed both jobs immediately. The API reports `runner_id: 0`, empty `steps`, and no runner name for both Ubuntu and Windows jobs; the retry (attempt 2) has the same state. Job-log retrieval returns `BlobNotFound`. This points to a runner-allocation/service-level failure before any workflow step executes, not a test assertion or compilation failure. No source-level pass/failure can be inferred.

## Remaining work

- Run the focused accessor test and the full suite on a functioning Go runner.
- Confirm the relevant behavior against Microsoft VBA rather than treating interpreter regression expectations as reference compatibility evidence.


## Follow-up — intermediate handler coverage

The same regression file now includes `TestOptionalByRefNestedMutationUsesIntermediateErrorHandler`. An intermediate procedure installs its own handler, receives a nested mutation/error, records Err.Number=722, and uses Resume Next to continue after the failed call. Omitted default storage remains local; explicitly supplied caller storage is updated. This source has not been compiled or executed.


## Follow-up — accessor-local handler matrix

Added `TestOptionalByRefAccessorOwnHandlerResumesAfterNestedMutation` to the regression file. Property Get, Let, and Set each install their own `On Error GoTo` handler, forward an Optional Variant ByRef index to a nested procedure, handle error 723, and resume after the failed call. Both omitted defaults and explicit caller variables are exercised. Assertions verify local default storage, caller write-through, Err.Number, and that accessor handler state does not leak into the caller.

The commit is `a0091c6a83013262c188a89ce38a499cc1f4174f`. This test has not been executed because the associated Actions jobs failed before runner allocation.


## Follow-up — Property Let accessor-local handler regression

Added `internal/interpreter/property_let_optional_byref_accessor_handler_test.go` with `TestPropertyLetOptionalByRefAccessorOwnHandlerPreservesStorage`. The Property Let accessor installs its own `On Error GoTo` handler; a nested procedure increments a forwarded Optional Variant ByRef argument and raises error 723. The handler records Err.Number and uses `Resume Next`. The test checks omitted default storage (10 → 11, caller remains 30), explicit caller aliasing (30 → 31), procedure-frame restoration, and no handler-state leakage.

Commit: `1a249d028863ede2d64cdcfe36b47e974f7fa654`. The commit is confirmed to add the test file (118 lines). Actions run #16124 (`48019302064`) failed both Linux and Windows jobs with no steps/logs; compilation and test execution remain unverified.


## Follow-up — Property Get/Set accessor-local handler matrix

Added `internal/interpreter/property_get_set_optional_byref_accessor_handler_test.go` with `TestPropertyGetAndSetOptionalByRefAccessorOwnHandler`. The table-driven cases cover Property Get and Property Set accessors with their own `On Error GoTo Handler`; a nested procedure increments the forwarded Optional Variant ByRef value and raises error 723. The accessor records `Err.Number` and executes `Resume Next`. Assertions distinguish omitted default storage (10 → 11, caller remains 30) from explicit caller aliasing (30 → 31), and check procedure-frame and handler-state restoration.

Commit: `87e05a1db015d96c8c67a43bedfdaa25f5fd15ee`. The file is confirmed added. CI execution has not yet been confirmed; do not treat this test as passing until a runner executes it.


## Follow-up — ByRef dynamic-array rank refresh after later argument evaluation

Extended `internal/interpreter/byref_argument_refresh_test.go` with `TestByRefDynamicArrayRefreshesAfterLaterArgumentChangesRank`. The first argument captures a one-dimensional dynamic-array cell; evaluation of the second argument erases and reallocates that same cell as a two-dimensional array. The receiving procedure declares a two-dimensional ByRef array. This specifically verifies that pre-frame ByRef validation reads the live storage state after all argument expressions have been evaluated, rather than validating against the stale rank captured by the first argument. Expected result: 91 (array element 84 plus second argument result 7).

Commit: `bef718bb06612624364d9d17959b3722b4c38882` (GitHub confirms 67 added lines in the existing regression file). Actions run #16135 (`48020960736`) failed both jobs with `steps=null` and `logs_url=null`; no Go compilation or test result is available.


## Follow-up — Host Property Get is not repeated during ByRef preflight

Added `TestByRefHostPropertyGetterIsNotRepeatedDuringArgumentBinding` to `internal/interpreter/host_member_test.go`. The first argument is a Host Property l-value; a later argument expression writes a new value to that property. The test asserts the getter is invoked exactly once during argument capture, the later setter executes once, and the binding/preflight phase does not re-read the host property. This protects the deliberate distinction between refreshable local storage proxies and externally observable Host Property Get proxies.

Commit: `bd1671f76ed16bf0c1e0b60c120fcd146e7a7460`. Test execution remains pending.
