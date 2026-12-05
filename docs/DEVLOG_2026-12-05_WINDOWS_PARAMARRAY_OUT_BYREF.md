# 2026-12-05 — Windows native ParamArray and pure [out] ByRef boundary

## Native ParamArray fixture

Added an in-process Windows/amd64 IDispatch fixture test that executes the production Invoke path using the platform-neutral dispatch layout produced from a ParamArray request. The fixture verifies native DISPPARAMS.cArgs and the COM-reversed VARTYPE sequence for three expanded elements plus one fixed argument.

## Pure [out] ByRef initialization

The native DISPPARAMS builder previously read the caller reference for every ByRef argument. That meant an output-only formal could receive the caller's stale value even though the interpreter had correctly initialized the request as Empty. The builder now avoids reading caller storage for Direction=out and seeds native storage with a typed zero value. Supported initial values include Variant/Empty, BSTR, IDispatch/Nothing, integer and floating scalars, BOOL, DATE, and CY.

When a reference identity is shared by [out] and [in,out] formals, the builder pre-resolves input-bearing aliases before allocating cells. The shared cell therefore starts with the input value independent of formal argument order.

## Regression coverage

- Real in-process IDispatch Invoke receives expanded ParamArray argument count and order.
- Pure [out] VT_I4 storage starts at zero rather than the caller's stale value and writes back the COM-updated value.
- An [out] argument preceding an aliased [in,out] argument shares one cell initialized from the caller's input value.

## Commits

- 820d701e50e62f933f6bd67c41e3f1b91e86ae86 — native ParamArray fixture.
- 375f2c9e31ddeae3f6034d2862e87f067be7a512, 529f6e21c371d767ccbfd62356f16ce6544d1373 — [out] typed initialization.
- fec7ce9dee344ca012f3e4d37cb9b2da5f03f066 — pure [out] regression.
- 529f3cbfbd687289c9470b52c80caaeb9c04dc43, d3610c43853669f8db3b544ddff25d427e62605a — alias-safe cell initialization.
- 5826c30139b684468e727b01f18fdb959eee98c1 — alias regression.
- 0bbd63677096fa1092a5dc8c3bbd3344bcb17185, 0c2911fdbbe8b0c8e9b24be4d548936a7cc5a66a — import cleanup and Variant fallback.

CI has not allocated runners; tests remain unverified.

## Follow-up: output pointer ownership

Pure [out] BSTR* cells must begin as NULL, not an allocated empty BSTR, because the callee may replace the pointer. NativeAutomationByRefArgument.InitializeOutput now releases the initial empty BSTR and zeros the pointer cell. It also provides corresponding reset behavior for interface pointers, SAFEARRAY pointers, VARIANT cells, and scalar storage. The reset is skipped when the same caller storage aliases an [in,out] formal.

A Windows regression verifies null BSTR* initialization, simulated COM assignment, and caller writeback.

Commits: 98426a6c (cell reset), a4b21f24 (dispatch integration), af502bfb (BSTR regression).

## Follow-up: separate pure output allocation from input initialization

A second audit found that the lower-level native ByRef allocator still read its reference cell even after the dispatch layer stopped reading the caller. Added `BuildNativeAutomationByRefArgumentUninitialized`, which allocates zeroed native storage without marshaling an initial value. The regular builder keeps its input-bearing behavior.

Pure `[out]` dispatch now uses the uninitialized path. This makes `SAFEARRAY**` start as a NULL pointer, while the portable reference cell carries an unallocated empty array solely to satisfy the declared Automation type. If the same reference aliases an input-bearing formal, the pre-snapshotted input seeds the shared native cell, independent of argument order.

Added a Windows regression asserting the `[out] SAFEARRAY**` cell is non-NULL as an address but contains a NULL SAFEARRAY pointer.

Commits: 10631428 (allocator split), 72e6d99c (dispatch integration and alias seeding), b436cb19 (SAFEARRAY** regression), bbd49bd0 (unallocated array descriptor).

The SAFEARRAY** regression was strengthened: the caller reference deliberately contains a BSTR even though the formal is `SAFEARRAY**`. The pure `[out]` path must still succeed and present a NULL native SAFEARRAY pointer, proving it does not inspect or marshal stale caller storage.

Commit: cb8d7e30.

## Follow-up: real IDispatch pure [out] VARIANT*

The in-process Windows IDispatch fixture now handles `VT_VARIANT | VT_BYREF`: it clears the native output cell, populates a replacement Automation value, and returns the configured HRESULT. A new production-path regression calls `IDispatch::Invoke` with a pure `[out] VARIANT*` whose caller-side stale value is a BSTR. The fixture writes VT_I4(2468), and the original caller reference receives that value after synchronization.

This confirms the complete allocation → DISPPARAMS → native Invoke → VARIANT decode → caller writeback path. Existing failure-path behavior remains best-effort: `SyncByReferences` runs even when Invoke returns a failing HRESULT, with synchronization errors joined to the Invoke error. The IDispatch** E_FAIL fixture test already asserts that behavior; changing it requires an explicit compatibility decision.

Commit: e50026cf.

## Follow-up: real IDispatch pure [out] BSTR*

The in-process Windows IDispatch fixture now handles `VT_BSTR | VT_BYREF`. It releases any existing BSTR pointer, allocates the configured replacement BSTR, and writes the new pointer to the native BSTR* cell. A new production-path regression invokes this fixture with a pure `[out] BSTR*` whose caller-side stale value is a Long; the caller receives the replacement string after synchronization.

Together with the previous VARIANT* regression, this covers native BSTR* and VARIANT* replacement through actual IDispatch::Invoke. Existing fixture coverage also includes SAFEARRAY** and IDispatch** replacement.

Commit: 410887d4.

## Follow-up: ByRef output publication when Invoke fails

Added two Windows in-process IDispatch regressions. The fixture writes a replacement BSTR* or VARIANT* output and then returns E_FAIL. `InvokeNativeAutomationDispatch` returns the failing HRESULT error, but still synchronizes the ByRef output cell, so the caller receives the replacement value. Together with the existing IDispatch** E_FAIL regression, this makes the current best-effort output publication policy explicit across three pointer/value families. This is not transactional rollback; SAFEARRAY** failure replacement remains uncovered.

Commit: 97d94570.

## Follow-up: SAFEARRAY** output when Invoke fails

Added a Windows in-process IDispatch regression where the fixture creates a replacement SAFEARRAY(VARIANT), writes it to the pure `[out] SAFEARRAY**` cell, and then returns E_FAIL. The test verifies the caller receives a copied array preserving a negative lower bound and mixed I4/BSTR elements, even though Invoke reports failure. The call scope is closed and the fixture IDispatch reference count is checked afterward.

Commit: bed569a5. This proves the observable writeback path; exact native SAFEARRAY destruction under all replacement and decode-error cases remains a separate ownership audit.

## Follow-up: SAFEARRAY output ownership and NULL semantics

Reviewed the native SAFEARRAY ByRef path. `automationValueFromNativeSafeArray` copies bounds and elements into the portable value model and does not own/destroy the incoming pointer. The ByRef cell retains native destruction responsibility until the call resource scope closes. This allows repeat synchronization without transferring or double-freeing the native array. A new regression verifies that a NULL SAFEARRAY** output maps to an unallocated Array Variant with no bounds.

Commits: c87aea26 (NULL output regression); see bed569a5 for failed-HRESULT SAFEARRAY output publication.

## Follow-up: intrinsic TypeLib types drive native ByRef VARTYPE

The interpreter's external dispatch request builder now maps unambiguous intrinsic parameter names to runtime Automation VARTYPEs. This closes a gap where the type name was preserved for diagnostics but the native Windows builder could not distinguish a typed `[out] Long` from a Variant output. The mapping covers Variant, Integer, Long, LongLong, Byte, Boolean, Single, Double, Currency, Date, String, Object, and IDispatch. Explicitly qualified and unknown/user-defined types remain unresolved to avoid guessing; alias and imported type resolution is the next step.

Commits: 301a955a, d1711f85, 1c05a9be.
