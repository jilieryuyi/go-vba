## 2026-12-05 — Intrinsic TypeLib parameter types now select native ByRef VARTYPE

- `BuildExternalDispatchRequest` previously preserved the textual `ParameterType` but left `DispatchArgument.AutomationType` unset. Consequently, pure `[out]` typed parameters such as `Long` could reach the native builder as VT_VARIANT instead of VT_I4.
- Added `externalAutomationVARTYPE`, mapping only unambiguous intrinsic names: Variant, Integer, Long, LongLong, Byte, Boolean, Single, Double, Currency, Date, String, Object, and IDispatch.
- Parameters with an explicit external TypeLibrary identity and unknown/user-defined names remain unresolved (`AutomationVTEmpty`) rather than being guessed. This intentionally leaves aliases, enums, records, and interface-qualified types for a later metadata-aware resolver.
- Added interpreter regressions covering all mapped intrinsic names and ensuring qualified names are not accidentally treated as built-ins.
- Commits: 301a955a (mapping), d1711f85 (tests), 1c05a9be (identity test correction).
- CI has not been observed executing; check latest Actions state before reporting.

Next: resolve aliases and user-defined Automation types through the loaded TypeLib dependency graph, then add end-to-end `[out] Long` and `[out] String` dispatch tests proving that the native DISPPARAMS uses VT_I4|BYREF and VT_BSTR|BYREF respectively.
 
---

## 2026-12-05 — SAFEARRAY output ownership and NULL result semantics

- Audited `automationValueFromNativeSafeArray`: it copies each element and bounds into the portable AutomationValue; it does not take ownership of or destroy the native SAFEARRAY. The containing ByRef cell remains responsible for native destruction in `NativeAutomationByRefArgument.Close`.
- `NativeAutomationByRefArgument.readNative` therefore publishes a detached copy to the caller while retaining the native pointer in the call cell. Scope closure destroys the native SAFEARRAY once; repeated synchronization reads the same still-owned native array and does not transfer/double-free it.
- Added `TestBuildNativeDISPPARAMSPureOutSafeArrayNullWritesUnallocatedArray`: a NULL SAFEARRAY** output synchronizes to an unallocated Array Variant with no bounds, rather than being treated as a populated zero-element array.
- Commits: bed569a5 (failed-HRESULT replacement) and c87aea26 (NULL output semantics).
- CI remains unexecuted: latest observed Actions jobs were runner_id=0 / steps=0.

Next: add a multi-Sync regression for SAFEARRAY output and inspect failure paths where element decoding fails; then review pointer replacement ownership for BSTR* and IDispatch** under server-side failure.
 
---

## 2026-12-05 — SAFEARRAY** output publication on failed Invoke

- Added `TestNativeIDispatchInvokeFixturePublishesOutSafeArrayOnFailure` to the in-process Windows IDispatch fixture suite.
- The fixture creates a replacement SAFEARRAY(VARIANT) with a non-zero lower bound (-2) and mixed I4/BSTR elements, stores it into the pure `[out] SAFEARRAY**` cell, and returns E_FAIL.
- The test asserts Invoke reports failure while the caller receives an array with the original lower bound and both values intact. It then closes the call scope and verifies the fixture IDispatch reference count returns to its initial value.
- Commit: bed569a5.
- This exercises SAFEARRAY output decoding and caller publication on a failed HRESULT. It does not yet independently prove native SAFEARRAY destruction exactly once under every replacement/error combination; that remains a resource-ownership audit item.
- CI remains unexecuted: recent Actions jobs have runner_id=0 / steps=0.

Next: inspect the SAFEARRAY decode/ByRef cell cleanup path for ownership transfer versus copy semantics, add focused null/zero-element and replacement-failure cleanup tests, then consolidate the four VARTYPE failure-path tests.
 
---

## 2026-12-05 — ByRef output publication on failed Invoke is now explicit

- Added Windows IDispatch fixture regressions for pure `[out] BSTR*` and `[out] VARIANT*` when the server writes output storage and then returns E_FAIL.
- Both tests assert that Invoke returns an error while the caller reference still receives the output value. This matches the current `InvokeNativeAutomationDispatch` policy: synchronize ByRef cells after the native call regardless of HRESULT, then combine the HRESULT exception with any synchronization/EXCEPINFO errors.
- This policy is now covered for BSTR*, VARIANT*, and IDispatch** (existing replacement failure regression). It is best-effort publication, not transactional rollback. SAFEARRAY** failure publication remains to be covered.
- Commit: 97d94570.
- CI remains unexecuted: latest Actions jobs have runner_id=0 / steps=0.

Next: add SAFEARRAY** E_FAIL replacement coverage and verify cleanup/ownership when a failed call replaces an existing output pointer. Then consolidate duplicated fixture test setup without obscuring per-VARTYPE assertions.
 
---

## 2026-12-05 — Pure [out] BSTR* through native IDispatch Invoke

- Extended the Windows in-process IDispatch fixture with a `VT_BSTR | VT_BYREF` case. It frees the incoming BSTR pointer if present, allocates the configured replacement BSTR, and stores the replacement pointer into the caller-provided BSTR* cell.
- Added `TestNativeIDispatchInvokeFixtureWritesPureOutBSTR`: the caller starts with a Long while the formal is pure `[out] BSTR*`; native Invoke succeeds and the caller receives `COM fixture BSTR`. The call scope then owns and releases the resulting BSTR cell.
- Together with `TestNativeIDispatchInvokeFixtureWritesPureOutVariant`, the fixture now exercises real `[out]` BSTR* and VARIANT* replacement/writeback. SAFEARRAY** and IDispatch** replacement fixture coverage already exists.
- Commit: 410887d4.
- CI remains unexecuted: latest Actions jobs report runner_id=0 and steps=0.

Next: consolidate fixture output replacement cases and test BSTR/VARIANT/SAFEARRAY outputs when Invoke returns a failing HRESULT; document exact ownership and publication semantics before changing behavior.
 
---

## 2026-12-05 — Pure [out] VARIANT* through native IDispatch Invoke

- Extended the in-process Windows IDispatch fixture to handle `VT_VARIANT | VT_BYREF`: it clears the output VARIANT cell, writes a replacement Automation value into the native cell, and returns the configured HRESULT.
- Added `TestNativeIDispatchInvokeFixtureWritesPureOutVariant`. The caller starts with a stale BSTR while the formal is pure `[out] VARIANT*`; the real Invoke path receives an empty native VARIANT, the fixture writes VT_I4(2468), and the original caller reference receives 2468 after synchronization.
- This complements the existing real-fixture SAFEARRAY** and IDispatch** replacement tests and the BSTR* direct native-cell regression. It does not yet prove BSTR* replacement through the fixture.
- Commit: e50026cf.
- HRESULT policy observed in current implementation: `SyncByReferences` is attempted after Invoke regardless of HRESULT, and writeback errors are joined with the Invoke exception. The existing IDispatch** E_FAIL fixture regression explicitly exercises this best-effort output publication behavior. Do not change this policy without a dedicated compatibility decision and regression coverage.
- CI has not executed: latest observed Actions jobs were runner_id=0 / steps=0. Windows tests remain unverified.

Next: add real-fixture BSTR* replacement, then test SAFEARRAY** replacement with HRESULT failure and define/lock down partial output publication and ownership on failure.
 
---

## 2026-12-05 — SAFEARRAY [out] regression strengthened

- Updated the pure `[out] SAFEARRAY**` Windows regression so the caller's existing value is deliberately a BSTR, not an array. Dispatch construction must still succeed and expose a NULL native SAFEARRAY pointer, proving the old caller value is neither read nor marshaled.
- Commit: cb8d7e30; devlog update: 730c762e.

---

## 2026-12-05 — Pure [out] ByRef allocation is now genuinely input-free

- Follow-up audit found that the dispatch layer skipped reading the caller for pure [out], but `BuildNativeAutomationByRefArgument` still read its internal reference cell and marshaled an initial value. This was especially problematic for SAFEARRAY** because a typed zero/empty array is not the same as a NULL output pointer, and the previous path could allocate then destroy a temporary SAFEARRAY.
- Split native ByRef allocation from input initialization. Existing `BuildNativeAutomationByRefArgument` retains its input-bearing behavior; new `BuildNativeAutomationByRefArgumentUninitialized` allocates zeroed native storage without reading or marshaling any initial value.
- Dispatch now uses the uninitialized path for pure [out] parameters. For a reference aliased by an input-bearing formal, it seeds the shared cell from the pre-snapshotted input value regardless of argument order. Pure [out] SAFEARRAY descriptors use an unallocated empty VBA array only for the portable reference-cell type declaration; the actual native SAFEARRAY** cell starts NULL.
- Added a Windows regression proving a pure [out] SAFEARRAY** has a valid ByRef cell address and a NULL initial SAFEARRAY pointer.
- Commits: 10631428 (separate allocation from initialization), 72e6d99c (dispatch integration and alias seeding), b436cb19 (SAFEARRAY** regression), bbd49bd0 (unallocated array descriptor seed).
- CI remains unverified: latest observed Actions jobs were runner_id=0 / steps=0; no test execution is claimed.

Next: add pure [out] VARIANT** and interface pointer writeback cases through the in-process IDispatch fixture; then audit Invoke HRESULT failure behavior and resource ownership on partial output replacement.
 
---

## 2026-12-05 — Native pure [out] ownership semantics

- Extended pure [out] ByRef initialization beyond typed zero values: native BSTR* cells are now reset to NULL after allocation, so a COM callee can assign a new BSTR without leaking an allocated empty string. IDispatch** remains NULL; scalar cells are zeroed; VARIANT cells are cleared to VT_EMPTY.
- Added NativeAutomationByRefArgument.InitializeOutput and invoke it only for pure output storage. If the same caller reference is also passed to an [in,out] formal, the shared cell is not reset; the pre-resolved input value remains intact.
- Added a Windows regression that asserts an [out] BSTR* starts NULL, simulates COM assigning a BSTR, and verifies caller writeback.
- Commits: 98426a6c (native cell reset), a4b21f24 (dispatch integration), af502bfb (BSTR output regression).
- CI remains unverified because GitHub Actions runners are not allocated; no tests have executed.

Next: support and test SAFEARRAY** pure [out] initialization, then test BSTR/VARIANT/[out] writeback through the in-process IDispatch fixture and define whether failed Invoke calls should publish partial ByRef outputs.
 
---

## 2026-12-05 — Windows native ParamArray and pure [out] ByRef boundary

- Added a Windows/amd64 in-process IDispatch fixture case that receives the real DISPPARAMS built from a ParamArray call. It asserts native cArgs and the reverse COM VARTYPE sequence for expanded values followed by the fixed positional argument.
- Fixed pure [out] ByRef marshaling: the native DISPPARAMS builder previously read caller storage unconditionally, overriding the interpreter's Empty initialization and leaking stale input values into an output-only parameter. It now avoids caller reads for Direction=out and initializes a correctly typed zero value for supported scalar, BSTR, dispatch, date, currency, and Variant cells.
- Preserved alias semantics when one caller variable is passed to both [out] and [in,out] formals: input-bearing aliases are pre-read before native cell allocation, so argument order cannot cause an [out] slot to seed a shared cell with zero. Added Windows regressions for stale-value suppression/writeback and the out-first alias case.
- Commits: 820d701e (native IDispatch ParamArray fixture), 375f2c9e / 529f6e21 (pure [out] initialization), fec7ce9d (pure [out] regression), 529f3cbf / d3610c43 (alias-safe initial cell), 5826c301 (alias regression), 0bbd6367 / 0c2911fd (imports and Variant fallback).
- Windows tests and Go tests remain unexecuted in CI: latest jobs have runner_id=0 and steps=0. No test-pass claim is made.

Next: extend the native fixture to validate actual scalar/BSTR argument payloads and ByRef out writeback through IDispatch::Invoke; then verify SAFEARRAY** [out] initialization and audit HRESULT failure writeback policy.
 
---

## 2026-12-05 — ParamArray identity validation across argument slots

- Moved case-insensitive duplicate-parameter validation ahead of ParamArray expansion so a ParamArray slot cannot bypass the same parameter-identity guard used by ordinary positional/named arguments.
- Added a regression for a ParamArray slot colliding by name with another argument slot.
- Commits: 00c573fd (implementation), b1266d8c (regression).
- CI still has no assigned runners and no executed steps; all Go verification remains unconfirmed.

Next: native Windows fixture coverage for actual expanded DISPPARAMS and audit [out] ByRef initial-value handling in the native marshaler.
 
---

## 2026-12-05 — Optional Missing holes and omitted ByRef marshaling

- Added DISPPARAMS regressions proving an omitted Optional positional argument remains a Missing sentinel in its signature slot after COM argument reversal, and an explicitly named Optional Missing argument remains in the named prefix with its resolved DISPID.
- Fixed a native-boundary defect for omitted Optional ByRef parameters: BuildExternalDispatchRequest previously retained ByReference=true even though an omitted parameter has no caller reference. The Windows adapter correctly requires a reference for every ByRef slot, so such a call would fail before Invoke. The projected DispatchArgument now sets ByReference only when the slot was actually supplied; omission remains a by-value Missing sentinel.
- Extended optional [out] regression to pass the resulting request through BuildAutomationDispatchParameters and assert the final DISPPARAMS slot is Missing and not ByRef.
- Commits: 641a2e82 (optional-hole tests), 695e5bfc (implementation), 50d4a584 (end-to-end regression).
- CI remains unverified: recent jobs fail with runner_id=0 and steps=0.

Next: add a Windows native IDispatch fixture for ParamArray expansion and optional Missing holes, then audit named DISPIDs sourcing from imported FUNCDESC metadata rather than relying on adapter callers to assemble a map.
 
---

## 2026-12-05 — Expand external ParamArray into Automation arguments

- Closed a runtime boundary gap: external ParamArray values were preserved in DispatchArgument.Variadic, but BuildAutomationDispatchParameters previously emitted only the slot's placeholder Value. Native IDispatch::Invoke therefore did not receive the actual variadic elements.
- The platform-neutral DISPPARAMS builder now expands each ParamArray element into an ordinary positional DispatchArgument, then applies the standard reverse rgvarg ordering. An empty ParamArray contributes zero arguments.
- Rejects named, Missing, or ByRef ParamArray containers; rejects Missing elements and variadic payloads attached to non-ParamArray slots. Each emitted element is cloned and carries no caller storage reference.
- Added runtime-level ordering/empty/invalid-shape regressions and interpreter integration coverage from BoundExternalMember.BindArguments through BuildExternalDispatchRequest to BuildAutomationDispatchParameters.
- Commits: 07fdf7d0 (implementation), c0371d3e (runtime tests), 17444675 (self-contained invalid-shape fixture), e2bbedab (interpreter integration), 971d87d9 and 9eff91f7 (correct Kind type assertions).
- CI has not run any job steps because runners remain unassigned; compilation and tests remain unverified.

Next: inspect optional Missing argument holes and named argument metadata end-to-end, then add a Windows native IDispatch fixture with multiple expanded ParamArray elements to assert actual DISPPARAMS.cArgs and rgvarg order.
 
---

## 2026-12-05 — Automation named-argument binding hardening

- `BuildAutomationDispatchParameters` now rejects duplicate parameter bindings case-insensitively across positional and named slots, duplicate resolved named DISPIDs, and ordinary named parameters attempting to use reserved `DISPID_PROPERTYPUT` (-3).
- Property setter value remains a dedicated first named slot with the reserved DISPID and is not conflated with index parameters.
- Named DISPID lookup now scans all case-insensitive key matches and rejects conflicting IDs rather than returning whichever map entry happens to be visited first. This removes Go map iteration nondeterminism for malformed lookup tables.
- Regression coverage includes duplicate names, positional/named collisions, duplicate IDs, reserved ID misuse, valid setter layout, and conflicting case-folded lookup keys.
- Commits: `f5bb8e995ad460678f009abe51adb6bd4cfd7eac`, `b659d4cd5a00cc73431113b6b288a489f126f94b`, `11d68cae810940e2289f83c8a62cf51880b7fe37`, `88a5f4788483ce3a4e156ec9e0c1d25f37cbb192`.
- CI jobs still terminate before runner allocation (`runner_id=0`, `steps=0`); compilation and tests are unverified.

Next: validate the entire path from imported parameter descriptors to interpreter DispatchRequest, including optional positional holes, ParamArray, LCID/retval filtering, and named argument DISPIDs. Add public-path integration tests before changing native Windows marshaling.
 
---

## 2026-12-05 — Reject ambiguous Automation DISPPARAMS bindings

- Hardened `BuildAutomationDispatchParameters` before it emits the platform-neutral DISPPARAMS layout.
- Duplicate parameter bindings are rejected case-insensitively across positional and named slots, preventing the same signature parameter from being supplied twice.
- Named parameters resolving to the same DISPID are rejected; ordinary named parameters may not claim the reserved `DISPID_PROPERTYPUT` value (-3).
- Property setter's dedicated value slot remains separate and is still emitted first with the reserved property-put DISPID.
- Added regressions for duplicate named arguments, positional/named collisions, duplicate resolved DISPIDs, reserved DISPID misuse, and a valid setter layout.
- Commits: `f5bb8e995ad460678f009abe51adb6bd4cfd7eac` (implementation), `b659d4cd5a00cc73431113b6b288a489f126f94b` (tests).
- CI/test execution has not been verified; no pass is claimed.

Next: audit named argument resolution from imported FUNCDESC parameter metadata through interpreter binding into the Automation adapter, especially optional holes and ParamArray expansion; then exercise the same invalid/valid matrix through the public dispatch path.
 
---

## 2026-12-05 — Deterministic Type Library dependency graph order

- Added a DAG regression with five shared/transitive dependencies and a root whose reference list is deliberately permuted between two builds.
- Asserts identical dependency-first order across builds, graph validation for both snapshots, and exactly one provider load per dependency.
- Existing coverage already exercises shared dependency deduplication, cycle path diagnostics, deep iterative traversal, cancellation, and provider identity substitution; this test closes the determinism gap explicitly.
- Commit: `d8383bdc3372665e1ec0a9a3176c4175a49dd06d`.
- CI/test execution has not been verified; no passing result is claimed.

Next: define and test a host-neutral Automation invocation request/result contract that uses the validated accessor, DISPID, InvokeKind, argument order, named argument DISPIDs, and ByRef write-back semantics. Keep the runtime independent from COM and let the future adapter own native marshaling.
 
---

## 2026-12-05 — Property Get/Let/Set snapshot round trip

- Added a full Property Get/Let/Set family fixture and exercised ImportLibrary → MarshalLibrary → UnmarshalLibrary.
- The test verifies accessor identity by InvokeKind, shared DISPID, default-member metadata, optional index parameter flags/default value, and the setter value-parameter distinction (Let Variant vs Set Object).
- Re-resolves the three accessors with FindPropertyAccessors and verifies FindDefaultMember for Property Get after restoration.
- Verifies Library.Clone keeps accessor pointers tied to its own member slice and parameter defaults isolated from the original snapshot.
- Commit: `172044e17c8c90cb08831fa2c86301635069b1f5`.
- CI/test execution has not been verified; no passing result is claimed.

Next: extend project-level dependency graph coverage for shared transitive nodes, deterministic traversal, and cycle diagnostics; then define a provider-neutral invocation contract that consumes the normalized accessor and parameter metadata without coupling the language runtime to COM.
 
---

## 2026-12-05 — Type Library snapshot round-trip for raw Automation flags

- Added codec regression coverage proving `MarshalLibrary` / `UnmarshalLibrary` preserve raw VARDESC `VARFLAGS`, FUNCDESC `FUNCFLAGS`, and PARAMDESC `PARAMFLAGS`, including unknown high bits.
- The fixture covers both module-level and type-level variables, external variable type qualification, ByRef metadata, Optional/HasDefault state, and a typed default value.
- The test asserts full structural equality after the snapshot round trip and checks the semantic VARFLAGS helpers remain correct after restoration.
- Commit: `7944ebf01ac44899bd60fc65cd0ba713313594fd`.
- CI/test execution remains unverified; no pass is claimed.

Next: extend codec coverage to full property accessor families (Get/Put/PutRef, DISPID, index names/order, default member metadata), then add project graph tests for shared transitive dependencies and cycle handling.
 
---

## 2026-12-05 — Semantic VARDESC / VARFLAGS accessors

- Added `Variable.HasFlag` for querying raw VARFLAGS bits, including unknown/future bits that the portable model intentionally preserves.
- Added semantic helpers for the commonly consumed flags: `IsReadOnly`, `IsSource`, `IsBindable`, `IsHidden`, `IsRestricted`, `IsDefaultBind`, and `IsNonBrowsable`.
- Helpers are available for both module-level and type-level VARDESC variables; no flag normalization discards the original raw bitset.
- Added regression coverage for the imported global and record-field variables, every helper, an unknown future flag, absent flags, and Clone preservation.
- Commits: `970f549f7f1d196cbcf7a5381a2a7323be400260` (API), `465b7d765767997e3252f31f7f6658b8399bed83` (tests).
- CI/test execution has not been verified in this batch. Do not infer a passing suite from successful GitHub contents commits.

Next: inspect Type Library codec round trips for all VARDESC/FUNCDESC metadata (especially raw VARFLAGS, raw PARAMFLAGS, unknown bits, and optional/default values), then add property-accessor family round-trip coverage and multi-project shared/cyclic dependency tests.
 
---

## 2026-12-05 — FUNCDESC calling-convention normalization

- The host-neutral importer now derives the normalized `CallingConvention` from the raw FUNCDESC `CALLCONV` code when the descriptor does not already provide a normalized value.
- Known codes 0–9 map to the portable FastCall, CDecl, Pascal, Macro, StdCall, FPFastCall, SysCall, MPW, MPWCDecl, and PPC values. The raw code and presence bit are always retained.
- Explicit normalized values take precedence over derived values. Unknown future codes remain available through `CallingConventionCode` without inventing a normalized interpretation.
- Added table-driven regressions for all known codes, explicit-value precedence, and unknown-code preservation.
- Commits: `190fe99a1919a7ce4736282cb6c787cdf62581c3` (importer), `e0b50c8a638d3b2ae379b5020e71369a1a5d492f` (tests).
- CI remains blocked before runner allocation; no test-pass claim is made.

Next: extend the same importer audit to VARDESC/VARFLAGS and optional/default parameter metadata, then verify Type Library import/export round trips and project-level shared dependency/cycle handling.
 
---

## 2026-12-05 — Host-neutral importer implemented-interface regression coverage

- Added `internal/typelib/import_implemented_type_regression_test.go` to cover the end-to-end projection of `TYPEATTR` source-interface metadata and `IMPLTYPEFLAGS` relationships through `ImportLibrary`.
- The regression checks the legacy default/source-interface fields, qualified `DefaultInterfaceRef` / `SourceInterfaceRefs`, complete implemented-interface flags, and rejection of conflicting default-interface declarations.
- This closes a gap in importer coverage: the normalized model and validation already supported qualified CoClass references, but the importer regression suite did not assert that every convenience and qualified representation stayed synchronized.
- Commit: `47dacf741e04b4bc3ef8dee5ad21a3f972c6cb0d`.
- CI has not yet been verified for this commit. No Go test-pass claim is made.
 
Next: inspect importer/exporter round trips for VARDESC/VARFLAGS and FUNCDESC calling-convention / optional-parameter metadata; add graph-level project tests for shared transitive dependencies and dependency cycles; then run the focused typelib suite and full repository suite when an Actions runner actually allocates.
 
---


## 2026-12-05 — Transitive Type Library dependency closure

- Added project-level dependency closure resolution for Type Libraries. A project's direct references now cause their declared Type Library dependencies to be loaded recursively, including multi-hop dependencies and cycles.
- Every loaded library is checked against the requested identity; nil provider results, missing dependencies, invalid metadata, and identity mismatches abort the operation.
- The resolver stages cloned snapshots, registers the complete closure in an in-memory provider, then runs `ValidateWithProvider` on every library. This makes the qualified alias, method parameter/return, CoClass default-interface, and source-interface validation effective against the complete dependency graph rather than only directly loaded libraries.
- Both `ResolveTypeLibraries` and `ResolveTypeLibrariesGraph` now resolve and validate dependency closures before publishing. Project graph updates remain atomic: a failure in any transitive dependency prevents all staged projects from being updated.
- Added tests for a three-library dependency chain with a cross-library alias and for atomic failure when a transitive dependency is missing.
- Commits: `ffacc07e33c05c2fe39572a229b3cc5dfca464f9` (closure resolution), `580dbbc9a15ec68f7f5ca24727c9b6c77aff9875` (tests).
- CI/test execution remains to be checked; no test-pass claim is made in this handoff.

Next: add graph-level transitive dependency tests (including a dependency cycle and shared dependency across projects), audit import/export metadata population, and expose a host-neutral import builder for TYPEATTR/FUNCDESC/IMPLTYPEFLAGS data without introducing a Windows or Office dependency into the language core.


## 2026-12-05 — Qualified CoClass default and source interfaces

- Added reusable `TypeReference{Name, Library}` metadata while retaining the legacy CoClass `DefaultInterface` and `SourceInterfaces` string fields for source compatibility.
- Added `Type.DefaultInterfaceRef` and `Type.SourceInterfaceRefs` so default interfaces and outgoing event/source interfaces can identify their declaring Type Library explicitly.
- Structural validation checks CoClass-only placement, non-empty names, consistency between the legacy default-interface name and its qualified descriptor, declared external dependencies, and duplicate qualified source-interface references.
- Added `ResolveTypeReferenceDescriptor` as a shared resolver entry point for qualified type descriptors.
- `ValidateWithProvider` now resolves CoClass default and source interfaces through the declared-reference graph and requires each target to resolve to Interface or Dispatch. This rejects missing targets and known non-interface types instead of accepting a same-named type from an unrelated library.
- Deep cloning copies each descriptor and its optional Library identity.
- Added tests for valid external default/event interfaces, a record incorrectly used as a default interface, a missing source interface, and clone isolation.
- Commits: `9982524fc5440ff4b6bd9e8898bb2f6ac812bd48` (model), `7d998725273422b4770172eb88869547958d35c6` (clone), `5f2561b636483148a7eabf942906aa9c7c2bd204` (resolver/validation), `2a2fdec8ab61bce63cce03f57625700db34a7825` (tests).
- Test and CI status must be checked after the final documentation commit; no test-pass claim is made here.

Next: reconcile legacy and qualified CoClass metadata in importers, add explicit source-interface flags/association semantics where provider metadata exposes them, and audit all import/export paths so the new descriptors are populated consistently rather than only supported by the normalized model.


## 2026-12-05 — Explicit external type references on method signatures

- Added `Member.ReturnTypeLibrary *Identity` and `Parameter.TypeLibrary *Identity`. Existing string-only signatures remain source-compatible and continue to represent local, intrinsic, or unresolved Automation names.
- Structural validation now requires every explicit return/parameter library identity to be present in the declaring library's References list and rejects a library identity without a corresponding type name.
- Added `Library.ResolveTypeReferenceInLibrary` to resolve a named type against either the current library or an explicitly declared referenced library. The resolver checks provider availability, dependency declaration, missing target types, and follows aliases to canonical library-qualified identities.
- `ValidateWithProvider` now resolves explicitly qualified method return types and parameters, and uses the same qualified resolver for Property Get/Let and Property Set value types.
- Deep cloning now copies return-type and parameter type-library identities, avoiding pointer sharing between snapshots.
- Added tests for external method parameter/return resolution, missing external return types, undeclared member type libraries, and clone isolation.
- Commits: `df6c5f159092db5a26d5306f74b3a5d999f8fc87` (member annotations), `0543be922bc4681f882204aa7334ce53f33098ce` (clone), `363a46dafb04017839ac80fe2a2574b183ae71a3` (resolver), `be8c80ef12f3e8f369b8ec12b68c35c84717dd16` (tests), `58529bab4578636b67d6b92ebfe4194d5c22f2f9` (parameter annotation).
- CI and test execution must be checked after this batch; no test-pass claim is made here.

Next: add explicit TypeReference metadata for CoClass default interfaces and source/event interfaces, validate those references through the same provider-aware resolver, and check that resolved targets are Interface or Dispatch types. Then consolidate string and qualified references into a shared API without breaking existing provider adapters.


## 2026-12-05 — Provider-aware Type Library validation

- Added `Library.ValidateWithProvider(ctx, provider)`. It runs the existing structural validation, resolves every explicitly external alias through the declared-reference graph, and honors context cancellation.
- Property Get/Let value types are compared using resolved, library-qualified identities, so aliases in separate Type Libraries cannot pass merely because their source names match.
- Property Set / PutRef final value parameters are checked as object-reference assignments when metadata is available. Interface, Dispatch, and CoClass targets are accepted; known scalar/record/enum targets are rejected. Unknown intrinsic or generic Automation descriptors remain permitted because metadata providers may omit their definitions.
- Added tests for matching and mismatching cross-library Get/Let aliases, valid interface and invalid record Property Set targets, and canceled contexts.
- Commits: `b7387401b30817f88b62c3a4e2d87470dbd14538` (provider-aware validation), `9cf3bb60dcbb30a3897a926d6a0cd78106de843d` (generic descriptor handling), `cee419632ed3b9c9c34a044b23590455368bb5be` (tests), plus `[latest]` (validate all explicit external aliases).
- Tests have not been executed locally in this workflow; CI status must be checked before claiming a pass.

Next: extend type references on member return/parameter descriptors so direct external interfaces (not only aliases) carry an explicit declaring-library identity; then model CoClass default-interface and source-interface references with the same resolver rather than relying on unqualified names.


## 2026-12-05 — Cross-Type-Library alias references

- Added explicit `Library.References []Identity` metadata and optional `Type.BaseTypeLibrary` for aliases whose targets are declared by another Type Library. Existing local aliases and intrinsic/external unresolved names retain their previous representation.
- Added `ResolveTypeReferenceWithProvider`, which follows local and cross-library alias chains through the existing `Provider` abstraction. External libraries are loaded only when explicitly declared in the current library's References list.
- Resolver checks context cancellation, missing referenced libraries, missing target types, undeclared references, and alias cycles spanning multiple libraries.
- Deep cloning now copies the reference list and the optional alias-library identity without sharing mutable pointers.
- Local `ResolveTypeReference` now rejects explicitly cross-library aliases instead of accidentally resolving a same-named type in the current library. Provider-less `Validate` defers type equality checks involving such aliases rather than making an incorrect local inference.
- Added tests for successful cross-library resolution, undeclared references, missing target types, cross-library alias cycles, and clone isolation.
- Commits: `43941aa4d67711407177ed9d5be800542a2c6f6e` (model), `46a036781004d11149566271b3a29df53e3a055e` (clone), `5d178f2f4e2670b6c4ed3e122bc662f0aa4c12fc` (resolver), `52ae4a8a43296a6ac0e158c0afd366cb6d608b0b` and `f28153f2f1f4d2d50b3c8a6fe14ce2ed453a2a5` (validation), `f2e252c07241cb101e6d0ff78ebe029ffe53f9f4` (tests), `4612b45a6707d5b42548b63e21b9457792b2a295` (provider-less validation safety).
- Tests have not been executed in this workflow; no test-pass claim is made.

Next: add provider-aware validation for Property Get/Let/Set families so cross-library alias identity is checked rather than deferred; then validate Property Set value types using interface identity and dispatch/coclass relationships without imposing scalar Property Let rules on object assignment.


## 2026-12-05 — Library-qualified Automation type identity and alias resolution

- Added `TypeIdentity`, whose key includes the declaring Type Library identity and prefers a type GUID, falling back to the type name and kind. Same-named types from separate libraries therefore do not collapse into one identity.
- Added `Library.ResolveTypeReference` to follow local `KindAlias` chains through `Type.BaseType`, returning a library-qualified terminal identity for locally declared types and a normalized terminal name for intrinsic/external references.
- Alias cycles and aliases without a base type produce explicit errors. Unresolved terminal names remain supported because a snapshot may not contain every referenced library or intrinsic type.
- Property Get / Let compatibility now compares resolved identities, allowing a local alias and its target interface/record to match without accepting unrelated local types.
- Added tests for cross-library identity separation, alias chains, cycles, missing alias targets, and alias-equivalent Get/Let signatures.
- Implementation: `47734d54028e61de011dea09d559864b280342c5`.
- Tests: `ef687d7ed35d770f8feaea4613b5a8e5d6ba143e`.
- No test-pass claim: CI must execute the Go test steps on an allocated runner.

Next: introduce an explicit cross-library type-reference form or resolver context so aliases can target types in referenced libraries, then apply that resolver to Property Set interface compatibility. Preserve support for intrinsic and incomplete metadata.

## 2026-12-05 — Mixed ByRef/value multi-index coverage

- Added a mixed signature regression: first index is ByRef, second index is a side-effecting ordinary expression, and the assigned value is another side-effecting expression.
- The test checks reference metadata, caller-variable write-back, and exactly-once execution of ordinary expressions.
- Commit: `8cd07e0cfd62f44af909441727dc2bc5822b9e63`.
- Tests remain unverified because CI jobs have not allocated a runner.
- Next: inspect accessor-family signature compatibility and test getter/setter index metadata alignment.

---

## 2026-12-05 — Multi-index setter preflight coverage

- Added malformed multi-index assignment cases for unknown names, positional-after-named ordering, and case-insensitive duplicate names.
- All candidate calls contain side-effecting index and RHS functions; the test asserts no expression executes and no Host dispatch occurs after structural validation rejects the call.
- Commit: `bcfe8880b74fa425267d027179d3ec4342505fe8`.
- CI execution remains unverified until a runner allocates and executes Go test steps.
- Next: mixed ByRef and ordinary index argument aliasing.

---

## 2026-12-05 — Multi-index setter evaluation-order coverage

- Added a side-effecting two-index named Property Put test.
- Source order is intentionally column then row, while TypeLib declares row then column. The test asserts source-order evaluation, declaration-order Host slots, RHS-last execution, and exactly-once evaluation.
- Commit: `2b8bd3b659bad4433432b76098b454f1be0c89a1`.
- CI has not yet executed tests; require a real runner and Go test steps before reporting a pass.
- Next: multi-index malformed-call preflight with side effects and ByRef expression interactions.

---

## 2026-12-05 — Multi-index ByRef setter write-back

- Added a two-index default Property Put regression test. Both index arguments are ByRef and are supplied by name in reverse order.
- Host-side writes through both references are asserted against the original VBA variables; dispatch order and RHS placement are also checked.
- Commit: `c1bf1b4cea1a018160fb0007a037e8f49787ab39`.
- CI must still be treated as unverified unless Go test steps execute on a runner.
- Next: multi-index side-effect expression evaluation order and exactly-once semantics.

---

## 2026-12-05 — Multi-index default setter coverage

- Added a write-only default-property test with two named indices, intentionally supplied in reverse order.
- Covers both scalar Property Put and object Property PutRef, checking dispatch order follows the declared signature and that the object reference is preserved.
- Commit: `95d8ce5862cf8444fe9b57d32a3c0a3df587a823`.
- CI remains blocked before test execution (`runner_id=0`, zero steps); no test-pass claim.
- Next: multi-index ByRef index semantics and side-effect evaluation ordering, then full suite verification.

---

## 2026-12-05 — Indexed Property PutRef coverage

- Added named and positional index execution cases for a non-default write-only Property PutRef, including an omitted Optional parameter.
- Dispatch assertions cover Property PutRef, parameter slot order, Missing semantics, and object identity.
- Commit: `b75da99c8d99228874649111f6ad3b7741aae739`.
- Latest observed CI jobs have `runner_id=0` and no steps, so the workflow failure reflects runner allocation rather than a demonstrated Go test failure. No passing test claim.
- Next: validate the complete suite in an environment that actually allocates a runner; then extend setter family coverage to multiple indices and ByRef indices.

---

## 2026-12-05 — Named indexed external setter coverage

- Added a test for non-default named indexed property assignment, covering named and positional index arguments with an omitted Optional parameter.
- Confirms final dispatch parameter order and values (index / Missing locale / assigned RHS), as well as Property Put and member name.
- Commit: `17eb54f7c469c4cea150b7f9439ee9ff339af18b`.
- Next: mirror the coverage for Property PutRef and multiple index parameters; then validate with focused and full test runs when CI runners are available.
- No test-pass claim is made for this commit.

---

## 2026-12-05 — Named write-only Automation properties

- Added a runtime-level test exercising ordinary named write-only properties, distinct from the existing write-only default-property tests.
- `widget.Count = 23` must dispatch Property Put; `Set widget.Child = child` must dispatch Property PutRef and preserve the host object identity. Neither property provides Property Get.
- Commit: `8817b20c3c6d0455e4ad4012bcde1de3e3147882`.
- The commit is not equivalent to a passing test run; CI runner allocation remains the verification blocker.
- Next: named/indexed setter argument coverage and full-suite verification.

---

## 2026-12-05 — Setter value parameter validation

- Property Put/PutRef's final visible value parameter is now restricted to input-by-value semantics. Optional/defaulted, ByRef, [out], and [in,out] value parameters are rejected. Empty direction remains accepted for backward compatibility; [in] is accepted.
- Regression tests cover each rejected mode and both accepted direction forms.
- Commits: `5006d74344f7d37b42f6a3ee6e02d10f1d32b2f4`, `5d9ec04976be547307a511683f304833a1aef719`.
- Not test-verified yet; distinguish GitHub commit acceptance from Go test execution.
- Next: integration coverage for partial accessor families and assignment dispatch.

---

## 2026-12-05 — Property accessor semantic validation

- Direct semantic binding now accepts only Property Get, Property Put, and Property PutRef for property members; unknown values no longer slip through when callers bypass Type Library snapshot validation.
- Put/PutRef must expose a source-level assigned-value parameter after excluding hidden LCID/retval slots. ParamArray cannot occupy that value slot. Property Get may remain parameterless.
- Regression coverage includes invalid invoke kind, missing setter value slot, ParamArray misuse, and all three supported accessor kinds.
- Commits: `67bc3ab679d305cb9936a2e80db94194468dab9f`, `472f9aeb845edeb138661e4dbc77902f1bd0a470`.
- Not test-verified. Continue to distinguish code committed from code verified until CI reaches an allocated runner.
- Next: test accessor registration and full Let/Set execution paths, especially indexed/default properties.

---

## 2026-12-05 — Property accessor lookup API

- Added `FindMemberByInvokeKind` and `FindPropertyAccessors` to the Type Library model so Automation Property Get/Put/PutRef accessors sharing a source-level name can be resolved independently.
- The legacy `FindMember` API remains unchanged for compatibility; new code handling properties must use the invoke-kind-aware lookup to avoid accidentally selecting the wrong accessor.
- Tests cover all three accessors sharing a DISPID, invalid invoke kinds, missing accessors, and nil receivers.
- Commits: `bdda249cfdb3b51bcb01d21d38ad7a5477b3ca24`, `9d595893fe30cfe716c316889cb296f28b15879e`.
- Not test-verified locally. CI runner allocation remains the gating issue; no green run is claimed.
- Next: integrate accessor-aware lookup in semantic/interpreter resolution and implement Let-vs-Set assignment selection without conflating object references and scalar values.

---

## 2026-12-05 — Semantic and dispatch direction guards

- `semantic.BindExternalMember` now rejects invalid non-empty Automation parameter directions before constructing a bound call descriptor.
- `BuildExternalDispatchRequest` repeats the same validation as a final boundary guard, so callers that construct semantic bindings directly cannot bypass it.
- Accepted values are `in`, `out`, and `inout`; empty direction remains accepted for legacy/incomplete metadata. Existing ByRef constraints for ordinary `[out]` and `[in,out]` parameters remain unchanged.
- Regressions cover invalid `output` and accepted empty direction.
- Commits: `66b981a260370348509773cc14ba0182a4d448fc`, `c8605e6b531885b5b1351841a2873d53e03c7c02`; dispatch guard commits `7edb188adc0d16a43197fb7f55f4e38ed937ae69`, `2ba8ed5988e4709e5b72f7f3249e25303381eff8`.
- Not test-verified: current Actions runner exits before allocating a runner (runner_id=0, no steps).
- Next: consolidate a table-driven three-layer validation matrix and continue external Automation return/property semantics.

---

## 2026-12-05 — Dispatch-boundary malformed direction guard

- `BuildExternalDispatchRequest` now rejects any non-empty parameter direction other than `in`, `out`, or `inout`. This closes the direct-binding bypass where callers can construct a semantic binding without first registering a validated Type Library snapshot.
- Empty direction remains accepted for compatibility with existing incomplete metadata fixtures. The existing ByRef requirement for ordinary `[out]` and `[in,out]` parameters is unchanged.
- Regression: `TestBuildExternalDispatchRequestRejectsInvalidParameterDirection`.
- Commits: `7edb188adc0d16a43197fb7f55f4e38ed937ae69`, `2ba8ed5988e4709e5b72f7f3249e25303381eff8`.
- No test pass is claimed. Latest observed Actions jobs failed before runner allocation (runner_id=0, no steps).
- Next: mirror the guard in semantic binding and unify the three validation layers' test matrix.

---

## 2026-12-05 — HRESULT-only external dispatch error mapping

- Added TestExternalHRESULTErrorMapsIntoVBAHandler with an external dispatch adapter returning runtime.NewHRESULTError(-2147352571, cause), the signed DISP_E_TYPEMISMATCH HRESULT.
- The parsed VBA procedure catches the host error with On Error GoTo, reads Err.Number and Err.Description, then resumes execution.
- The expected VBA mapping is error 13 (Type mismatch), proving an adapter can preserve a native HRESULT without pre-classifying it as a VBA error.
- The existing runtime classifier already maps recognized HRESULTs; this test covers the complete external-dispatch-to-Err path.
- Execution remains unverified because GitHub Actions jobs currently fail before runner allocation.

---
## 2026-12-05 — Host HelpFile/HelpContext through VBA Err

- Extended TestExternalHostErrorMetadataFlowsThroughVBAHandler to capture Err.HelpFile and Err.HelpContext in the parsed VBA handler in addition to Number, Description, and Source.
- The HostError supplied office-help.chm and help context 73; the test now asserts both values survive the external dispatch and On Error GoTo/Resume Next path.
- No Err object implementation change was needed: errObject.ReadMember already exposes HelpFile and HelpContext, and recordRuntimeError already copies validated HostError metadata.
- This closes the previously identified coverage gap without duplicating or changing the existing Err state implementation.
- Next: add a real external dispatch test for HRESULT-only host errors and confirm the HRESULT mapping reaches Err.Number.
- Execution remains unverified while Actions jobs fail before runner allocation.

---
## 2026-12-05 — HostError metadata through VBA error handler

- Added TestExternalHostErrorMetadataFlowsThroughVBAHandler using a host adapter that returns runtime.NewHostError(440, description, source, helpFile, helpContext, cause).
- A parsed VBA procedure handles the external failure with `On Error GoTo Handler`, reads Err.Number, Err.Description, and Err.Source, then resumes the continuation.
- The regression checks that explicit host error number 440 and its description/source survive the interpreter mapping, and that the caller continues to execute.
- This establishes a concrete adapter contract for Office-kernel integrations: return runtime.HostError when the host has authoritative VBA error metadata.
- Test execution remains unverified because Actions jobs fail before runner allocation (`steps=null`).
- Next: propagate HelpFile/HelpContext through the Err object and cover HRESULT-only host failures.

---
## 2026-12-05 — External output write failure through On Error GoTo

- Added TestExternalOutWritebackFailureFlowsThroughVBAOnErrorGoToHandler using a real parsed VBA procedure and the existing failing `[out] Long ByRef` host adapter.
- The procedure installs `On Error GoTo Handler`, calls the external member, captures `Err.Number` in the handler, and executes `Resume Next`.
- The resumed continuation increments the caller's original typed Long from 7 to 8; the handler observes VBA error 13; the error handler is inactive after completion.
- This complements the existing `On Error Resume Next` integration test and covers label-based recovery across the external Automation dispatch boundary.
- Test execution remains unverified because GitHub Actions jobs have failed before runner allocation with no steps/logs.
- Next: test host-originated `runtime.HostError` metadata (number/source/description) through the same handler path, then audit property-get return dispatch.

---
## 2026-12-05 — Retval validation at semantic binding boundary

- Mirrored retval cardinality and required-[out] constraints in semantic.BindExternalMember, not only typelib.Library.Validate, because callers can construct semantic symbols directly without first registering a validated library snapshot.
- Updated the Type Library validation regression so the retval+LCID conflict reaches its dedicated diagnostic after satisfying required-[out] metadata.
- Strengthened the parsed-source retval integration test to assert ReturnType Long is actually present in DispatchRequest.
- Added a semantic binding regression rejecting duplicate retval parameters.
- Test execution remains unverified; Actions jobs still fail before allocating a runner.

---
## 2026-12-05 — Automation retval contract and return type metadata

- Added ReturnType to runtime.DispatchRequest and populate it from typelib.Member.ReturnType so an Automation adapter can marshal the returned Variant according to the declared function type.
- Documented that [out, retval] is a reserved COM metadata slot, not a VBA source argument or caller ByRef write target; DispatchMemberInvoker's returned Variant is the VBA-visible function result.
- Added Type Library validation for zero or one retval parameter, and when present it must be a required [out] slot (not Optional, defaulted, or ParamArray).
- Added validation regressions for duplicate retval slots and invalid retval direction, plus a dispatch request regression for ReturnType propagation.
- Added parsed-source integration coverage in TestExternalRetvalIsReturnedAsVBAFunctionValue: adapter returns Long(42), and VBA assignment receives 42.
- No test pass is claimed; GitHub Actions runner allocation remains unavailable (`steps=null`).
- Next: exercise `On Error GoTo`/`Resume Next` around failed external output writes and audit return-type conversion behavior.

---
## 2026-12-05 — Automation retval to VBA function result

- Added TestExternalRetvalIsReturnedAsVBAFunctionValue, which parses and executes VBA assigning target.Transform(7) to a typed Long variable.
- The Type Library member declares ReturnType Long and a reserved [out, retval] parameter. The adapter verifies the retval slot is metadata-only (Missing, no caller reference) and returns Long(42) from InvokeDispatch.
- The VBA expression receives 42 from the adapter return value; the retval slot is not consumed as a source-level argument and is not exposed as an ordinary ByRef target.
- Clarifies the adapter contract: COM retval storage is normalized by the provider into the DispatchMemberInvoker return Variant.
- No test pass is claimed; latest GitHub Actions jobs continue to fail before runner allocation with steps=null.
- Next: validate retval metadata cardinality/direction and cover On Error GoTo/Resume Next for external output failures.

---
## 2026-12-05 — Mixed [in,out]/[out] ByRef aliases

- Added TestExternalMixedInOutAndOutArgumentsPreserveAliasSemantics using parsed VBA source that passes one variable to an external [in,out] Long parameter and an [out] Long parameter.
- The adapter receives the caller's initial value (3) for [in,out], Empty for [out], and the same DispatchReferenceIdentity for both arguments.
- Writing 21 through [in,out] is immediately visible when reading the [out] alias; writing 22 through [out] becomes the final caller value.
- This verifies that parameter direction changes the dispatch input value, not the identity of the caller-owned storage location.
- No test pass is claimed; GitHub Actions continues to fail before runner allocation with steps=null.
- Next: cover On Error GoTo and Resume Next for output write-back failures, then inspect retval handling for Automation function returns.

---
## 2026-12-05 — External [out] ByRef alias identity

- Added TestExternalOutArgumentsPreserveAliasedCallerStorage using parsed VBA source that calls FillBoth value, value.
- The adapter verifies both output references expose the same DispatchReferenceIdentity, writes 11 through the first reference, reads 11 through the second, then writes 12 through the second.
- The caller variable finishes at 12. This proves duplicate ByRef arguments preserve shared storage identity and write-through behavior across the Automation dispatch boundary.
- No test pass is claimed; CI runner allocation remains unavailable and the Go 1.23 job has no execution steps/logs.
- Next: cover mixed [in,out] and [out] aliases, then cover On Error GoTo/Resume Next behavior for a write-back failure.

---
## 2026-12-05 — Multiple external [out] writes and partial completion

- Added `TestExternalMultipleOutWritesKeepEarlierSuccessfulWriteWhenLaterWriteFails`, executing a parsed VBA procedure with two `[out] Long ByRef` parameters under `On Error Resume Next`.
- The adapter writes 10 to the first caller variable, then attempts an invalid String write to the second. The first write remains visible, the second caller variable retains its previous value, and VBA captures Err.Number 13 before continuing.
- This explicitly documents ordinary DispatchReference semantics: successful ByRef writes are immediate and are not rolled back because a later output write fails. Host adapters requiring all-or-nothing behavior must stage their output values before publishing them.
- The previous single-output regression also now expects VBA Type mismatch error 13, rather than the generic application-defined error number.
- No local Go test execution is claimed; Actions jobs continue to fail before runner allocation with no steps/logs.
- Next: cover `On Error GoTo` plus `Resume Next` for this multi-output failure, then test duplicate output aliases where two parameters target the same caller variable.

---
## 2026-12-05 — External [out] write-back failure through VBA Resume Next

- Added `TestExternalOutWritebackFailureFlowsThroughVBAResumeNext`, which parses and executes a real VBA procedure with `On Error Resume Next` around an external Type Library `[out] Long ByRef` call.
- The fake Host adapter attempts to write a non-numeric String through the caller's typed Long reference. The write fails with `runtime.ErrDispatchReferenceWrite`; the original caller value remains 7.
- VBA receives the runtime error through `Err.Number` (type mismatch, 13), continues after the failed dispatch, and increments the unchanged result to 8. This verifies the failure crosses the Host adapter boundary and participates in normal VBA statement-level error handling.
- This is committed regression coverage only. No local gofmt/compile/test/race/vet run is claimed; recent GitHub Actions jobs have failed before allocating a runner (`runner_id=0`, no steps/logs).
- Next: cover the same failure under `On Error GoTo` with `Resume Next`, and cover multi-output calls where an earlier successful ByRef write remains visible if a later output write fails.

---
## 2026-12-05 — Structured external ByRef write-back errors

- Added `runtime.ErrDispatchReferenceWrite` so The interpreter can distinguish caller-reference write-back failures from their own invocation failures using `errors.Is`.
- `externalVariableReference.Write` now wraps declared-type conversion, object-assignment, and storage-proxy write errors with the sentinel while preserving the underlying cause and variable name.
- The typed `[out] Long` regression now asserts the structured error identity and confirms the caller's previous value remains unchanged after failed conversion.
- This does not add rollback: successful writes remain immediate, and a failed later host operation does not undo earlier successful ByRef writes.
- Go 1.23 CI still fails before runner execution (`steps=null`); no test pass is claimed.

---
## 2026-12-05 — Optional external [out] omission semantics

- Added `TestOptionalExternalOutParameterPreservesOmissionSemantics`: both an omitted Optional `[out]` slot and an explicit `Missing` remain `Missing` at the dispatch boundary and carry no caller reference.
- Added `TestSuppliedOptionalExternalOutParameterRetainsWritebackReference`: a supplied Optional `[out] ByRef` argument is write-only on entry (`Empty`) and retains its live caller reference.
- These tests distinguish omitted Optional storage from a supplied output target without exposing stale caller values to the adapter.
- Test execution remains unverified because the latest Go 1.23 Actions job failed before runner steps (`steps=null`).
- Next: extend the same semantics through parsed VBA source and `On Error Resume Next`, then validate type-library output conversion/error mapping.

---
## 2026-12-05 — External [out] write-back type enforcement

- Added `TestExternalOutDispatchUsesCallerDeclaredTypeOnWriteback` with convertible and invalid output values.
- The fake Automation adapter verifies that a Type Library `[out] Long ByRef` parameter receives `Empty` on entry while retaining a live caller reference.
- A returned String `42` is converted by the caller's declared VBA Long variable and stored as 42. A non-numeric String fails at `DispatchReference.Write`; the caller value remains 7.
- Clarified the runtime-level `DispatchReference` contract: caller-declared type/object/declaration rules apply; failed conversion does not publish a partial value; successful writes remain immediate if the host call later fails.
- This is committed regression coverage and contract documentation. No test execution is claimed until a Go 1.23 runner completes the suite with usable logs.
- Next: cover Optional `[out]` omission versus an explicitly supplied `Missing`, then exercise `[out]` conversion and ByRef failure behavior through parsed VBA procedures and `On Error Resume Next`.

---
## 2026-12-05 — [out] / [in,out] Dispatch boundary handoff

- `[out]` non-retval parameters are now passed to host adapters with `Value = Empty`; their `DispatchReference` is retained for output. This prevents the previous VBA variable value from being misrepresented as an input.
- `[in,out]` keeps its current Variant value plus the caller reference.
- Type-library validation, semantic binding, and dispatch request building reject ordinary `[out]` / `[in,out]` parameters without `ByReference`. Hidden retval and LCID slots are exempt.
- Tests cover out value isolation, reference preservation, inout input preservation, and invalid direction flags.
- Commits: `eb56ba1e239fae61c624b834275981aad02c1e30`, `8170166e5a5e1b1c23a904cac773063d1639b472`, `4cfcb52193f60e10e546c2a6ff9b84fd4a593088`, `cd03685ea2065669275d57838f3ed65b2010aa1e`, `fdb134df04fe13d0cfe51ba4fc41e669f3710fb6`, `275058fe6530882221ba78b7223333c09555ad0d`, `438600ffd6b474070f668ba90f4a8a4dec377103`.
- Validation not confirmed: no local test execution and recent Actions jobs have no accessible step/log output.
- Next: optional `[out]`/Missing semantics, typed caller-variable write-back, and conversion failures.

---

## 2026-12-05 — External Dispatch ByRef failure semantics handoff

- Contract clarified: DispatchReference writes are immediate, not staged. A host write performed before returning an error or panicking remains visible to VBA. There is no interpreter rollback. Adapters needing atomicity must stage changes themselves.
- Added integration coverage for both returned error and panic after a ByRef write, with VBA `On Error Resume Next`; confirms caller storage retains the write, execution continues, and Err retains failure detail.
- Commits: `c08fd4b2d5f1d54bac85608c5c7d81a6c9bbd5e9`, `2d9073a10dd8b074c58d395ec7ef2f9612c18750`, `7dfd5ff389778fde9dc66932493e4b18e99f05db`.
- Tests are not verified: no local Go run and no actionable GitHub Actions logs available.
- Next: investigate DirectionOut input initialization and direction-specific adapter semantics without changing the immediate-write guarantee.

---

## 2026-12-05 — Aliased external ByRef end-to-end handoff

- Added `TestExternalDispatchPreservesAliasedByRefArgumentsEndToEnd`: invokes a registered host member with the same VBA variable in two ByRef slots; adapter observes shared identity and cross-alias read/write, and caller storage ends with the final value.
- Commits: `ac98492dff9dff4edd2de6cfb31b8ccc39c496e2`, `0c21004c55bf36d78f4d53093b87595529adb5e2`, `3fb4e6cc08d64a305de1885c408e18022c5e6784`.
- Runtime contract and wrapper implementation are in preceding handoff section: `runtime.DispatchReferenceIdentity` returns the underlying variable cell.
- Tests remain unverified because no local run was performed and GitHub Actions exposes no steps/logs.
- Next: specify and test error-time ByRef mutation semantics for external Dispatch calls.

---

## 2026-12-05 — External Dispatch ByRef alias handoff

- Introduced optional `runtime.DispatchReferenceIdentity` for stable, comparable alias identity across DispatchReference wrappers.
- Interpreter-backed references return their underlying variable cell, preserving same-variable aliasing across multiple external ByRef parameters.
- Regression test checks same-cell identity, distinct-cell separation, and cross-alias read/write visibility.
- Commits: `3162e791b2431336a3b502b8cccd186026ffb9bb`, `0492975a1bad0075350ae8a64cf07ac8e17cbbba`, `64eaa87bf8f9722c1273eb7127ee8fdfe017bdd8`, `0cd5248c2dbab8299dff86856bcc71f1cc1cd498`.
- Tests have not been confirmed passing: Actions runs continue to fail without job step/log data, and no local Go test run was performed.
- Next: add end-to-end aliased ByRef external Dispatch tests and define error-time write-back semantics.

---

## 2026-12-05 — COM activation HRESULT handoff

- Added `E_NOINTERFACE` → VBA 430 and `REGDB_E_CLASSNOTREG` → VBA 429, including error catalog metadata.
- Runtime conversion tests and end-to-end external dispatch tests now cover both values; the VBA handler reads `Err.Number` and `Err.Description`.
- Test HRESULTs use signed decimal values so the constants are representable as Go `int32`.
- Commits: `43cfe168427f494652658a1e2e2fe521897c80a7`, `02202914f23584299ea245ac921b92efc0ec8dab`, `1f80db43158ec42216d4a87ea150953dc49e947e`, `2fea1bfe817ecf5b787a460dbacd2dc296141dfd`, `4cb39cdd8e998dd61ea1919e3022424b83654f9d`.
- GitHub Actions still exposes failed jobs with no steps/logs; validation is unresolved.
- Next: continue external dispatch ByRef/property semantics and obtain a functioning test run.

---

## 2026-12-05 — Automation HRESULT end-to-end handoff

- Added VBA `On Error GoTo` integration coverage for HRESULT mappings 430 (`DISP_E_UNKNOWNINTERFACE`), 458 (`DISP_E_BADVARTYPE`), and 440 (`DISP_E_EXCEPTION`), including `Err.Number` and `Err.Description` reads.
- Commits: `2a6ad9ef594b3911e5cb3b2597baf5868a7dfc09`, `dcc86e20d343c4fd0ed342e727b461e4d0743bcb`.
- CI workflow definition is conventional: checkout, Go 1.23 setup, gofmt check, `go test ./...`, `go vet ./...`. Actions jobs currently fail before exposing steps/logs, so there is no trustworthy test result.
- Next: validate on a functioning runner, then continue expanding Automation error translation only where the HRESULT-to-VBA mapping is well-defined.

---

## 2026-12-05 — Additional Automation HRESULT mappings handoff

- Added `DISP_E_UNKNOWNINTERFACE` → 430, `DISP_E_BADVARTYPE` → 458, and `DISP_E_EXCEPTION` → 440 mappings and corresponding canonical catalog entries.
- Tests cover helper conversion and `MapError` classification, including preservation of the underlying native error cause.
- Commits: `863036fbea4f588fbb58780b6f3ce108a1bdac54`, `891aa9c9124f9658773f19392e3067537f00b917`, `3273bd2088e62fcfba3af36db98b1e913a6059d6`, `dbf40dcea6070512891c620d14bbacacaecd84a2`, `c87cf8fd13cc87e0465e4beb0149592ab905d695`.
- Actions still has no usable execution logs; validation remains unresolved.
- Next: end-to-end `Err` coverage for these HRESULTs and investigate the runner failure.

---

## 2026-12-05 — HostError/HRESULT dispatch handoff

- Added end-to-end registered external dispatch tests for explicit HostError metadata and native HRESULT classification.
- The HostError case checks `Err.Number`, `Description`, `Source`, `HelpFile`, and `HelpContext`; the HRESULT case checks `DISP_E_UNKNOWNNAME` maps to VBA error 438 and preserves the underlying cause text.
- Commits: `9ccb0887b5d245b1c7713ff694d6f63a04994e6f`, `f4e258735d873104d7ad8053c06315c4fe2e65eb`.
- Run #7058 was queued at handoff time; earlier recent jobs report failure without steps/logs. Validation remains unresolved.
- Next: cover wrapped HRESULTs and HostError precedence, then check the full CI result.

---

## 2026-12-05 — Runtime Err source and external dispatch integration handoff

- Runtime failures without Host-provided `Source` now populate `Err.Source` from the EvaluationContext default (`GoVBA`); explicit Host source metadata is preserved.
- Added end-to-end coverage for an external dispatch panic handled by VBA `On Error GoTo`, including reads of `Err.Number`, `Err.Description`, and `Err.Source` before `Resume Next`.
- Commits: `491b776db3465561526d26490cc45dc3eff3c413`, `55d4f3924f29780bfac395f04073ea32a7b0b7d9`, `355d74c12ebe7fa5c7303c490753f0437ebed714`, `9a90f3d2bd3c9bc2c80d1d432b1adf6eb9a4879f`.
- Actions continues to fail before exposing any job steps/logs; no test pass is claimed.
- Next: test HostError/HRESULT metadata end-to-end through registered Type Library dispatch and VBA error handling.

---

## 2026-12-05 — External dispatch panic diagnostics handoff

- Panic diagnostics now identify the Type Library type/member and invoke kind, with DISPID included when the registered request has one.
- Method, Property Get, and Property Put regression cases assert both panic containment and operation context.
- Commits: `84dc8917ec6b8c312fa7c002a1ef49510f0b6fd0` (contextual error) and `2455d6a77caa77849d9e8adcd902df831791617e` (tests).
- No successful Go 1.23 execution is available; recent Actions failures expose no executed steps/logs.
- Next: check latest workflow diagnostics; then continue HostError/Err propagation coverage and validate the entire external dispatch path on a functioning runner.

---

## 2026-12-05 — Mixed scalar/array cleanup handoff

- Added failure-injection coverage for a mixed ByRef call: scalar Stage succeeds, StageArray returns an error, then Rollback and Close both return errors.
- The test checks all error identities, zero partial publication (including versions), and exact lifecycle counts.
- Commit: `3d92796705fee8821ed037cbddaeef1ad8de9f34`.
- Run #7044 again has `steps: null` and `logs_url: null`; no usable test output.
- Next: inspect transaction argument staging order and add callback ordering/cleanup assertions; get an independent Go 1.23 runner to execute gofmt, tests, race, and vet.

---

## 2026-12-05 — Array cancellation handoff

- Added Session-level cancellation tests for ReadArray and StageArray. Both cancel the original invocation context during the adapter callback and verify errors.Is(context.Canceled), no partial scalar/array publication, and Rollback/Close cleanup exactly once.
- Fake adapter now checks context cancellation before returning array data or accepting staged array data.
- Inspected CI YAML: no unusual workflow logic; Go 1.23 setup, formatting, tests, vet. Run #7039 reports failed with missing job steps/logs, so cause remains unknown.
- Commit: `4370766749a05d68a4caa25d6664c186bfccb457`.
- Next: mixed multi-argument failures, cancellation between the final Stage and Commit boundary, and diagnose why Actions job payloads have no steps/logs.

---

## 2026-12-05 — Partial-Begin and array isolation handoff

- Added partial Begin + Close returned-error test. It asserts both errors are preserved, Close once, Rollback never, Host state unchanged.
- Added array transaction clone isolation test for ReadArray return values, StageArray input values, and array metadata bounds.
- Commits: `74d6669228039b0750797d60c28644df409974df`, `d0b74d4181abfce1cc6944b2918e206a0b5c6673`.
- Run #7034 failed with missing job steps/logs; no Go test result can be inferred.
- Next: cancellation during ReadArray/StageArray, multi-argument cleanup with mixed panic/error, and inspect CI workflow configuration because repeated jobs are reported failed without diagnostics.

---

## 2026-12-05 — Array and partial-Begin panic handoff

- Added ReadArray and StageArray panic injection to the external fake adapter and public Session tests for both.
- StageArray test mutates both a scalar and an array in VBA, then panics during array staging; it asserts scalar value/version, array value/bounds/default metadata, and lifecycle remain unchanged/cleaned.
- Added Begin returning partial transaction + error with Close panic; verifies Begin and Close panic error identities, no Rollback, exactly one Close.
- Commit: `e4520d0ec31bae13eb46ef40aada73b5e5eb6490`.
- Run #7027 was queued; inspect its Go 1.23 job and logs before claiming validation.
- Next: test partial Begin with returned Close error as well as panic; audit array metadata cloning and context cancellation at array staging; run targeted and full Go test/race/vet gates on a functioning runner.

---

## 2026-12-05 — Adapter panic containment handoff

- Added tests: Read panic + Rollback panic + Close panic in one invocation; Stage panic with rollback and close.
- Runtime now wraps error-valued panic payloads with `%w`, preserving `errors.Is`; Commit panic still states outcome unknown and does not trigger Rollback.
- Commits: `7ed1bcc2a9adfc733d23e0acfdf0722a51bf387f`, `cdf877acd3ec83f5f81a9291367940d7e1b50cf1`, `fd7b259ec05ceb38b121e4300ed0aa3341da16da`.
- Run #7021 was queued; inspect completion and job diagnostics before claiming verification.
- Next: add StageArray panic coverage, verify panic behavior for partial Begin handles, and exercise Commit/Close error composition plus the full CI gate.

---

## 2026-12-05 — Cleanup error aggregation handoff

- New external Session conformance test injects Stage, Rollback, and Close failures simultaneously and asserts all three sentinel errors remain discoverable via `errors.Is`.
- It also verifies no Host publication, no Commit attempt, exactly one Rollback, and exactly one Close.
- Commits: `35854a293ebb090234c4590ee217ec46573b1d40`, `1b85efd36e4f61acfa27be02489b20ddc63c9a50`.
- CI Run #7015 has failed with the same missing Go 1.23 job steps/logs; no test pass is claimed.
- Next: verify this failure-injection test on a functioning runner, then add analogous tests for Read/StageArray panic and Rollback/Close panic, and review cancellation and unknown-outcome behavior for all terminal paths.

---

## 2026-12-05 — Commit-boundary cancellation semantics

- Added `TestExternalHostAdapterSessionCancellationDuringCommitDoesNotRollbackOrRetry`.
- The external adapter cancels the invocation context during its single Commit callback and returns `context.Canceled` without publishing. Assertions: Commit attempts=1, Rollback attempts=0, Close=1, Host value/version unchanged.
- The interpreter's transaction scope marks CommitAttempted before invoking the adapter. The finish path therefore closes the transaction but does not issue Rollback or retry after a terminal Commit attempt.
- Commit: `7e22058b2d6d3296ee9d5e51c1d55cac70cd1606`.
- Not yet validated by CI or local Go tooling. Previous Go 1.23 Actions runs #6997/#7002 exposed no steps or logs; no test pass is claimed.
- Next: formalize a public Commit outcome contract: a returned error must be definitive all-or-none failure; a panic/transport interruption can have unknown outcome. Add tests for both and for cleanup error aggregation.

---

## 2026-12-05 — Cancellation-before-Commit rollback conformance

- Added `TestExternalHostAdapterSessionCancellationBeforeCommitRollsBackAndCloses`.
- Cancellation is triggered by the external transaction wrapper during Stage, after VBA execution and after staging the ByRef value, but before Commit. The test requires `context.Canceled`, no Host value/version change, and Begin/Commit/Rollback/Close = 1/0/1/1.
- Rollback explicitly rejects a canceled context, proving the Session cleanup path detaches cancellation for rollback.
- Commit: `a7527dec721143314800dc2b33b12e6b6330ad2e`.
- CI has not returned a workflow run for this commit. Prior Go 1.23 run #6997 and rerun failed without steps/logs; no test pass is claimed.
- Next: validate on Go 1.23, then test cancellation at the Commit boundary. A cancellation observed by Commit must obey the adapter's all-or-none Commit contract; once Commit has been attempted, do not issue Rollback or retry when outcome is uncertain.

---

## 2026-12-05 — Invocation context propagation through external Host transactions

- Added `TestExternalHostAdapterSessionPropagatesInvocationContextAcrossTransaction` in the external public-package conformance suite.
- A private context value is checked independently by adapter `Begin`, transaction `Read`, `Stage`, and `Commit`. The test invokes a real VBA Sub through the Session context-aware API and verifies the resulting Host value and one Begin/Commit/Close lifecycle.
- Commit: `518086c194ddffe19d87c1e1c1e91c3b5b480d4a`.
- CI lookup for this push commit currently returns no workflow run; local Go tooling was not run. Treat the test as committed, not verified.
- Next complete chain: validate this test on Go 1.23, add cancellation-before-commit rollback coverage, then test cancellation racing with Commit and document the adapter's publication boundary. Do not automatically retry after a Commit attempt with unknown outcome.

---

## 2026-12-05 — Concurrent transaction overlap boundary

- Added overlapping-transaction regression: both transactions start at one version, first commit succeeds, second stale commit conflicts, and the first value is preserved.
- Added disjoint-transaction regression: independent location sets both commit; unrelated version changes do not cause whole-domain false conflicts.
- API contract section 29 clarifies conflict granularity is the declared location set, not automatically the entire Host domain.
- Current coverage is deterministic and uses a fake versioned coordinator. Production adapter concurrency/race/stress testing remains outstanding.
## 2026-12-05 — Snapshot isolation and mixed scalar/array transaction boundary

- Fake coordinator captures a consistent Begin snapshot for scalar values, array values, array metadata, and version tokens.
- Scalar Read and array ReadArray now read from the captured snapshot; staged scalar/array writes are visible to subsequent reads in the same transaction.
- Added direct regression tests for snapshot isolation/read-your-writes and for a scalar conflict rejecting a mixed scalar + array/metadata commit without partial publication.
- API contract section 28 records that value and array declaration metadata are one atomic state and that all declared locations must be validated before any publication.
- Next: broaden snapshot tests to mixed scalar/array reads and adapter conformance, then add production adapter race/stress validation when an adapter exists. Current tests use a deterministic fake coordinator only.
## 2026-12-05 — Optimistic conflict / no partial publication

- Fake coordinator now captures per-location versions at Begin and validates the entire declared set before publishing any staged data.
- Added a two-location public invocation regression where a competing Host writer changes one location after staging. Commit rejects the transaction, the untouched location is not partially committed, the competing value survives, and Rollback/Close execute once.
- The regression is a deterministic contract test, not a real concurrent stress test. Production adapters still need their own locking/CAS/version validation and race testing.
- Test execution remains unverified until Actions exposes actual Go test steps.

---

## 2026-12-05 — Deterministic Begin location set

- Added a regression test for sorted unique transaction locations and deterministic alias-handle selection by lowest input index.
- `beginHostArgumentTransaction` passes one canonical descriptor per location and maps every alias input index to it.
- The new test is committed but awaits a functioning Go CI runner.

---

## 2026-12-05 — Commit success / Close failure semantics

- Added regression coverage proving a successful Commit remains published when Close later fails. Expected lifecycle: Begin=1, Commit=1, Rollback=0, Close=1; the Close error is preserved.
- Do not automatically retry an invocation on this error: publication already succeeded and only cleanup failed.
- Test is committed but not yet executed because the GitHub Actions runner has not provided usable test-step output.

---

## 2026-12-05 — Transaction data-operation guards

- Read, ReadArray, Stage, and StageArray now require an Active transaction scope and reject calls after any terminal transition or Close attempt.
- Added `TestHostArgumentTransactionScopeRejectsAccessAfterClose` to assert local rejection and no adapter staging after Close.
- Verify Go 1.23 tests once GitHub Actions provides a runner; do not treat the regression test as executed yet.

---

## 2026-12-05 — Host transaction state machine

- `hostArgumentTransactionScope` now uses explicit Active, CommitAttempted, Committed, RolledBack, and BeginFailed states. The once-only Close guard is separate so closing preserves the terminal outcome.
- Commit is rejected outside Active; Rollback transitions before invoking adapter code; duplicate Rollback and Close are idempotent. Partial Begin error cleanup uses BeginFailed.
- Added `TestHostArgumentTransactionScopeEnforcesTerminalStateTransitions`.
- Tests not yet run locally; confirm Go 1.23 CI actually executes steps.

---

## 2026-12-05 — Partial Begin failure cleanup

- `beginHostArgumentTransaction` now handles the unusual but legal Go return shape `(nonNilTransaction, err)`: it calls Close exactly once to release partially initialized resources, skips Rollback because Begin did not complete, and preserves the original error while joining Close failure.
- Added fake-coordinator controls and `TestHostProcedureClosesPartiallyInitializedTransactionWhenBeginReturnsError`.
- Expected lifecycle: Begin=1, Rollback=0, Close=1; Host storage remains unchanged and `errors.Is(err, beginErr)` remains true.
- Tests were committed but not executed locally; verify with Go 1.23 and CI when a runner is available.

---

## 2026-12-05 — Commit panic cleanup regression

- Added a Commit-panic path to the transaction fake and `TestHostProcedureCommitPanicDoesNotRollbackAndClosesTransaction`.
- Expected lifecycle: Begin=1, Commit=1, Rollback=0, Close=1. The returned error must contain the unknown-outcome diagnostic.
- Updated transaction contract docs: returned Commit error and Commit panic have different guarantees; panic means publication state is unknown, so clients must reconcile before retrying.
- The fake panics before publication; this validates cleanup behavior, not adapter crash atomicity. Tests remain unexecuted due to unavailable GitHub runner/local Go toolchain.

---

## 2026-12-05 — Commit-attempt marker finalized

- Follow-up commit `2162a787f400000cb0e26d64536506f263dc0ae1` sets `commitAttempted` before invoking the adapter Commit method. This completes the earlier state-field/Rollback-guard change in `8fe7af2f9c348e87abacd17ce99c8d07d669fcc1`.
- Re-fetched the main-branch source and test: the marker is set before the callback, Rollback skips after a Commit attempt, and the renamed regression expects no Rollback after Commit failure.
- Go 1.23 Actions run #6896 still failed before any steps were reported; no local Go toolchain was run. The follow-up commit had no workflow run visible at handoff time.

---

## 2026-12-05 — Failed Host transaction Commit is terminal

- Updated `internal/interpreter/host_procedure_transaction.go` to record every Commit attempt before invoking the adapter. A returned Commit error is terminal under the public contract; GoVBA must Close but must not issue Rollback afterward.
- Commit panic is treated as an unknown publication outcome. GoVBA avoids a second terminal operation and still attempts Close; callers must not blindly retry.
- Updated `TestHostProcedureClosesAtomicTransactionAfterFailedCommitWithoutRollback` to assert Rollback is not called after Commit failure.
- Updated `docs/HOST_TRANSACTION_API.md`. No local Go toolchain was run; CI remains blocked by runner/job startup failures.
- Next: audit transaction cleanup under panic in Begin/Read/Stage and verify error aggregation with Close failures; then run Go 1.23 tests, race, and vet on a functioning runner.

---

## 2026-12-05 — Coordinator transaction takes precedence over per-location Lease

- Changed the interpreter's Host ByRef invocation preflight so a successfully negotiated coordinator transaction skips independent per-location `HostArgumentLease` acquisition. The coordinator transaction owns isolation for the complete declared location set; acquiring the same underlying lock through both Begin and Lease could deadlock.
- Legacy Lease acquisition is preserved when the invocation does not negotiate a complete transaction.
- Added `TestHostProcedureCoordinatorTransactionDoesNotAcquireDuplicateHostLease`: a Host reference advertises both transaction and Lease capabilities; the test asserts the transaction lifecycle runs and Lease Acquire/Release callbacks are not invoked.
- Updated `docs/HOST_TRANSACTION_API.md` with the precedence contract.
- Verification: source and test were committed through GitHub Contents API; no local Go toolchain was run. CI runner allocation failures remain unresolved, so this test is not yet verified.
- Next: audit Begin panic/partial initialization and the distinction between Commit failure, Rollback failure, and Close failure; then validate on a functioning Go 1.23 runner.

---

## 2026-12-05 — Public Host transaction interfaces

- Added root-package `host_argument_transaction.go` with an opaque `HostArgumentLocation`, constructor validation, optional `HostArgumentTransactionReference`, `HostArgumentTransactionCoordinator`, and lifecycle interface `HostArgumentTransaction`.
- The API uses `context.Context` for Begin/Read/Stage/Commit/Rollback, keeps location handles opaque to GoVBA, and documents atomic Commit/failure guarantees and scoped identities.
- Added `host_argument_transaction_external_test.go` in package `govba_test`. It verifies an external package can implement the capability interfaces, construct valid locations, reject missing identity/handle, and exercise the coordinator/transaction contract surface.
- Commits: `b53bdc39136c5289b85e3ae6087492fcdd38668c`, `130ba63f3e988ee523e1467e6490de874e8812eb`.
- Important boundary: this is the public API surface only. Session invocation does not yet negotiate or execute the new capability. Existing adapters and runtime behavior remain unchanged; do not describe multi-location atomic transactions as active until Session integration and end-to-end tests are implemented.
- Next: implement the internal bridge and invocation negotiation before any Host Read; ensure one coordinator/domain for the complete deduplicated ByRef location set; strict-mode rejection before reads; whole-invocation compatibility fallback; transaction rollback/close/panic semantics; array metadata staged with value.
- No local Go toolchain was run. Verify latest Actions result after the API commits; runner allocation failures observed in previous runs remain unresolved.

---

## 2026-12-05 — CI recheck after Phase C contract draft

- Latest run #6755 for commit `7ee56dea8d9eb452f4aa2a90b899da784e1f8b76` again failed before runner allocation. Job `Test (Go 1.23)` has `runner_id=0`, empty `runner_name`, and `steps=[]`; this is not a Go compilation or test result.
- Run URL: https://github.com/jilieryuyi/go-vba/actions/runs/47476676509
- No local Go toolchain was available/executed in this workflow. All newly added test cases remain unverified until a runner actually starts.
- Phase C API semantics are documented; exact public Go signatures are intentionally still pending review.

---

## 2026-12-05 — Phase C transaction contract and Savepoint handle lifetime

- Added `TestMemoryHostReleasedSavepointHandleCannotBeReused`: after Release, RollbackTo with the stale handle must fail and must not alter the parent staged overlay; the outer Rollback still discards the staged value.
- Commit: `f7c42ae1fceb5255418a207e61534ea307537349`.
- Added `docs/HOST_TRANSACTION_API.md` as the Phase C public API semantic contract. It fixes negotiation scope, opaque location handles, coordinator/domain agreement, strict-vs-compatibility behavior, transaction lifecycle, error outcomes, and the rule that ordinary nested VBA calls do not create Savepoints.
- The contract preserves the existing same-Session Host ByRef re-entry fail-fast guard. Savepoints are reserved for a future separately modeled nested Host transaction context, not the current EvaluationContext call stack.
- Added a link/decision summary to `docs/HOST_TRANSACTION_DESIGN.md`; this is a design-only contract and intentionally does not invent final Go method signatures before context/cancellation and descriptor construction receive a focused API review.
- Latest previously observed CI run #6750 failed before runner allocation (`runner_id=0`, empty runner name, no steps). The new Savepoint test has not been executed locally or by a functioning runner.
- Next: review the exact root-package capability interfaces and method signatures, then implement public opt-in transaction descriptors/coordinator bridge plus external-package conformance tests. Preserve legacy adapters and the user's existing Go Office kernel boundary.

---

## 2026-12-05 — Nested Savepoint release remains inside outer transaction

- Added `TestMemoryHostOuterRollbackDiscardsReleasedNestedWrites` to the test-only Host transaction model.
- The test stages an outer write, stages a nested write under a Savepoint, releases the Savepoint, then rolls back the outer transaction. Both writes must remain unpublished and the outer transaction must end in RolledBack.
- This closes an important semantic gap: Savepoint Release merges nested work into the parent overlay; it is not a nested Commit. Only the outermost transaction Commit may publish Host state.
- Commit: `6163778bb7bb0c8be98957f64c0b50dab1c2c88a`.
- Latest observed CI run for the prior docs commit (#6747) failed before runner allocation: `runner_id=0`, no runner name, no steps. The new test has not been run locally or by a functioning CI runner.
- Next: define the public transaction API decisions (Session/coordinator ownership, opaque location handles, strict-vs-fallback negotiation, nested invocation ownership) before moving from the Phase B model into production Session integration. Preserve existing non-transactional adapters and keep Office object-model responsibilities outside GoVBA.

---

## 2026-12-05 — Remove stale store-wide version reference from transaction model

- Audited `internal/interpreter/host_argument_transaction_model_test.go` against its current store structure and found a stale `tx.store.version++` reference left behind after the model moved to per-location versions. The store no longer declares a global `version` field, so this reference would prevent the test package from compiling once the workflow reaches the Go toolchain.
- Removed the obsolete increment. Commit conflict detection and successful writes now consistently use only `locationVersions`; no store-wide version references remain in this model.
- Commit: `d261a6153e8e8ebf43e2f677ac62fc1502adfa3e`.
- The latest workflow lookup had not yet returned a run for this commit. Earlier Run #6742 failed before runner allocation (`runner_id=0`, empty runner name, no steps), so it did not validate source compilation. No local Go toolchain was run.
- Next: obtain an actual Go 1.23 execution for the current branch and address any compiler/test findings. Then continue from the test-only transaction model toward a separately reviewed public Host transaction contract; do not expose the reference model as production API.

---

## 2026-12-05 — Nested and joined HostError chain coverage

- Added `TestMapErrorPreservesNestedHostErrorMetadataAndCauseChain`: an outer HostError overrides explicitly supplied VBA metadata while the inner HostError and provider sentinel remain reachable through the unwrapped cause chain.
- Added `TestMapErrorPreservesEveryHostErrorInJoinedCauses`: the first HostError supplies primary VBA metadata, while the second joined HostError and both provider sentinels remain preserved in the multi-error cause.
- Commits: `8462d756fbc495392d779c98d7eb863c4c95c11a` and `f4b5b2fac144355896806feb88069d747686c5ea`.
- CI Run #6742 failed in about two seconds before runner allocation: job `Test (Go 1.23)` has `runner_id=0`, an empty runner name, and no steps. The workflow definition itself has the expected checkout, Go 1.23 setup, gofmt, `go test ./...`, and `go vet ./...` steps. This failure is infrastructure/startup-side evidence, not a Go test result.
- No local Go tests, gofmt, or vet were executed. Changes remain unvalidated.
- Next: validate these tests on a functioning runner; inspect the GitHub Actions runner/organization availability rather than changing a healthy workflow spec to mask runner allocation failure. Then proceed to Host Adapter transaction coordination with explicit prepare/commit/rollback semantics and no Office-kernel duplication.

---

## 2026-12-05 — Nested handler re-enable does not leak into caller

- Added `TestNestedReenabledCalleeHandlerRestoresCallerHandler`.
- The callee handles an initial error, disables its own handler with `On Error GoTo 0`, installs a second handler, handles a second error, and resumes at the correct continuation statement. The caller then raises a third error and must still reach its own independent handler.
- Assertions cover both callee handlers running once, caller Err.Number=723, both Resume Next continuations, and clean procedure/error-handler state after return.
- Commit: `d53bdf3457a0c99b5fd61fe5e74529c8bbaa7660`.
- The previous commit's Run #6735 failed before runner allocation (`runner_id=0`, no steps); no push run was visible yet for this commit at the time of this check. No local Go tests or gofmt/vet were run.
- Next: inspect whether this commit receives a workflow run; continue strengthening typed HostError behavior across joined/multi-wrapper errors, then move toward production Host Adapter transaction coordination only after error and frame semantics are validated.

---

## 2026-12-05 — Re-enable procedure error handler after GoTo 0

- Added `TestOnErrorHandlerCanBeReenabledAfterGoToZero` in `internal/interpreter/on_error_test.go`.
- The procedure handles its first error, disables its handler with `On Error GoTo 0`, installs a second label handler, and raises a second error. Assertions verify each handler runs exactly once, the second handler sees Err.Number 714, `Resume Next` continues at the statement immediately following the failing `Err.Raise`, and procedure/call-stack state is restored.
- Extended `TestMapErrorPreservesWrappersOutsideHostError` to assert `errors.As` can discover the original typed `*HostError` through nested `fmt.Errorf` and `errors.Join` wrappers while `errors.Is` still finds both adapter and provider sentinels.
- Commits: `7cafa398a4f9d64468798759587f9f62240da095`, `09366b5cf3eea2b74f0b903fcc535fab45b0a15b`, `1f5cb4d3f27d1e260e1b9aca5603d5d1b44b26f0`, `8270a7acdd36109114be2029cc075517b02bb7cd`.
- Workflow Run #6735 was queued when checked. Earlier Run #6729 ended in failure before runner allocation (`runner_id=0`, no steps, empty runner name); this is not evidence of a Go test assertion failure.
- Local Go tests/gofmt/vet were not run. Treat the changes as committed but not yet validated.
- Next: check Run #6735, then add nested handler re-enable/disable propagation coverage and test MapError behavior when multiple HostError wrappers are joined, without changing Office-kernel responsibilities.

---

## 2026-12-05 — Preserve typed HostError through VBA error mapping

- Updated `runtime.MapError` so mapping a direct `HostError` to a VBA `RuntimeError` retains the original typed HostError in the Go error chain instead of exposing only its underlying provider cause.
- This keeps both contracts available: VBA callers receive mapped Number/Description/Source/HelpFile/HelpContext, while Go callers can still use `errors.As` for `*HostError` and `errors.Is` for the provider cause.
- Added `TestMapErrorPreservesDirectHostErrorTypeAndCause`.
- Added nested interpreter coverage for the same typed-error contract and for a callee that disables its own handler with `On Error GoTo 0` before a failing external dispatch.
- Commits: `a32eb584655ec1730f9cca6db539e27db18e9159`, `35a0d885a0cfd718bdd1ed116f31788e03348301`, `6300623f3752cf1e8af191ee099574654fefe70e`.
- No local Go test execution has been performed. GitHub Actions reports a job failure in approximately two seconds with no runner assigned and an empty step list; this points to a workflow/job startup or GitHub-side issue, not yet a demonstrated Go test failure. Do not claim tests passed.
- Next: validate the new error-chain behavior with CI or a local Go run, then add coverage for re-enabling a handler after `On Error GoTo 0` and for wrapper chains containing multiple HostError values.

---

## 2026-12-05 — Typed HostError chain and callee GoTo 0 coverage

- Extended the unhandled nested external dispatch regression to verify `errors.As` discovers the original `*runtime.HostError`, and `errors.Is` still discovers the provider diagnostic sentinel after procedure unwinding.
- Added `TestNestedExternalDispatchAfterCalleeGoToZeroReachesCallerHandler`: the middle procedure first handles an error, disables its handler with `On Error GoTo 0`, then receives a failing external dispatch; the caller's independent handler must receive the HostError metadata.
- Commits: `16a3066d9315783897f751754857e33a5a276565` and `6300623f3752cf1e8af191ee099574654fefe70e`.
- These are test additions; no production behavior was changed. No local Go test execution has been performed. CI status must be checked before claiming these tests pass.
- Next: continue with error-handler re-enable transitions and inspect workflow configuration/job diagnostics to explain repeated Actions failures.

---

## 2026-12-05 — Preserve typed HostError through unhandled procedure unwind

- Extended `TestNestedExternalDispatchErrorWithoutAvailableCallerHandlerReturnsError` to assert `errors.As` can still discover the original `*runtime.HostError` after the nested procedure stack unwinds.
- The test also checks HostError number/source/help metadata and uses `errors.Is` to ensure the provider diagnostic sentinel remains discoverable.
- Commit: `16a3066d9315783897f751754857e33a5a276565`.
- This is regression coverage only; no production behavior was changed. CI has not yet reported a run for this commit and no local test execution was performed.
- Next: add focused `On Error GoTo 0` and re-enable tests, then diagnose the Actions workflow's repeated failures from workflow configuration and job metadata rather than assuming the test code is the cause.

---

## 2026-12-05 — Unhandled nested external HostError propagation

- Added `TestNestedExternalDispatchErrorWithoutAvailableCallerHandlerReturnsError`.
- The test enters a middle procedure's error handler, raises a second error through a nested external dispatch while that handler is active, and verifies the HostError escapes `Execute` when no inactive caller handler is available.
- It checks the original provider description remains visible in the returned error and that procedure frames are restored after unwinding.
- Commit: `b5b527a93841bdb3c371ef2d105b9e5357069632`.
- Test has been committed but not run locally. CI result is pending; do not claim it passes.
- Next: inspect the returned error with `errors.As` to verify the original typed HostError and wrapped provider diagnostic remain discoverable, then add tests for `On Error GoTo 0` and handler disable/re-enable transitions around nested calls.

---

## 2026-12-05 — Nested external HostError metadata regression coverage

- Extended `TestNestedExternalDispatchErrorSkipsActiveMiddleHandler` to capture `Err.HelpFile` and `Err.HelpContext` in the outer inactive handler.
- The test now checks that the complete user-visible HostError metadata set used by this path—Number, Source, Description, HelpFile, and HelpContext—survives unwinding past an active middle-procedure handler.
- Commit: `bb25f1058a5ce9c9c8fc062fbcae553b3a2ffb9b`.
- Test-only change; production dispatch and error-frame behavior are unchanged. No local Go test execution was performed, and CI has not yet been verified. Do not claim this test passed.
- Next: add a complementary regression where the outer handler is also active/disabled or where no caller handler exists, then inspect whether the original HostError remains discoverable as a Go error after VBA handler processing.

---

## 2026-12-05 — Panic-safe transaction cleanup and error aggregation (reference model)

- Added test-only `runMemoryHostTransaction`: callback success -> Commit -> Close; callback error -> Rollback -> Close. Callback, rollback/commit, and close errors are joined so each cause remains discoverable.
- Panic is not swallowed. The harness attempts Rollback and Close, then re-panics with `memoryHostTransactionPanicError`; its multi-error Unwrap preserves an error-valued original panic payload and cleanup failures.
- Added four tests covering panic rollback, rollback/close failures during panic cleanup, callback+rollback+close error aggregation, and committed state preservation when Close fails.
- Removed obsolete global baseVersion/store version bookkeeping; conflict validation is now exclusively per-location.
- Commits: `90b9301433e947071f41ec9a81679cb92a159acc`, `74f576133ceb7a8e3789982984b8c17ff86a63b1`.
- Test-only model. Go test execution is not yet verified; recent Actions runs still report failure without step/log details. Do not claim tests passed.
- Additional coverage: `TestRunMemoryHostTransactionAggregatesCommitAndCloseFailures` verifies that failed Commit and subsequent Close failure remain independently discoverable and that no staged value is published.

---

## 2026-12-05 — Explicit transaction lifecycle state machine (reference model)

- Added explicit test-model states: Active, Committed, CommitFailed, RolledBack, RollbackFailed, and Closed; Closed retains the pre-close outcome in terminalState.
- Commit/Rollback are one-shot terminal operations. Active savepoints still reject Commit without terminating the transaction. Commit failure/conflict and Rollback failure are distinct outcomes.
- Close is rejected while Active without mutating state. After a terminal outcome, Close records the release attempt even when it returns an injected error; the prior outcome remains inspectable and repeated Close is rejected.
- Fixed a stale snapshot assertion to match the current location-specific conflict error format.
- Added tests: `TestMemoryHostTransactionLifecycleStatesAreExplicitAndTerminal`, `TestMemoryHostTransactionCommitAndRollbackFailuresHaveDistinctStates`, `TestMemoryHostTransactionCannotCloseBeforeTerminalOutcome`, and `TestMemoryHostTransactionCloseFailureStillRecordsClosedOutcome`.
- Commits: `2fb0cafef1cf3befe8e62a6ae9b57aa0e6c38e68`, `4e2ca08a8cc780dac26cdb56033a02b3c2e37c7c`.
- Test-only model; no public adapter or Session integration. No local Go test run is available; CI outcome must be checked separately.

---

## 2026-12-05 — Per-location optimistic conflict validation

- Replaced store-wide version conflict checks in the test-only transaction model with per-location versions.
- Begin captures values and versions under the same read lock. Scoped coordinator Begin captures only canonical declared locations, with matching versions in the same critical section.
- Commit validates every location in the transaction snapshot (including read-only participants), then increments versions only for staged locations. Writes outside the transaction scope no longer cause false conflicts.
- Added tests: `TestMemoryHostTransactionUnrelatedLocationWriteDoesNotCauseConflict`, `TestMemoryHostTransactionDetectsConcurrentWriteToReadSnapshotLocation`, and `TestMemoryHostCoordinatorScopedSnapshotIgnoresUnrelatedConcurrentWrite`.
- Commits: `50b5d5ebc2d5bc03ae9dcd091a7df3ba9c4d45b4` (tests), `90a020c14683e7422ca5357472ee78b605954382` (capture versions under lock).
- Still test-only; no production API or Session integration. CI diagnostics remain unavailable and no local Go test execution has been performed.

---

## 2026-12-05 — Coordinator mismatch and Begin failure coverage

- Added `TestMemoryHostCoordinatorRejectsForeignCoordinatorAndBeginFailure`: a valid-looking location from another coordinator instance is rejected before Begin, and an injected Begin failure returns the original error without producing a transaction or changing Host state.
- Commit: `6a05611a4b126c1a5233691358feb464a714e180`.
- Workflow run `47472025243` for this commit was queued at the time of inspection; prior runs still expose no diagnostic step/log metadata. No test result is claimed.

---

## 2026-12-05 — Scoped transaction coordinator reference model

- Extended `internal/interpreter/host_argument_transaction_model_test.go` with a test-only `memoryHostTransactionCoordinator` and `beginForLocations`.
- It validates the complete location set before Begin, requires one non-empty coordinator identity and transaction domain, rejects coordinator/domain mismatches and unknown locations before transaction creation, deduplicates canonical aliases, and snapshots only the declared location scope.
- Added tests: `TestMemoryHostCoordinatorBeginsOneScopedTransactionForCanonicalLocations`, `TestMemoryHostCoordinatorRejectsMixedDomainBeforeBegin`, and `TestMemoryHostCoordinatorRejectsUnknownLocationBeforeBegin`.
- Commit: `79dd80a694cc09a7a885e4479a3e2b4b3a74e392`.
- This remains a test-only executable reference model. No public coordinator interface or Session production integration is introduced until its failure semantics and API contract are reviewed.
- Validation: CI diagnostics remain unavailable (job steps/log URL null); tests have not been run locally, so no pass claim is made.

---

## 2026-12-05 — Invocation-local Host Location Registry

- Refactored Host ByRef location grouping into `hostArgumentLocationRegistry` in `internal/interpreter/host_procedure.go`.
- The registry canonicalizes distinct wrapper objects that expose the same non-empty `ArgumentReferenceIdentity`, preserves the first wrapper as the canonical read/stage reference, records all input indexes, and provides input-to-location lookup.
- References without a stable identity remain separate by input position; the implementation does not guess aliasing.
- Lease grouping and staged write-back now consume the same canonical location key, removing duplicated key-generation rules.
- Added tests for alias canonicalization, unidentified-reference isolation, reverse lookup, unique-location count, and invocation-local lifetime.
- Code commits: c17dfbd364ab741739ce2c78430392ec32d407a8, 17b8b56183d3ece5c441dd5fde7b909a99693dcf, c26710ff879c5a6b3dc174175e36819d85f2c8ef.
- Boundary: this is an invocation-local registry, not a process-wide registry, transaction context, cross-Session lock manager, or atomic multi-location coordinator.
- Validation: GitHub Actions job metadata still provides no steps or logs; no local Go test result is available. Do not claim tests pass.

---

## 2026-12-05 — Re-entrancy guard panic cleanup coverage

- Added `TestHostInvocationReentrancyGuardResetsAfterHostCallbackPanic`: a Host Read callback panics once; after recovery, the guard must be cleared and a subsequent Host invocation on the same context must succeed.
- This complements the synchronous nested-call test and verifies defer cleanup on panic unwinding.
- Code commit: 11190f9e17234bb39a2cc26f85a212df8a08c20c.
- CI for this commit reports failure, but the GitHub Actions job endpoint returns `steps=null` and `logs_url=null`; the failure is not diagnostically attributable to Go source. No local test execution is available.

---

## 2026-12-05 — Same-context Host callback re-entrancy guard

- Added `EvaluationContext.hostArgumentInvocationActive` and fail-fast `ErrHostArgumentInvocationReentrant` at the Host ByRef entry point.
- The guard is set before any Host identity/lease/Read callback and cleared with defer on all normal/error/panic exits. Nested entry is rejected before it can inspect parameters or mutate the outer call state.
- Added `TestHostArgumentCallbackCannotReenterSameEvaluationContext`, exercising synchronous re-entry from a Host reference Read callback and verifying the outer invocation still commits once and the guard is cleared.
- Re-exported the sentinel from the public root package as `govba.ErrHostArgumentInvocationReentrant`.
- Code commits: 4dd2084a2aaef95f78d79af79eea88fd5cf273f3, 8e0b52685c1d5c54e8e48ceb939e9deac0c605b2, 8002f38d46556468aeb7203d2ccfffbae46a3b3a, 338e006de0d7bb62e40df47d45120451cc0b4da5.
- Scope: same-context synchronous re-entry is explicitly rejected. This is not a concurrency mutex and does not make EvaluationContext safe for simultaneous goroutines. Cross-context/shared-domain transaction coordination remains future work.
- Validation: GitHub Actions currently fails immediately with no job steps/log URL; no local Go execution available, so test pass is not claimed.
- Next: add public API coverage for the exported error and verify panic/early-error paths clear the guard; diagnose CI runner failures before further production refactors.

---

## 2026-12-05 — VBA error handling vs Host transaction boundary

- Inspected the actual EvaluationContext procedure frame restoration and Host ByRef staging/write-back path.
- Added two production-path regression tests: a handled inner VBA runtime error must retain inner ByRef mutations and commit only once at the outer Host boundary; an unhandled inner error must fail the outer Host call and perform no Host write-back.
- This establishes that ordinary nested VBA Procedure frames are not transaction savepoints. Savepoints are reserved for genuinely nested/re-entrant Host transaction participants after transaction-domain and re-entrancy semantics are defined.
- Code commits: 181d181a2f4774387199cca2781cb2abcc491fc2 (tests), 70889b070c6cc379465feda715201c4c85b85a5f (test source escaping fix).
- Updated HOST_TRANSACTION_DESIGN.md to make the outer Host invocation the transaction boundary and preserve VBA On Error behavior.
- Validation: no local Go execution. GitHub Actions currently reports immediate failures with job steps/log URLs unavailable; do not infer a source test failure or a pass.
- Next: inspect exact Actions workflow and runner failure diagnostics, then execute targeted tests in a local checkout if repository access permits. After validation, assess whether Host adapter re-entrancy needs an explicit nested coordinator contract.

---

## 2026-12-05 — Outer rollback closes nested savepoint stack

- Completed the nested savepoint model edge cases: strict LIFO resolution, outer Commit rejection while savepoints remain active, and outer Rollback aborting every outstanding nested savepoint.
- Added TestMemoryHostOuterRollbackAbortsAllActiveNestedSavepoints. It verifies staged values remain invisible after outer rollback, the transaction can be closed, and Commit remains terminally rejected.
- Code commits: af807de83b8d28f41d288f73df2072ba1cb898ea (LIFO semantics and tests), a40b5f0a5f91a8a250b726950484b4904ac73cf5 (formatting), 1a60c593a25194a26f670927b37fe7a25e0f7b9a (clear nested stack on outer rollback), eaa665d85d41d2f517b1fe539530d1fd12f7bf68 (outer rollback regression).
- Scope remains test-only. The production Host ByRef path is unchanged; no production transaction coordinator is exposed.
- Validation: CI run for the latest code commit is not yet available in the commit-specific lookup. Previous run #6613 failed before exposing job steps (steps=null, logs_url=null), so it does not establish a Go source failure or pass. No local full-repository test was run.
- Next: inspect Session/Host nested invocation and error-frame restoration; only then design a transaction-context stack and public adapter conformance tests.

---

## 2026-12-05 — Nested savepoint LIFO constraints

- Extended the test-only in-memory Host transaction model with an explicit savepoint stack.
- rollbackTo and releaseSavepoint now require strict LIFO order. An out-of-order operation is rejected without altering the active nested overlay or savepoint stack.
- The model rejects outer Commit while any nested savepoint remains active; after the inner savepoint is resolved and the outer savepoint is released, Commit proceeds normally.
- Added TestMemoryHostNestedSavepointsEnforceLIFOAndIsolateEachInvocation and TestMemoryHostTransactionRejectsCommitWithActiveSavepoint. These cover an inner failure followed by a successful nested invocation, preservation of outer/middle staged values, and recovery after rejected out-of-order operations.
- Code commit: af807de83b8d28f41d288f73df2072ba1cb898ea.
- Scope: test model only. No production coordinator API or Session transaction-context integration was added. No claim is made that current Host ByRef calls are atomic across multiple locations.
- Validation: GitHub Actions Run #6613 (ID 47470581073) was queued at handoff time; no test result is available. No local Go execution was performed.
- Next: inspect actual Session and Host invocation re-entrancy, including nested class/host calls and error-frame restoration, then map the proven call boundaries to a transaction-context stack proposal. Keep production integration blocked until that design is backed by public adapter tests.

---

## 2026-12-05 — Transaction domains and nested invocation savepoints

- Added test-only savepoint support to the in-memory transaction model. Savepoints snapshot the staged overlay while retaining the outer Begin snapshot.
- Added `TestMemoryHostNestedInvocationRollbackPreservesOuterStaging`: an inner invocation stages a value then fails; after rollback-to-savepoint, the outer staged value remains, the inner value reverts to the Begin snapshot, and the outer call can continue and Commit.
- Added `TestMemoryHostNestedInvocationSuccessReleasesSavepointAndKeepsWrites`: successful nested writes remain staged for the outer Commit.
- Added a capability-negotiation model requiring every location to resolve to the same non-empty coordinator identity and transaction-domain identity before Begin; canonical aliases are deduplicated.
- Added `TestMemoryHostTransactionRejectsCoordinatorAndDomainMismatch` for different coordinators, different domains, and missing domain identity; added `TestMemoryHostTransactionNegotiationDeduplicatesAliasesWithinOneDomain`.
- Updated `docs/HOST_TRANSACTION_DESIGN.md` with all-or-nothing domain negotiation and a proposed nested policy: reuse the outer transaction/snapshot, use savepoints for nested error recovery, and commit only at the outermost boundary. This remains a design proposal pending validation against actual Session re-entrancy and VBA error-handler behavior.
- Code commits: `8275f15cf269aa3485873625c4caba7812fd231a` (savepoint model) and `1398bf42a28453f238c3455b9198c5870bd30785` (domain negotiation tests); design doc commit: `4a83063d5c20596b1c1b49d3ff84e69f74b47220`.
- Validation: not locally run; inspect Actions for runner allocation and logs. The model remains test-only and does not implement production coordinator integration.
- Next: inspect Session/Host invocation re-entrancy and error-frame handling to determine where a transaction context stack/savepoint boundary can live; then add a public API conformance prototype without wiring it into production execution yet.

---

## 2026-12-05 — Transaction begin/read/stage and alias fixture coverage

- Added fault injection for Begin, Read, and Stage to the in-memory transaction model.
- Added `TestMemoryHostTransactionBeginReadAndStageFailuresAreContained`: Begin failure returns no transaction; Read/Stage failures preserve their causes and do not mutate externally visible Host state; the test explicitly rolls back the opened transaction.
- Added `TestMemoryHostTransactionStagesDuplicateLogicalLocationOnce`: two aliases mapped to one canonical location stage one transaction entry, read-your-writes returns the latest value, and Commit publishes one canonical location.
- Code commits: `37f3bf0` (fault/alias tests) and `f8b1b0942a336e1559f83de43dd4c593d0988b53` (field formatting).
- Together with prior work, the model now exercises Begin/Read/Stage/Commit/Rollback/Close outcomes, stale snapshots, commit failure atomicity, concurrent observers, and terminal lifecycle state. It still does not model a real coordinator's capability negotiation or nested transaction behavior.
- Validation: not locally run; inspect CI runner diagnostics for this commit. Do not interpret the in-memory model tests as production adapter conformance.
- Next: design tests for transaction-domain mismatch and nested invocation semantics. A key unresolved policy is whether nested calls share the outer transaction (atomic outer call) or require savepoints; choose only after defining what VBA error handling and re-entrant Host calls require.

---

## 2026-12-05 — Transaction rollback and close failure semantics

- Extended the test-only memory transaction model with injectable Rollback and Close failures, keeping resource closure separate from transaction completion.
- Added `TestMemoryHostTransactionRollbackFailurePreservesPrimaryAndCleanupErrors`: uses `errors.Join` to verify the original invocation failure and rollback failure remain discoverable; the in-memory fixture keeps staged values invisible and permits resource Close after failed Rollback.
- Added `TestMemoryHostTransactionCloseFailureDoesNotUndoSuccessfulCommit`: Commit publishes both locations; a subsequent Close failure is reported independently and does not revert or misrepresent the committed values.
- Updated `docs/HOST_TRANSACTION_DESIGN.md`: recommends separate Rollback and Close semantics and explicitly distinguishes a committed write followed by Close failure from an uncommitted write.
- Code commit: `d661828dfd84771c54e1f7098e0e57add3184d93`; design doc commit: `ba2f9e9bc62aa821f57cfc6fdd61eb8cf6308be9`.
- Validation: not locally executed; check Actions diagnostics after the next push. The fixture is a behavioral contract model only, not a production Host transaction API.
- Next: test Stage/Read/Begin failures and duplicate logical-location staging, then decide whether a transaction coordinator should own location alias resolution or receive already-deduplicated opaque handles. Keep nested invocation/savepoint semantics undecided until those boundaries are tested.

---

## 2026-12-05 — Transaction model lifecycle and snapshot conflict semantics

- Extended the test-only memory transaction model with explicit transaction-local Begin snapshots, read-your-writes, a store version, and stale-snapshot conflict rejection.
- Added `TestMemoryHostTransactionReadsFromOneBeginSnapshot` and `TestMemoryHostTransactionRejectsStaleSnapshotWithoutPartialCommit`. A transaction cannot silently overwrite an external update made after its snapshot; Commit rejects the stale version and preserves the external value without publishing any staged sibling location.
- Added `TestMemoryHostTransactionCommitAndRollbackAreTerminal`: Commit and Rollback are terminal, and repeated Commit/Rollback or Stage after closure are rejected.
- Added scheduler yields to the concurrent observer test so its progress loops do not monopolize a processor.
- Test commits: `8cfea23` plus prior model commits `eaa8bd9`, `5d7c56a`, `84716b1`, `d07f0c0`.
- Validation: Actions Run #6599 (ID `47469885349`) concluded failure; its Go 1.23 job exposed `steps=null` and `logs_url=null`. This does not establish a source test failure. No local checkout or test execution.
- Design implication: the first model uses a coarse store-wide version, which is safe but may reject unrelated concurrent changes. Before production design, compare it with per-location versions plus a coordinator-level commit lock or backend-native snapshot isolation. Atomic visibility still requires one Host-owned commit boundary.

---

## 2026-12-05 — Executable model for Host multi-location transactions

- Added `internal/interpreter/host_argument_transaction_model_test.go`, a test-only in-memory model of the proposed transaction contract; it does not add or imply a production API.
- Coverage:
  - staged writes remain invisible before Commit and all locations publish under one lock boundary;
  - Rollback discards every staged write and rejects later Stage;
  - injected Commit failure publishes no staged location;
  - a transaction reads from one Begin snapshot and observes its own staged writes;
  - a stale snapshot is rejected atomically when an external write changes the store version;
  - concurrent observers only see complete old or complete new snapshots.
- Test commits: `eaa8bd9` (initial model), `5d7c56a` (snapshot read-your-writes), `84716b1` (stale snapshot conflict), and `d07f0c0` (formatting).
- The fixture deliberately models optimistic snapshot validation with a store-wide version. It is a contract prototype, not a claim that the current Host ByRef pipeline already offers these semantics.
- Validation: no local source checkout, gofmt, compile, test, or race run. CI must be checked; previous jobs have frequently failed before exposing runner steps.
- Next: add model coverage for transaction lifecycle state and rollback/commit failure interactions, review whether store-wide versioning is too coarse compared with per-location versions, then use the fixture to settle transaction ownership and nested invocation semantics. Only after that should a production API be proposed.

---

## 2026-12-05 — Host multi-location transaction design boundary

- Added `docs/HOST_TRANSACTION_DESIGN.md`, a proposal for an optional coordinator + per-invocation transaction object. It defines the atomicity requirement, lifecycle, all-or-nothing capability negotiation, failure/error states, compatibility with current leases/CAS/compensation, and staged implementation phases.
- Updated `docs/HOST_ADAPTER.md` to link the proposal and explicitly state it is not implemented or part of the current public API.
- Design commit: `5ef5d53d7f9dba0dedcd6d9b810cdced4ee5f67e`; adapter-doc commit: `09aa53b18b8e9a7327390996cd255a72b589e9c5`.
- Key design constraint: the new capability must provide one consistent read view and one atomic multi-location Commit. It must not be implemented as sequential CAS calls or described as compensation-based atomicity.
- Validation: Actions Run #6590 for the public transaction-identity panic / nil-release tests failed before exposing job steps (`steps=null`, `logs_url=null`); no source-level test result is available. Documentation-only commits do not validate code.
- Next: build an in-memory transaction fixture and observer tests proving all-old-before-Commit / all-new-after-Commit visibility, then use those tests to settle coordinator ownership, location handles, rollback/close semantics, and nested invocation behavior before adding public interfaces or changing the Session execution pipeline.

---

## 2026-12-05 — Public transaction-identity panic and nil-release validation

- Added `TestPublicSessionExposesTransactionIdentityCallbackPanicBeforeLeaseOrSnapshot` in `govba_test.go`. It composes split Lease and Versioned Array alias wrappers for the same Host location, makes the transaction-identity callback panic, and verifies the public structured capability error preserves the original cause. No Lease acquisition, versioned snapshot, or CAS may occur after the preflight callback fails.
- Added `TestPublicSessionRejectsNilHostLeaseReleaseCallback`. A public Host Lease provider returns `nil, nil`; the invocation must return the public `HostArgumentLeaseAcquireError` with the nil-release diagnostic before any array snapshot or write-back.
- Test commit: `fb21694e73919b199b62d1136bf8748a84e23eb3`.
- These close two remaining public adapter boundaries from the previous handoff: transaction-identity callback panic and successful-acquisition-without-release-function. Existing production code already rejects both; this batch locks the behavior at the exported Session API.
- Validation: no local checkout/test run. Prior Actions runs #6585 and #6588 failed with job `steps=null` and `logs_url=null`; the failure cannot be attributed to source compilation or tests. Check the new run for runner allocation and diagnostics.
- Next: audit the exported Host capability contracts for consistency (scalar vs array, identity vs transaction identity, typed-nil handling), add any missing public API negative tests, then make a design proposal for an optional true multi-location Host transaction capability with explicit Begin/Commit/Rollback semantics. Do not implement it by wrapping sequential CAS operations and do not call compensation atomic.

---

## 2026-12-05 — Public Host capability callback panic surface

- Added `TestPublicSessionExposesHostIdentityCapabilityPanic` in `govba_test.go`. A Host identity callback panics during ByRef preflight; the public API returns the exported `HostArgumentCapabilityPanicError`, preserves the original panic cause for `errors.Is`, and performs no Host Read/Write.
- Together with the prior lease acquisition panic tests, this locks down two separate callback boundaries: identity sampling is converted into an ordinary structured error, while lease acquisition panic remains a structured panic payload after earlier lease cleanup.
- Test commit: `8248fe3`; import-format follow-up: `8b24b82`.
- Next: test transaction-identity callback panic through the public composition path and nil release callback rejection/cleanup, then document the precise public adapter failure matrix. A real multi-location transaction interface remains a separate design decision; per-location CAS plus compensation is not equivalent to an atomic Host transaction.

---

## 2026-12-05 — Host lease acquisition panic cleanup contract

- Extended `internal/interpreter/host_argument_lease_test.go` with `TestHostLeaseAcquisitionPanicCleansEarlierLeasesAndPreservesCleanupFailure`: a later alias/location panics during lease acquisition after an earlier lease was acquired; the earlier release is still attempted, the panic is wrapped as `HostArgumentLeaseAcquirePanicError`, and a cleanup panic remains discoverable through the error chain.
- Added public API integration coverage in `govba_test.go` with `TestPublicSessionExposesLeaseAcquisitionPanicAndEarlierCleanupFailure`. It verifies the root-package error alias, acquisition key, original panic cause, earlier cleanup error, and exactly-once acquisition/release counts.
- Commits: `6434981` (interpreter regression), `8330d44` (assertion refinement), `8417842` (public API integration), `da8dde9` (import formatting).
- No production code changed: inspection confirmed acquisition panic cleanup already exists; this batch makes its behavior an explicit internal and public API contract.
- Validation: not run locally. The environment has Go 1.23.2 but cannot resolve GitHub DNS to obtain a checkout. Check the Actions job for runner allocation; previous jobs frequently failed before runner assignment, so a workflow conclusion alone is not a source-test result.
- Next: add public API coverage for a panic in the Host identity/transaction capability callbacks and for nil lease-release callbacks, then assess whether a first-class Host transaction capability is warranted beyond the current per-location leases and versioned CAS with compensating rollback.

---

## 2026-12-05 — Class method-local recovery of nested Property Get errors

- Added `TestClassMethodHandlesNestedPropertyGetErrorWithoutLeakingHandler` in `class_me_test.go`.
- The Property Get raises an error; the enclosing class Function catches it with its own `On Error GoTo`, converts Err.Number into its return value, and resumes to normal function exit. The caller has a separate named handler that must remain configured and must not be activated.
- Assertions cover returned error number, original Err metadata, caller handler configuration, call/execution stack cleanup, and caller variable-environment restoration.
- Test commits: `f36ca92` (new scenario) and `3de161e` (correct frame assertion for a caller using GoTo rather than Resume Next).
- Together with `TestClassMethodPropagatesUnhandledPropertyGetErrorToCaller`, this covers both branches: nested accessor failure propagates to caller when unhandled by the method, and remains local when the method handles it.
- No production code changed; this work extends executable behavior contracts before any explicit execution-frame refactor.
- Validation remains unconfirmed: Actions run `47468786511` reported failure but its sole Go 1.23 job returned `steps=null` and `logs_url=null`. No local Go test execution was available.
- Next: cover Property Let/Set failure propagation through class methods, then inspect workflow runner diagnostics and establish a testable baseline before refactoring procedure state into explicit frames.

---

## 2026-12-05 — Nested Class Method → Property Get error propagation

- Added `TestClassMethodPropagatesUnhandledPropertyGetErrorToCaller` in `class_me_test.go`.
- A class Function reads `Me.Value`; the Property Get raises a controlled error without a local handler. The caller's `On Error Resume Next` receives the failure, observes the original Err.Number, and retains its own recovery mode.
- Assertions cover preserved Err metadata (number/source/description) and cleanup of call depth, execution depth, and call stack.
- Test commits: `61eedcb` (initial test) and `43ead4b` (runtime import and shared Err metadata assertion).
- This extends the prior accessor-local handling tests with the opposite case: an unhandled accessor error must propagate through the enclosing class method to the caller. No production code changed.
- Validation: no local Go test execution in this session. Prior Actions jobs have reported failure with null step/log metadata; inspect the latest run after this commit for actionable diagnostics.
- Next: add the complementary case where the class method handles an accessor failure locally and returns normally; then cover nested Property Set failure propagation and begin a small explicit execution-frame prototype only after these contracts are verified.

---

## 2026-12-05 — Property Set object-reference error-frame isolation

- Added `TestClassPropertySetRestoresCallerHandlerAndObjectReference` in `class_runtime_test.go`.
- The Property Set accessor installs a local GoTo handler, raises a controlled error, resumes at the following `Set` statement, and stores an object reference. The caller retains a distinct named handler throughout the assignment.
- Assertions verify the stored value remains an object reference, caller handler mode is restored, and no call/execution frame leaks.
- Test commit: `293b0d5`.
- Combined accessor coverage now includes Property Get + Property Let scalar behavior and Property Set object-reference behavior. These tests pin accessor-local error recovery without changing the established procedure-frame implementation.
- Next: cover class method -> nested Property Get/Set -> caller error propagation and accessor failures that are not handled locally; then investigate why the Actions job has no step/log payload before considering execution-frame refactoring.

---

## 2026-12-05 — Class Property Get/Let error-frame isolation

- Added `TestClassPropertyGetAndLetRestoreCallerErrorHandlerFrame` in `class_runtime_test.go`.
- The class Property Let configures a local GoTo handler, raises a controlled error, resumes at the following assignment, and updates its backing field. Property Get independently configures Resume Next, handles its own raised error, and returns the expected value.
- The caller has its own named error handler configured before both accessor invocations. The test asserts the accessor-local modes do not leak, the caller's handler configuration is restored, the result is correct, and call/execution stacks are empty afterward.
- Test commit: `798902e`. This adds regression coverage only; existing `invokeProcedure` frame save/restore remains the implementation boundary.
- Validation remains unconfirmed: this session has no local Go execution, and recent Actions jobs expose no steps/logs despite reporting failure.
- Next: add equivalent Property Set/object-reference accessor coverage, then class method -> nested accessor -> caller error propagation tests. Do not refactor frame state until these cases run under a working Go 1.23 CI job.

---

## 2026-12-05 — Recursive procedure handler-frame isolation

- Added `TestCalleeRestoresCallersPendingResumeContinuations` in `procedure_error_state_test.go`: seeds caller statement/retry/loop continuation state, runs a callee that configures `On Error Resume Next` and handles its own error, then asserts all caller continuation identities and caller error mode are restored. Test commit: `2fa2478`.
- Added `TestRecursiveProcedureFramesKeepIndependentErrorHandlers` in `procedure_test.go`: recursive Function frames use distinct handler modes; the base frame handles its own raised error with Resume Next and the value propagates through five callers. It also asserts call/execution stacks and handler mode return to project scope. Test commit: `b03be6b`.
- The existing procedure implementation already snapshots/restores caller continuations and handler mode in a deferred unwind; these tests pin both ordinary and recursive call-frame contracts. No production rewrite was justified by this audit.
- Workflow definition `.github/workflows/ci.yml` runs gofmt, `go test ./...`, and `go vet ./...` under Go 1.23. The run for `2fa2478` completed as failure, but the GitHub job record again exposed `steps=null` and `logs_url=null`; it is not actionable evidence of a code/test failure. The recursive test has not yet been run by CI.
- Next: obtain usable runner logs/diagnostics, verify these tests compile and pass, then extend frame tests to property Get/Let/Set accessors and errors crossing class-instance method boundaries before changing production execution state.

---

## 2026-12-05 — Procedure-frame Resume continuation isolation

- Audited `invokeProcedure` in `internal/interpreter/context.go`: the callee snapshots caller statement/retry/loop continuations, initializes its own recovery state, and restores the caller's state in the deferred unwind alongside handler mode, environments, module/options, execution depth, and call-stack metadata.
- Added `TestCalleeRestoresCallersPendingResumeContinuations` in `procedure_error_state_test.go`. The caller seeds all three pending continuation channels; a callee configures `On Error Resume Next`, handles its own raised error, and returns. The test verifies the caller's statement/retry continuation identities and loop callback survive unchanged, the callback is not invoked by the callee, and callee error mode does not leak.
- Test commit: `2fa2478`.
- No production change was justified: procedure-frame isolation already exists in the implementation; this commit pins its observable contract.
- Validation: not run locally. Prior Actions runs returned completed/failure with job `steps=null` and `logs_url=null`, so the status remains inconclusive.
- Next: add tests for recursive procedure frames and error propagation through a callee that exits via a control-flow signal; inspect the actual workflow configuration and runner diagnostics before making further production changes.

---

## 2026-12-05 — Resume label abandons pending loop recovery

- Audited the procedure execution boundary in `context.go`: procedure calls snapshot and restore `resumeContinuation`, `resumeRetryContinuation`, `resumeLoopContinuation`, handler state, execution depth, and caller environments in a deferred unwind. No production change was made to this already-scoped boundary.
- Audited Resume dispatch: a valid named Resume target is resolved before recovery state is consumed; once valid, all pending statement/retry/loop continuations are detached, the program counter jumps to the target, and the handler is deactivated. This is the intended abandon-and-jump behavior.
- Added `TestValidResumeLabelDiscardsPendingLoopRecoveryState`, complementing `TestInvalidResumeLabelPreservesPendingRecoveryState`. It asserts a valid Resume label clears all three continuation channels, does not invoke the loop continuation, and deactivates the handler.
- Test commit: `ae7ecd4`.
- Validation remains unconfirmed: Actions has repeatedly failed before exposing any job steps/logs, and no local Go test execution is available in this session.
- Next: add procedure-frame regression coverage proving a callee's temporary loop continuation cannot overwrite a caller's pending continuation; then pursue actionable CI diagnostics and only refactor continuations after the behavior is pinned.

---

## 2026-12-05 — Resume Next with nested loop exits

- Added `TestNestedForEachResumeNextHonorsInnerExitFor`: repeated faults in nested For Each loops use Resume Next, then the resumed tail reaches the inner Exit For. Assertions cover four visits/handler entries across two outer items, skipped division results, and continuation cleanup.
- Added `TestDoContainingForEachResumeNextHonorsExitDo`: Resume Next in an inner For Each must preserve the enclosing Do's Exit Do boundary. Assertions cover two visits/handler entries, skipped division results, and continuation cleanup.
- Test commits: `4f99129`, `c838dc7`.
- Neither test has been executed locally. Actions runs `47467876338` and `47468020018` both failed with job records exposing `steps=null` and `logs_url=null`; these results do not establish whether Go compilation or tests passed or failed.
- Next: audit continuation cleanup for Resume label jumps, procedure returns, and ordinary loop completion; then obtain an actionable Go 1.23 runner result before treating this regression batch as verified.

---

## 2026-12-05 — Resume Next with nested Exit For

- Added `TestNestedForEachResumeNextHonorsInnerExitFor`: two nested For Each loops encounter a fault on each visited item; the handler uses Resume Next, and the resumed tail must still honor the inner Exit For boundary.
- Assertions cover four visited items/handler entries across two outer items, no execution of the skipped division result (total=0), and cleanup of the saved loop continuation.
- Test commit: `4f99129`.
- Not executed locally. Latest Actions run `47467876338` failed with job `145509082035` exposing `steps=null` and `logs_url=null`; this is not evidence of a Go test failure or pass.
- Next: add the symmetric Resume Next + Exit Do case, then audit continuation cleanup on Resume label jumps, procedure returns, and ordinary loop completion. Do not migrate to typed frames until these behavioral boundaries are pinned by tests.

---

## 2026-12-05 — Repeated Resume and nested loop exits

- Added `TestNestedForEachRepeatedResumeFaultHonorsInnerExitFor`: repeated fault/retry in nested For Each followed by inner `Exit For`; asserts count=4, total=9, handlerCalls=2, and continuation cleanup.
- Added `TestDoContainingForEachRepeatedResumeFaultHonorsExitDo`: repeated fault/retry inside For Each followed by enclosing `Exit Do`; asserts bodyCount=2, total=3, handlerCalls=2, and continuation cleanup.
- Test commits: `ec981b6`, `c70364f`; devlog: `f58e307`.
- Not executed locally; check Actions before claiming validation.
- Next: inspect runner status, add Resume Next exit-interaction cases, and audit cleanup for Resume label, procedure return, and normal loop completion.

---

## 2026-12-05 — Verify For Each outer iteration after nested recovery

- Strengthened repeated Do precondition recovery tests inside For Each by accumulating each item into `visited` before the nested Do and asserting `visited == 3` for items [1, 2].
- This catches an outer-loop continuation loss that the prior enumerator-factory-count assertion could not detect.
- Test commit: `767229b`; devlog: `60d365b`.
- Not executed locally; Actions runner allocation is still failing before steps start.
- Next: inspect Actions again; run full interpreter tests when a runner starts. If the new outer-iteration assertions fail, fix the actual Resume/Resume Next chain before migrating to explicit frames.

---

## 2026-12-05 — Three-level continuation recovery

- Corrected the single-level regression test to simulate production Resume dispatch: move the saved continuation out of `resumeLoopContinuation` and clear the slot before invocation.
- Added a three-level inner/middle/outer re-arm regression and a Resume Next propagation regression.
- Test commit: `28ea8bb`; Resume Next propagation test: `b0e3f0f`; devlog: `abfd98f`.
- Latest Actions job inspected: `runner_id=0`, `steps=0`; runner did not start, so no test result is available.
- Next: interpreter-level repeated-fault test proving For Each advances to the outer item; then Exit For/Exit Do and continuation cleanup coverage.

---

## 2026-12-05 — Preserve outer continuation after inner retry fault

- Fixed `pushLoopContinuation` composition: if an inner continuation faults and re-arms itself, its suspended outer continuation is appended after the new inner retry chain instead of being lost.
- Added `TestPushLoopContinuationPreservesOuterAfterInnerRearmsOnFault`; verifies first attempt stops before outer execution, second attempt order is inner → outer, and outer executes once.
- Runtime fix commit: `9dc4733`; regression test commit: `73457c2`; devlog: `c197334`.
- Committed but not locally executed.
- Next: three-level inner/middle/outer retry test, then Resume Next and Exit For/Exit Do interaction coverage before typed-frame migration.

---

## 2026-12-05 — Loop continuation composition order

- Added `TestPushLoopContinuationComposesInnerBeforeOuter` to pin innermost-before-outermost continuation execution.
- Devlog: `829bf51`.
- A proposed For/For Each consolidation was reverted because the generic helper's Exit signal consumption is not interchangeable with the nearest-loop Exit For boundary. No such refactor remains in source.
- Committed but not locally executed.
- Next: design an explicit continuation stack/frame model. Critical missing lifecycle invariant to address: when an inner continuation faults again and re-arms itself, its suspended outer continuation must not be lost.

---

## 2026-12-05 — Resume Next after repeated Do fault inside For Each

- Added `TestOnErrorResumeNextAfterRepeatedDoPreConditionFaultInsideForEach`: first handler uses Resume and deliberately faults again on the same inner Do precondition; second handler uses Resume Next.
- Assertions cover zero Do body executions, two handler entries, one For Each enumerator creation, and no stale loop continuation.
- Test commit: `3ebeb80`; devlog update: `2018400`.
- Committed but not locally executed.
- Next: audit continuation lifecycle and nested loop boundary behavior; only then design a typed frame migration.

---

## 2026-12-05 — Repeated Do precondition faults inside For Each

- Added `TestOnErrorResumeRearmsDoPreConditionInsideForEachAfterRepeatedFault`: first Resume retries the inner Do precondition and faults again; the second handler repairs the divisor and Resume completes.
- Assertions cover two handler entries, one Do body execution, one object enumerator creation, and no stale loop continuation.
- Test commit: `20195b7`; devlog: `423ba6e`.
- Committed but not locally executed; CI runner allocation must be checked before claiming validation.
- Next: audit continuation registration/consumption and cleanup across Resume, Resume Next, GoTo, procedure return, and repeated handler entry before designing typed continuation frames.

---

## 2026-12-05 — Resume Next at Do postcondition inside For Each

- Added `TestOnErrorResumeNextSkipsDoPostConditionInsideForEach`: a Do postcondition faults after the body completes inside For Each; Resume Next skips the failed Do phase and allows the enumerator to process the next item.
- Assertions cover two completed body executions, two handler entries, one enumerator factory call, and no stale loop continuation.
- Test commit: `2e93cc8`; devlog: `b1ea0b5`.
- Test is committed but not locally executed; CI must be inspected for runner allocation before drawing conclusions.
- Next: exercise repeated inner condition-retry faults while outer For Each continuation is suspended, then audit continuation ordering and cleanup.

---

## 2026-12-05 — Do precondition inside For Each

- Added `TestOnErrorResumeRetriesDoPreConditionInsideForEach`: plain Resume retries the failed inner Do precondition and preserves the active For Each enumerator.
- Added `TestOnErrorResumeNextSkipsDoPreConditionInsideForEach`: Resume Next skips the failed Do statement while the outer enumerator continues to its next item.
- Both tests assert the enumerator factory is called once and no stale loop continuation remains.
- Test commit: `0d7ae38`; devlog: `0223c40`.
- Tests are committed but unverified; no local test execution is available.
- Next: cover Resume Next at nested Do postconditions and repeated condition faults with both inner and outer continuations pending before introducing typed continuation frames.

---

## 2026-12-05 — Nested Do postcondition inside For

- Added `TestOnErrorResumeComposesDoPostConditionInsideFor`: a Do postcondition fails inside an outer For; Resume retries the postcondition, continues the Do loop without replaying its completed body, then returns to and advances the outer For.
- Assertions cover one handler entry, expected body execution count, final For control variable, and no stale loop continuation.
- Test commit: `85d5753`; devlog: `8559b2b`.
- Not run locally; recent Actions runs failed before runner allocation (`runner_id=0`, `steps=[]`). Do not claim passing.
- Next: add Do precondition inside For Each and Resume Next mixed-loop boundary tests, then evaluate typed continuation frames without destabilizing the established behavior.

---

## 2026-12-05 — Repeated Do condition fault recovery

- Hardened Do precondition and postcondition continuations: when a condition retry itself faults, the same continuation is re-armed before the error is redispatched.
- Plain Resume retries the failed condition phase; Resume Next skips the failed condition phase without replaying the completed body.
- Added `TestOnErrorResumeRearmsDoPreConditionAfterRepeatedFault` and `TestOnErrorResumeRearmsDoPostConditionAfterRepeatedFault`.
- Implementation commit: `f0952b4`; regression tests: `7998076`; devlog: `8fea3b6`.
- Tests remain unverified locally; recent Actions runs failed before runner allocation (`runner_id=0`, no steps). Do not mark tests passing without an actual runner execution.
- Next: inspect nested loop continuation composition when a Do condition retry faults inside an outer loop, then consider extracting common condition-retry machinery.

---

## 2026-12-05 — Repeated While condition fault regression

- Added `TestOnErrorResumeRearmsWhileConditionAfterRepeatedFault`: first retry faults again, the handler is re-entered, and the second retry succeeds without losing the loop condition continuation; body executes once.
- Test commit: `6a2214e`; devlog update: `d824116`.
- The existing Actions failure for the implementation commit is pre-runner (`runner_id=0`, empty steps); this added test's CI result is pending. No test result is claimed.
- Next: apply the same re-arming audit to Do pre/post-condition continuations and test mixed nested Do/While condition faults.

---

## 2026-12-05 — While precondition Resume recovery

- Updated `executeWhile` to retain the failed condition phase as a loop continuation.
- Plain `Resume` retries the condition and enters the body only if the retry succeeds; `Resume Next` skips the failed While statement.
- If retrying the condition faults again, the continuation is re-armed before redispatch so another handler entry does not lose the While phase.
- Factored body execution into `executeWhileIteration` to avoid replaying completed body side effects.
- Added `TestOnErrorResumeRetriesWhilePreConditionBeforeExecutingBody` and `TestOnErrorResumeNextSkipsWhileAfterPreConditionFailure`.
- Commits: implementation `d496ac8`, test `95c6724`, newline correction `709e982`, repeated-retry hardening `64aef1e`, devlog `41dff7b`.
- Actions Run #6517 (`47466001964`) failed before runner allocation: job `145502841361` has `runner_id=0`, `steps=[]`, and no runner name. This does not establish a source/test failure. No local checkout was available; gofmt, compile, tests, race, and vet remain unverified.
- Next: audit repeated faults in Do pre/post-condition continuations and mixed nested Do/While condition recovery.

---

## 2026-12-05 — Reverse nested Resume Next and Err.Clear history

- Added `TestForEachContainingDoResumeNextPreservesBothLoopLevels`: a For Each outer loop contains a Do While loop; each inner iteration raises division-by-zero, the handler executes Resume Next, and execution must continue through the remaining body and both loop levels.
- Assertions cover four handler entries, four successful post-fault body statements, two outer enumerations, the last observed division-by-zero Err.Number, and public Err.Number reset to zero after handling.
- Added `TestErrClearPreservesErrorFunctionAfterHandledRuntimeError`: an automatically raised division-by-zero is handled with On Error Resume Next, Err.Clear resets public Err.Number, while Error() continues to return the last raised error description.
- Commits: `b17bb4c` (reverse nested-loop test), `a9e8ae4` (Err.Clear integration test), `5c0b974` and `9307d19` (formatting-only follow-ups).
- CI run `47465770891` for the latest test commit failed; job diagnostics remain unavailable. No local Go execution is available in this session, so tests and gofmt are not claimed as passing.
- Next: continue auditing Resume continuation state when a resumed continuation itself faults, and pursue actionable GitHub Actions diagnostics without changing workflow behavior speculatively.
---

## 2026-12-05 — Resume Next across nested Do / For Each

- Added `TestDoContainingForEachResumeNextPreservesBothLoopLevels` to exercise a division fault in an inner For Each nested inside an outer Do While. The handler uses Resume Next on each item; assertions cover both loop levels, all six handler entries, skipped failing statements, remaining body statements, and Err.Number clearing after successful completion.
- Expected results: outer rounds=2, body count=6, handler hits=6, total=60, last captured Err.Number=division-by-zero, final Err.Number=0.
- Commit: `abbc7635d7fc729cd11be34f2e83426c689fbf87`.
- CI run `47465541384` (run 6505) failed immediately. Job `145501277116` has `steps:null` and `logs_url:null`; no test execution result can be confirmed. The workflow definition itself remains conventional: checkout, Go 1.23 setup, gofmt, `go test ./...`, and `go vet ./...`. No unsupported claim about the failure cause is made.
- Next: obtain diagnostics for the Actions runner failure, then add Resume Next coverage in the opposite nesting direction (For Each containing Do) and test Err.Clear / Error() interaction around handled errors.
---

## 2026-12-05 — Err state assertions across repeated Resume

- Strengthened `TestForResumeContinuationFaultReentersErrorHandler` to capture `Err.Number` on both handler entries and after the loop completes. It now verifies that each new fault repopulates the public Err state and successful Resume clears `Err.Number` to zero.
- This complements the existing `errState.clear` contract: public Err properties are reset on successful Resume, while the independent last-raised record remains available to the Error function semantics.
- Commit: `d4402c22236e31db13b1b5a519bb235e1dae0987`.
- CI for this test commit has not yet appeared in the commit-specific run lookup. The latest observed Actions runs still fail almost immediately with no step/log payload; no test result is claimed.
- Next: add Resume Next coverage for mixed Do + For Each nesting and assert Err state when a nested continuation itself faults; continue investigating the missing Actions diagnostics.
---

## 2026-12-05 — Re-entering On Error after resumed-loop faults

- Added `TestForResumeContinuationFaultReentersErrorHandler`: a fault occurs in a For body, Resume replays the saved continuation, and the next iteration faults again. The handler must be entered a second time; expected handler hits=2, body count=2, total=3.
- Added `TestForEachResumeNextContinuesOuterEnumeratorAfterInnerFault`: Resume Next skips only the failing statement, executes the remaining body statement, and continues the existing For Each enumeration; expected count=3 and total=35.
- The second-fault test exercises the `Execute` path where a saved loop continuation fails after `handlerActive` is reset. It is intended to catch stale handler state and continuation loss.
- CI remains non-diagnostic: the latest known run reports a completed failure within roughly two seconds, but its job has `steps:null`, `logs_url:null`, and one check annotation whose endpoint is not accessible through the available GitHub integration. No Go test result is confirmed.
- Commits: tests `6c7e72ce60b0f2fea01d4183114faac5aba0c203`; corrected Resume Next expected aggregate `5310f105deb6a7f8e15b00857abf5a897195abda`.
- Next: obtain a real runner/test log; inspect and add explicit assertions for Err state across successive handled errors, then cover Resume Next through nested Do/For Each combinations.
---

## 2026-12-05 — For / For Each mixed-loop recovery and Exit Do

- Added `TestForContainingForEachResumeRestoresBothLoopLevels` and `TestForEachContainingForResumeRestoresBothLoopLevels`, covering numeric For and For Each nesting in both directions. Both assert exactly four body visits and aggregate result 9 after a handler repairs a division fault and executes Resume.
- Added `TestDoContainingForEachResumeHonorsExitDo`, checking that Exit Do raised from within a resumed For Each body propagates to and exits the enclosing Do rather than being mistaken for Exit For.
- CI runs for recent commits still terminate as failures almost immediately; the GitHub job endpoint reports no steps and log download returns BlobNotFound. This indicates the available CI result is not diagnostic; tests have not been executed/verified in this environment.
- Commits: initial For + Exit Do cases `31929ca7782e81d9aab18b32e90b14024b59dc3b`; reverse For Each + For case `ef6247594293ed5fb02cfc7cbd0d52994504b45b`.
- Next: investigate why Actions jobs have no runner logs; then verify nested continuation semantics with actual Go test execution. Review Resume Next mixed-loop cases and error-handler re-entry after a continuation raises a second error.
---

## 2026-12-05 — Mixed Do / For Each Resume coverage

- Added cross-loop recovery tests in both directions: For Each containing Do While, and Do While containing For Each. They assert that the current inner loop completes, the enclosing loop resumes at its next iteration, and body side effects are not duplicated.
- Added `TestNestedForEachResumeHonorsInnerExitFor`: after a fault is repaired and Resume replays the interrupted inner body, Exit For must terminate only the inner enumerator while the outer For Each continues.
- The earlier `executeForEach` continuation-composition fix remains in place; these tests exercise its interaction with Do continuations and resumed control-flow signals.
- Commits: mixed-loop tests `cd8e2a9a14c24decf68316639650147535e0d32a`; Exit For regression `3e5070b63f24bddbc122fda1f14641028ae16a26`.
- Validation: GitHub Actions continues to mark jobs failed almost immediately, with no step summaries or downloadable job logs exposed by the integration. The newest test commit triggered another run; source-level test outcomes remain unverified. Do not report tests as passing until a runner result or usable failure annotation is available.
- Next: investigate the CI failure/runner availability, then add the corresponding mixed For + Do/For Each and Exit Do cases; review error-state cleanup when a resumed continuation raises a second fault.
---

## 2026-12-05 — Nested For Each continuation composition

- Fixed a continuation overwrite in `executeForEach`: it assigned `resumeLoopContinuation` directly, which could replace an inner For Each loop's saved enumerator continuation when an outer For Each handled the same propagated fault. It now uses `pushLoopContinuation`, preserving inner-to-outer recovery composition.
- Added `TestNestedForEachResumeComposesEnumerators`: a runtime fault in the innermost body is repaired by the handler; Resume must finish the current inner enumerator, continue the outer enumerator, and avoid recreating enumerators. Expected totals: six body visits, total 18; outer enumerator factory once and inner factory once per outer item (twice).
- Commits: implementation `d3b2b667777e6486ae564d9427f14c800fb73b2d`; regression test `573cae291e5c213e519ade6e5fcc0c7cea94910c`.
- CI run `47464494860` was queued for the test commit when checked. Earlier workflow attempts ended in failure but the GitHub integration returned no job-step summaries and the log download was unavailable; this change is not claimed as tested until a usable runner result is obtained.
- Next: exercise nested For Each + Do/For combinations and ensure Exit For/Exit Do signals target the correct active loop when a saved continuation is resumed.
---

## CI follow-up — 2026-12-05

- Push workflow for commit `966532f0a29a5b0c374b55d7fa27bb78534fa02e` was created (run `47464280130`) but its first attempt concluded `failure`; the GitHub job endpoint returned no step summaries and the log download was unavailable, so the failure cause is unknown and must not be attributed to source/tests.
- Requested a rerun of failed job `145497086291`; GitHub accepted the rerun request. No result from the retry is available yet.
---

## 2026-12-05 — Do precondition Resume recovery

- Refactored Do execution into `executeDo` and `executeDoIteration`, so a failed precondition can be retried without entering the body twice or re-evaluating the precondition through a recursive restart.
- A precondition runtime error now installs a loop continuation: plain `Resume` retries the precondition and enters one iteration only if it succeeds; `Resume Next` skips the Do statement.
- Added `TestOnErrorResumeRetriesDoPreConditionBeforeExecutingBody` and `TestOnErrorResumeNextSkipsDoAfterPreConditionFailure`.
- Commits: runtime `ffbeb483c8f98997d651495adb371d120e988a27`; tests `9740cf6d9e4a3a6e32674baac67c32ff09e0cc47`.
- Validation: source and regression tests are committed; no Go test execution has been confirmed. Run `go test ./internal/interpreter` and the full suite before marking this change verified.
- Next: audit continuation composition for nested Do/For Each loops, especially Exit Do/Exit For during resumed execution.
---

## 2026-12-05 — Do postcondition Resume retries condition, not body

- Fixed `executeDo` when a Do Loop postcondition raises a runtime error after the body has completed. It now installs a loop continuation: `Resume` re-evaluates the failed postcondition and starts another iteration only when the condition requires it; `Resume Next` treats the failed postcondition as skipped and exits the Do statement.
- This prevents a plain `Resume` from re-running side effects already performed by the current iteration.
- Added `TestOnErrorResumeRetriesDoPostConditionWithoutRepeatingBody` and `TestOnErrorResumeNextSkipsDoPostConditionAndLeavesLoop`.
- Commits: runtime `79dc34d6ca717066ae8fdd1952688b7c8c9919a5`; tests `4ec6ce8951403f7b23c0974a7c74f36fee3b6ef4`.
- Validation: test source is committed; no Go test execution has been confirmed. Verify parser acceptance of the Do/Loop Until test programs and run the interpreter package tests before treating these regressions as passing.
- Next: exercise Do precondition failures and combined Do/While/For Each continuation paths, then audit loop exit signals during resumed postcondition evaluation.
---

## 2026-12-05 — Invalid Resume Label preserves recovery state

- Fixed `Execute` so a named `Resume label` is resolved before nested statement, retry, or loop continuations are consumed.
- A missing target now returns the label-resolution error without clearing pending recovery state or invoking a saved loop continuation.
- Added `TestInvalidResumeLabelPreservesPendingRecoveryState` covering all three continuation slots and asserting the loop callback is not called.
- Commits: implementation `292259bf15581e8ef5695f1fe1ae5c2a1966beb2`; regression `886f3affc511513c1521f192408cb45af1308816`.
- Validation: source/test changes are committed, but no Go test result is claimed; check the corresponding Actions run for an actual runner and test steps.
- Next: cover invalid Resume targets with an active nested handler, then exercise errors in Do pre/post conditions and mixed For Each/Do continuation paths.
---

## 2026-12-05 — Mixed loop continuation and Resume Label coverage

- Added nested host-object For Each recovery test; both enumerator factories must be called exactly once across Resume.
- Added Do While containing While/Wend recovery coverage.
- Added Resume Label test asserting Resume Done abandons the active loop callback and does not continue the loop.
- Commits: 43c6561d750afc1b75ff45bd056a31336e8d0f80, 9d6468a16c1dc0479b0fa8ce8f310def6c9b5492, 0ee27cb81f50218bca51ae8ff058d007503b2985, 4ac3b03ab412cef1d92f437d95f7d3fd66994a27, 05403885b377ae98034228bf0b342064dca179c5.
- Validation pending: no actual Go test execution has been confirmed; recent Actions job records lack logs.
- Next: test Resume Label cleanup of error and retry state, errors in Do pre/post conditions, and For Each nested under Do.
---

## 2026-12-05 — Repeated Resume Next and mixed-loop coverage

- Added a repeated Resume Next scenario where the restored tail faults a second time, requiring a second handler invocation while retaining the active For-loop continuation.
- Added a nested For + While test to exercise composition across different loop implementations.
- Expected values were manually traced and corrected: repeated Resume Next total=13; nested For/While total=32. Tests remain unexecuted pending a working CI runner.
- Commits: `98ab2b2c0bb1fb9712e461b2c81b07d26958e346`, `50a0568ebb90f4c5fbd1456fce8791741da35eae`.
- Next work: test For Each mixed nesting, Do/While continuation composition, Resume Label clearing, and faults in loop conditions.
---

## 2026-12-05 — Re-enter handler for faults during loop continuation

- `Execute` no longer immediately returns an error raised by a saved loop continuation. It routes the error through the regular procedure-level error-dispatch logic using the original fault statement location.
- The resumable loop-body helper reschedules the newly faulted retry/remaining body segment, allowing a second (or later) `Resume` to retain loop progression rather than losing the loop callback.
- Regression added: `TestOnErrorResumeReentersHandlerForFaultDuringLoopContinuation`, with two separate faults and two handler invocations in a nested loop-resumption path.
- Commits: `a65fd735bc15d59ed8b6fc63f296d9b3f2c51e8a`, `170079c0590f24663a5c687bab476eb3fb6888ef`, `499a6d4de22f7fa5f8368c73a6a5afe3d3db9951`.
- Validation is pending: test added but not executed; recent Actions job data contains no runner logs/steps.
- Next investigate repeated `Resume Next`, mixed For/For Each/Do/While nesting, and whether a fault in a postcondition or loop condition can be resumed with the same precision.
---

## 2026-12-05 — Loop exit policy and nested For test

- Shared resumable loop body now receives an explicit `allowExit` flag; removed the synthetic `ast.ExitTarget(255)` sentinel. `Do` handles `Exit Do`; `While/Wend` does not swallow loop-exit control signals.
- Added nested `For i` / `For j` regression for a fault inside the inner loop, asserting counter/total and final loop variables after Resume.
- Commits: `d20981d2545777b32f32f02ac966be075fd3314b`, `cb46c56ddd8df11ecb19e59af91787c048959b47`, status `edff43516cac8f468bfd63696be5d43970f88c12`.
- Tests have been added but not run; Actions jobs have not exposed runner steps or logs.
- Important unresolved defect area: if the resumed continuation itself faults again, the loop callback returns that error directly; the procedure-level handler does not yet re-enter. Fix this before broad compatibility claims.

---

## 2026-12-05 — Nested loop recovery and Do/While

- Loop recovery callbacks now compose rather than overwrite: the innermost active loop resumes first, then each enclosing loop continues its own captured body and iteration state.
- `Do...Loop` and `While...Wend` now use the shared resumable-body mechanism. Do resumes after its body and checks the postcondition without replaying its precondition; While rechecks its condition for the next iteration.
- Added Do/While tests alongside the For and For Each tests. Commits: `2e67f9b967e83c7ed525bb72e46e93ceaba9013f`, `2b35e263c39fa994b7eee462c1633ebc7e2f3511`, `314effd4a7f39d348bd878325d89a150512d39b7`, `d74e0eeb201c868415d3f6e6cd5139f47d66549b`.
- CI run #6448 job record has no steps or logs (`logs_url=null`), so no test result can be inferred.
- Next priorities: (1) ensure a second error during a resumed continuation re-enters the correct handler, (2) define/test Resume Label in loops, (3) test mixed nested For/For Each/Do/While including Exit For/Exit Do, (4) handle condition-evaluation failures without losing loop phase.

---

## 2026-12-05 — For Each Resume continuation implemented

- `For Each` now retains its array cursor or exact host `runtime.Enumerator` across procedure-level Resume. The collection expression and `VBAForEach()` are not re-evaluated/recreated during recovery.
- Plain Resume retries the failing current-item continuation; Resume Next runs only the remaining statements for that item. Then enumeration proceeds from the preserved cursor. Regression tests assert `VBAForEach()` is called exactly once.
- Commits: implementation `580c5962b137bf49b1666a81d51bf700055c2b53`; tests `c980bf95847eb493e8e7dda6a941fd9ff9ef41f1`; status `6ff45f5d8b20fc7c5170a20c97e44fcb0efcdfc9`.
- Known limitations: nested loop continuation composition and second errors during resumed continuations need a stronger continuation stack; Resume Label semantics within a loop need tests; Do/While not yet implemented. Actions currently fail before runner allocation, so no go test result is available.

---

## 2026-12-05 — For-loop Resume continuation implemented

- `For` loop body errors now capture a continuation callback that closes over the evaluated final bound, step, direction, and current loop variable. At procedure-level Resume, the callback retries the failing continuation for plain Resume or runs only the remaining body for Resume Next, then advances the current loop and continues later iterations.
- Regression tests cover both Resume modes with a three-iteration loop and verify no repeated earlier side effects. Implementation commit `e4b1a8819e220113171ebf4c49f3ee1930b9603c`; tests `2f78cba2d990e4ef78261048715c3572f6e1ab88`.
- Not yet implemented: For Each enumerator state, Do/While condition phase, Resume label within loop, and robust re-handling if the resumed continuation fails again. The callback currently propagates a second error rather than re-entering the handler; address this before claiming full VBA Resume compatibility.
- CI Run #6438 has no runner, no steps, and no logs; no Go formatting/test/vet result is available.

---

## 2026-12-05 — Loop-aware Resume and CI runner diagnosis

- Confirmed loop Resume gap in `executeFor`, `executeForEach`, `executeDo`, and `executeWhile`: nested continuation errors bubble out of the loop, so procedure-level Resume/Resume Next does not restore the active iteration. Do not fake this with a cloned loop header; that can re-evaluate bounds/collection and replay side effects.
- Next implementation: explicit loop execution frame carrying evaluated For bounds/step/current variable, For Each enumerator/current item, Do/While condition phase, body continuation, and Exit state. Integrate a resumable action/cursor into the procedure-level handler; cover both retry and skip semantics for nested loops.
- CI diagnosis: Run #6433 job #145487820878 has `runner_id: 0`, empty runner name, zero steps, and a 404 for logs. The workflow never started on a runner. Treat test status as unknown, not passed or failed by source.
- Latest commits: nested retry `80af052b98f612cbe38887788a215b636c38f653`; regression `813e65857f6b1ac7d7a429ebcd8c00d8e9ce6895`; formatting `38ae1d251b8d664d8106377044d5ed0c8dcc389e`; status `da875e5337604c55373e5eeaeafe339b7a8dd976`.

---

## 2026-12-05 — Nested plain Resume retry continuation

- Implemented a distinct retry continuation for nested statement lists. Plain \`Resume\` now replays the nested faulting statement and its remaining nested-list tail instead of restarting the enclosing If and repeating preceding side effects.
- Regression test: \`TestOnErrorResumeRetriesNestedFaultWithoutRepeatingEarlierSideEffects\` in \`internal/interpreter/on_error_test.go\`.
- Commits: implementation \`80af052b98f612cbe38887788a215b636c38f653\`; test \`813e65857f6b1ac7d7a429ebcd8c00d8e9ce6895\`; status \`7b0cbf9007132595db39b3f35191770d29b285ff\`.
- Actions Run #6431 is failed with no step summaries or logs URL; verification is unresolved. Do not report test success.
- Next: add a loop execution-frame continuation that retains iterator/current-item state, then test plain Resume and Resume Next inside nested For/For Each/Do loops. Also test Resume label interaction and repeated faults during retry. Do not solve loop recovery by re-evaluating the entire loop header or replaying prior body side effects.
- Keep the exact-retry scope limited to nested statement-list paths until loop cases are implemented and verified.

---

## 2026-12-05 — Development continuation: nested Resume retry and CI evidence

- Reconciled README phase/status with the active P10 Host Adapter hardening and current error-handling work.
- Latest observed main commit before this status update: `9291bfc0831a782c362723138dcf3a2f1114d4bb`; README synchronization: `c811f4e3bff4bd0f50bb820133ff4d70a49f65f2`.
- Go 1.23 Actions Run #6426 (ID `47460719560`) completed as failure, but its only job (`145485313788`) exposes neither steps nor logs URL. This does not establish a compile/test failure. No local Go execution evidence is available; do not claim gofmt, go test, race, or vet passed.
- Next implementation target: replace procedure-level-only Resume retry positioning with an execution cursor that can represent the exact nested fault statement and its enclosing execution path. Preserve loop iteration and block continuation semantics; do not identify a statement by source span alone because repeated loop executions can share a span.
- Required regression cases before claiming completion: (1) a side effect before the fault inside an If is not repeated by plain Resume; (2) Resume Next continues after the inner fault and then through each enclosing block; (3) nested loops resume in the correct iteration; (4) errors raised by called procedures resume at the caller's call statement; (5) a second error during resumed execution re-enters the enabled handler without losing the remaining continuation.
- Specification references: Microsoft VBA Resume statement and [MS-VBAL] error handling. Keep the known gap explicit until these tests run successfully on Go 1.23.
- Architecture remains unchanged: independent Go VBA interpreter/runtime first; existing Go Office kernel integration later through Host Adapter.

---

## 2026-12-05 — Nested Resume retry boundary clarified

- Documentation now explicitly records a remaining semantic boundary: after an error in a nested block, plain `Resume` currently retries the enclosing AST statement. Exact source-line retry without replaying earlier side effects in the same nested block remains open. Do not claim this behavior is fully VBA-compatible until implemented and regression-tested.
- Documentation commit: `fdd01eb3b838cc3ebb9d047129d9240f5c8fb798`.

---

## 2026-12-05 — Handler re-entry while replaying nested continuation

- Fixed a recovery-tail loss: synthetic `BlockStatement` now executes its children through the normal `EvaluationContext.Execute` statement-list loop. If a later statement in the saved nested continuation fails, the new execution frame captures its remaining suffix and propagates it to the procedure-level handler.
- Added `TestOnErrorResumeNextReentersHandlerForFailureInSavedContinuation`: two failures in the nested execution/recovery path must activate the handler twice; the second `Resume Next` must preserve and execute the remaining inner/outer statements.
- Commits: `79cf64480c8df68f399945c815db0b51386f3e26`, `73067eabe3561dc80ff7b1d1c99b6991da029579`; docs `425c00f80c1caea20ac359cd6763214fefb2b793`, `9bc214217e1291ca52226a446e5d7b1ee4c3b5bd`.
- Local gofmt/compile/test/race/vet and CI verification remain unavailable; do not treat this change as validated until a Go runner executes the suite.

---

## 2026-12-05 — Nested handler Resume dispatch

- A `Resume` statement inside a nested block of the error-handler section now propagates its control-flow signal to the procedure-level Execute loop. This prevents the nested block's local program counter from consuming a procedure-scoped resume target.
- Added `TestResumeInsideNestedHandlerBlockReturnsToProcedureExecutionLoop`.
- Commits: `f288a5264f3cdd96b1f93be1f06940fc4b447461`, `74c98206af95ced2ce0f726fb3ab21039e5c33c2`; devlog update `57846488cb049a55f899609b1d7ceaed68e326fd`.
- CI/local test status remains unverified; workflow logs are unavailable.

---

## 2026-12-05 — Resume Next restores nested block continuation

- Fixed a same-procedure nested-block recovery gap: when a procedure-level `On Error GoTo label` handles an error raised inside nested executable blocks, each unwinding block now preserves its remaining statements. `Resume Next` reinserts the continuation at the original fault boundary in inner-to-outer order, then proceeds with the enclosing procedure.
- `Resume` continues to retry the procedure-level faulting statement; `Resume label` discards the saved continuation and transfers to the procedure label. Procedure invocation saves/restores the continuation field with the other procedure-scoped error state.
- Added `TestOnErrorResumeNextContinuesInsideNestedBlocks`, covering two nested If blocks and inner/middle/outer successor statements.
- Commits: `10f7435984078910e84f86c881072cb0f975a5c7`, `2d02a83efb40ad59de614393247ef87b626fb68e`, `a74701323905381ba1edb1d5c133a8f1d675a803`, `f4df07ca330aa52b7b6716536541e624a5b44aea`; docs `2201c02c1a8139b116666f8d859b455bb2b38b13`, `d827b699a06f978b777707b41543846c3473b685`.
- Reference: Microsoft VBA Resume statement, including the distinction between same-procedure faults and errors returned from a called procedure. CI/local execution remains unverified.

---

## 2026-12-05 — Resume without active error maps to VBA Error 20

- Added `runtime.ErrResumeWithoutError`, VBA error catalog entry 20, and MapError classification. Executing Resume outside an active handler now raises VBA runtime error 20 instead of the generic unsupported-statement sentinel.
- Added interpreter regression tests for the error number/description and for `On Error Resume Next` handling error 20; added runtime mapping coverage.
- Implementation commits: `6025a70a3113450bbeb954585b574b543ddad991`, `5b610a36ac58a82e69e52553466b043bfcb73c9a`; tests: `104b6e4bee1ca131d969e47e41542e2e9ba5c0a1`, `54e2b98b44c3800e4b1fb36167cad0bbc83ecca8`; docs: `b974b92b35e2022890f672c375dbd8392632dedc`, `fcd264775602591018f7c1804cd8d738228378c6`.
- Reference: Microsoft VBA Resume statement and Error 20 documentation. Full test/format/race/vet status remains unverified until a usable Go runner is available.

---

# 2026-12-05 开发增量：支持 On Error GoTo -1

## 实现范围

- Parser 现在识别 `On Error GoTo -1`，将负号和整数 1 作为一个保留形式消费，并将语句 Span 覆盖完整文本。
- Interpreter 复用当前过程级错误处理禁用路径：清除 Err 状态、退出 Resume Next/GoTo label 策略并清除活动 handler 状态。它不会把 -1 当作跳转标签。
- `On Error GoTo 0` 保持既有行为；`On Error GoTo label` 和 `On Error Resume Next` 不变。
- 新增 parser 测试 `TestParseOnErrorGoToMinusOne`，以及 interpreter 测试 `TestOnErrorGoToMinusOneClearsAndDisablesCurrentHandler`，覆盖 Err.Number 清零和后续错误不再进入旧 handler。

## 规范依据

- [MS-VBAL — On Error Statement](https://learn.microsoft.com/en-us/openspecs/microsoft_general_purpose_programming_languages/ms-vbal/e2561165-c99a-444b-8bc0-be60a196867a) 将 `GoTo -1` 纳入语法。
- [Microsoft Learn — On Error Statement](https://learn.microsoft.com/en-us/office/vba/language/reference/user-interface-help/on-error-statement) 记录过程级错误处理策略、活动 handler 与调用者 handler 的传播规则。GoVBA 当前对 -1 的处理复用禁用并清理当前 handler 的执行路径；更细粒度的 Microsoft VBA 参考环境差分仍待补充。

## 提交与验收

- Parser：`44f7687cf7eac3f60fb4df3eb3646ea2330127ce`
- Parser test：`624e2ed6038030a3abf353934cf6b019a40a5e0c`
- Interpreter test：`a50a073f56c1c214b638521ce93a1883e4bea926`
- Go 1.23 Runs #6379 / #6381 均报告 failure，但 Jobs API 没有 steps 与 logs URL；无法判断失败发生在 checkout、setup-go、编译或测试阶段。没有本地 Go 工具链结果，不宣称 gofmt、go test、race 或 vet 通过。

---
## 2026-12-05 — Err.Raise default Source follows project identity

- `errState` now retains a `defaultSource` independent of the mutable public `Err.Source` property. New EvaluationContext instances default it to `GoVBA`; `SetProjectIdentity` updates it to the trimmed VBA project identity.
- `Err.Raise` now uses `defaultSource` only when the current `Err.Source` is empty. Existing non-empty Source values remain reusable when the optional argument is omitted/Missing; an explicitly supplied Empty still clears Source. `Err.Clear` clears public Err metadata but intentionally retains the project default.
- Added `TestErrRaiseUsesProjectIdentityWhenSourceIsNotAlreadySet` and `TestErrRaiseOptionalSourceReuseAndExplicitEmpty`; implementation commits: c61a477d889a6a1174d74a72b2b53c9a27e44e06 and 9921b1be7eb6e20df6ad2a14c64ad4c1a0c9eac2; tests: f0f760e4b9e4b0389278c550e6ebd3c950529335; Host Adapter contract docs: 99403684cda1214d1eae5ea87599d7e4e8d1204c.
- Semantics checked against Microsoft VBA Raise method and [MS-VBAL] Raise runtime semantics: omitted optional values reuse uncleared Err properties; when no prior Source exists, current project identity supplies the default. Explicit Empty remains a supplied value, not an omitted argument.
- Go workflow Run #6373 (ID 47458881406) for the implementation commit failed with no job steps or logs URL; diagnostics remain unavailable. The test-only and docs commits did not produce separately observable workflow runs. Do not claim Go 1.23 tests, race, vet, or formatting passed. Next: obtain a runner with usable logs and run gofmt -l ., go test ./..., go test -race ./..., and go vet ./....

---
## 2026-12-05 — End-to-end lease cleanup after transaction identity panic

- 在上一轮 identity callback panic 防御基础上，新增 TestHostProcedureReleasesLeaseWhenTransactionIdentityCallbackPanics：两个别名分别提供 Versioned Scalar 与 Lease，Lease provider 的 transaction identity callback panic 时，调用返回 HostArgumentCapabilityPanicError，errors.Is 保留原始 cause，已获取 Lease 仍被释放，且 Versioned Read/CAS 与 Host 写回均未发生。
- 新测试提交：b8d59732c64360eba3ca2446de2d8996a5c89d0f。Go 1.23 Run #6368（ID 47458261536）failure；Jobs API 仍返回 steps=null、logs_url=null，job logs 下载不可用。已请求重跑，但尚未取得可诊断日志。
- 本轮实现/测试/公开别名/契约文档分别见 0cc4fdfffcc7110699d9b6709fc8d1cf20b05d4f、ecfa651ce8fc75cc7e1957ed7222c806e3529dba、3a67e857e2a800b3d3832fe109940b3692e5e803、a38bc555a99313b45bbad9b1ded327642c9a938f；测试格式调整提交 63a7a03729e46fd2cc8a31e81a394843bd16b050。
- 尚未获得本地 Go 1.23 执行结果；不得标记 gofmt、go test、race 或 vet 通过。下一步优先拿到可诊断 Runner 日志，再验收本轮新测试及全量 Host ByRef 测试矩阵。

---
## 2026-12-05 — Contain Host identity capability callback panics

- 修复 ArgumentReferenceIdentity() 与 HostArgumentTransactionIdentity() 回调直接 panic 时逃逸解释器的问题。
- 新增 HostArgumentCapabilityPanicError，保留能力名称和原始 panic payload；当 payload 是 error 时支持 errors.Is / errors.As。普通 identity callback panic 在 Lease acquisition 前转换为返回错误；transaction identity callback panic 在 Lease 已获取后转换为返回错误，并由现有 defer 正常释放 Lease。
- transaction identity 配对校验改为返回 (bool, error)，两侧 callback 各采样一次；缺失能力/空身份/身份不匹配仍拒绝配对。
- 新增 TestHostArgumentIdentityCallbacksConvertPanicsToStructuredErrors，覆盖 identity 与 transaction identity 两种 panic、错误链和单次回调。
- 实现提交：0cc4fdfffcc7110699d9b6709fc8d1cf20b05d4f；测试提交：ecfa651ce8fc75cc7e1957ed7222c806e3529dba；公开错误别名：3a67e857e2a800b3d3832fe109940b3692e5e803；契约文档：a38bc555a99313b45bbad9b1ded327642c9a938f。
- Go 1.23 Run #6361（ID 47457926308）failure；Jobs API 没有 steps，job log 下载返回 404 BlobNotFound。未取得可诊断执行结果；本轮未标记测试通过。需要在可用 Go 1.23 runner 上执行 gofmt -l .、go test ./...、go test -race ./...、go vet ./...。

---
## 2026-12-05 — CI Run #6288 diagnostic and retry

- 当前 main HEAD：`e4c78c58b456ac2e61aa11b738a079c82fd0a97f`。Go 1.23 workflow Run #6288（ID `47453618211`）结束为 failure；Job `145461408561` 的 Jobs API 返回 `steps=null`、`logs_url=null`，下载日志返回 `404 BlobNotFound`。
- 已请求对该 Run 的失败 Job 执行重跑；紧接着查询时仍只返回原失败 Job，尚未观察到新的 attempt/job。不能将该状态解释为代码编译或测试失败，也不能宣称本轮测试通过。
- 当前工作树的 Go 1.23 验收仍缺少可诊断执行结果。下一步继续等待/检查重跑结果；若仍无 Runner steps/logs，应保留环境阻塞事实，不盲目修改源码或 CI workflow。可执行环境恢复后，按顺序运行 `gofmt -l .`、`go test ./...`、`go test -race ./...`、`go vet ./...`，重点验收 alias-provided Lease 并发回归及 Host ByRef 失败清理矩阵。

---

## 2026-12-05 — CI result for alias-provided Lease regression

- 测试提交 `00c36be14d4a1f770f3c269256cf7cd4b77c07d9` 对应 Go 1.23 Run #6285（ID `47453491677`）失败；Job `145460967098` 未提供 steps 或 logs URL，暂时无法诊断失败阶段及原因。
- 当前 main HEAD：`e4c78c58b456ac2e61aa11b738a079c82fd0a97f`。没有本地 Go 工具链结果；新并发回归测试仍处于待 CI 诊断状态。

---

## 2026-12-05 — Add alias-provided Lease concurrency regression

- 新增 `TestHostProcedureLeaseProtectsLocationWhenOnlyAliasProvidesLease`：同一 Host location 由两个不同 wrapper 表示，第一个 wrapper 只提供 legacy Read/Write，第二个 wrapper 提供 Lease；多个独立 EvaluationContext 并发调用同一 ByRef 位置，验证解释器能从别名集合中选出 Lease provider，并让该 Lease 覆盖首个 staging wrapper 的读取、执行与写回，最终计数无 lost update。
- 测试提交：`f8000af31531683a527205fd3a1d573408fc0ff2`；随后修正测试 fixture，使 legacy wrapper 不再意外实现 Lease 接口，修正提交：`00c36be14d4a1f770f3c269256cf7cd4b77c07d9`。当前测试文件扫描到 56 个 Test 函数名，无重复名称。
- 更新 `docs/HOST_ADAPTER.md`，新增 Scalar/Versioned Scalar/Array/Versioned Array/Lease/Capability composition/Concurrency/Failure aggregation 一致性验收矩阵，并明确当前测试验证内部协议；第三方直接复用同一套测试函数仍需要将 ByRef Reference/Lease/Versioned 接口提升为稳定公开 API，不能让外部包依赖 `internal/runtime`。
- 尚未收到新测试提交的 CI 结果；本地 Go 工具链不可用，不能宣称测试通过。

---

## 2026-12-05 — CI check after duplicate declaration fix

- 修复提交 `b76493d97b62468c02dff7daabbb62800158ee5c` 对应 Go 1.23 Run #6277（ID `47452939015`）仍为 failure；Job `145459094277` 没有 steps/logs URL，日志下载接口不可用。当前无法确定该 failure 是否仍由测试文件其他编译/测试问题引起，或来自 runner/checkout 阶段。
- 本轮补充明确 `HostArgumentLeaseReleaseError.WritesCommitted` 语义：只有全部 staged Host writes 成功完成才为 true；写回中途失败时即使已有部分位置提交也为 false。部分提交风险必须结合 `HostArgumentWriteError.RollbackErrors` 与 `StorageMayBeInconsistent()` 判断。代码注释提交 `df04df552d6625e36b14bee677f61d214daa3e4b`，Host Adapter 文档提交 `1c0389fb61a81fe858c814bff0a54e3e651e658e`。
- 当前 main HEAD：`1c0389fb61a81fe858c814bff0a54e3e651e658e`。未取得可诊断 CI 日志或本地 Go 测试结果，不能宣称本轮通过验收。

---

## 2026-12-05 — Remove duplicate Host lease aggregation test declaration

- 检查测试文件时发现 `internal/interpreter/host_argument_lease_test.go` 中 `TestHostProcedureAggregatesWriteRollbackAndLeaseReleaseFailures` 已存在一个更完整的版本（覆盖两个 rollback 错误及两个 lease release 错误），后续追加时又出现同名函数声明，会导致 Go 编译阶段报重复声明。
- 删除后追加的重复版本，保留原有覆盖面更完整的测试；同时扫描该文件的 55 个测试函数名，确认无重复名称。
- 修复提交：`b76493d97b62468c02dff7daabbb62800158ee5c`。
- `HostArgumentLeaseReleaseError.WritesCommitted` 的现有实现仅在全部 Host staged writes 成功后设为 true；写回失败（即使部分位置曾提交）且随后补偿/释放失败时仍为 false。该字段表达“Host 写回阶段整体完成”，不表示“任何位置都未曾写入”；部分提交风险由 `HostArgumentWriteError.StorageMayBeInconsistent()` 和 `RollbackErrors` 表达。后续文档应明确这两个字段不可互相替代。
- 尚未获得本地 Go 工具链结果；修复提交后的 CI 需要继续检查，不能仅凭静态扫描宣称编译通过。

---

## 2026-12-05 — Cover rollback failure combined with lease release failure

- 新增 `TestHostProcedureReportsInconsistentStorageWhenRollbackAndLeaseReleaseFail`，模拟第一个 Host location 提交成功、第二个 location 写入失败、第一个 location 补偿也失败、随后 lease release 失败。
- 验证最终聚合错误保留 primary write error、rollback error、lease release error 三类原因；`HostArgumentWriteError.StorageMayBeInconsistent()` 为 true；`HostArgumentLeaseReleaseError.WritesCommitted` 为 false（事务没有全部提交）；所有 lease 仍被释放；未成功补偿的 Host 值保持为已提交值，不伪报恢复成功。
- 测试提交：`52bb81a21a74c0eaf2a1851a6d9d8f5d145315f1`。
- 前一测试提交 `359a2d7fab6f9d00f08944d31343243898a0e8a0` 的 Go 1.23 Run #6271（ID `47452594677`）failure；Job `145457912437` 没有 steps/logs URL，日志下载返回 `404 BlobNotFound`。这不能确定失败阶段或原因。新提交 `52bb81a` 的 workflow run 尚未出现在查询结果中。
- 本地环境仍无法拉取仓库/运行 Go 工具链；尚未执行 `gofmt`、`go test ./...`、`go vet ./...`。不宣称测试通过。
- 下一步：获取可诊断 CI 日志或可用 Go 1.23 环境；审查 `HostArgumentLeaseReleaseError.WritesCommitted` 的命名与语义是否应明确为“全部 Host stages 已提交”，并为 rollback panic、lease release panic 的组合补充一致性断言。

---

## 2026-12-05 — Aggregate Host write failure, rollback, and lease release failure

- 扩展 `leaseAwareHostReference` 测试替身，支持按写入序号注入 Host Write 错误；新增 `TestHostProcedureAggregatesWriteRollbackAndLeaseReleaseFailures`。
- 场景：第一个 Host location 写入成功，第二个 location 写入失败，第一个 location 的逆序补偿成功，随后第一个 lease 的释放返回错误。
- 断言：最终错误同时保留原始写入错误与 lease release 错误；可通过 `errors.As` 分别取得 `HostArgumentWriteError` 和 `HostArgumentLeaseReleaseError`；补偿成功时 `StorageMayBeInconsistent()` 为 false；`WritesCommitted` 为 false；两个 lease 均释放；Host 值恢复原状；事件顺序严格为 acquire → read → commit → rollback → reverse release。
- 测试提交：`359a2d7fab6f9d00f08944d31343243898a0e8a0`。该提交的 commit-run 查询暂未返回 workflow run，后续需要复查。
- 尚无可诊断的 Go 1.23 CI 日志，也没有本地 Go 工具链测试结果；本轮只提交测试，不宣称格式化、编译或测试通过。
- 下一步：补充 rollback 自身失败且 lease release 同时失败的错误聚合场景；检查 `WritesCommitted` 与 `StorageMayBeInconsistent` 在部分提交/补偿失败时的边界定义，并补充契约文档。

---

## 2026-12-05 — CI result for legacy Write panic compensation test

- `29ffe6849f86d056ff259e3edd7144f39156c8f6` 对应 Go 1.23 Run #6266（ID `47452272600`）已结束，结论 failure；Job `145456812977` 未返回 steps 或 logs URL，日志下载返回 `404 BlobNotFound`。
- 该 CI 结果无法区分 runner/checkout/编译/测试阶段，不足以判断新测试是否触发失败。仍未取得本地 Go 1.23 验证结果。

---

## 2026-12-05 — Verify best-effort compensation after a legacy Host Write panic

- 扩展 `transactionalHostScalarReference` 测试替身，使其可模拟 Host `Write` 在修改底层值后 panic；新增 `TestHostProcedureLegacyWritePanicAttemptsCurrentLocationCompensation`。
- 验证 legacy `Write` 没有版本 Token，panic 时提交结果未知，因此解释器会尝试对当前 location 以及之前已提交的 location 执行 best-effort 逆序补偿；本测试中当前 location 的补偿成功，原值恢复，`HostArgumentWriteError` 不含 rollback errors，且原始 panic cause 保留。
- 测试提交：`29ffe6849f86d056ff259e3edd7144f39156c8f6`。该提交的 workflow run 尚未出现在 commit-run 查询结果中，需后续复查。
- 当前仍未取得可诊断的 Go 1.23 CI 日志；先前 Run #6263 的 Job 未提供 steps/logs URL。本地执行环境无法解析 `github.com`，尚未运行 `gofmt`、`go test ./...`、`go vet ./...`。不宣称测试通过。
- 下一步：比较 legacy / versioned scalar / versioned array 在 Write 返回 error、panic、空 token 时的补偿边界；取得可运行 Go 1.23 的验收环境后再做完整验证。

---

## 2026-12-05 — Cover versioned array adapter panic after an unknown commit outcome

- 扩展 `versionedHostArrayTestReference`，允许指定 CAS 调用在模拟底层存储已接受写入后 panic；新增 `TestHostProcedureVersionedArrayPanicWithUnknownCommitOutcomeIsNotCompensated`。
- 测试验证：panic 被转换为 `HostArgumentAdapterPanicError` 并保留原始 cause；外层返回 `HostArgumentWriteError`；未知提交结果通过 rollback diagnostic 标记 `StorageMayBeInconsistent()`；解释器不使用旧版本 token 对当前 location 再执行 CAS 补偿；模拟存储中的新数组值与版本被保留。
- 测试提交：`f79edf777ede025ab6803323761efce4b2a727dc`。
- Go 1.23 Run #6263（ID `47452179717`）failure；Job `145456489369` 未返回 steps 或 logs URL。仍无可用的 CI 执行日志，且本地环境无法解析 `github.com`，因此未能运行 `gofmt`、`go test ./...`、`go vet ./...`。不能将 CI 失败归因于该测试或代码，也不能标记验收通过。
- 下一步：补充 legacy `Write` panic（部分修改后 panic）的 best-effort 当前 location 补偿测试，并对比 versioned scalar/array 的 unknown-outcome 语义；获取可诊断 CI 日志后再处理实际失败原因。

---

## 2026-12-05 — Exercise CAS failure atomicity and compensation conflict matrix

- 扩展 `internal/interpreter/host_procedure_versioned_array_test.go` 的测试 Adapter，支持注入指定 CAS 调用的普通错误；新增 `TestHostProcedureVersionedArrayCASReturnedErrorDoesNotMutateLocation`，验证普通非冲突 error 返回时本次 CAS 不改变 Host 数组值、元数据和版本 token。
- 新增 `TestHostProcedureReportsInconsistentStorageWhenArrayCompensationConflicts`：先提交版本化数组，再让后续 scalar CAS 因外部更新而冲突，随后让数组补偿 CAS 再次遇到外部版本冲突；断言 `HostArgumentWriteError.StorageMayBeInconsistent()` 为 true、只记录一个 rollback error，并保留外部数组/标量数据。
- 测试提交：`ef5ff097dc094edeabdb231e85aefbb9c879e557`。
- Go 1.23 Run #6260（ID `47451753235`）仍为 failure；Job `145455025313` 的 Jobs API 返回空 steps、无 logs URL，日志下载返回 `404 BlobNotFound`。本地尝试 `git clone` 时运行环境无法解析 `github.com`，因此无法拉取仓库运行 `gofmt`、`go test ./...` 或 `go vet ./...`。目前不能确认失败原因，也不能宣称测试通过。
- 下一步：在可执行 Go 1.23 的环境取得可诊断结果；继续补充多个 Host location 的提交顺序、panic/unknown outcome、lease release 失败组合测试。不得将失败归因于代码或 CI runner，除非取得对应证据。

---

## 2026-12-05 — Clarify versioned CAS failure semantics under concurrency

- 进一步审查测试适配器的冲突注入方式后，收紧措辞：`CompareAndWriteArray` 返回 error 必须保证**本次调用本身没有修改**值和元数据；这不排除其他并发写入者独立修改存储，解释器也不得通过补偿覆盖该并发结果。
- 更新 `internal/runtime/array_reference.go` 与 `docs/HOST_ADAPTER.md`，避免把 CAS 失败原子性误写成“整个调用期间 Host 存储绝对不变”。
- 修订提交：`bb2d237dd9be29f3be511ec51e061ec3c3682a0b`、`0ba8ecee337c7d4167b01d73ac1761a776c9de8b`。
- 最近可诊断的 Go 1.23 CI 仍不可用：Run #6253（ID `47451419313`）失败，Job `145453872019` 未返回 steps/logs URL；未取得本地 Go 测试结果。后续必须取得日志或本地 Go 1.23 执行结果，不能把 CI failure 归因于代码，也不能声称测试通过。
- 下一步：在测试中明确区分“CAS 调用失败且自身未修改”与“并发写入导致版本冲突”，继续检查多个 location 的回滚与冲突交互；同时解决 CI 诊断缺口。

---

## 2026-12-05 — Define failure-atomic contract for versioned array CAS

- 审查 `InvokePublicProcedureWithHostArguments` 的失败补偿分支后，确认解释器在 `CompareAndWriteArray` 返回任何 error 时都不会对当前 location 使用旧 token 再做回滚；只有先前已成功提交的 location 才按逆序补偿。
- 因此强化 `runtime.VersionedArrayArgumentReference` 契约：`CompareAndWriteArray` 返回任意非 nil error（不只版本冲突）都必须保证数组值和元数据均未修改；成功必须返回非空新 token。无法满足此保证的 Adapter 不得实现该可选接口。
- 在 `docs/HOST_ADAPTER.md` 增加同一失败原子性约束及其原因，明确避免旧 token 覆盖并发更新。
- 契约实现提交：`9ebe208679aa1c02999e84934b4f33c7a3b437cd`；Adapter 文档提交：`140eadee5dac8f705a9c2a94a4507b7a2c530591`。
- 最新文档提交对应 Go 1.23 Run #6253（ID `47451419313`）failure；Job `145453872019` 仍无 steps/logs URL，日志诊断能力继续不可用。未取得本地 Go 测试结果，不标记测试通过。

---

## 2026-12-05 — Isolate Host transaction identity pairing contract tests

- 新增 `internal/interpreter/host_transaction_identity_test.go`，将 Lease/versioned provider 事务身份配对规则独立成单元测试。
- 覆盖相同身份、不同身份、任一侧为空、双方为空、缺少身份能力接口，以及 typed-nil versioned reference。
- 验证成功配对时两侧 identity callback 各执行一次；缺少能力接口或 typed-nil 引用时，在调用任何 identity callback 前拒绝。
- 测试提交：`05f447546467a575745c442cb544413b90d51240`。
- 本轮未执行本地 Go 测试；等待该提交对应的 GitHub Actions 结果，不将测试代码提交视为验收通过。
- 新增测试提交 `05f447546467a575745c442cb544413b90d51240` 对应 Go 1.23 Run #6247（ID `47451047708`）仍为 failure；Job `145452618989` 的 steps/logs URL 均缺失，日志下载再次返回 `404 BlobNotFound`。当前仍无法诊断是 runner、checkout、编译还是测试失败；不宣称测试通过。

---

## 2026-12-05 — CI rerun still fails without diagnostic logs

- 针对 transaction identity single-sample 测试提交 `050cd1a66d1a6de9d3d210a1a76dfbc897f4343e` 的 Go 1.23 Run #6240（ID `47450377142`）执行了失败 job 单独重跑。
- 原 job `145450854306` 与重跑 job `145451716069` 均为 failure；Jobs API 未返回 steps 或 logs URL，日志下载返回 `404 BlobNotFound`。
- 当前无法将失败归因于代码、测试、checkout 或 runner。未取得本地 Go 工具链执行结果；不得声称 gofmt、`go test ./...`、race 或 vet 通过。
- 本轮没有修改生产代码。下一轮先取得可诊断的 CI 输出或本地 Go 1.23 验收环境，再依据真实失败阶段修复；不要盲目改动 workflow。

---

## 2026-12-05 — Sample Host transaction identities once during capability validation

- Lease 与 versioned scalar/array provider 的事务身份配对检查，改为每侧 callback 单次采样后比较，避免同一布尔表达式重复进入 Adapter。
- 新增 `TestHostArgumentTransactionIdentityValidationSamplesEachCallbackOnce`，覆盖匹配、不匹配、空身份及回调计数。
- Adapter 契约说明事务身份必须在一次调用期间稳定，解释器不以重复调用刷新身份。
- 实现提交：`57701a1170c315599e821a8b637af8cb2ff6b35a`；测试提交：`050cd1a66d1a6de9d3d210a1a76dfbc897f4343e`；契约文档提交：`2b3ec72af7e5bc9cedcbb09315ffa706c4f28fb6`；计划提交：`21b1ab9256179397396e72218a5193c9c2d14fd5`。
- 未执行本地 Go 测试；CI 待核实。
- 计划复选框统计：`733/1191 = 61.5%`，仅表示登记任务完成率。

---

## 2026-12-05 — Reject typed-nil Host ByRef references before callbacks

- Host procedure 在 identity 采样前检测 ByRef reference 的底层动态值是否为 nil；拒绝时返回 `ErrUnsupportedArgument`，不触发 identity/Lease/metadata/Read/Write 回调。
- 新增 `TestHostProcedureRejectsTypedNilByRefReferenceBeforeCallbacks` 覆盖 typed-nil Host reference。
- Adapter 文档新增 typed-nil ByRef 引用约束。
- 实现提交：`7036615965fbb9800581f2286f9a6b900ab077fa`；测试提交：`0f779126980b7b0563dd39845efffee58a13d8b5`；契约文档提交：`dd7739a84d59bbd2dbd8b1f26142eb169d3eb4d5`；计划提交：`a63adf4d6e3ba6acc83acef3b2016752a42604b4`。
- 未执行本地 Go 测试；CI 待核实。
- 计划复选框统计：`733/1191 = 61.5%`，仅表示登记任务完成率。

---

## 2026-12-05 — Sample Host ByRef identity once per invocation

- ByRef identity 现在在 Lease acquisition 前采样，每个有效 ByRef 参数只调用一次；Lease key、别名判定、数组元数据快照、staging 和版本化 wrapper 选择统一使用该快照。
- `snapshotHostArrayArgumentMetadata` 接受可选的已采样 identity map，旧内部调用方式仍兼容。
- 新增 `TestHostProcedureSamplesByRefIdentityOnceBeforeLeaseAcquisition`，使用会在第二次查询时改变身份的引用验证一次采样语义。
- 契约文档明确 Adapter 必须在一次调用期间保持 identity 稳定。
- 实现提交：`22c6dd2dd216eb6b97cc1066935b37c98bf85e2a`；数组预检提交：`d4c61503132581ac69f4afe3b28263ace7e4907a`；测试提交：`cb8e0b92be3704b0e7d22ea54f2954f46a969e37`；契约文档提交：`a891884195751c99ab96803a6eae14910f2fe0f7`；计划提交：`e6b03120a866608041714129f9775d4ec02717ec`。
- 未执行本地 Go 测试；CI 结果待核实。
- 计划复选框统计：`733/1191 = 61.5%`，仅表示登记任务完成率。

---

## 2026-12-05 — Reject typed-nil Host Lease providers before acquisition

- `acquireHostArgumentLeases` 现在检测实现了 Lease 接口但底层为 typed-nil 的 provider，避免 nil receiver panic；返回带 location key 的 `HostArgumentLeaseAcquireError`。
- 新增 `TestAcquireHostArgumentLeasesRejectsTypedNilProviderBeforeAcquiringAnyLease`，验证 provider 收集/校验先于任何 Acquire，前序合法 Lease 不会因后续 typed-nil provider 而被部分获取。
- 更新 Host Adapter 文档，明确 typed-nil Lease provider 属于协议错误。
- 实现提交：`9e3a73f3a20106e608ac3cf30e036378b2ccecb8`；测试提交：`a042e12703255dec632fb75f5d4efd10170c6954`；契约文档提交：`e4bb4ae6756a2c9f93ab650046b7a8fae5b5099c`；计划提交：`be518b1d62abe299b075c10b8dc1c5ba06e445f0`。
- 未执行本地 Go 测试；CI 需按本轮测试提交单独核实。
- 计划复选框统计：`733/1191 = 61.5%`，仅表示登记任务完成率。

---

## 2026-12-05 — Reject successful Lease acquisition without Release callback

- 新增 `TestAcquireHostArgumentLeasesRejectsNilReleaseAndCleansPriorLeases`：Adapter 返回 `nil, nil` 时拒绝该 Lease，验证此前已获取 Lease 仍被清理，cleanup error 保留在错误链中，失败 key 可诊断。
- 更新 `docs/HOST_ADAPTER.md`，明确成功获取必须返回非 nil release 函数；`nil, nil` 是协议错误。
- 测试提交：`5951f03c0b86ff3441c284e5011aa4f965af05a2`；契约文档提交：`08a28b5b27498a6d0e80fb5a7479814e1783d922`；计划提交：`604bb46406454404f7dc37ebec3faf0d0de249ca`。
- 未执行本地 Go 测试；CI 结果另行核实。
- 计划复选框统计：`730/1187 = 61.5%`，仅表示任务登记完成率。

---

## 2026-12-05 — Acquire panic with multiple prior Lease cleanup failures

- 新增 `TestHostProcedureAcquirePanicAggregatesMultiplePriorLeaseCleanupFailures`：第三个 Lease Acquire panic，前两个已获取 Lease 分别在 Release 时返回普通 error 与 panic；错误链保留原始 acquisition panic 和两种 cleanup failure。
- 验证按 LIFO 尝试释放所有已获取 Lease、held 计数归零，且获取阶段失败不发生 Host 写回。
- 测试提交：`792452206c1c76f37ef8ea5267a5483797d900bf`；开发计划提交：`5aa314dd05676d28739fef7ad3a33ad02263af58`。
- 本轮未执行本地 Go 测试；CI 结果需单独核实，不能将提交视为通过。
- DEVELOPMENT_PLAN.md 复选框统计：`727/1183 = 61.5%`，仅表示任务登记完成率。

---

## 2026-12-05 — Mixed Lease release panic and returned error

- 新增 `TestHostProcedureAggregatesReleasePanicAndReturnedError`：一个 Host Lease release 返回普通 error，另一个 release panic；验证两个故障均保留在统一错误链中。
- 验证 LIFO 清理继续执行、两个 held 计数归零，Host 写回值仍为已提交结果，`WritesCommitted=true`。
- 测试提交：`8d057814f8448606ab9867b904b0e0d586214236`；开发计划提交：`dba61503c8511fe868131d685bd619ae726d23e6`。
- 本轮未执行本地 Go 测试；等待 CI 真实执行结果，不将测试代码提交视为通过。
- DEVELOPMENT_PLAN.md 复选框统计：`725/1180 = 61.4%`，仅代表任务登记完成率。

---

## 2026-12-05 — Invocation panic with multiple Lease cleanup failures

- 新增 `TestHostProcedurePanicPreservesMultipleLeaseReleaseFailures`：Host Read panic 与两个 Lease release error 同时发生；验证原始 panic payload 仍保留，两个 cleanup sentinel 均能通过 `errors.Is` 检索，`errors.As` 可取得 `HostArgumentLeaseReleaseError`。
- 验证 Lease 按 LIFO 释放且全部归零；Read panic 发生在提交前，故不得发生 Host 写回，`WritesCommitted=false`。
- 测试提交：`d4ca7e20fc7a9d770c43f276cf9db7cbeb0994b9`；计划同步提交：`1d19210049fe1994f7d9ba8f55ae5c57b5881e44`。
- 本轮未执行本地 Go 测试；CI 运行结果必须单独核实，不将测试代码提交等同于通过。
- DEVELOPMENT_PLAN.md 复选框统计：`723/1177 = 61.4%`，仅表示计划任务登记完成率。
- 下一步：检查 invocation panic wrapper 对多个 cleanup errors 的结构化可枚举性，并继续完善 Host Adapter 错误契约与真实 Go 1.23 验收。

---

## 2026-12-05 — Multiple Lease release failures are aggregated

- 新增 `TestHostProcedureAggregatesMultipleLeaseReleaseFailures`：两个不同 Host location 的 release 都返回独立 sentinel error；验证两个原因均可由 `errors.Is` 检索，`errors.As` 可取得 `HostArgumentLeaseReleaseError`，且 `WritesCommitted=true`。
- 验证 release 仍按 LIFO 顺序全部尝试，两个 held 计数均归零，已经提交的 Host 值保持正确。
- 测试提交：`c1f555391c1898248fbd5aa24459947e726d6422`；计划同步提交：`a98d9799ee5010a9beb5167329a4aef45cac214e`。
- 本轮未在本地执行 Go 测试；必须等待本轮 CI 的真实测试输出，不能将测试代码已提交视为通过。
- 当前 DEVELOPMENT_PLAN.md 复选框统计：`721/1174 = 61.4%`；这是登记任务交付率，不代表 VBA/Office 兼容率。
- 下一步：继续覆盖 invocation panic 与多个 release failure 同时发生的错误链；随后验证 release callback panic 与 returned error 混合时的聚合和 LIFO 清理。

---

## 2026-12-05 — Non-error invocation panic payload observability

- 新增 `TestHostProcedurePreservesNonErrorInvocationPanicPayloadAndLeaseReleaseFailure`：使用 string 类型的 Host Read panic payload，并同时注入 Lease release error，验证结构化 `HostArgumentInvocationPanicError.Value` 原样保留非 error payload，`errors.Is/errors.As` 仍可检索 cleanup failure，Lease 归零且无 Host 写回。
- 该测试补齐与 error panic payload 测试的互补边界；非 error payload 不伪装为 error cause，也不丢失原始值。
- 测试提交：`3daef0207be2d432f9111b2c3688080346aae308`；计划同步提交：`d17cf4afb2e463faed0bd8df834b1cfcb247404d`。
- 本轮未在本地执行 Go 测试；CI 结果需以本轮提交对应的真实 workflow 为准。测试代码已提交不代表验收通过。
- 当前 DEVELOPMENT_PLAN.md 复选框统计：`719/1171 = 61.4%`；这是登记任务交付率，不是 VBA 或 Office 兼容率。
- 下一步：取得本轮 Go 1.23 CI 的真实 steps/logs；随后审查其他 panic wrapper 对非 error payload 的保留方式，并继续完成 P10 Host Adapter 组合故障矩阵。

---

## 2026-12-05 — Invocation panic cause preserved through Lease cleanup wrapper

- 修复 `HostArgumentInvocationPanicError.Unwrap`：与 acquisition panic wrapper 一致，改为多错误 unwrap；当 invocation 期间的原始 panic payload 是 error 时，`errors.Is` / `errors.As` 可同时遍历原始 panic cause 与 Lease cleanup failure。
- 强化 `TestHostProcedurePreservesInvocationPanicAndLeaseReleaseFailure`：Host Read panic 使用 sentinel error，并断言原始 panic cause 和 release failure 均可由 `errors.Is` 找到，原有 typed cleanup error、WritesCommitted=false、Lease 归零及无写回断言继续保留。
- 更新 `docs/HOST_ADAPTER.md`，正式记录 Lease acquisition/release 回调契约、部分获取后的 cleanup 顺序、panic 错误包装、WritesCommitted 含义，以及 Lease 仅提供同一逻辑 location 的协作式互斥，不构成跨 location 全局原子事务。
- 实现提交：`2db10c6149dcf1df142f21c2dacc208e70d44808`；测试提交：`ce18757e05af375b128ca4e39cfac210d2c723b6`；契约文档提交：`6c02e34d7c592279c32976f98873def1e1de67b9`。
- 尚未取得本轮本地 Go 测试结果。CI 前序 run 持续 failure 且 job log endpoint 返回 404 BlobNotFound；本轮不宣称测试通过。
- 下一步：检查多错误 unwrap 在所有 panic wrapper 的一致性；补充 panic payload 为非 error 值时的可观测性测试；继续排查 CI failure 是否来自 runner/log storage 基础设施。

---

## 2026-12-05 — Lease acquisition panic cause is now discoverable

- 修复 `HostArgumentLeaseAcquirePanicError.Unwrap`：由只暴露 `CleanupError` 的单错误 unwrap 改为多错误 unwrap；当原始 panic payload 是 `error` 时，同时暴露原始 panic cause 与此前 Lease 清理错误。原始非 error panic payload 仍保留在 `Value` 字段中。
- 强化 `TestHostProcedurePreservesCleanupFailureWhenLeaseAcquirePanics`：原始 panic 改为 sentinel error，并同时断言 `errors.Is(panicErr, panicValue)` 与 `errors.Is(panicErr, cleanupFailure)` 成立。
- 实现提交：`e9322bb8d10bba05ebb3efe2f9350cc4d3a7dd65`；测试提交：`624c9cb422f4bbe547e5772ffe2ae083970eb01d`。
- 该修复补齐 acquisition panic 的错误链可观察性；仍保留原有 panic 传播语义，不把 Adapter acquisition panic 静默转换为普通调用错误。
- CI 尚未取得针对本轮代码的可用执行日志；未在本地运行 Go 测试，不能标记为通过。前序 Actions job 日志接口曾返回 404 BlobNotFound，继续单独追查。
- 下一步：检查 HostArgumentLeaseAcquirePanicError 多错误 unwrap 是否在所有调用边界（尤其是外层 invocation panic 包装）都可发现；继续审查 Host Adapter 契约文档中关于 panic/cleanup 的约定。

---

## 2026-12-05 — Partial lease cleanup panic cause verification

- 强化 `TestAcquireHostArgumentLeasesAggregatesPartialCleanupPanic`：部分 Lease 的 Acquire 返回 error 和 cleanup 函数；cleanup 函数现在以 sentinel error panic。测试不仅确认之前已获取的 Lease 仍按 LIFO 释放，还通过 `errors.Is` 验证该 panic cause 穿过 `callHostLeaseRelease`、`errors.Join` 和 `HostArgumentLeaseAcquireError.CleanupError` 保持可发现。
- 代码/测试提交：`f29402012c1a0f524569a109dd3e2e017f2abfa9`。
- CI 最新可见 Run #6139（ID `47444398122`）为 failure；Jobs API 只返回单个失败 job，`steps=null`、`logs_url=null`。尝试读取 job logs 返回 404 BlobNotFound，无法确定失败原因。未取得本地 Go 测试结果，不能声称测试通过。
- 当前判断：部分 cleanup panic 的实现路径已有测试覆盖；接下来优先定位 GitHub Actions 失败是否为 runner/日志基础设施问题，避免在没有证据时改动 CI workflow；同时继续审查 acquisition panic 的原始 panic payload 与已获取 Lease cleanup failure 的组合可观察性。

---

## 2026-12-05 — Lease release panic cleanup and error-chain preservation

- 新增 `TestHostProcedureContinuesReleasingLeasesAfterReleasePanic`：两个不同 Host location 均成功获取 Lease、执行 VBA 并提交写回；后获取的 Lease 在释放时 panic，断言释放仍按 LIFO 继续处理前一个 Lease、两个 held 计数归零、写回结果保留，并返回 `HostArgumentLeaseReleaseError` 且 `WritesCommitted=true`。
- 修复 `callHostLeaseRelease`：当 Lease release 回调 panic 的 payload 本身是 error 时，使用 `%w` 保留原始 cause，使调用方可用 `errors.Is` 检查；非 error payload 仍转换为描述性错误。
- 代码提交：测试 `88d27d9fb5e61123360dcbfd635356e280642c73`；实现修复 `912c2bfe7e0e77ae7507908b715c04975353d082`；强化 errors.Is 断言 `01dfadcac9bdff3c4b963d35890ddf70eea26d69`。
- CI：最新提交对应 Run #6138（ID `47444325463`）当前 queued；前序 Run #6137/#6136 failure。尚未获得本地 Go 测试结果，不能标记验收通过。
- 后续：继续核对跨类型别名解析边界；验证 Lease acquire 返回 error 同时返回部分 cleanup 函数且 cleanup panic 时，之前已获取 Lease 是否仍严格 LIFO 释放；检查 panic cause 的 errors.Is/errors.As 可观察性。

---

## 2026-12-05 — Reject Lease providers without transaction identity capability

- 新增数组负向测试 `TestHostProcedureRejectsArrayLeaseWithoutTransactionIdentityCapability`：Lease alias 不实现 `runtime.HostArgumentTransactionIdentity`，versioned array alias 声明事务身份；调用必须以 `ErrUnsupportedArgument` 拒绝，且拒绝前不执行数组 snapshot/CAS，Lease 必须释放。
- 新增标量负向测试 `TestHostProcedureRejectsScalarLeaseWithoutTransactionIdentityCapability`：Lease alias 缺少事务身份接口，而 versioned scalar alias 声明事务身份；调用必须拒绝，versioned provider 不得读取或 CAS，Host 值保持不变，Lease 释放。
- 两个测试分别提交：数组 `a48051ad6ddcb251707d32a273317554dfc718fc`；标量 `50bc271c17ad218ee13f5df03af8adb6cc92037a`。
- CI Runs #6131/#6132 仍为 failure；Jobs API 返回 `steps=null`、`logs_url=null`，无法确认具体失败步骤。尚无本地 Go 执行结果，因此测试验收未完成。
- 下一步：跨类型 transaction identity mismatch 组合矩阵，以及多 Lease release 错误的聚合边界检查。

---

## 2026-12-05 — Mixed Array + Scalar Lease/Versioned capability composition

- 新增 `TestHostProcedureCombinesArrayAndScalarLeasesInOneTransaction`（`internal/interpreter/host_procedure_versioned_array_test.go`）：一次 VBA 调用包含数组 Lease alias + versioned array alias，以及标量 Lease alias + versioned scalar alias；每组 alias 使用独立 ByRef identity，但都声明相同的非空 Host transaction identity。
- 成功路径断言数组和标量各自完成一次快照/CAS，标量选择了预期 versioned provider，两组 Lease 均在调用结束后释放，Host 数组元素和标量值均符合 VBA 计算结果。
- 该用例验证的是跨类型、多 ByRef location 的能力组合；当前实现对每个 ByRef identity 分别校验 Lease 与 Versioned provider 的 transaction identity，不把不同 location 强制合并为一个全局事务，也不声称跨 location 原子提交。
- 测试提交：`f19bd5fed02b864d921a9e90ff546537b6b9cd4d`。
- CI Run #6128（Go 1.23）报告 failure，但 Jobs API 仍返回 `steps=null` 且无日志 URL，无法区分 gofmt、go test、vet 或 runner 故障；本轮未获得本地测试执行环境，验收仍未确认。
- 后续：为该混合用例增加 Lease/Versioned transaction identity mismatch 的跨类型矩阵；补充 Lease 缺少 identity interface 的拒绝测试；继续审查多个 location 的 lease acquire/release 顺序与失败聚合。

---

## 2026-12-05 — Mixed versioned Array + Scalar ByRef commit/compensation

- 在 `internal/interpreter/host_procedure_versioned_array_test.go` 新增 `TestHostProcedureCommitsVersionedArrayAndScalarTogether`：同一 VBA 过程同时修改 versioned array 与 versioned scalar，分别断言数组快照/CAS 和标量 CAS 成功一次，Host 值均正确提交。
- 新增 `TestHostProcedureRollsBackVersionedArrayWhenLaterScalarCASConflicts`：数组先提交，后续标量 CAS 因外部更新发生冲突；解释器必须使用数组提交后返回的新 token 执行补偿，恢复数组值和 metadata，同时保留标量外部更新。
- 这组测试覆盖混合类型、多 location 的成功提交与部分提交回滚；不代表跨 location 原子事务，也不替代并发/race 验收。
- 最新测试提交：`b08100a97f81a8a186257e55d7cb5361b4399725`（测试体与 fixture 参数名修正：`607f3032530fd886a0f471539f8d97d51852d285`；初始测试：`e3afe98fd60ae8dd0408af54fa08f7398605e535`）。
- CI Run #6123（commit `e3afe98`）以及随后 #6124（commit `b08100a`）报告 failure；Jobs API 返回 `steps=null`，日志下载返回 BlobNotFound。当前无法确认失败发生于 gofmt、go test、go vet 或 runner/日志服务阶段；本地也未能执行测试，因此不得标记验收通过。
- 下一步：为混合提交增加 Lease + 共同 transaction identity 组合测试；补充缺失 transaction identity interface 的负向覆盖；继续处理多 location 回滚失败与 lease release 错误聚合。

---

## 2026-12-05 — Scalar lease transaction identity: empty/mismatch cases

- 增加空事务身份回归 `TestHostProcedureRejectsEmptyScalarLeaseTransactionIdentity`，覆盖同一 alias identity 下 versioned provider 返回非空身份、lease provider 返回空身份的场景。
- 测试过程使用两个 ByRef 参数分别绑定两个 wrapper，确保实际进入 lease 获取和能力协商，而不是因参数个数不匹配提前返回。
- 拒绝路径断言：版本化 provider 无 Read/CAS、Host 值不变、lease 完成 acquire/release。
- 与前一提交的异事务域测试共同覆盖“身份为空”和“身份不相等”两类拒绝条件；同事务域成功路径继续由既有测试覆盖。
- 测试提交：`7253dc2c52556119d3dc81d842434bc849f08e00`（此前实现与测试提交：`d38c17a`、`67a7b06`、`73b28a7`）。
- CI Run #6118 failure；Jobs API 返回 `steps=null`，日志下载接口不可用。当前容器无法解析 GitHub 域名，无法 clone 仓库执行本地 Go 测试。验收状态仍为未确认。
- 下一步：取得可诊断 CI 输出；完成缺少 HostArgumentTransactionIdentity 能力的负向用例；随后验证标量/数组混合多 location 提交、逆序补偿与 Lease 释放错误聚合。

---

## 2026-12-05 — Scalar Lease/CAS transaction identity regression coverage

- 扩展 `orderedVersionedScalarAlias` 与 `leaseOnlyScalarAlias` 测试 wrapper，使其显式暴露事务身份。
- 修复原有跨 wrapper 能力组合成功用例：Lease 与 versioned scalar provider 使用相同的非空事务域。
- 新增异事务域拒绝用例，验证在版本化 Read/CAS 和 VBA 写回之前拒绝；Host 值保持不变，Lease 正常释放。
- 测试提交：`67a7b06328596b66987c34d7cdc04588d4d8d5b2`。
- GitHub Actions Go 1.23 Run #6112 为 failure，但 job steps 返回空数组，下载日志接口返回 BlobNotFound；无法据此判断失败属于测试、编译还是 runner/日志基础设施。当前环境无法解析 github.com，未能本地 clone 执行 Go 测试。
- 因此本轮测试已编写并触发 CI，但尚未获得可诊断的实际执行结果；不得标记验收通过。
- 下一步：恢复可诊断 CI，执行定向测试、`go test ./...`、`go test -race ./...` 与 `go vet ./...`；再覆盖缺失/空事务身份及多位置混合回滚。

---

## 2026-12-05 — Scalar versioned ByRef lease transaction identity

- 修复 `InvokePublicProcedureWithHostArguments` 的标量 ByRef 版本化写回能力协商：当同一非空 ByRef identity 的 lease provider 与 `VersionedArgumentReference` 来自不同 alias wrapper 时，必须同时实现 `HostArgumentTransactionIdentity`，并返回相同的非空 transaction identity。
- 与此前数组 `VersionedArrayArgumentReference` 的规则对齐。仅有相同 `ArgumentReferenceIdentity` 不足以证明 lease 锁与 CAS version token 属于同一事务域。
- 不满足契约时，在调用 `ReadWithVersion` 和进入 VBA 过程之前拒绝调用，避免错误锁保护错误版本域。
- 实现提交：`d38c17a32d66c759ea821eca45256fe99974ea65`。
- 本轮尚未新增对应标量 alias 回归测试，也未执行本地 gofmt、编译、定向测试、`go test ./...`、race 或 vet；该修复尚未验收。CI 需检查最新提交的实际 job steps/logs。
- 下一步：补充 lease-only 与 versioned-only 两个不同 alias wrapper 的同事务/异事务测试，断言异事务在任何 versioned Read、VBA 执行和 Host 写回前被拒绝；随后覆盖 lease release 失败与多 location 回滚的组合场景。

---

## 2026-12-05 — VersionedArray 多候选 alias provider 确定性

- 新增 TestHostProcedureVersionedArraySelectsFirstCapableAliasInArgumentOrder：两个同 identity 的数组 wrapper 都支持 VersionedArrayArgumentReference，验证参数顺序中第一个 provider 执行 snapshot 和 CAS，第二个不参与。
- 测试同时验证底层存储只发生一次原子快照、一次条件写回，且不退回 legacy Read/Write。
- 更新 HOST_ADAPTER_CONCURRENCY.md：数组 version token 只能由生成它的 provider 对应版本域解释；同一 stage 的 snapshot 与 CAS 必须由同一个 wrapper 完成。
- 测试提交：bae7b8affdb69fb91f1a7dc02f30551e6dcbae58；协议文档：d15def278ed7df1f5584cee48778b588425a071d；开发计划：7a62c65d50246a41136052ba6b9e853ea3c25da4。
- 本轮未本地执行 gofmt、编译或测试；需等待 CI 的定向与全量验收。不要将测试代码已提交视为测试通过。
- 下一步：审查数组 versioned snapshot 返回值本身的完整性（metadata、bounds、Variant array 的 bounds 是否一致），以及 provider 的 identity/capability 约束；随后补充数组 rollback 与 lease release 失败的组合场景。

---

## 2026-12-05 — Host alias 多能力 wrapper 组合

- 继续审查发现：上一轮虽然把 VersionedArray alias 候选扫描改成参数顺序，但标量 VersionedArgumentReference 分支仍保留 `range argumentIdentity` map 遍历。已补齐修复，标量和数组 provider 选择均按 supplied 参数顺序执行。
- 新增 `TestHostProcedureNegotiatesLeaseAndVersionedProviderAcrossDifferentAliases`：同一 identity 由 legacy staging wrapper、versioned snapshot/CAS wrapper、lease-only wrapper 分别提供能力；验证 lease provider 在整个调用期持有，versioned provider 只执行一次 snapshot/CAS，release 发生在 CAS 完成后。
- 更新 `docs/HOST_ADAPTER_CONCURRENCY.md`：明确相同 identity 不自动意味着共享锁、版本域或宿主事务。Adapter 必须确保 lease、snapshot、CAS 访问同一底层存储及版本域；解释器的确定性选择不能验证这一事实。
- 修复提交：`9735469f0c5d23b59e65d87be9d18dcf4683b150`；测试提交：`7415708dfd3f21cc429974e8a68b09e18e1b2d1b`；协议文档：`31c3fd34ea290179818d268a3cc199fe33aee31b`；计划：`2c64082cc2c1ef3776735c1966b9c2fdc7832e31`。
- 本轮未本地执行 Go 编译或测试；CI 需以最新提交对应 workflow 为准。代码提交和测试编写不等于验收通过。
- 下一步：为 VersionedArray 多候选 wrapper 补同等测试，并进一步验证数组 Value、metadata、version token 的原子快照契约；随后恢复可诊断 CI 日志。

---

## 2026-12-05 — Deterministic alias capability negotiation

- 发现 Host ByRef 标量/数组版本化能力协商遍历 alias identity 的 Go map，导致同一 identity 有多个可选 wrapper 时，versioned snapshot/CAS provider 可能随 map iteration 随机变化。
- 修复标量和数组候选扫描：按 supplied 参数顺序选择第一个同 identity 且支持对应 versioned interface 的 wrapper；快照与条件写回保持使用同一 wrapper。
- 新增 `TestHostProcedureSelectsFirstVersionedScalarAliasInArgumentOrder`，用 legacy staging wrapper 和两个共享底层存储的 versioned wrapper，验证按参数顺序选择第一个 versioned wrapper。
- 修正 Host procedure 注释：staging/read proxy 与 lease provider 独立协商。
- 实现提交：`7a95271da87df507eed7cfbabec25860cfe72f5f`、`4dd0141c86b0f0c808feb8843c8217db0584d461`；测试提交：`2e091c9ae3c713c2898e05b0ef92c546c07b2822`；计划提交：`69464eb06aa593c98e6978abe673c9456a15be80`。
- CI 尚未获得可诊断日志；本轮未本地执行 Go 编译或测试。任务勾选表示代码已提交，不代表运行验收通过。
- 下一步：为数组 wrapper 多候选协商增加同等确定性测试；明确 lease provider 与 versioned snapshot/CAS provider 跨 wrapper 时的 shared transaction context 契约。

---

## 2026-12-05 — Follow-up correction

- 修正多重回滚测试中的 VBA 源码字面量，改为 Go 原始多行字符串，避免把真实换行放进普通双引号字符串。
- 修正提交：`d512e9b1bde94332bc919867bb8fa5c80169dfbf`。此前测试提交：`bf4144a50c439accd9db86660eb5a3c58334e50e`。
- 修正后的提交 CI：Go 1.23 job 仍显示 failure，但 jobs API 返回 `steps=null`、`logs_url=null`，无法确认失败发生在 checkout、编译还是测试阶段。本轮没有本地 Go 执行结果。
- 后续必须先获取可用 CI 日志或本地执行结果，再把这些测试标记为验收完成；当前任务勾选仅表示测试代码已编写，不表示已运行通过。

---

## 2026-12-05 — Rollback aggregation and aliased array write-back

- 新增 `TestHostProcedureAggregatesMultipleRollbackFailures`：第三个 Host 写回失败，第二和第一 location 的补偿分别 panic；断言两个 rollback error 均保留、按逆序提交顺序排列，且其他补偿仍继续执行。
- 新增 `TestHostProcedureWritesAliasedVersionedArrayExactlyOnce`：同一数组 Host reference 作为两个 ByRef 数组参数传入，断言原子版本快照只读取一次、CAS 只提交一次。
- 为版本化数组测试 fake 增加快照读取计数。
- 测试提交：`bf4144a50c439accd9db86660eb5a3c58334e50e`；计划提交：`d9b9f06a453f3b22f56628b2d7063b265d7d5413`。
- CI 状态见本轮执行记录；本轮未执行本地 gofmt/test/race/vet。新增测试仍需 CI 或本地执行确认。
- 下一步：补足不同 wrapper（同一 storage identity）混合 legacy/versioned capability 的协商矩阵，并检查 rollback aggregation 与 errors.Join 的调用方可观测性；CI 目前没有可用日志时继续保留为未验收状态。

---

## 2026-12-05 — Multi-array partial commit compensation

- 补齐前一轮遗漏的数组回滚 panic 测试：`TestHostProcedureReportsVersionedArrayRollbackPanicAfterLaterWriteFailure`。该用例验证先提交数组、后续标量写回失败、数组 rollback CAS 已恢复值和 metadata 后 panic；断言 panic 错误链、InputIndex、StorageMayBeInconsistent 和 v0/v1 token 顺序。
- 新增 `failFirstVersionedHostArrayReference` 与 `TestHostProcedureRollsBackEarlierArrayWhenLaterArrayCASFails`：第一个数组 CAS 成功，第二个数组 CAS 按契约返回冲突；解释器使用第一个数组的新 token 回滚，恢复 bounds/metadata，第二个数组不发生写入。
- 测试提交：`3d85bab92b37a799d26ed60749436224ed2c9eb1`、`e9b641b3e47780322fced086af9555d9a864bfee`；计划提交：`401c98813c115a46b33c1d57047029546d2ca0a6`。
- 本轮明确发现此前记录中“数组 rollback panic 测试已存在”不准确：当时文件并未包含该测试；本轮已补入并通过 fetch_file 复核。
- CI 待检查；本轮未执行本地 gofmt/test/race/vet。不能宣称新增用例已编译或通过。
- 下一步：增加多个 location 回滚同时失败的错误聚合，以及数组 alias 只提交一次、多个 wrapper 共用一个 Host storage identity 时的回滚验证；持续排查 Go 1.23 CI 无 steps/logs 问题。

---

## 2026-12-05 — Versioned Array commit + later failure compensation

- 新增 `trackingVersionedHostArrayReference`，记录每次 CAS 使用的 expected token，并支持在指定 CAS 调用提交后 panic。
- 新增 `TestHostProcedureRollsBackCommittedVersionedArrayAfterLaterWriteFailure`：数组先以 v0 提交并返回 v1，后续标量写回 panic；断言数组使用 v1 恢复，原始 Value bounds 与完整 metadata（包括 Fixed、Bounds、ElementDefault）恢复，补偿成功且不误报存储不一致。
- 新增 `TestHostProcedureReportsVersionedArrayRollbackPanicAfterLaterWriteFailure`：数组回滚 CAS 在恢复值和 metadata 后 panic；断言保留 rollback panic payload，记录输入位置，标记存储可能不一致，并且只使用 v0/v1 两个有效 token，不进行旧 token 重试。
- 测试提交：`83b578304ec77c33454246c449d548a1bb688263`、`237193911e55794a30ae42c41ea46395d5c50dab`；计划提交：`37bec2ad2790d625e0e18f4008123187791358a1`。
- CI 尚待执行结果；本轮未运行本地 gofmt/test/race/vet，新增用例尚未取得编译和运行通过证据。
- 下一步：扩展为两个或多个数组/标量混合 location，验证多个回滚错误聚合、共享 alias 的一次性写回，以及 lease 生命周期覆盖整个补偿流程。

---

## 2026-12-05 — Versioned Array CAS panic regression

- 新增 `panicVersionedHostArrayReference` 与 `TestHostProcedureMarksVersionedArrayWritePanicAsUncertain`。
- 测试模拟 `CompareAndWriteArray` 已更新数组 Value、metadata 和版本后发生 panic；断言解释器将其包装为 `HostArgumentAdapterPanicError`，错误链保留 panic error payload，并通过 `HostArgumentWriteError.RollbackErrors` 标记提交结果未知。
- 验证数组只读取一次、CAS 只调用一次、版本只推进一次；禁止使用旧 token 猜测性重试。
- 测试提交：`44f13513387f9af97656f3fb661063110617096e`；计划提交：`80fbf7cb7dc6a7a2bd2fdbb904105c7d92f86834`。
- CI 结果待查询；此前 Go 1.23 runner jobs 仍曾出现 completed/failure 但无 steps/logs 的异常，不能把代码提交视为测试通过。
- 本轮未运行本地 gofmt/test/race/vet；需在有真实 runner logs 后核验接口签名、编译和用例运行。
- 下一步：增加前序数组 CAS 成功后，后续 location 失败时用最新 token 回滚原始数组值及完整 metadata；之后补数组 rollback panic 与多 location 混合事务矩阵。

---

## 2026-12-05 — Host rollback panic 隔离与多 location 清理继续性

- 新增 `TestHostProcedureReportsRollbackWritePanic`：验证初始 legacy Write panic 与补偿 Write panic 同时发生时，主错误、rollback error、panic error payload 错误链均保留，并将存储状态标记为可能不一致。
- 新增 `TestHostProcedureContinuesRollbackAfterOneLocationPanics`：构造两个 Host location，第二个 location 写回 panic，第一个 location 回滚 panic；验证逆序回滚继续执行，第二个 location 仍恢复到原值，不因前一项 rollback panic 提前退出。
- 测试提交：`792e661e6f10a3a7acd867ea099e19c5772fd471`、`2889dc527b6e1848778f594d9584debc3dd0a3bc`；计划提交：`cc968ab55d6d81ebea73f077aceb011f38722360`。
- CI Run `47428155143` 为 failure；Jobs API 返回 `steps=null`、`logs_url=null`，仍无可诊断执行日志。未取得 Go 编译、定向测试或全量测试通过证据。
- 本轮未运行本地 gofmt/test/race/vet；新增测试尚待真实执行验收。
- 任务统计沿用当前计划文件机械复选框统计；不得将任务完成率表述为 VBA 兼容率。
- 下一步：补齐 VersionedArray CompareAndWriteArray panic 与 rollback panic 的 Value + metadata 一致性覆盖，再进入跨 location 混合 CAS/legacy 写回失败矩阵；持续排查 CI runner/logs 失效。

---

## 2026-12-05 — Host Adapter 写回阶段 panic 补偿

- 发现 Host Adapter 在事务写回阶段直接 panic 时，旧流程只会释放 invocation lease，未进入普通 Write error 的补偿路径；这会让已部分变更的 Host location 留在未知状态。
- 新增 `HostArgumentAdapterPanicError` 与 `callHostAdapterWrite`，覆盖 legacy Write、Versioned CompareAndWrite、VersionedArray CompareAndWriteArray，以及各自的 rollback 调用。
- legacy Write panic：纳入当前 location 的 best-effort 原值补偿；补偿若再次 panic，记录结构化 rollback error，继续处理其余 rollback。
- Versioned CAS panic：提交结果未知，禁止使用旧 version token 盲目 CAS 回滚；以 `HostArgumentRollbackError` 标记该 location 可能不一致。普通 CAS 返回错误仍遵守接口保证的“不修改 Host”语义。
- `HostArgumentAdapterPanicError.Unwrap` 暴露 panic payload 本身若为 error 时的错误链。
- 新增两项回归：legacy Write 修改后 panic 并成功恢复；versioned CAS 模拟提交后 panic，验证不执行旧 token 重试且明确报告存储不一致。
- 提交：`8777670e0b70fc833034ebfeac740919017d6b58`（实现）、`543bede6e17475cd3f3d7ba824c9c481db3be7b6`（测试）、`75c5566d042ebf4cff665da1f0e96d58ff6f70f8`（错误链）、`70df418768a6406cc180e5ae929eb5a1b81c5e0c`（计划）。
- CI Run `47427801035` 为 failure；Jobs API 仍返回 `steps=null`、`logs_url=null`，未取得可诊断执行日志。尚未获得编译/测试通过证据，本轮不得标记验收通过。
- 当前计划复选框统计：`652/1081 = 60.3%`；这是任务登记交付率，不是 VBA/Office 兼容率。
- 下一步：覆盖多个 location 中前序 CAS 已提交、后序 legacy Write panic 的组合补偿；补齐数组 CAS panic 和 rollback panic 专项回归；修复/恢复 CI runner 后完成 gofmt、全量测试、race 与 vet。

---

## 2026-12-05 — Host invocation panic 与 lease cleanup 双重错误保留

- 在 Host ByRef 调用入口补齐 panic 清理语义：若 Host 调用阶段发生 panic，且 lease release callback 同时失败，解释器现在 panic 一个 `HostArgumentInvocationPanicError`，通过 `Value` 保留原始 panic payload，通过 `CleanupError` 保留结构化 `HostArgumentLeaseReleaseError`。
- 若 lease cleanup 成功，仍按原行为传播原始 panic，不改变既有 recover 调用方的正常路径。
- 新增真实 Host procedure 回归：Host Read panic + lease release failure；验证原始 panic payload、errors.Is/errors.As、lease 计数归零、无 Host 写回、`WritesCommitted=false`。
- 实现提交：`9922971a650403ee8c8dd12119616dda0d5bf38c`；测试提交：`20e07b4eb0c51dd59503b5065fe9afa81c44ddc9`；计划同步：`58f3556c9d287ecb59a2d5a963af05bbfe9ce772`。
- 同时修正两处 Host alias lease 注释：首 wrapper 继续负责 staging/Read/Write；lease provider 独立协商，同 identity 的后续 wrapper 可以提供 lease。相关提交：`adc0f42768925f64d92e23c413afaae8a122c7f3`、`45d762ba26a5ee3d652da00349ee9c8eaa2b9ad7`。
- CI：实现、测试、计划提交对应 Runs `47427199956`、`47427218508`、`47427240035` 均显示 failure；Jobs API 返回 `steps=null`、`logs_url=null`，无法取得执行日志。该状态不能证明 Go 编译/测试失败，也不能证明通过。本轮未运行本地 gofmt/test/race/vet，功能待真实执行验收。
- 当前计划任务统计：`647/1075 = 60.2%`（按 DEVELOPMENT_PLAN.md 中 Markdown 复选框机械统计；表示登记任务交付率，不是 VBA/Office 兼容率）。
- 下一步：扩展 Host Write/CAS panic、多个 lease release failure 与 callback re-entry；同时优先恢复 Go 1.23 CI runner 的真实执行和日志。

---

## 2026-12-05 — Host alias lease capability 契约说明修正

- 修正 `host_argument_lease.go` 与 `host_procedure.go` 中两处过时注释：同一 identity 的第一个 wrapper 仍是 staging/Read/Write 代理，但 lease provider 会独立协商，允许后续 alias wrapper 提供 lease 能力。
- 该区分与现有 `TestAcquireHostArgumentLeaseUsesLeaseCapableAliasWrapper` 及 Host alias lease 集成测试一致；本次仅修正文档性注释，没有改变运行时行为。
- 提交：`adc0f42768925f64d92e23c413afaae8a122c7f3`、`45d762ba26a5ee3d652da00349ee9c8eaa2b9ad7`。
- 未执行本地 gofmt/test/race/vet；本次提交尚未取得可诊断 CI 执行结果，不得标记验收通过。
- 计划登记完成率沿用最近记录 645/1071（60.2%）；本轮未改变任务复选框，且该比例仅表示登记任务交付率，不代表 VBA 兼容率。
- 下一步：继续覆盖 Host invocation 执行期间 panic、回调重入与多 location 部分提交；随后优先恢复 Go 1.23 CI runner 的可诊断执行证据。
 
---

## 2026-12-05 — Preserve cleanup errors when Host lease acquisition panics

- Added `HostArgumentLeaseAcquirePanicError{Key, Value, CleanupError}`.
- If a later Adapter `AcquireArgumentLease` panics, previously acquired leases are still released in reverse order; cleanup errors are now attached instead of discarded.
- Regression test: first lease acquired, second acquisition panics, first release fails. Asserts original panic value in `Value`, location key, discoverable cleanup error, reverse cleanup event order, zero Host writes, and no held leases.
- Commits: production `b695817ab1e9d138d94149c50a2b1eb65c51a59e`; test `4f4d80de3ef39b0b8d5189c30b006f21ff981230`.
- Compatibility note: recovered panic dynamic type is now the wrapper; original panic value is preserved in `Value`. Callers that compare recovered panic values directly must adapt.
- Not verified locally with gofmt/test/race/vet. Latest Actions Run #5917 failed but job steps/logs are unavailable; CI remains non-diagnostic.
- Current task bookkeeping: 645/1071 (60.2%), not a VBA compatibility metric.
- Next: decide whether wrapping Adapter panics is an acceptable public contract; consider an opt-in panic observer or structured invocation panic boundary if preserving exact recovered values is required.

---

## 2026-12-05 — Host Lease acquisition cleanup classification

- Added `HostArgumentLeaseAcquireError{Key, Cause, CleanupError}` in `host_argument_lease.go`.
- Acquisition failure now preserves both the failed location's cause and failures while releasing previously acquired leases through `Unwrap() []error`.
- Extended the partial-acquisition cleanup test: first lease acquisition succeeds but its release fails; second location acquisition fails. Both causes remain discoverable with `errors.Is`, and the typed acquisition error is available with `errors.As`.
- Commits: production `413b012342566984810706711eacd64dd5df999c`; test `440a1c444d6d9dbe98986ed972cb7e5414257ba7`.
- Not locally verified with gofmt/test/race/vet. CI remains non-diagnostic.
- Remaining edge: panic during a later Acquire currently triggers best-effort release then re-panics; cleanup failures are not attached to the panic. Decide whether a panic wrapper is desirable without violating panic semantics.
- Task completion rate 642/1067 (60.2%), task bookkeeping only.

---

## 2026-12-05 — Host write/rollback/lease-release error aggregation

- Added `TestHostProcedureAggregatesWriteRollbackAndLeaseReleaseFailures`.
- Scenario: two independent Host locations; first write commits; second write fails; both compensating writes fail; both lease release callbacks also fail.
- Assertions preserve both typed errors (`HostArgumentWriteError`, `HostArgumentLeaseReleaseError`) in the same joined error tree, and preserve all five underlying causes for `errors.Is`.
- Confirms `WritesCommitted=false` for a partial/failed transaction and both release callbacks are attempted.
- Test commit: `368b6165d1ec8691c0818d35921215787356df21`.
- Not verified by local gofmt/test/race/vet. Latest Actions Run #5905 failed without accessible job steps/logs; do not infer a source failure or a pass.
- Next: specify Adapter-level recovery/quarantine/retry semantics after a release callback reports an error; inspect whether acquisition cleanup failures need a dedicated typed error.
- Task completion rate 640/1064 (60.2%), task bookkeeping only.

---

## 2026-12-05 — Host ByRef lease release failure classification

- 新增 `HostArgumentLeaseReleaseError{Cause, WritesCommitted}`。调用方可用 `errors.As` 识别清理错误、用 `errors.Is` 匹配底层 Adapter 错误。
- `WritesCommitted=true` 表示所有 staged Host ByRef 写回已完成，之后 release 失败；false 表示 VBA 执行/写回尚未成功完成。该标志不代表 release 失败时资源仍然锁定：lease release callback 是否真正释放由 Adapter 契约决定，当前错误只报告 callback 返回错误。
- 新增提交后 release failure 和 VBA 除零失败后 release failure 两条测试。
- 提交：生产 `cf09586`；测试 `9000ffe`、`08fb1e4`。
- 尚未执行 gofmt、定向测试、全量测试、race 或 vet。Actions Run #5897–#5899 仍 failure 且 logs/steps 不可见；不能将其归因为源码。
- 后续：增加多 location 部分提交失败 + rollback + release error 的聚合测试；评估 Adapter 是否需要可恢复 lease / quarantining 协议；优先恢复可诊断 CI。
- 任务登记完成率 636/1059（60.1%），不是语言兼容率。

---

## 2026-12-05 — Versioned array test formatting follow-up

- 整理 `host_procedure_versioned_array_test.go` 新增回归测试代码，统一 import 顺序、fixture 字段对齐与新测试函数格式。提交 `d06a1f3`、`ab68ab2`。
- 最新测试点包括：rollback CAS conflict、empty rollback token、多维 Preserve、Enum/UDT identity、不一致原子快照拒绝。
- 仍需在可用环境实际运行 `gofmt -l .`、定向测试和完整 CI。GitHub Actions logs API 返回 BlobNotFound，当前失败原因不可诊断；本地 clone 因 DNS 失败。

---

## 2026-12-05 — Atomic Host Array Snapshot Validation

- 新增版本化 Host 数组原子快照一致性回归：即使 preflight metadata 与 atomic snapshot metadata 相同，只要 metadata Bounds 不匹配数组 Value 的真实 Bounds，也必须拒绝调用 VBA procedure；不触发 CAS、不写回后续参数、不走 legacy Read/Write。
- 相关提交：`ac3b6f4`、`8390aff`。
- CI Run #5889/#5890 对应提交均显示 failure，但 GitHub jobs API 没有 steps/logs；job logs endpoint 返回 BlobNotFound，无法诊断失败原因。
- CI workflow 当前包含 gofmt、`go test ./...`、`go vet ./...`。不要因为 run conclusion=failure 就断言源码测试失败；也不能称为通过。
- 本地尝试浅克隆失败：当前执行环境无法解析 github.com。因此本轮未执行 gofmt/test/vet。
- 下一轮优先恢复 CI 日志可见性或取得本地仓库副本，随后先运行 gofmt 与新增定向测试，再跑全量/race/vet。

---

## 2026-12-05 — Host Array CAS Regression Matrix 扩展

- 版本化 Host 数组 CAS 已接入 Interpreter Host procedure。核心路径：lease → metadata preflight → 原子 value+metadata+version snapshot → VBA staging → 单次 value+metadata CAS → 失败时逆序 CAS 补偿。
- 新增 `host_procedure_versioned_array_test.go` 覆盖：
  - 一维 `ReDim Preserve` 的原子快照与 CAS；
  - 提交时版本冲突保留 Host 外部修改；
  - 后续标量写回失败时，用数组 commit 返回的新 token 补偿；
  - 空初始 token、空 commit token、空 rollback token；
  - rollback CAS 冲突时保留外部并发更新并报告 storage uncertainty；
  - 相同 identity 的 legacy/versioned alias wrappers 能力协商；
  - 多维 `ReDim Preserve` 的完整 Bounds 提交；
  - Enum / UDT 数组声明身份在版本化路径的保留。
- 既有 `host_procedure_repeated_redim_test.go`、`host_procedure_transaction_test.go` 等 legacy lifecycle 测试覆盖非版本化 Adapter 的 Read/Write 与补偿回退。
- 最新测试提交：`1b37d91`、`d040c74`、`1fe668b`。计划同步：`3beea8a`。
- CI Run #5885 对最新测试提交排队；Run #5883/#5884 失败。GitHub Actions jobs endpoint 返回 `steps=null`、`logs_url=null`，日志下载返回 BlobNotFound；无法从中得出测试失败的源码原因，也不能判定通过。
- 本地 Go 1.23.2 可用，但网络 DNS 无法解析 github.com，浅克隆失败；本轮未执行任何本地 Go 测试、gofmt、race 或 vet。
- 下一轮：先确认 #5885 及后续 CI 是否恢复可诊断步骤；一旦可运行，先 gofmt，再跑定向测试、`go test ./...`、`go test -race ./...`、`go vet ./...`。如 CI 仍无 logs，优先修复 workflow/runner 可观测性，不要把红灯猜成源码问题。
- 当前开发计划登记进度 634/1055（60.1%），不是 VBA 兼容率。

---

## 2026-12-05 — Host Array CAS Interpreter 集成已提交

- 已将 Runtime `VersionedArrayArgumentReference` 接入 `InvokePublicProcedureWithHostArguments`。
- 代码路径：先获取 Host lease；对每个数组参数做声明/alias metadata preflight；staging 时仅对相同非空 ByRef identity 的 wrappers 协商版本化数组 Adapter；使用其原子 `ReadArrayWithMetadataAndVersion` 取得 value+metadata+token，并要求 metadata 与 preflight snapshot 一致。
- Host stage 保存 `originalArrayMetadata`、`arrayMetadata`、`arrayVersion`；VBA 仅修改 stage。CAS commit 用最终 Variant Bounds 更新 metadata，并通过 `CompareAndWriteArray` 同时写 value+metadata。
- 多 location 失败时逆序回滚；数组 rollback 使用成功 commit 返回的最新 token。CAS conflict 不覆盖外部更新；空 initial token 在调用前拒绝；空 commit/rollback token 标记 storage uncertainty。
- 版本化 Adapter 可由后出现的 alias wrapper 提供，第一 wrapper 可作为 legacy view；candidate identity 使用前置 preflight 捕获值，避免重复调用可能不稳定的 identity 方法。
- 新测试：`internal/interpreter/host_procedure_versioned_array_test.go` 覆盖成功 ReDim Preserve、冲突保护、后续 scalar commit 失败时数组 CAS rollback、空初始/提交 token、跨 alias wrapper 能力协商。
- 重要提交：`ebcbec1`（Interpreter 集成初版）、`704f071`（统一分支修正）、`c47b0a3`（identity preflight 修正）、`d9bf5d2` / `04aaff6` / `22a52ef`（测试）。文档状态更新 `cf64534`。
- 最新 CI Run #5879（47422457527）Failure，Job 145354... 无 steps/logs_url；#5872–#5878 同样无可诊断步骤。不能将 failure 归因为 Go 测试失败，也不能宣称通过；本地没有 Go 工具链结果。
- 下一轮优先处理：获取可诊断 CI 执行证据；验证编译与已有测试；补充 versioned Enum/UDT、多维数组、ReDim Preserve 多轮、rollback CAS conflict、empty rollback token、legacy fallback 及 race tests。不要再重复增加未验证的接口声明。
- 计划登记进度 633/1055（60.0%），非 VBA 兼容率。

---

## 2026-12-05 — Versioned Host Array Runtime 契约已落地

- 新增 Runtime 可选接口于 `internal/runtime/array_reference.go`：`VersionedArrayArgumentReference`。
- 方法：`ReadArrayWithMetadataAndVersion() (value, metadata, version, err)` 原子返回同版本快照；`CompareAndWriteArray(expectedVersion, value, metadata) (newVersion, err)` 原子条件替换数组值与完整 metadata。
- 新增 sentinel：`ErrHostArrayVersionConflict`、`ErrHostArrayVersionTokenInvalid`。既有 `ArrayArgumentReference` 不变。
- 新增 `internal/runtime/array_reference_versioned_test.go`，覆盖 contract fake 的 defensive metadata snapshot、CAS 成功、stale token 不修改 metadata。
- 提交：runtime `35a081b8155cd978b4fbe4ac02856acfd0702aaf`；测试 `54376df00a524c4da27ac8b1a15ae3087a15b407`；计划 `0f76693f98ee9457230f233a69ed861aee1e37c7`。状态记录另有后续提交。
- CI：检查测试 SHA 时 workflow_runs 与 combined status 均为空；本地无 Go 工具链执行证据。测试未验收。
- 立即下一步：在 `internal/interpreter/host_procedure.go` 中对同 identity alias 协商 `VersionedArrayArgumentReference`；数组 snapshot 改为 value+metadata+token；在 hostStage 保存 original metadata/current metadata/version；成功时 CAS 写回，失败时用最新 token 逆序补偿；保持 legacy fallback。
- 之后补齐真实 interpreter 测试：初始 token 为空、快照后外部修改冲突、ReDim Preserve 更新 metadata、后续 location 失败回滚、rollback 冲突、空 post-write/rollback token、Enum/UDT identity、alias wrapper 与 legacy Adapter。
- 当前计划任务完成率 629/1055（59.6%）；该比例仅代表登记任务交付率。

---

## 2026-12-05 — Host Array versioned snapshot 下一轮交接

- 本轮新增设计文档 `docs/HOST_ARRAY_VERSIONING.md`，README 已加入入口，开发计划新增 P10-HOST-ARRAY-VERSIONED-SNAPSHOT 8 项验收任务。
- 目标接口方向：`VersionedArrayArgumentReference` 原子返回 value + full metadata + version，并以 CompareAndWriteArray 原子替换 value + metadata。
- 必须保留现有 `ArrayArgumentReference` 兼容路径；只在相同非空 ArgumentReferenceIdentity 的 alias 集合内协商版本能力；lease 在 metadata/value snapshot 前取得并覆盖执行/提交/补偿。
- 关键实现约束：所有 alias 声明在执行 VBA 前逐项校验；同一数组 location 只快照/提交一次；ReDim Preserve/Erase 只操作 staging；CAS conflict 不覆盖外部值；补偿使用最新成功 token；空 token 和补偿冲突必须进入 rollback uncertainty。
- 最新已知代码头提交：`a747e77fe2a4e9c96ff849601f3066312c81e5ab`。Run #5860（47421311052）失败，但 Job 145350263348 的 steps/logs_url 均为空，无可诊断 Go 执行证据；没有本地 Go 工具链结果。不得标记 CI 通过或将无日志 failure 归因为源码错误。
- 下一轮实施顺序：先读 `internal/runtime/members.go` 中现有 scalar version contract、`internal/interpreter/host_procedure.go` 中 scalar staging/rollback；定位 `ArrayArgumentReference` 与 metadata validation 的定义；实现 Runtime contract + fake tests；然后集成 Interpreter snapshot/commit/rollback。
- 开发计划登记进度更新为 627/1055（59.4%），仅代表登记任务交付率。当前版本化数组仍未实现。

---

## 2026-12-05 — ReDim Preserve + typed Host alias + later argument rollback

- 提交 `48673a48071f04b17c7e1d258c6dfcd8a21531d6` 新增 `TestHostProcedureTypedArrayAliasReDimPreserveRollsBackAfterLaterFailure`，Enum/UDT 各一组。
- 每组 procedure 有两个强类型 ByRef 数组参数（不同 wrapper、同一 Host storage）和第三个标量 ByRef 参数。通过第二数组别名执行 `ReDim Preserve` 并写入扩展位置，再修改标量；标量 Host 写入故障触发事务回滚。
- 验证数组 Host Read=1、Write=2（提交一次、补偿一次）；第二 wrapper 不重复读写；数组 Bounds、原元素、ElementDefault、ElementTypeIdentity、Enum/UDT identity 和标量原值恢复。
- 此前 `1bd3348` 已覆盖不含 ReDim 的 Enum/UDT alias 后续标量失败回滚。
- `48673a4` 查询时尚无关联 push workflow run；Run #5766 对前一提交仍失败且无 steps/logs。未本地运行 Go 工具链，所有新增测试必须标记为待 CI 验收。
- 下一步：关注 CI 日志可用性；补充 Host 数组本身部分写入后失败、再回滚的 typed alias Preserve 测试，检查主写入错误与回滚错误聚合。

## 2026-12-05 — Enum/UDT Host 数组别名后续参数失败回滚

- 提交 `1bd33488a465f61e4e7607f08ce0f1143dd0b1bd` 新增 `TestHostProcedureTypedArrayAliasRollsBackOnceAfterLaterScalarFailure`。
- Enum/UDT 各自建立真实 VBA procedure，两个强类型 ByRef 数组参数经不同 wrapper 共享同一 Host storage；过程通过第二参数修改数组元素，再修改第三个标量 ByRef 参数。
- 标量 Host 写入故障触发整体回滚。断言数组物理 Read=1、Write=2；第一个 wrapper 完成唯一一次提交和一次补偿，第二个 wrapper 不重复读写；metadata 只采样一次。
- 回滚检查覆盖数组全部元素值、Enum/UDT identity、Bounds、ElementDefault、ElementTypeIdentity，以及标量原值。
- CI Run #5766 / Job #145327191857 显示 failure，但无 steps/logs；Run #5762 的重跑同样无步骤日志。不要推断为代码失败，也不能声称测试通过；本地未运行 Go 工具链。
- 下一步：在可用 CI 日志恢复后诊断流水线；继续扩展 ReDim Preserve + 多别名 + 后续参数失败的组合事务，确保数组 Bounds 和类型元数据随数据一同恢复。

## 2026-12-05 — Enum/UDT Host 数组别名后续参数失败回滚

- 提交 `1bd33488a465f61e4e7607f08ce0f1143dd0b1bd` 新增 `TestHostProcedureTypedArrayAliasRollsBackOnceAfterLaterScalarFailure`。
- Enum/UDT 各自建立真实 VBA procedure，两个强类型 ByRef 数组参数经不同 wrapper 共享同一 Host storage；过程通过第二参数修改数组元素，再修改第三个标量 ByRef 参数。
- 标量 Host 写入故障触发整体回滚。断言数组物理 Read=1、Write=2；第一个 wrapper 完成唯一一次提交和一次补偿，第二个 wrapper 不重复读写；metadata 只采样一次。
- 回滚检查覆盖数组全部元素值、Enum/UDT identity、Bounds、ElementDefault、ElementTypeIdentity，以及标量原值。
- 查询提交 SHA 时尚无 push workflow run；未本地运行 Go 工具链。下一步先检查 CI，再扩展 ReDim Preserve + alias + 后续参数失败的组合事务测试。

## 2026-12-05 — 真实 Host procedure Enum/UDT 数组别名调用

- `bfbea30` 新增 `TestHostProcedureTypedArrayAliasesInvokeAndWriteBackOnce`：Enum 与 UDT 两种子用例。两个不同 Host wrapper 共享相同 ByRef / Array storage identity，传入两个同类型 ByRef 数组参数。过程体经第二个参数修改元素，断言共享值可见、物理 storage 只 Read/Write 一次、metadata 只采样一次。
- 同一提交新增 `TestHostProcedureRejectsVariantAndTypedArrayAliasesBeforeRead`：Variant 与强类型 Enum/UDT 数组混合别名，真实入口必须在 Host Read/Write 前拒绝。
- CI Run #5762 / Job #145325729826 显示 failure，但没有 steps 和日志；已请求一次 rerun。之前 Run #5758 rerun 后仍是无日志 failure。未本地运行 Go 工具链，必须保留待验收状态。
- 下一步：检查 Run #5762 重跑；继续补充同一 Enum/UDT alias 在后续其他参数写回失败时的回滚，特别是验证同一 storage 只补偿写回一次、值和完整 metadata 均恢复。

## 2026-12-05 — Host 数组共享 Public UDT 与别名顺序覆盖

- `5fbb313` 增加 `TestSnapshotHostArrayMetadataCacheAcceptsSharedPublicUDTAlias`，验证同一 Public UDT 声明在两个共享 Host wrapper 之间可复用 metadata。
- `302b192` 增加/修正 `TestSnapshotHostArrayMetadataValidatesTypedDeclarationBeforeVariantAlias`：Enum 与 UDT 均覆盖 typed-first / Variant-second 顺序。注意该提交修正了测试先解析类型身份、后 RegisterModule 的顺序问题，类型身份现于模块注册后取得。
- 两个测试均断言 metadata 仅采样一次，Host Read/Write 为零。
- 最终提交：`302b192c681b6636e7ccd69c2ee283c2e746911b`。查询时未发现关联 push workflow run；没有本地 Go 测试环境验收，不要声称测试通过。
- 下一步：补充真实 `InvokePublicProcedureWithHostArguments` 多参数同一 Host reference 的正向/反向顺序调用测试，再核查 Host call staging 的 alias write-back 是否只写一次。


## 2026-12-05 — Host 数组别名共享身份缓存防绕过

- 提交 `350b7e2` 新增三个测试：
  - `TestSnapshotHostArrayMetadataCacheCannotHideForeignProjectEnumAlias`
  - `TestSnapshotHostArrayMetadataCacheCannotHideForeignProjectUDTAlias`
  - `TestSnapshotHostArrayMetadataCacheAcceptsSharedPublicEnumAlias`
- 负向用例用两个不同 Project context 生成同名 Enum/UDT 声明身份，再让两个 Host wrapper 声明相同 ArrayStorageIdentity 与 ByRef identity。第一个 Variant alias 缓存 metadata 后，第二个强类型参数仍必须执行自己的 declaration identity 校验。
- 正向用例确认相同 Public Enum declaration 可共享 snapshot。
- 所有用例检查 metadata 只采样一次、Host Read/Write 均为零。
- CI Run #5753 当前 queued；未完成前不报告通过。尚未在本地执行 gofmt/go test/go vet。
- 下一步：补共享 Public UDT 正向对照，并从真实 Host procedure invocation 验证两个参数 alias 的整体行为。


## 2026-12-05 — Host Enum/UDT 跨 Project 数组身份预检

- 新增两个真实入口测试：`TestInvokeHostProcedureRejectsForeignProjectEnumArrayBeforeRead`、`TestInvokeHostProcedureRejectsForeignProjectUDTArrayBeforeRead`。
- 两个测试均通过 `InvokePublicProcedureWithHostArguments` 调用强类型 ByRef 数组参数，提供来自另一 Project 的同名 Enum/UDT metadata。
- 预期行为：拒绝发生于 Host metadata preflight；ArrayMetadata 采样一次，Host Read/Write 均为零。
- 提交：`aa421ac`。查询时尚未出现 push workflow run；未本地运行 Go 工具链。
- 下一步：补充别名共享存储的异声明冲突与合法公共声明正向对照，确认共享 metadata cache 不会掩盖 Project 声明差异。


## 2026-12-05 — Host Enum 数组 ReDim Preserve 声明身份

- 新增 `TestHostProcedureReDimPreserveRetainsEnumElementDeclarationIdentity`，位于 `internal/interpreter/host_procedure_repeated_redim_test.go`。
- 通过模块中真实 Enum 声明变量取得名称和 identity，构造 Host ByRef Enum 数组，执行 `ReDim Preserve values(-1 To 2)` 并写入新元素。
- 验证所有元素（原元素、新增默认元素、新写入元素）保持同一 Enum declaration identity；验证 ElementDefault、ElementTypeIdentity、Bounds 同步和 Host Read/Write 各一次。
- 提交：`26ff8b7`。查询时尚未出现对应 push workflow run；未本地执行 Go 工具链。
- 下一步：覆盖跨 Project 同名 Enum/UDT 作为 Host 参数时的声明身份预检拒绝，确保在读取 Host 存储之前拒绝，且不发生写回。


## 2026-12-05 — Host UDT 数组 ReDim Preserve 声明身份

- 新增 `TestHostProcedureReDimPreserveRetainsUDTElementDeclarationIdentity`，位于 `internal/interpreter/host_procedure_repeated_redim_test.go`。
- 使用真实 Host ByRef 调用，对 UDT `Record` 动态数组执行 `ReDim Preserve values(-1 To 2)`，并写入新元素的字段。
- 检查原元素字段值保留、新元素字段默认值正确、所有元素 UDT identity 与声明一致；Host 元数据 ElementDefault、ElementTypeIdentity、Bounds 同步，物理 Read/Write 各一次。
- 提交：`1c65068`。Actions Run #5741（47412491526）当前 queued，尚无测试结果；未本地运行 Go 工具链。
- 下一步：以同一真实 Host 调用路径补充 Enum 数组 Preserve，再覆盖跨 Project 同名 UDT 的预检拒绝与无写回保证。


## 2026-12-05 — Host 三维数组 ReDim Preserve 与非零下界

- 新增 `TestHostProcedureThreeDimensionalReDimPreserveKeepsNonZeroLowerBounds`，文件 `internal/interpreter/host_procedure_repeated_redim_test.go`。
- 通过真实 Host ByRef 调用，将三维动态数组 Bounds 从 `-1 To 0, 2 To 3, -2 To 0` 扩展到 `-1 To 0, 2 To 3, -2 To 1`。
- 验证前两维和所有下界不变、原元素保留、新位置可写、Host metadata Bounds 同步，Host 只 Read/Write 各一次。
- 提交：`99d6806`。查询时尚未观察到 push workflow run；未运行本地 Go 工具链，不宣称测试通过。
- 下一步：补充三维非最后维度拒绝与 rank 不匹配边界，再进入 Enum/UDT 元素声明身份的 Preserve 覆盖。


## 2026-12-05 — Host 多维数组 ReDim Preserve

- 新增测试位于 `internal/interpreter/host_procedure_repeated_redim_test.go`：
  - `TestHostProcedureMultiDimensionalReDimPreserveChangesOnlyLastDimension`
  - `TestHostProcedureMultiDimensionalReDimPreserveRejectsNonFinalDimensionChange`
- 成功路径：二维 Host ByRef Long 数组从 `0 To 1, 1 To 2` 扩展为 `0 To 1, 1 To 4`；验证原元素、新元素、Bounds/metadata 一致以及一次 Read/Write。
- 拒绝路径：尝试把第一维从 `0 To 1` 改为 `0 To 2`；要求报错且 Host 不发生 Write，原始 Bounds、metadata、元素保持不变。
- 提交：`e599041`。
- Actions Run #5733（47411887020）Job 无 steps、无 logs_url，已请求重跑；未获得可诊断 Go 1.23 结果，不宣称测试通过。
- 下一步：验证多维 ReDim Preserve 对数组 rank、固定数组声明、元素 Enum/UDT 身份的交互；同时持续处理 runner 初始化无日志故障。


## 2026-12-05 — 连续 ReDim 后的跨参数失败补偿

- 新增 `TestHostProcedureRepeatedReDimPreserveRollsBackAfterLaterArgumentWriteFailure`，文件：`internal/interpreter/host_procedure_repeated_redim_test.go`。
- 过程先对同一 Host 数组连续两次 ReDim Preserve 并写入新元素，再修改第二个标量 ByRef 参数；注入第二参数 Host Write 失败。
- 断言数组只有一次 Read、两次 Write（最终提交 + 补偿）；原始数组值、Bounds、ElementDefault、ElementTypeIdentity 全部恢复；错误 InputIndex=2；无 rollback errors，存储一致。
- 提交：`8a9c267`。当前尚未观察到 push workflow run，未执行本地 Go 工具链。
- 下一步：优先修复/诊断 Actions 无 steps、无 logs_url 的 Job 初始化问题；取得可诊断 CI 后运行定向测试、全量测试和 vet，再继续扩展 Enum/UDT/Object 数组元数据的 ReDim Preserve 组合。


## 2026-12-05 — Host Array 连续 ReDim Preserve

- 新增测试 `TestHostProcedureRepeatedReDimPreserveCommitsFinalArrayMetadataOnce`，文件：`internal/interpreter/host_procedure_repeated_redim_test.go`。
- 真实 VBA 过程对同一 Host ByRef 动态数组连续执行两次 `ReDim Preserve`，并在两次扩展后分别写入元素。
- 验收断言：Host Read/Write 均为 1 次；最终 Bounds 为 `-1 To 5`；Host 元数据 Bounds 与数组值一致；ElementDefault 和 ElementTypeIdentity 保持不变；原始及两次新增元素均保留。
- 提交：`6a26170`。
- 尚未获得该提交的 Actions push run；本地 clone 因 DNS 无法访问 GitHub，未运行 gofmt、定向测试、`go test ./...` 或 `go vet ./...`。
- 最近 Run #5723（47411179704）仍失败于无 steps、无 logs_url 的 Job 初始化状态，不能据此判定代码测试失败或通过。
- 下一步：在可诊断 Runner 上验证本测试；随后补充连续 ReDim 后的第二参数写回失败场景，确认多次内部数组变更仍只触发一次 Host commit，并在失败时恢复完整原始值与声明元数据。


## 2026-12-05 — Host Array 完整声明 metadata 回滚覆盖

- 扩展 `hostArrayLifecycleTestReference` 测试夹具，新增 `metadataAfterWrite` 按 Write 序号替换完整 metadata 的能力，仅用于模拟 Host Adapter。
- 扩展 `TestHostProcedureDistinctArrayAliasWrappersPartialWriteAndRollbackSuccess`：首次部分写入后同时改变 ElementDefault、Fixed、Bounds、ElementTypeIdentity、ObjectTypeName、ObjectTypeIdentity；补偿写回成功后，完整原始 `ArrayArgumentMetadata` 恢复。
- 同时验证原始数组 Bounds 与元素值恢复。该测试强调：解释器补偿时提交原始 Variant 快照，Host Adapter 负责在成功 Write 中同步维护所有 Host 声明元数据；解释器无法从 Variant 自动推导 Host 专属声明身份。
- 提交：`f094412`（测试夹具）、`ad0d3cf`（测试断言）；开发记录：`docs/DEVLOG_2026-12-05_HOST_ARRAY_FULL_METADATA_ROLLBACK.md`。
- 尚未获得可诊断 CI 日志或本地 Go 测试结果；不宣称 gofmt、定向测试、全量测试或 vet 通过。
- 下一步：审视动态数组 ReDim 成功后的完整 metadata 一致性，并排查 CI runner 无日志失败。

---

## 2026-12-05 — 不同 Host Array wrapper 的部分写回与成功补偿

- 新增 `TestHostProcedureDistinctArrayAliasWrappersPartialWriteAndRollbackSuccess`，两个独立 wrapper 指向同一 Host Array storage；首次 Write 在修改数组值与 Bounds metadata 后返回错误，补偿 Write 成功。
- 验证主错误 InputIndex=1 且保留原始部分写入错误；RollbackErrors 为空，`StorageMayBeInconsistent()` 为 false。
- 验证底层 storage 只 Read 一次、Write 两次（提交尝试 + 一次补偿），实际 Read/Write 只经首 wrapper；两个 wrapper 的 identity 各采样一次、metadata snapshot 共享一次。
- 验证调用前的数组 Bounds、元素值及完整 `ArrayArgumentMetadata` 均恢复。
- 测试提交：`96a8d0c`、`6ca71b6`、`1072beb`、`0ded714`、`075391b`；开发记录：`docs/DEVLOG_2026-12-05_DISTINCT_HOST_ARRAY_ALIAS_ROLLBACK_SUCCESS.md`。
- 尚无可诊断 runner 日志或本地 Go 测试结果；不宣称 gofmt、定向测试、全量测试或 vet 通过。
- 下一步：扩大 ArrayMetadata 声明字段回滚覆盖，并继续排查 CI 无日志失败。

---

## 2026-12-05 — 不同 Host Array wrapper 的部分写回与回滚失败

- 新增 `TestHostProcedureDistinctArrayAliasWrappersPartialWriteAndRollbackFailure`，两个不同 wrapper 以相同 ByRef identity 和 ArrayStorageIdentity 指向同一 Host Array storage。
- 模拟第一次 Host Write 已修改数组值和 Bounds metadata 后返回错误，随后补偿 Write 在恢复前再次失败。
- 验证共享 Host storage 只 Read 一次、只 Write 两次（一次提交尝试 + 一次补偿尝试）；首 wrapper 承担实际 Read/Write，第二 wrapper 不重复触碰存储；identity 各采样一次、metadata snapshot 共享一次。
- 验证 `HostArgumentWriteError` 的主错误 InputIndex=1、一个 rollback error 归属输入 1，且 `StorageMayBeInconsistent()` 为 true。Host 保留部分提交后的值与 Bounds，测试明确检查该不一致状态。
- 测试提交：`d42a5d4`；计数与断言修正：`753f26b`；开发记录：`docs/DEVLOG_2026-12-05_DISTINCT_HOST_ARRAY_ALIAS_ROLLBACK_FAILURE.md`。
- 尚未获得可诊断的 runner 执行日志或本地 Go 测试结果，不宣称 gofmt、定向测试、全量测试或 vet 通过。
- 下一步：补充同一别名存储下“提交失败但补偿成功”的跨 wrapper 测试，并检查错误归属始终指向首个 stage 输入。

---

## 2026-12-05 — 不同 Host Array wrapper 的别名生命周期

- 新增 `TestHostProcedureDistinctArrayAliasWrappersReDimAndWriteBackOnce`，覆盖两个不同 Adapter wrapper 指向同一 Host Array storage 的真实调用。
- 两个 wrapper 具有相同 `ArgumentReferenceIdentity` 与 `ArrayStorageIdentity`，显式 opt-in 共享 ArrayMetadata snapshot；过程通过第一个别名 `ReDim Preserve`，再通过第二个别名写入新元素。
- 断言每个 wrapper 的 ByRef identity 只采样一次、共享 metadata 只采样一次、物理 Host Read/Write 各一次、Preserve 数据保留、Host Bounds/metadata 一致，两个返回值均反映相同最终数组。
- 测试提交：`0b2d567`；开发记录：`docs/DEVLOG_2026-12-05_HOST_ARRAY_ALIAS_WRAPPERS.md`。
- 尚未取得可诊断 Go 测试结果，不宣称 gofmt、定向测试、全量测试或 vet 通过。
- 下一步：覆盖不同 wrapper 的别名数组写回失败/补偿回滚，确认共享 storage 只发生一次物理补偿写入，并正确聚合回滚错误。

---

## 2026-12-05 — Host Array 写回与元数据事务回滚

- 新增 `TestHostProcedureArrayReDimMetadataRollsBackAfterLaterArgumentWriteFailure`：数组 ReDim 成功提交后，第二个标量参数写回失败，验证数组补偿写回恢复原始元素、Bounds 与 Adapter 元数据。
- 新增 `TestHostProcedureArrayPartialWriteFailureRestoresValueAndMetadata`：Host 数组 Write 先改变存储与 Bounds 再返回错误，验证解释器会补偿当前失败 stage，且不会继续写入后续参数。
- 两个测试均通过真实 `InvokePublicProcedureWithHostArguments` 路径执行；共享 fixture 检查读取次数、写入次数、最终数据和元数据一致性。
- 测试提交：`7c4046f`；开发记录：`docs/DEVLOG_2026-12-05_HOST_ARRAY_TRANSACTION_ROLLBACK.md`。
- 尚未取得可诊断 Go 工具链结果，不宣称 gofmt、定向测试、全量测试或 vet 通过。
- 下一步：验证相同 Host Array storage identity 的别名参数在多参数修改/ReDim 生命周期中只进行一次物理 Read/Write，且各返回参数值一致。

---

## 2026-12-05 — Host ByRef 写回逆序回滚与错误聚合

- 新增 `internal/interpreter/host_procedure_transaction_test.go`：通过真实 `InvokePublicProcedureWithHostArguments` 调用两个独立 Host ByRef 参数，注入第二个参数提交失败以及两个参数的回滚失败。
- 验证提交顺序为 first→second，补偿顺序为 second→first；主错误参数索引、`errors.Is` 主/回滚错误遍历、两个回滚错误聚合、`StorageMayBeInconsistent()` 和最终 Host 值均有断言。
- 提交：`37b011b`（测试）、`10319f6`（事件断言格式修正）；开发记录：`docs/DEVLOG_2026-12-05_HOST_PROCEDURE_ROLLBACK_ORDER.md`。
- 尚无可诊断 Go 测试结果；Actions Job 仍无 steps/logs_url，不宣称 gofmt、定向测试、全量测试或 vet 通过。
- 下一步：Host 数组 ReDim 写回失败/部分修改后的补偿回滚与元数据 Bounds 同步测试；随后覆盖跨别名的单次物理写回。

---

## 2026-12-05 — Host ByRef 写回错误链测试

- 新增 `internal/interpreter/host_procedure_error_test.go`，覆盖 `HostArgumentWriteError` 的主错误与回滚错误 `errors.Is` 遍历、回滚错误 `errors.As` 提取、`StorageMayBeInconsistent` 状态，以及 nil receiver 安全性。
- 提交：`6d541b4`；开发记录：`docs/DEVLOG_2026-12-05_HOST_ARGUMENT_ERROR_CHAIN_TESTS.md`。
- 当前未能在容器中 clone（网络 DNS 不可用），GitHub Actions 最近 Job 仍无 steps/logs_url；仅确认代码提交，不宣称 gofmt 或 Go 测试通过。
- 下一步：补齐 Host procedure 写回端到端测试，覆盖多独立参数顺序提交、失败后的逆序补偿写回、多回滚错误链，以及别名参数的单次物理写回。

---

## 2026-12-05 — Host Array 身份协议空值拒绝

- `ArrayArgumentReferenceIdentity` 是适配器主动选择的跨 wrapper 元数据共享协议；其 `ArrayStorageIdentity` 与 `ArgumentReferenceIdentity` 必须均为非空且完全一致。
- 修复 `snapshotHostArrayArgumentMetadata`：对数组身份为空、ByRef 身份为空或二者均为空的 opt-in wrapper，在调用 `ArrayMetadata`、Host `Read`、Host `Write` 前拒绝，并返回可由 `errors.Is(..., ErrUnsupportedArgument)` 识别的错误。
- 不实现该 opt-in 接口的旧适配器继续保持兼容，不参与跨 wrapper 元数据缓存。
- 新增 `TestSnapshotHostArrayArgumentMetadataRejectsEmptyOptInIdentitiesBeforeSampling`，覆盖三种空身份组合及零 Host 访问断言。
- 生产提交：`69064df`；测试提交：`f566327`；开发记录：`docs/DEVLOG_2026-12-05_HOST_ARRAY_EMPTY_IDENTITY.md`。
- 尚未取得可诊断 Go 工具链结果；不得宣称 gofmt、定向测试、`go test ./...` 或 `go vet ./...` 通过。后续先检查对应 Actions 是否真正执行了步骤。

---

## 2026-12-05 — Host Array 别名声明逐项验证

- 新增 `TestSnapshotHostArrayArgumentMetadataValidatesEveryAliasedDeclaration`：同一 Host 数组被不同 wrapper 作为 Variant 与 Enum 参数别名传入时，预检复用一次元数据采样，但仍逐项验证每个 VBA 声明；第二个 Enum 声明身份冲突时在任何 Host Read/Write 前拒绝。
- 新增 `TestSnapshotHostArrayArgumentMetadataReturnsIndependentClones`：各参数槽获得独立的 Bounds 元数据副本，修改一个快照不会污染另一个。
- 测试提交：`016a53d`。
- CI Run #5631（47403458792）failure；Job 145287750667 无 steps/logs_url，已请求重跑。无诊断日志，不能据此认定测试失败原因或测试通过。
- 尚未本地执行 Go 工具链。

---

## 2026-12-05 — Host Array 元数据预检快照抽取与别名覆盖

- 将 Host 数组元数据预检抽取为 `snapshotHostArrayArgumentMetadata`，由 `InvokePublicProcedureWithHostArguments` 在任何 Host Read 之前统一调用。
- 具备相同非空 ByRef/ArrayStorage identity 的不同 wrapper 只采样第一个 wrapper 的 ArrayMetadata；该快照会分别校验每个对应 VBA 参数声明，并复制到各输入槽。
- 增加回归测试：共享存储元数据只采样一次；ByRef identity 与 ArrayStorage identity 冲突时在采样前拒绝；缺少身份协议的旧 wrapper 不共享缓存。
- 测试 fake 独立计数 ArrayMetadata、Read、Write，验证预检不触碰 Host 值存储。
- 代码提交：`9c31743`（预检抽取）、`9a21717`（调用路径接入）、`3ecc440`（测试）。
- 尚未本地执行 Go 工具链；截至记录时尚未观察到对应 push workflow run，不能标记测试通过。
- 补充修正测试 fake 的 Read 返回值，最终测试提交为 `bcf1ce0`。
- CI：Run #5628（47403018127）failure；Job 145286180196 无 steps/logs_url，已请求重跑。该失败无可诊断日志，不据此判定代码失败或通过。

- 本轮新增计划任务 6 项，其中 4 项完成、2 项待完成；登记完成率按上一轮基数更新为 545/924（59.0%），仅代表计划任务登记进度，不代表 VBA 兼容率。

---

## 2026-12-05 — Host Array 元数据兼容测试 CI 跟进

- 测试提交 `c9ed613` 对应 Actions Run #5615（47401999702）failure。Job 145282560910 没有 steps 与 logs_url；下载日志端点返回 404 BlobNotFound。已请求重跑失败 Job。
- 本次 CI failure 无可诊断日志；不能判定为测试断言失败，也不能宣称测试通过。
- Runtime/Interpreter 代码与测试均已提交；待 Go 1.23 CI 提供可诊断结果。

---

## 2026-12-05 — Host Array 元数据身份校验兼容性补充

- 在上一轮 Enum/UDT 元素声明身份一致性校验基础上，补充 identity-less legacy 数组默认值的兼容性测试，确保 Runtime 不会在缺少可用身份的旧适配器场景中擅自推断 Project/Module 身份。
- 测试提交：`c9ed613`。本轮未改变生产代码。
- 代码验收仍待 CI；当前没有本提交对应的 Actions push run 返回，未本地执行 Go 工具链。
- 登记任务完成率沿用上一轮统计口径；本轮仅补充兼容性验证，不新增计划任务。

---

## 2026-12-05 — Host Array 元素声明身份一致性（CI 跟进）

- 实现提交 `0a3ea04`，测试提交 `eb76948`。Runtime Validate 现在会拒绝 Enum/UDT 元素默认值携带的非空身份与 `ElementTypeIdentity` 不一致或缺失的元数据。
- Actions Run #5609（47401371332）failure；Job 145280367248 的 steps 为空，`logs_url=null`；单独查询 Job Steps 仍返回空数组。已请求重跑失败 Job，尚未观察到重跑结果。
- 未本地执行 Go 工具链。当前没有可诊断日志，不能把该 failure 归因为代码测试失败，也不能宣称通过。
- 任务登记完成率：541/918（58.9%），不代表 VBA 兼容率。

---

## 2026-12-05 — Runtime Host Array 元素声明身份一致性

- `runtime.ArrayArgumentMetadata.Validate()` 新增 Enum/UDT 元素声明身份交叉校验：当 `ElementDefault` 自身携带非空 Enum/UDT declaration identity 时，必须与 `ElementTypeIdentity` 一致；不一致或元数据遗漏身份均拒绝。
- 保留兼容边界：identity-less legacy Variant 默认值不强制推断身份；普通基础类型的 `ElementTypeIdentity` 不受影响；不读取或修改 Host array storage。
- 新增 Runtime 回归：Enum/UDT identity mismatch、identity missing 均拒绝；identity 匹配时接受。
- 代码提交：Runtime `0a3ea04`；测试 `eb76948`。
- Actions：测试提交对应 push run 尚未返回；未在本地执行 Go 工具链，当前不标记测试通过。
- 计划任务完成率：2/2（100.0%）；仅为登记任务交付率，不代表 VBA 兼容率。

---

## 2026-12-05 — Automation Event 引用身份异常值与类型隔离（CI 跟进）

- 回归测试提交：`ddf00c4`。覆盖 nil、不可比较切片 identity，以及 `int(7)` / `"7"` 不同动态类型；预期无 panic，且独立引用不发生误合并。
- Actions Run #5602（47400522604）返回 failure，但 Job 145277409602 的 `steps=null`、`logs_url=null`，仍无可诊断执行日志。已请求重跑失败 Job；重跑结果待观察。
- 当前不能据此宣称 gofmt、定向测试、全量测试或 vet 通过，也不能断言失败由新增测试引起。
- 计划登记任务完成率：539/915（58.9%），不代表 VBA 兼容率。

---

## 2026-12-05 — Automation Event 引用身份异常值与类型隔离

- 将 Automation Event 测试 wrapper 的 identity 类型扩展为 `any`，新增表驱动回归：nil identity、不可比较 identity（`[]int`）和不同动态类型但相似文本表示（`int(7)` / `"7"`）。
- 这些情况不得 panic，也不得把不同 DispatchReference 错误合并；应回退到可比较 DispatchReference 的精确句柄身份。测试分别断言独立快照、独立写回和各自最终值。
- 代码提交：`ddf00c4`。
- GitHub Actions Run #5602（47400522604）已创建，当前 queued；尚无测试结论。上一轮 Run #5598 仍是无可诊断日志的 failure，不能当作代码测试失败或通过。
- 本轮只增加测试覆盖，没有改变生产语义；不比较/猜测底层存储关系，跨 wrapper 合并仍要求 Adapter 提供稳定、可比较 identity。
- 当前计划任务完成率更新为 1/1（100.0%）；该数字是登记任务完成率，不是 VBA 兼容率。

---

## 2026-12-05 — Automation Event ByRef 跨包装器别名身份

- Runtime 新增可选接口 `runtime.AutomationEventReferenceIdentity`。Automation Event Adapter 可为不同 Go wrapper 提供同一个稳定、可比较的底层存储身份；不实现该接口的旧 Adapter 保持兼容，仍按可比较的 DispatchReference 实例身份识别别名。
- Interpreter 的 `writeBackAutomationEventArguments` 将别名身份用于事务快照与失败回滚：同一物理存储只读取一次快照；成功写回仍按 VBA 参数顺序逐个提交；失败时同一身份只回滚一次，避免多个 wrapper 对同一底层存储重复回滚。
- 新增两项测试：不同 wrapper 共享 identity 时只做一次快照且按参数顺序写入；第二个 wrapper 写入失败时通过共享 identity 回滚一次并恢复原始值。
- 代码提交：Runtime `d8ef27c`；Interpreter `da64f0e`；测试 `89bd575`。
- 当前边界：identity 必须在一次事件分发期间稳定、非 nil、可比较，并在同一事件源内唯一。无效/不可比较 identity 不参与跨 wrapper 合并；旧接口仍可用。该接口是适配器提供的身份声明，不会通过反射猜测不同 wrapper 的底层存储关系。
- 未在本地执行 Go 工具链。Actions Run #5598（47399977950）失败，但 Job 145275481135 的 `steps=null`、`logs_url=null`，没有可诊断日志；不能判定 gofmt、定向测试、全量测试或 vet 的实际结果，也不能标记通过。
- 任务统计口径：本轮计划新增 5 项，其中 4 项实现与回归测试已交付，CI 验收 1 项未完成。当前计划任务完成率为 537/912（58.9%）；该比例仅代表登记任务交付率，不代表 VBA 兼容率。

---

## 2026-12-05 — Automation ByRef 快照失败与 Handler 失败隔离

- 新增 \`TestAutomationEventByRefSnapshotFailurePreventsAllWrites\`（代码提交 \`0ab6db8\`）：第二个参数读取快照失败时，验证第一个参数也没有被写入，且底层引用保持原值。当前实现先完成全部快照，再进入写入阶段，此测试将其固定为回归约束。
- 新增 \`TestAutomationEventByRefHandlerFailureDoesNotWriteBack\`（代码提交 \`0ab6db8\`）：VBA WithEvents Handler 执行 \`Err.Raise\` 失败后，宿主 ByRef 引用保持原值，确认失败 Handler 不会进入写回阶段。
- 本轮只增加测试，没有改变生产逻辑；生产代码已有“快照阶段任一 Read 失败立即返回”和“invokeNamedProcedure 失败立即返回”的顺序保护。
- 尚未本地执行 Go 测试；CI 待检查。

- CI 追踪：提交 `0ab6db8` 对应 Actions Run #5486（47389426718）失败；Job 145238478602 的 `steps=null` 且 `logs_url=null`，没有可用测试日志，不能据此判断测试失败原因或宣称通过。

---

## 2026-12-05 — Automation ByRef 别名顺序与回滚错误链

- 生产修复（\`4bf9076\`）：当 Automation ByRef 写回失败且回滚也失败时，改用 \`errors.Join\` 同时包装原始写回错误与回滚错误。调用方现在可分别通过 \`errors.Is\` 识别两类底层错误，而不只是从错误字符串中看到回滚信息。
- 新增测试（\`11b5b83\`）：\`TestAutomationEventByRefAliasedArgumentsUseParameterOrder\` 固定同一引用被两个参数别名引用时按参数声明顺序写入，成功情况下后一个参数的值 22 成为最终值。
- 新增测试（\`11b5b83\`）：\`TestAutomationEventByRefRollbackErrorRemainsDiscoverable\` 验证第二次写入失败且回滚也失败时，\`errors.Is\` 能分别发现写入错误和回滚错误。
- 之前已有别名回滚测试覆盖：第二次写入失败但回滚成功时，共享引用恢复到最初值。以上行为是当前 GoVBA 写回策略的明确约定，不宣称所有第三方 COM Server 都必然采用相同的内部参数别名语义。
- 本轮已复核生产代码和测试 diff；未在本地执行 Go 测试。CI 结果待检查。

- CI 追踪：生产修复提交 `4bf9076` 对应 Run #5479（47388947401），测试提交 `11b5b83` 对应 Run #5480（47389000922）；两次 Job 均为 failure，但 `steps=null`、`logs_url=null`，当前没有可用测试日志，不能判定是代码失败还是 runner/job 初始化问题，也不能标记测试通过。

---

## 2026-12-05 — Automation ByRef 别名参数回滚

- 新增 \`TestAutomationEventByRefAliasedArgumentsRollbackToOriginalValue\`（代码提交 \`0d8ff26\`）：两个 Automation 事件参数指向同一个 DispatchReference，第二次写入注入失败；验证回滚后共享引用恢复为最初的值 10。
- 该用例覆盖普通多参数回滚之外的别名边界：参数引用可能重合，不能假设每个 ByRef 参数都对应独立存储单元。
- 本轮只增加回归测试，未改写回算法；已复核代码 diff，尚未本地执行 Go 测试。现有算法按参数顺序提交写回，并在失败时逆序尝试回滚；本测试将验证这一策略对别名引用的表现。
- 后续还需明确成功写回时同一引用出现多次的最终值规则，并覆盖 rollback 本身失败时错误信息是否同时保留原始写回错误与回滚错误。
- CI 验收待跟进；无 steps/logs 的失败不能当作测试结果。

- CI 追踪：提交 `0d8ff26` 对应 Actions Run #5473（47388539697）失败；Go 1.23 Job 145235354692 的 `steps` 为空且 `logs_url=null`，没有可用测试输出，不能据此判断失败原因或标记通过。

---

## 2026-12-05 — 事件订阅者参数隔离

- 新增 `TestRaiseEventGivesEachSubscriberIndependentArgumentValues`（代码提交 `3afd8e5`）：第一个宿主订阅者替换收到的参数切片元素，第二个订阅者仍必须观察到原始事件值 41。
- 该测试固定 `executeRaiseEvent` 对每个回调分别 Clone 参数 Variant 的隔离约束，避免订阅者通过修改参数切片污染后续回调。与 Automation ByRef 写回不同，此处验证的是普通事件分发的 ByVal/值隔离。
- 本轮仅增加测试，未改生产代码；已复核 diff，尚未本地执行 Go 测试。
- CI 验收待跟进；若无可诊断 job steps/logs，不得视为通过。

- CI 追踪：提交 `3afd8e5` 对应 Actions Run #5467（47388128214）失败；Go 1.23 Job 145233887868 的 `steps` 为空且 `logs_url=null`，没有可用测试日志，不能据此判断测试失败原因或标记通过。

---

## 2026-12-05 — 多个 WithEvents 订阅者的局部错误恢复

- 新增 \`TestWithEventsLocalHandlerRecoveryDoesNotStopNextSubscriber\`（代码提交 \`8a71481\`）：同一事件源依次绑定两个真实 VBA WithEvents 接收者。第一个接收者通过 \`On Error GoTo Failed\` 捕获并恢复错误 779，随后继续处理事件参数；第二个接收者仍须收到同一次事件。
- 断言覆盖第一接收者的后续语句、捕获的 Err.Number=779，以及第二接收者收到的参数值 41。该场景区别于“回调返回 nil”的宿主层测试，直接经过 VBA Handler 与事件订阅链路。
- 本轮只增加集成回归测试，未改动生产运行时代码；已复核 GitHub commit diff，尚未在本地执行 Go 测试。
- 后续 CI 需要确认该测试可编译、可运行；若通过，再补充两个接收者先后顺序及未处理错误阻断的对照场景。既有 \`TestRaiseEventPropagatesHandlerErrorAndStopsCurrentDispatch\` 已覆盖宿主订阅者未处理错误时停止分发。
- 当前尚未观察到该提交的 push workflow run，不得标记验收通过。

- CI 追踪：代码提交 `8a71481` 对应 Actions Run #5461（47387653826）失败；Go 1.23 Job 145232231108 的 `steps` 为空且 `logs_url=null`，没有可诊断测试输出。不能据此判断测试失败原因，也不能标记通过。

---

## 2026-12-05 — WithEvents 局部恢复后的 Err 生命周期

- 扩展 `TestWithEventsHandlerGoToResumeNextHandlesItsOwnError`（提交 `d090fdd`）：事件处理器通过 `On Error GoTo Failed` `Resume Next` 局部处理 Err.Raise 777 后，额外验证触发方看到的 `Err.Number` 已清零，而 `Error()` 仍保留最近一次错误描述 `handled locally`。
- 该断言把 Err 的公开属性生命周期与最近错误描述生命周期区分开，防止局部恢复后错误编号泄漏或 Error() 历史描述被意外清空。
- 本轮仅增加回归断言，没有改动运行时实现；diff 已复核，尚未在本地执行 Go 测试。提交暂未观察到对应 push workflow run，不能视为 CI 通过。
- 后续应继续验证多个 WithEvents 订阅者的分发语义：一个订阅者局部处理错误后，后续订阅者仍应收到同一事件；未处理错误则应停止分发并传播给调用方。

- CI 追踪：`d090fdd` 对应 Actions Run #5455（47387203306）失败；Job 145230611322 的 steps 仍为空且 logs_url=null。该结果没有可用的测试输出，不能据此判断新断言失败，也不能标记通过。

---

## 2026-12-05 — WithEvents handler 局部 GoTo 错误处理

- 新增 `TestWithEventsHandlerGoToResumeNextHandlesItsOwnError`（提交 `cd8d77c`）：事件处理器自身使用 `On Error GoTo Failed`，通过 `Err.Raise 777` 进入局部标签，捕获 Err.Number 后执行 `Resume Next`，并验证处理器继续执行 `lastValue = value`。
- 测试同时检查 Err.Number=777、事件触发调用正常返回、handlerActive 退出后关闭、Resume Next 不泄漏到调用方，以及 class/module/procedure/options/variables/depth 调用帧恢复。
- 本轮为新增回归测试，未改动生产运行时语义；提交 diff 已复核，但尚未在本地执行 Go 测试。
- CI：对应 Actions Run #5451（47386832875）失败；Job 145229280711 没有 steps，logs_url 为空，无法取得日志。仍不能判断失败是否发生于 Runner 初始化或测试阶段，不能标记验收通过。

---

## 2026-12-05 — WithEvents 嵌套事件 GoTo/Resume Next

- 最新测试：`TestOuterHandlerGoToResumeNextHandlesNestedEventCallbackError`（提交 e52cfb9）。外层 handler 改为 On Error GoTo Failed，标签捕获内层错误的 Number/Source/Description 并执行 Resume Next；继续验证 LastValue=107 和根执行帧恢复。
- `.github/workflows/ci.yml` 依次执行 gofmt、go test ./...、go vet ./...。新提交尚无 workflow 结果；此前 Run #5439 job 无 steps/logs，重跑仍 failure 且日志 BlobNotFound，无法判断是 Runner 初始化还是代码问题。
- 不得声称测试通过。下一步先查看 e52cfb9 的 push run；如仍无可诊断步骤，检查/修复 CI 工作流可观测性，再进行 Go 1.23 验收。

- CI 结果更新：e52cfb9 对应 Actions Run #5445（47386257147）已结束为 failure；Job 145227268073 的 steps 为空，日志下载再次返回 BlobNotFound。与 #5439 一样，失败发生在无可见步骤的状态，不能归因于 gofmt/测试/代码，也无法据此验收。

---

## 2026-12-05 — WithEvents 嵌套事件错误元数据完整性

- 加强 TestOuterHandlerResumeNextHandlesNestedEventCallbackError：内层事件处理器抛出错误 778（Source=Nested.Event、Description=inner callback failed），外层处理器以 On Error Resume Next 接管后，立即保存 Err.Source / Err.Description。
- 新增 ErrorSource / ErrorDescription 属性断言，原有断言继续覆盖 Err.Number=778、外层继续执行、Resume Next 不泄漏到根调用方及执行帧恢复。
- 提交：f81a14e（测试扩展）、58a3b03（格式整理）。无 push workflow / combined status 记录；未执行 Go 1.23 测试，不能标记通过。
- 下一步：先在可诊断 Runner 上执行该定向测试、go test ./... 和 go vet ./...；如失败，依据实际日志修复事件调用/错误传播帧。

- CI 复核：提交 58a3b03 对应 Actions Run 47385693125（#5439），Go 1.23 Job 145225310482 首次 failure，steps/logs_url 均为空；已请求重跑，Job 145226071251 再次在无 steps/logs 的状态下 failure。尝试读取日志返回 BlobNotFound。该结果属于 Runner/作业初始化不可诊断，不能据此判定新增测试失败或通过。

---

## 2026-12-05 — HRESULT 到 VBA Err 的 Host 错误传播

- 新增 `runtime.HRESULTError` 与 `runtime.NewHRESULTError`，保留原生 32-bit HRESULT 和 cause；错误分类阶段使用既有 `VBAErrorNumberFromHRESULT` 将已知 HRESULT 映射为 VBA 错误号。
- HostError 显式非零 Number 优先；只有 Number 为 0 才从 cause 推导。未知 HRESULT 不猜测，映射为 application-defined 并保留底层 cause。
- 测试：`TestMapErrorUsesPreservedHRESULTAtRuntimeBoundary`；真实 VBA 源码 E2E：`TestHostHRESULTErrorReachesVBAErrHandlerFromParsedSource`，验证 Property Get 错误经过 On Error Handler 读取 Err.Number=13、Description=Type mismatch，并保留 Host Source。
- 提交：`f057a50`、`3066794`、`825a19e`、`89c6d2f`、`7a79c5d`。
- 验收状态：尚无本地 Go 执行结果；`7a79c5d` 无 push workflow run，combined status 为空。不要标记测试通过。下一步必须先获得可诊断 Go 1.23 执行环境，运行 gofmt、定向测试、`go test ./...`、`go vet ./...`。
- 架构边界不变：GoVBA 仅提供语言运行时和 HRESULT 错误归一化；Office/COM 对象模型与具体 HRESULT 提取仍由未来 Host Adapter 负责。

- 边界补充：FACILITY_CONTROL HRESULT 若低 16 位编码的 VBA 错误号为 0（例如 `0x800A0000`），现在返回未识别，避免把无效错误号 0 当成已映射错误；新增对应边界测试。修正提交：`ddcd93e`、`4f43dce`。该补充同样尚未获得 CI 执行证据。

- 后续修订：拒绝 `0x800A0000` 这类 FACILITY_CONTROL 低字为 0 的无效 VBA 错误号；修正 HRESULTError / HostError API 注释，并整理新增测试格式。相关提交：`ddcd93e`、`4f43dce`、`3027d34`、`ab140bf`、`60a358e`。最新代码提交 `60a358e` 仍无 push workflow run，combined status 为空；格式与测试执行状态均未得到 CI 证实。

---

## 2026-12-05 — Err.Raise 省略参数的跨过程再抛出

- 新增 `TestErrRaiseInActiveCalleeHandlerPreservesOmittedMetadataToCaller`：被调过程先抛出错误 717，设置 Source、Description、HelpFile、HelpContext；其活动 Handler 再执行 `Err.Raise 718`，省略全部可选参数。最外层调用方 Handler 捕获 718，并验证四项元数据按 VBA 规范从未清除的 Err 属性继承，且 Resume Next 后继续执行。
- 该覆盖将此前直接测试 `errObject.InvokeMember` 的参数继承规则扩展到真实 VBA 解析、过程调用、活动 Handler 向外传播和调用方捕获的完整链路。
- 代码提交：`64f046ee88bed117871af77d99c28b18978024c3`。已复核 diff；尚无本地 Go 测试执行证据。
- 规范依据：Microsoft Learn `Raise method` 明确规定，省略的参数若在 Err 对象中仍有未清除的属性值，则这些值用于新错误；MS-VBAL 对此有相同运行时语义。链接：https://learn.microsoft.com/en-us/office/vba/language/reference/user-interface-help/raise-method 和 https://learn.microsoft.com/en-us/openspecs/microsoft_general_purpose_programming_languages/ms-vbal/51d5d48c-8c9c-4a5d-a5f0-855eb28739f1。

---

## 2026-12-05 — 活动 Handler 向外层搜索与 VBA 规范核对

- 新增 `TestErrorInsideActiveMiddleHandlerSkipsToInactiveOuterHandler`：中间过程先捕获错误 715，使自己的 Handler 处于 active 状态；随后该 Handler 调用叶子过程，叶子触发错误 716。测试要求 716 越过中间过程的 active Handler，由最外层 enabled 且 inactive 的 Handler 捕获，并验证 Number/Source/Description、恢复后的后续执行及过程帧状态。
- 代码提交：`2e41675f0da9fdfd41d3b12a1a18cea16feaacbe`。已复核提交 diff，尚未取得 Go 测试执行结果。
- 规范核对纠正：此前怀疑 `On Error` 语句执行时清空 `Err` 可能不符合 VBA；查阅 Microsoft VBA `Clear method` 文档后确认，任何 `On Error` 语句都会自动调用 `Err.Clear`，现有 `ExecuteStatement` 行为符合规范，不应删除该清理逻辑。`Err` 是全局范围对象；错误处理时若调用可能产生错误的过程，应先保存相关 Err 属性。
- 参考：Microsoft Learn — On Error statement: https://learn.microsoft.com/en-us/office/vba/language/reference/user-interface-help/on-error-statement；Clear method: https://learn.microsoft.com/en-us/office/vba/language/reference/user-interface-help/clear-method-visual-basic-for-applications；Err object: https://learn.microsoft.com/en-us/office/vba/language/reference/user-interface-help/err-object。

---

## CI 复核 — 2026-12-05 深层错误传播测试

- 代码提交 `abf0215e5b65c362920007099981f8a4602c5027` 对应 Actions Run `47383600997`（#5410），Go 1.23 Job `145217921511` 返回 failure，但 `steps=null`、`logs_url=null`，未提供可诊断日志。
- 已请求重跑，API 接受后新 Job `145218416600` 仍返回 failure，依旧没有步骤和日志。当前不能据此判断新增测试失败，也不能宣称通过；需要获得可诊断的 runner 输出后才能验收。

---

## 2026-12-05 — 深层未处理错误传播与活动 Handler 重入边界

- 新增 `TestCallerGoToHandlerReceivesUnhandledErrorFromNestedCallee`：叶子过程触发带有 Number/Source/Description 的错误 713，中间过程不处理，调用方过程通过 `On Error GoTo` 接管，并验证 `Resume Next` 后继续执行。
- 新增 `TestErrorRaisedInsideActiveHandlerPropagatesOutward`：过程的错误处理程序处理错误 714 时再次触发错误 715；第二个错误不能递归进入同一个活动 Handler，必须向外传播，同时验证过程退出后 Handler frame 已恢复、Err 保留 715 的元数据。
- 代码提交：`abf0215e`。提交 diff 已复核；尚未取得 Go 测试结果。

---

## 2026-12-05 — 嵌套 Err.Clear 与 On Error GoTo 0 生命周期

- 新增 `TestNestedProcedureErrClearAndGoToZeroHaveDistinctScopes`：被调过程通过 `On Error GoTo` 捕获错误 711，在处理程序中读取 `Err.Number`、执行 `Err.Clear`，再以 `Resume Next` 返回正常语句路径并执行 `On Error GoTo 0`。
- 调用方随后验证共享 Err 对象的 Number/Description 已清空、`Error()` 仍保留最近一次 Raise 的描述，并再次触发错误 712。该错误必须由调用方原先的处理程序捕获，证明被调过程关闭自身 Handler 不会关闭调用方 Handler。
- 测试提交：`a96a6122`（初始测试）、`68f7eabd`（修正控制流，确保清理和 GoTo 0 位于可达路径）。本轮尚未取得可诊断的 Go 测试结果。
- 该测试明确区分两种生命周期：Err 公共属性是 EvaluationContext 级共享状态；On Error handler 配置随过程帧保存/恢复。`Error()` 的最近 Raise 记录独立于 `Err.Clear`。

---

## 2026-12-05 — 嵌套 VBA 过程错误处理程序隔离

- 新增 `TestNestedProcedureHandlersRestoreCallerHandler`：调用方过程先设置 `On Error GoTo CallerFailed`，调用方过程再调用内部设置独立 `On Error GoTo CalleeFailed` 的被调过程。
- 被调过程通过 `Err.Raise 709` 进入自己的处理程序，读取 `Err.Number` 后 `Resume Next` 正常返回；调用方随后独立触发 `Err.Raise 710`，必须进入调用方原先的 `CallerFailed`，不能跳转到被调过程的处理程序。
- 断言两个过程分别捕获 709 和 710，并验证执行结束后 call stack、变量环境和错误处理配置均恢复。
- 测试提交：`dc6efdd5`。本轮尚未取得本地 Go 测试结果；等待 GitHub Actions 可诊断结果后再验收。

---

## 2026-12-05 — Host Property Get/Let/Set 错误处理集成覆盖

- 新增 `TestHostPropertyGetLetSetErrorsReachVBAErrObject`，以真实 VBA 源码分别执行 Host Property Get、Property Let、Property Set 三种访问路径。
- Host Dispatch 对三种 InvokeKind 均返回带元数据的 `runtime.HostError`（Number=4622、Description=`The document is read-only`、Source=`Office.Document.Content`）。VBA 过程通过 `On Error GoTo` 捕获，并读取 `Err.Number`、`Err.Description`、`Err.Source`；测试逐一校验三项元数据以及实际 Dispatch InvokeKind 顺序。
- 代码提交：`7f7f2aea`（Get/Let 初始覆盖）、`419374bb`（扩展 Set）、`28e758f8`（测试命名）。本轮尚未取得本地或 CI 可诊断的 Go 测试结果。
- 覆盖范围是 Host 错误经 Property Get/Let/Set 进入 VBA Err 对象的链路；并不代表已经实现 Office COM HRESULT 自动转换、所有 Property 参数组合或 Windows COM 适配层。

---

## CI 复核 — 2026-12-05 HostError 端到端测试

- 文档提交 `1c7c56fdee23111a99cfe5c13a4323c4c67c12b6` 对应 Actions Run `47381733128`（#5395），Job `145211366802`（Test Go 1.23）失败；GitHub 仍返回 `steps=null`、`logs_url=null`，没有可诊断的测试日志。
- 已请求重跑该 Job，API 接受请求；重跑结果待后续检查。当前不能宣称测试通过，也不能据无步骤的失败判断源码失败。
- 最新代码修正为 `211f0e8780adb40c3372c25fed7a03dfeb175da4`，最新文档提交为 `1c7c56fdee23111a99cfe5c13a4323c4c67c12b6`。

---

## 2026-12-05 — HostError 测试夹具作用域校正

- 检查提交 `66c987c59badd73f2ec09bffadc06bec8caee76a` 的实际 diff 时发现，三个用于接收 Err 元数据的变量最初插入到了相邻的 ByRef 正常路径测试中。
- 已将变量声明移入正确的 HostError 端到端测试 `TestHostByRefDispatchFailureFromParsedVBAProcedurePreservesCallerValue`，避免污染其他测试上下文。修正提交：`211f0e8780adb40c3372c25fed7a03dfeb175da4`。
- 该修正仅调整测试夹具作用域，不改变运行时行为；仍需 Go 1.23 测试执行结果确认。

---

## 2026-12-05 — HostError 元数据端到端进入 VBA Err 对象

- 扩展 `TestHostByRefDispatchFailureFromParsedVBAProcedurePreservesCallerValue`：Host Dispatch 不再只返回普通 Go error，而是返回 `runtime.HostError`（Number=4605、Description=`Document is locked`、Source=`Office.Document.Save`，并携带原始 cause）。
- 新增真实 VBA 过程 `TryIncrementWithHandler`，通过 `On Error GoTo Failed` 捕获 Host 调用失败，在处理程序中读取 `Err.Number`、`Err.Description`、`Err.Source` 并通过 `Resume Next` 恢复执行。
- 测试断言上述三项元数据从 Host Adapter 穿过 Dispatch、运行时错误映射和 VBA 错误处理程序，最终写入调用方 ByRef 参数。此前的 Host 写入后失败场景仍保留，明确非事务性副作用。
- 代码提交：`66c987c59badd73f2ec09bffadc06bec8caee76a`。尚未取得 Go 1.23 的可诊断测试结果。
- 备注：`Err` 对象、`On Error GoTo` 和 `Resume` 基础机制在仓库已有实现；本轮补的是 HostError 元数据到 VBA 处理程序的端到端集成覆盖，不是重新实现这些功能。

---

## 2026-12-05 — Host ByRef 部分副作用与错误处理边界

- 扩展 `TestHostByRefDispatchFailureFromParsedVBAProcedurePreservesCallerValue`：模拟 Host 先通过 live ByRef Reference 将值写为 99，再返回错误。
- 未处理调用仍验证 Host 未写入时原始错误传播且调用方值保持 7；处理调用启用该写入，在 VBA `On Error Resume Next` 下继续执行 `amount = amount + 1`，最终调用方值为 100。
- 该用例明确区分两种语义：Host 在写入前失败时调用方值不变；Host 已通过 ByRef 引用写入后才失败时，VBA 错误处理不会自动撤销该写入。普通 ByRef Dispatch 不应被误认为 Host 原子事务。
- 代码提交：`171d3cadf6ffb9c3387a65211bec2f2eccb357fb`。提交后尚未返回 push workflow run；没有 Go 1.23 测试执行证据。
- 最近可见的 Go 1.23 Run `47380650866`（#5384）失败，Job `145207524459` 的 steps/logs_url 均为空；已请求重跑，但目前无可诊断日志。不得据此判断源码测试通过或失败。
- 下一步：实现/验证 `Err` 对象状态（Number/Description/Source/Clear）与 `On Error GoTo` 的 Host 错误映射；同时明确 Host Adapter 是否支持显式事务协议，不能由通用 ByRef 自动推断。

---

## 2026-12-05 — Host ByRef Dispatch 错误处理继续覆盖

- 扩展 `TestHostByRefDispatchFailureFromParsedVBAProcedurePreservesCallerValue`：同一真实 VBA 模块增加 `TryIncrementHandled`，在 `On Error Resume Next` 下调用返回错误的 Host ByRef 方法，随后继续执行 `amount = amount + 1`。
- 断言未处理路径保留原始 Host 错误（`errors.Is`）且调用方值不变；错误处理路径不向 Go 调用方返回错误，并继续执行后续语句，调用方值由 7 变为 8。
- 测试提交：`aeb5b5485a8a645c2192c50c0433fe249665acd0`；尚未查到该提交的 push workflow run，未取得测试执行结果。
- 前一代码提交 `ef5f50381ab174dd1684860f5104cb74f991d181` 对应 Run `47380443823`（#5381）failure；Job `145206791619` 的 `steps=null`、`logs_url=null`。已请求重跑，API 接受请求；仍需等待可诊断的 Job/日志。
- 以上仅验证 Host 在修改 ByRef 值之前返回错误时的调用方状态与 VBA 错误处理；不代表 Host 已发生部分写入后可以自动回滚。

---

## 2026-12-05 — 真实 VBA Host ByRef Dispatch 失败路径

- 在 `internal/interpreter/host_member_test.go` 新增 `TestHostByRefDispatchFailureFromParsedVBAProcedurePreservesCallerValue`。
- 测试从真实 VBA 源码经 Lexer / Parser / 模块注册执行 `TryIncrement(obj, counter)`，再进入 TypeLib Host Dispatch；Host 收到带 live ByRef Reference 的参数后，在未修改引用值的前提下返回原始错误。
- 断言原始 Host 错误可通过 `errors.Is` 穿透 VBA 调用链，Host 确实收到 ByRef 引用，调用方变量仍保持 7。该测试只证明 Host 拒绝且未写入时的传播/状态保持，不宣称对 Host 已发生的部分副作用具备自动回滚能力。
- 提交：`ef5f50381ab174dd1684860f5104cb74f991d181`。提交后查询暂未返回 push workflow run；未取得 Go 1.23 编译/测试结果，待 CI 或本地可信工具链验收。
- 下一步：扩展同一真实源码路径的 Host 写入后失败场景，明确部分副作用语义；随后补充调用方错误处理（`On Error`）对 Host 错误的 Err 状态/继续执行行为。

---

## 2026-12-05 — 本轮交付：Host ByRef 回滚错误断言与 CI Runner 复核

- 已检查默认分支：仅发现 `main`，继续直接在 `main` 上工作。
- 最新代码提交 `5ee62f1fea917b117a6262d0e204a7c1059d5bb4` 修正 `errors.As` 的目标类型：`HostArgumentRollbackError.Unwrap` 暴露指针，因此断言目标必须为 `*HostArgumentRollbackError`。
- 对应 Actions Run `47379429632`（#5375）报告 failure；Job `145203213465` 返回 `steps=null`、`logs_url=null`，没有测试实际执行的证据。已请求重跑该 Job，GitHub 接受请求；随后查询暂未返回可检查的 Job。当前不得把该提交标记为测试通过，也不能把 failure 归因于源码。
- 本轮审查确认：真实 VBA 源码到 Host Dispatch 已覆盖方法调用、索引属性 Get/Let、Property Set、ByRef 写回、同变量 ByRef alias 共享及 ByVal/ByRef 隔离；Host 参数事务入口另有多位置提交快照、失败恢复和错误聚合测试。它们仍都需要可诊断 Go 1.23 执行结果。
- 下一批优先补齐 VBA 源码驱动的 Host Dispatch 写回失败/恢复失败路径，并继续检查 Runner 启动故障；在获得可信执行结果前，不扩大“已通过”范围。
- 架构边界不变：GoVBA 负责 VBA 语言与运行时；Office 文档模型继续由宿主通过 Adapter 提供。

---

# 2026-12-05 — 回滚错误断言类型修正

- 修正 `TestStandardModuleHostByRefRollbackFailureAggregatesPrimaryAndRestoreErrors`：`HostArgumentWriteError.Unwrap` 暴露的是 `*HostArgumentRollbackError`，因此 `errors.As` 应使用指针目标。
- 提交：`5ee62f1fea917b117a6262d0e204a7c1059d5bb4`。仍待 CI 验收。

---

# 2026-12-05 — 多个独立 Host ByRef 位置的快照、事务回滚与错误聚合

- 在 `internal/interpreter/standard_procedure_argument_integration_test.go` 新增三项覆盖：
  - `TestStandardModuleHostByRefDistinctWriteBackReturnsCommittedSnapshots`：两个独立 Host 引用成功写回，验证返回参数快照与 Host 存储均为 11 / 22。
  - `TestStandardModuleHostByRefDistinctWriteFailureRestoresEveryCommittedLocation`：第一个位置提交成功、第二个位置写入后报错，验证两处存储均恢复原值。
  - `TestStandardModuleHostByRefRollbackFailureAggregatesPrimaryAndRestoreErrors`：模拟主写入失败及另一位置恢复失败，验证 `HostArgumentWriteError`、`HostArgumentRollbackError`、`errors.Is/As` 和 `StorageMayBeInconsistent`。
- 代码提交：`caf05cd5b094f6e9fc1ac57ed43d258fa6c93562`、`4f18b31ab3c09e4be7e63f8d21b42fcfc1b9ad88`。未在本地执行 Go 测试；等待 Go 1.23 CI 验收。
- 说明：这些用例直接覆盖 `InvokePublicProcedureWithHostArguments` 的 Host 参数事务入口；不是 VBA Host Dispatch 的端到端测试。已有 Host Dispatch 源码链路仍独立保留。下一步应考虑把事务入口的独立存储测试扩展到 VBA 源码可达的适配路径，并补充调用过程本身报错时 Host 存储保持不变的断言。

---

# 2026-12-05 — 真实 VBA 源码驱动 Host ByVal / ByRef 混合传参隔离

- 新增 `TestHostByValAndByRefMixedPassingFromParsedVBAProcedure`：VBA 将同一个调用方变量同时作为 Host 的 ByVal 与 ByRef 实参传递。Host 验证第一个参数只有值快照、没有 Reference；第二个参数带可写 Reference。
- Host 先确认两个参数的初始值均为 7，再通过 ByRef 写入 31，并再次检查 ByVal 快照仍为 7；最终调用方变量为 31。覆盖 Lexer / Parser / ParseModule / 模块注册 / VBA 过程参数绑定 / TypeLib Host Dispatch。
- 代码提交：`bffa14a2321f8526716bcfea44503da81480bd6d`。未在本地执行 Go 测试；需 Go 1.23 CI 验收。
- Host 源码链路当前覆盖双 ByRef alias 共享及 ByVal/ByRef 混合隔离。仍待返回参数快照、Host 写回失败恢复与恢复失败聚合边界。

---

# 2026-12-05 — 真实 VBA 源码驱动 Host ByRef 别名共享

- 新增 `TestHostByRefAliasIsPreservedThroughParsedVBAProcedure`：VBA 过程以同一个 `ByRef amount` 两次调用 Host `MutateBoth amount, amount`。Host 先通过第一个引用写入 20，再通过第二个引用读取，必须观察到 20；随后第二个引用写入 22，最终调用方变量也必须为 22。
- 此测试覆盖 Lexer / Parser / ParseModule / 模块注册 / VBA ByRef 形参 / Host Dispatch 双引用共享 / 调用方写回，验证的是可观察别名语义，而非仅比较内部指针。
- 提交：`5810c96ce53a32d5da4d5bcf4b887565b2421b5f`。提交后未查询到 push workflow run；本地未执行 gofmt 或 Go 测试，待 Go 1.23 CI 验收。
- 目前源码驱动覆盖方法调用、索引属性 Get/Let/Set、单 ByRef 写回及同一变量双 ByRef alias。ByVal/ByRef 混合隔离、返回参数快照和 Host 写回失败恢复仍待补。

---

# 2026-12-05 — 已解析 VBA 源码驱动 Host Property Set 与 ByRef 写回

- 新增 `TestIndexedHostPropertySetFromParsedVBAProcedure`：真实 VBA 过程执行 `Set target.Item = value`，验证 Host 收到 `DispatchInvokePropertyPutRef` 且对象值作为属性 RHS 传递。
- 新增 `TestHostByRefParameterWriteBackFromParsedVBAProcedure`：真实 VBA 过程声明 `ByRef amount As Long`，过程体调用 TypeLib 标记为 ByRef 的 Host 方法；Host 将 7 修改为 12，验证变更沿 Host Dispatch reference → VBA 参数 → 调用方变量完成写回。
- 代码提交：`9a65794c40fc4c9d566fe575dfb6531c6111e4a2`。提交后立即查询尚未发现 push workflow run；需后续检查 Actions。此前 #5354（`47376689642`）Job steps/logs_url 为空，不能据此判断源码测试。
- 本地未执行 gofmt、定向测试、`go test ./...`、`go vet ./...`。新测试待 Go 1.23 环境验收。
- 当前真实源码链路测试覆盖 Host 方法调用、索引属性 Get/Let/Set、Host ByRef 参数写回。仍待补：源码驱动的 alias 共享/隔离、Host 返回参数快照与写回失败恢复；Host 批量回滚不等同于原子事务。

---

# 2026-12-05 — 已解析 VBA 源码驱动 Host 索引属性 Get/Let

- 新增 `TestIndexedHostPropertyGetAndLetFromParsedVBAProcedures`：通过 Lexer / Parser / ParseModule 注册真实 VBA 模块，模块内 `ReadItem(ByVal target As Object)` 读取 `target.Item(3)`，`WriteItem(ByVal target As Object)` 执行 `target.Item(3) = "changed"`。
- 测试为 Host 对象注册 TypeLib Property Get 与 Property Put 两个签名，验证 Get/Let 的 DispatchInvokeKind、索引参数和赋值 RHS 顺序/值。
- 提交：`162d666595a40a734508accf65010d89679c43b9`。Run `47376689642`（#5354）failure；Job `145193563255` 的 steps/logs_url 均为 null，无测试执行证据。
- 本地未执行 gofmt、定向测试、`go test ./...`、`go vet ./...`。测试待可信 Go 1.23 CI 验收。
- 端到端当前覆盖 Host 方法调用（bddb933）及索引属性 Get/Let；Property Set、源码驱动 ByRef 引用别名/写回、调用失败恢复仍未覆盖。不要将此局部进展标记为整个 E2E 任务完成。

---

# 2026-12-05 — 从已解析 VBA 模块调用 HostObject 成员

- 新增 `TestHostObjectMemberInvocationFromParsedVBAProcedure`：使用真实 VBA 模块源码 `Public Function Calculate(ByVal target As Object) As Long`，经 Lexer、Parser、`ParseModule`、模块注册后执行 `Calculate(obj)`，由 VBA 过程体调用 Host 对象的 `Add(19, 23)`，预期结果 42。
- 该测试覆盖源码解析、过程注册、Object 参数绑定、Host 成员调用分派，不再仅依赖手工 AST 构造或独立表达式测试。
- 提交：`bddb9334738ef4405deb27ff1e49e8582da29395`。Run `47376325502`（#5350）failure；Job `145192269877` 的 `steps=null`、`logs_url=null`，没有测试执行证据。不得视为源码失败或测试通过。
- 本地未执行 gofmt / 定向测试 / `go test ./...` / `go vet ./...`。
- 下一步：扩展真实源码路径到 Host 默认成员和索引属性 Get/Let/Set，并验证 VBA 源码中 ByRef 参数的引用回写和失败恢复；先解决 Actions Runner 启动问题，或在可信 Go 1.23 环境验收。

---

# 2026-12-05 — Host ByRef Variant 数组 ElementTypeIdentity 别名冲突

- 新增 `TestStandardModuleHostByRefVariantArrayAliasElementIdentityMismatchRejectsBeforeRead`：两个 Variant 数组 ByRef wrapper 使用相同 Host identity、bounds 和 element default，但 `ElementTypeIdentity` 指向不同 Project/UDT 声明；必须在 Host storage Read/Write 前拒绝。
- 两个 wrapper 的 identity 均断言只采样一次。Variant 参数允许保留元素声明身份 metadata，因此该测试直接覆盖 alias metadata 比较，而不依赖 Long/UDT 参数声明预检先行拒绝。
- 提交：`bfc924785dba41a9b1491d9f815bafbc7b82a4cc`。Run `47375708003`（#5345）failure，Job steps/logs_url 为空；尚无 Go 测试执行证据。
- 先前新增的 Fixed metadata 冲突入口测试提交 `00288cd`，Run `47375291340`（#5341）同样 runner_id=0、steps=[]、logs_url=null。当前 CI 工作流文件本身启用且配置了 ubuntu-latest / Go 1.23；失败发生在 Runner 启动之前，需检查仓库 Actions 权限/额度/服务状态。
- 下一步：继续检查 HostObject 成员调用路径与真实 VBA 源码编译入口；CI 可诊断前所有新回归保持待验收。

---

# 2026-12-05 — Host ByRef 数组 Fixed metadata 别名冲突

- 新增 `TestStandardModuleHostByRefArrayAliasFixedMetadataMismatchRejectsBeforeRead`：两个不同 Host wrapper 具有相同 identity、相同数组 bounds/element default，但 Fixed metadata 分别为 false/true；调用必须在 Host storage Read/Write 前拒绝。
- 测试还验证两个 wrapper 的 identity 均只采样一次。
- 代码/测试提交：`00288cd2bab197a4aa67128f1d9814f66c1cbf3a`。当前未返回 push workflow run，尚无测试结论；未执行本地 Go 测试。
- 之前 CI Runs `47374721449`（#5336）和 `47374807822`（#5337）均 failure，Job steps/logs_url 为空，无法诊断为源码错误或 Runner 错误。
- 下一步：继续覆盖 Host 数组 ElementTypeIdentity / ObjectTypeName / ObjectTypeIdentity 声明冲突；随后转向真实 VBA 源码驱动的 Host 成员/索引属性调用。所有新测试必须等待可诊断 Go 1.23 CI 验收。

---

## CI 追加核验 — 2026-12-05

- 修正后的代码提交 `6138625f804ba0a40d77a07426da7698e319a7d0` 对应 Run `47374721449`（#5336）failure；文档更新提交 `b5f391eca4e5cf4640a38383d223022cf292fcbe` 对应 Run `47374807822`（#5337）failure。
- 两个 Job 均为 `Test (Go 1.23)`，但 GitHub 返回 `logs_url=null`、`steps=null`；与此前 runner/job 不可诊断现象一致。无法判定源码是否进入 checkout/build/test 阶段。
- 本地未运行 Go 测试。不得将该轮测试标为通过；下一步应先修复/恢复可诊断的 Actions runner/job 配置，或在有 Go 1.23 环境的可信执行器上运行 gofmt、定向测试、`go test ./...`、`go vet ./...`。

---

## 2026-12-05 — Host ByVal/ByRef alias 测试校正与 CI 状态

- `20afbaa` 新增 ByVal/ByRef 相同 identity 隔离测试；检查调用后参数快照时发现 Host API 只回填 ByRef 输出，ByVal 的输入快照保留在被调过程内部，不应断言 `updated[0].Value` 是读取后的值。
- 已修正测试，只验证 ByRef 更新快照；修正提交 `6138625`。
- Run `47374491899` 对 `20afbaa` 报 failure，但 Job steps/logs 为空，无法判断测试是否执行。对修正提交 `6138625` 暂未查到 push run；仍待 CI。
- 下一步：检查修正提交 CI；取得可诊断结果后再继续扩大 Host alias metadata 测试矩阵。不要把未执行的测试或无法诊断的 CI 标记为通过。

---

# 2026-12-05 — Host ByVal / ByRef alias 隔离

- 新增 `TestStandardModuleHostByValReferenceDoesNotJoinByRefAliasGroup`：ByVal 和 ByRef Host wrapper 即使声明相同 identity，ByVal 仍作为值快照读取，不采样 identity、不进入 ByRef stage、不写回；ByRef identity 恰好采样一次并写回一次。
- 提交：`20afbaa`。关联 Go Actions Run `47374491899`（run #5332）已创建，当前 queued；未取得测试结果。
- 前一提交 `26c2b62` 的 Run `47374028551` 在重跑后仍报告 failure，但 job steps/logs 为空，日志下载 BlobNotFound；仍无法归因源码或 Runner。不得将相关测试标记为已验收。
- 下一步：检查当前 Run 是否能取得可诊断 job steps/logs；随后继续完善 Host alias metadata 矩阵和真实 VBA 源码驱动的调用覆盖。

---

## CI 补记 — 2026-12-05 Host ByRef 数组别名 metadata 预检

- 代码提交 `26c2b6210a9f0720d564f724d2e09f3061cab461` 对应 Actions Run `47374028551` 首次结论 failure；Job `145184231648` 的 steps 为空、logs_url 为空，日志下载返回 BlobNotFound，无法判断测试是否实际执行。
- 已请求重跑该 Job，GitHub API 返回成功；重跑后的 Run 当前重新进入 queued，尚无结果。
- 不得将该测试或本轮代码标记为通过。下一步先检查 Run `47374028551` 的重跑状态和日志。

---

# 2026-12-05 — Host ByRef 数组别名 metadata 冲突预检

- 新增 `TestStandardModuleHostByRefArrayAliasMetadataMismatchRejectsBeforeRead`：两个不同 Go wrapper 声明同一 `ArgumentReferenceIdentity`，但提供不同数组 bounds metadata；调用必须在任何 Host storage Read/Write 前拒绝。
- 测试同时断言每个 ByRef wrapper 的 identity 只采样一次，防止预检和 staging 使用不同身份快照。
- 代码/测试提交：`26c2b62`。本轮尚未取得可诊断的 Go CI 结果，也未执行本地 Go 测试；不得视为验收通过。
- ParamArray extras 和 ByVal 参数不进入 ByRef alias identity 采样路径；本轮未改变该行为。
- 下一步：检查 CI 对本提交的 push run；通过后继续补真实 VBA 源码驱动的 Host 成员/索引属性别名测试，并设计显式 Host 批量事务能力，不能把普通引用的恢复写入描述为原子事务。

---

# 2026-12-05 — Host identity 单次采样

- 每个有效 ByRef Host 引用的 `ArgumentReferenceIdentity()` 在调用预检时只采样一次；快照被复用于别名类型/数组 metadata 校验及 stage 分组。
- 这样避免同一次调用内重复向 Adapter 查询 identity，确保 preflight 和 commit 阶段对 alias 的理解一致。Identity 仍须由 Host Adapter 保证调用期间稳定。
- 测试验证两个不同 wrapper 共享同一 identity 时，各自 identity 方法只调用一次，同时只通过首个 wrapper Read/Write 一次。
- 提交：`b3e9919`、`e63d428`。尚未取得本轮可诊断的 CI 或本地 Go 测试结果。
- 下一步：增加同一 identity 的数组 wrapper metadata 不兼容预检测试，并审查 ParamArray/ByVal 引用是否应参与 identity 采样；随后再推进显式 Host 批量事务协议。

---

# 2026-12-05 — Host 引用 identity 与包装器别名

- 补充不同 Go wrapper 对同一 Host storage 的别名覆盖：相同 `ArgumentReferenceIdentity` 只建立一个 stage，首个引用 Read/Write 各一次，其余 wrapper 不重复触发 Host I/O；所有参数快照共享最终值。
- `runtime.ArgumentReferenceIdentity` 注释明确 wrapper 可互换视图、identity 的稳定性/唯一性及错误复用风险。Host Adapter 必须保证相同 identity 指向同一底层位置且读写语义一致。
- 提交：`3bdd56c`、`48ac7a4`。测试尚未在可诊断的 CI Runner 或本地执行。
- 下一步：继续验证 identity 分组与数组 metadata 预检之间的边界，并设计显式批量事务能力；不能仅凭 identity 相同就推断 Host 支持原子 Commit/Rollback。

---

# 2026-12-05 — Host 存储一致性状态

- `HostArgumentWriteError.StorageMayBeInconsistent()` 为调用方提供直接的风险判断：任一恢复失败即为 true；全部恢复写入成功为 false。
- 注意 false 仅代表恢复调用成功，不保证外部观察者未见过中间写入，也不意味着跨引用原子性。真正原子提交仍需 Host 侧事务协调器。
- 测试覆盖回滚失败/成功两种状态。
- 提交：`ac52651`、`289d3cc`、`cca6da7`。未执行本地 Go 测试，CI 状态待核验。
- 下一步：在引入事务 API 前先把引用 identity、别名去重、写回顺序与 Host adapter 能力边界梳理清楚；事务接口应由 Host 显式提供，不改变普通 ArgumentReference 的兼容性。

---

# 2026-12-05 — Host 事务错误链完善

- Host 写回错误实现 Go 多错误展开，主写入失败与所有恢复失败均参与 `errors.Is` / `errors.As` 遍历。
- 每项 `HostArgumentRollbackError` 继续 unwrap 到 Host adapter 原始错误，保留错误链的可诊断性。
- 集成测试增加 `errors.As` 提取回滚失败对象的断言。
- 提交：`aaea4c2`、`3c51f44`、`f34f5d5`。CI 仍受 GitHub runner/job 无 steps 问题影响，没有本地测试结果。
- 下一步：设计事务协调能力时区分单引用恢复与多引用原子事务；不要让普通引用接口隐式承诺事务性，也不要把多个独立引用的 Commit 失败伪装成全局原子回滚。

---

# 2026-12-05 — Host ByRef 事务错误结构化

- Host 写回失败改为 `*HostArgumentWriteError`，含 `InputIndex`、`Cause`、`RollbackErrors`，并实现 `Unwrap()`；上层可通过标准 errors API 检查底层错误。
- 回滚错误不再只拼接在字符串中，而是可逐项读取参数位置与原始错误。文本诊断仍包含原有上下文。
- 新增结构化错误测试，覆盖写回失败且恢复也失败的双重故障。
- 提交：`e3996b5`、`bf0443d`。尚无可用 CI 或本地测试执行结果。
- 后续优先：为 Host adapter 定义显式事务/恢复能力契约，并进一步处理重复引用与多引用共享事务边界。

---

# 2026-12-04 — Host 数组部分写入失败恢复

- Host 测试 double 支持“外部存储已经被写入、Write 随后才返回 error”的部分副作用场景。
- 新增 `TestStandardModuleHostByRefArrayPartialWriteFailureRestoresOriginal`，验证失败引用本身也必须恢复，而不仅仅回滚此前成功提交的引用；检查原数组值与 bounds/metadata bounds。
- 连同此前两个测试，覆盖 ReDim Preserve 单数组回滚、多 Host 数组事务回滚、部分写入失败回滚。
- 提交：`becb745`、`3cc7f8d`、`30c18e6`。CI 当前不可诊断：可见 run `47371241889` / `47371308185` 立即 failure，job `runner_id=0` 且无 steps，日志 BlobNotFound。新提交暂未关联到 push run；没有本地 Go 测试结果。
- 下一步应审查恢复写入本身失败时的错误聚合与 Host adapter 事务能力边界；不能承诺对不可逆外部副作用实现绝对回滚。

---

# 2026-12-04 — Host ReDim Preserve 事务回滚测试

- 增加单数组 `ReDim Preserve` Host 写回失败回滚测试，覆盖数组内容与 bounds/metadata 恢复。
- 增加双数组事务测试：第一个数组提交成功、第二个数组写回失败，要求两者都回滚到原内容和原 bounds；检查两引用各自 Read 1 / Write 2。
- 测试提交：`becb745`、`3cc7f8d`。当前尚未获得 CI 或本地 Go 测试结果。
- 下一步应重点审查 Host `Write` 返回错误时是否允许部分副作用，以及恢复失败的错误聚合/可观测性；Host adapter 必须实现可靠的原值恢复语义，解释器无法替外部系统撤销不可逆副作用。

---

# 2026-12-04 — Host 对象数组声明元数据约束

- `ArrayArgumentMetadata.Validate()` 现在要求对象元素类型名称与 declaration identity 成对出现，并要求对象数组默认元素为 `Nothing`；在不读取 Host 存储的前提下拒绝不完整/错误默认值。
- 新增 runtime 元数据正反例测试；测试提交 `1c4fed4`，随后将错误默认值构造改为确定的 String Variant（`70dfc65`）。实现提交 `c39bef9`。
- 下一步：CI 可诊断性与 Host 数组 ReDim Preserve 的 staged write/rollback。当前没有本地 Go 工具链测试结果，不能宣称通过。

---

# 2026-12-04 — Host 固定对象数组 Erase

- 新增 `TestStandardModuleHostByRefFixedObjectArrayErasePreservesDeclarationAndNothing`，通过真实标准模块 Host ByRef 调用执行固定 `Range()` 对象数组的 `Erase`。
- 验证 fixed allocation/bounds、对象类型名称与 declaration identity 保留，元素重置为 `Nothing`，Host Read/Write 各一次。
- 提交：`5b9a0c5`。
- CI 注意：前一组 Enum/UDT 测试对应 Actions run `47369918360` 两次执行均失败，但 GitHub 未返回 job steps，下载日志接口报 BlobNotFound；目前无法归因。新提交未查到关联 workflow run，未有本地 Go 工具链结果。下一轮优先建立可诊断的 CI 反馈，再推进 ReDim Preserve 写回原子性，不应把这些测试描述为已通过。

---

# 2026-12-04 — Enum/UDT Erase 测试 CI 排查

- Actions run `47369918360` 的首轮 `Test (Go 1.23)` job 状态为 failure，但 job steps 为空，日志下载返回 BlobNotFound，当前没有足够证据归因于代码或 Runner。
- 已调用 GitHub 仅重跑失败 job，API 返回 success；重跑结果尚未出现。后续应先检查重跑 job 状态和日志，再决定是否修改测试。

---

# 2026-12-04 — Host 固定 Enum/UDT 数组 Erase 身份回归

- 新增 `TestStandardModuleHostByRefFixedEnumArrayErasePreservesDeclarationIdentity`：使用实际 Enum 声明及带 identity 的 Long 默认值，通过 Host 标准模块 ByRef 入口执行 `Erase values`；检查所有元素重置后仍携带同一 Enum name/identity，bounds 与 metadata identity 保持不变。
- 新增 `TestStandardModuleHostByRefFixedUDTArrayErasePreservesDeclarationIdentity`：使用实际 UDT 声明及带 identity 的结构默认值，执行相同生命周期；检查每个元素的 UDT name/identity、字段默认值、bounds 和 metadata identity。
- 两项测试均检查 Host 引用仅 Read 一次、Write 一次。
- 提交：`817e072`（测试初版）、`8ec1406`（Enum identity 接收修正）、`fbbdcf4`（改用 runtime `Fields()` accessor）。
- Actions push run `47369918360` 已创建，状态 queued；没有本地 Go 工具链结果，不能宣称编译或通过。
- 下一步：查看该 Actions run 的实际 job/测试结果；若通过，再推进 Host 固定对象数组 Erase 的声明身份及 Nothing 默认值，或开始覆盖 ReDim Preserve 失败路径的 Host 元数据原子性。

---

# 2026-12-04 — Host ByRef 固定数组 Erase 回归

- 新增 `TestStandardModuleHostByRefFixedArrayEraseRetainsBoundsAndResetsElements`，覆盖标准模块 Host ByRef 固定数组的语句级 `Erase`。
- 与动态数组 Erase 后解除分配的既有测试形成对照：固定数组必须保持原 bounds/分配状态，并将每个元素重置为元素声明默认值；Host 侧 bounds 元数据在一次 Read/Write 生命周期后保持一致。
- 提交：`28c2682`。
- 当前只完成测试代码与文档记录；没有本地 Go 工具链结果，且查询不到该提交对应的 push workflow run。不得宣称测试编译或通过。
- 下一步：继续覆盖固定 Enum/UDT 数组经 Host ByRef Erase 后的声明身份恢复，再补充 Host ByRef 多目标 ReDim/Erase 的提交失败与回滚边界；之后再推进真实 VBA 源码端到端的宿主调用。

---

## 2026-12-04 — Host 动态数组 ReDim Preserve / Erase 集成测试

- 提交 1e2d098：新增 Host-owned ByRef 动态数组的 `ReDim Preserve` 与 `Erase` 集成测试。
  - Preserve 测试使用非零下界，扩展数组后验证原有元素保留、新增范围可写入，并验证一次 Host 写回。
  - Erase 测试验证动态数组解除分配，同时保留 Long 元素默认值。
- 测试 Host reference 在成功写回时同步更新 bounds metadata，使下一次调用的 metadata 描述当前数组分配状态。
- 测试尚未实际执行，需等 CI Runner 分配后验证。不能据提交即宣称 Host 动态数组生命周期已经通过验收。

---

## 2026-12-04 — 多维、非零下界 Host 数组测试

- 提交 d1f7776：新增 Host ByRef 数组集成测试，使用二维 Long 数组，两个维度分别为 -1..0 和 2..3；VBA 过程写入 `values(-1, 2)` 与 `values(0, 3)`，验证真实下标读写和单次 Host 写回。
- 该提交只增加测试覆盖，不代表 Host 数组上的 `ReDim Preserve` 或 `Erase` 已支持。
- 测试尚未实际运行；CI 需等待 Runner 正常分配后才能确认。

---

## 2026-12-04 — Host ByRef 数组生命周期集成测试

- 提交 5e6bd78：新增通过 `InvokePublicProcedureWithHostArguments` 调用的 Host-owned ByRef 数组集成测试，覆盖元素修改写回、相同引用身份的两个 ByRef 数组参数共享 stage 且只写回一次、Host 写入失败后恢复原数组。
- 提交 5708c20：将测试数组元素赋值改为 runtime 正式 API `SetArrayAt`。
- 当前这些测试尚未实际执行。最新 Actions Run 47368821660 为 failure，但 Job 的 `runner_id=0`、`steps=[]`，说明 Runner 未分配，不能据此认定 Go 编译或测试断言失败。
- 后续优先在可用 Go Runner 上执行完整测试；通过后继续扩展非零下界、多维数组，以及 Host 引用上的 ReDim/Erase 行为测试。

---

## 2026-12-04 — Host 数组别名 UDT 名称一致性

- 提交 91e0983：`equalHostArrayMetadata` 比较 UDT 元素默认值时，同时核对规范化后的声明名称和 project-scoped identity；此前只比较 identity。
- 提交 83ef794：新增回归测试，两个 UDT metadata 即使 identity 相同，只要声明名称不同，也不能视为同一 Host 数组存储契约。
- 本轮补齐的是别名预检的一致性，不等于 Host 数组写回、rollback 或完整生命周期已验收。测试尚未执行，CI Runner 分配问题仍需解决。

---

## 2026-12-04 — Host 数组实际存储的 UDT 名称校验

- 提交 0237ff6：Host 数组快照验证 UDT 元素时，除 project-scoped identity 外，同时核对 UDT 声明名称。避免 malformed Host storage 使用相同 identity、不同类型名的 UDT Variant 绕过检查。
- 提交 2af2634：抽取 `equalHostArrayElementDeclaration`，集中比较元素默认值携带的 Variant subtype、Enum 声明名称/identity、UDT 声明名称/identity。
- 提交 8a56395：新增直接回归测试，覆盖 Enum 名称/identity 与 UDT 名称/identity 不一致，尤其覆盖“identity 相同但 UDT 名称不同”。
- 尚未完成完整 Host ByRef array lifecycle 验收；当前 CI 没有分配 Runner，测试没有实际运行。

---

## 2026-12-04 — Host 数组 ElementDefault 声明身份闭环

- 提交 510b243：修复 Enum/UDT 数组 metadata 的身份不一致漏洞。此前 `ElementTypeIdentity` 可以匹配当前参数声明，但 `ElementDefault` 本身却携带另一个 Project 的 Enum/UDT identity；后续 storage 校验只对比 storage 与这个错误 default，可能错误放行。现在 preflight 同时校验 ElementTypeIdentity 与 ElementDefault 内部的声明名称/identity。
- 提交 55f1a19：增加 Enum/UDT 两类伪造 metadata 回归用例，确保“正确的独立 identity 字段 + 错误的 ElementDefault identity”会被拒绝。
- 此修复补齐 metadata 内部一致性，不代表 Host ByRef 数组完整生命周期已经验收。后续仍需端到端验证 Host 读取次数、元素写回、别名、ReDim/Erase 和失败回滚；CI Runner 未分配时不能声称测试通过。

---

## 2026-12-04 — Host 数组别名 metadata 一致性

- 提交 cce1027：同一 Host reference identity 被多个 ByRef 数组参数引用时，除了校验参数声明类型，还必须保证所有参数看到同一份 storage contract。现在在第一次 Host Read 之前比较 Fixed/Dynamic、Bounds/rank、元素 Variant subtype、Enum/UDT identity、Object 元素类型及 identity。
- 提交 1946d57：新增 metadata 一致性回归测试，覆盖 Bounds、rank、Fixed、元素 subtype、Enum identity、Object identity 差异；同时补齐此前 Enum/UDT 测试使用 semantic 包但缺少 import 的问题。
- 此轮仍未完成 Host 数组端到端生命周期验收。下一步必须实现/测试同引用多参数共享、元素写回、ReDim/Erase、写回失败回滚，并确认 Host 读写次数。Actions Runner 未分配时不能声称测试通过。

---

## 2026-12-04 — Host ByRef Array 首轮 staging

- 提交 26852a0：Host ByRef 数组参数开始接入现有事务 staging。要求参数引用实现 `runtime.ArrayArgumentReference`；先读取并验证声明 metadata，再读取 Host storage。
- 单次 snapshot 后校验实际值必须为 Array，Bounds、元素 Variant subtype、Enum/UDT declaration identity 与 metadata 一致。数组参数使用带 `arrayDeclared`、Fixed/Dynamic、element default 和 Object element declaration 信息的 interpreter cell，复用既有 alias/stage/write-back/rollback 路径。
- 提交 9ec0ed8：补强 snapshot storage 的 Enum/UDT 元素身份核对，并避免先构造标量 cell。
- 当前仅完成首轮实现，未测试验收。必须补齐 Host ByRef 数组端到端测试：读次数、数组元素修改写回、同引用多参数 alias、ReDim/Erase、storage 与 metadata 不一致、写回失败回滚。未完成前不得宣称生产可用。
- GitHub Actions Runner 当前未分配（`runner_id=0`、`steps=[]`），测试尚未执行。

---

## 2026-12-04 — 下一轮：Host Array Enum/UDT 身份预检测试

- 提交 2971af8：为 `validateHostArrayArgumentMetadata` 增加 Enum 与 UDT 声明身份测试。覆盖同一声明身份可通过、跨声明同名类型拒绝、缺失 `ElementTypeIdentity` 拒绝。
- 测试使用真实模块注册和当前模块声明解析，不仅测试字符串比较。
- 本轮仍未获得可用 Go Runner，测试尚未执行；必须在 CI Runner 恢复后确认编译与全量测试。
- 下一步进入 Host ByRef 数组调用链设计：先扩展调用前预检和参数绑定计划，明确数组 metadata / rank / storage 读取时机，再实现单次快照、别名共享、写回和回滚。保留未支持路径保护，直到完整生命周期测试通过。

---

## 2026-12-04 — 下一轮：Host Array Enum/UDT 元素声明身份与 ByRef 数组生命周期

- 提交 36f7485：`validateHostArrayArgumentMetadata` 在已有 subtype、rank、fixed/dynamic、Object 元素检查之外，补充 Enum/UDT 元素的声明身份校验。只要当前声明解析器能得到 Enum/UDT identity，Host 的 `ElementTypeIdentity` 必须完全一致；缺失或跨 Project 同名异声明均在 Host storage Read 前拒绝。
- 该提交只收紧 metadata preflight，不代表 Host-owned ByRef 数组调用已经支持；`InvokePublicProcedureWithHostArguments` 仍保留明确的 unsupported guard。
- 本轮未运行 Go 测试，不能宣称验证通过。后续先补 resolver-backed Enum/UDT identity mismatch 测试，再设计 Host ByRef 数组完整的 metadata → Read → stage/alias → Write/rollback 生命周期。
- 不要在数组声明 metadata、实际 storage shape、aliasing 和事务写回全部覆盖前移除 unsupported guard。

---

## 2026-12-04 — 下一轮：类模块 ByRef 运行时冲突测试与源码入口

- 本轮修复 Host ByRef 声明身份预检的类模块作用域：hostByRefParameterTypeKeyForClass 在类型 key 计算期间临时建立 class module declaration scope，包含 Project identity、UDT 声明及身份，并恢复调用方 currentModule（5efd71f）。
- lookupEnumType 现在优先处理活动模块自己的 Enum，保证类模块 Private Enum 不被其他模块同名 Public Enum 捕获（d38381b）。
- 测试 e574df9 覆盖两个 Project 的同名类模块 Private Enum/UDT，确认类型 key 不同且解析成功，同时确认 currentModule 不泄漏。
- 下一步补真正 invokeNamedProcedure Host ByRef alias group 测试：同一 Host 引用身份绑定 class procedure 中两个不同私有声明类型，必须在 Read 前拒绝；相同私有类型则允许正常共享。检查 classDefinition.projectIdentity 在注册/创建类实例流程中是否始终准确。
- 再补 VBA 源码 Parse/Execute 路径的 ByRef alias 场景，以及跨 Project 引用类型导入 fixture。
- 固定长度 String 与数组 bounds 仍按 AST 节点身份保守比较，之后可支持仅静态整数字面量的规范化。
- 本地没有 Go 工具链结果；本轮 CI 状态待查。

---

## 2026-12-04 — 下一轮：跨项目 ByRef 运行时拒绝与源码端到端

- 新增 TestHostByRefParameterTypeKeySeparatesSameNamedTypesAcrossProjects（cb30a95）：两个独立 EvaluationContext 分别注册相同模块名、同名 Enum/UDT，但 project identity 不同；断言类型 key 不同且均解析成功。
- 该测试只验证 declaration key，不是跨项目 Host 调用端到端验证。下一步应构造可共存的引用类型导入/模块环境，验证同一 ArgumentReferenceIdentity 传给两个声明身份不同的 ByRef 参数时，在任何 Host Read/Write 前拒绝。
- 审查 class procedure 的身份解析上下文：invokeBound 将 currentModule 置 nil。对公开类型目前可通过唯一可见声明解析；若存在同名歧义必须 fail closed。评估是否应让 Host ByRef 预检显式使用 o.class.module 与 o.class.projectIdentity 作为声明 owner，避免依赖全局唯一性。
- 再补真实 VBA 源码 Parse/Execute 路径的 ByRef alias 场景，覆盖同一变量绑定两形参、声明类型冲突和命名参数重排。
- 固定长度 String 表达式与数组 bounds 仍保守按 AST 节点身份比较；后续可支持安全的整数常量规范化。
- 本地无 Go 工具链测试结果；CI 状态需按最新 commit 查询。

---

## 2026-12-04 — 下一轮：跨 Project 自定义类型身份集成与源码级 ByRef 测试

- 最新实现提交 13f0261：ByRef alias 声明签名接入 EvaluationContext 的现有类型身份解析。Enum 使用 declaredEnumType 的 Project/Module/Enum identity；UDT 使用 declaredUDTType + userTypeIdentity；Class 使用 declaredObjectIdentity。
- 未解析的自定义类型、外部对象类型不再按名字直接判等，而使用声明 AST 节点身份 fail closed。测试提交 c2079e7：分别创建的 TypeReference 对同一 UDT/Enum 得到稳定相同 key；未知同名自定义类型得到不同 key。
- 下一步构建两项目同名 UDT/Enum 的 resolver integration fixture，确认 project identity 进入 type key，跨项目别名在 Host Read 前被拒绝；再验证同项目相同声明仍允许。
- 需要关注 class procedure 调用时 currentModule 是否设置正确；Host 注册 procedure 可能没有 module frame，若解析不到 Private UDT/Enum 应继续 fail closed，而不是退化为名称匹配。
- 后续增加真实 VBA 源码 Parse/Execute 的 ByRef alias 测试，覆盖同一变量传入两个 ByRef 参数、跨声明类型别名冲突，以及命名参数重排。
- 固定长度 String 长度表达式和数组 bounds 目前仍按 AST 节点身份保守比较；可在之后加入仅限静态整数常量的规范化，不能执行任意表达式来决定别名类型兼容性。
- 本地未运行 Go 工具链；CI 尚待查询本轮提交的 workflow run，不能宣称测试通过。

---

## 2026-12-04 — 下一轮：UDT/Enum identity 与 ByRef 类型签名

- ByRef alias preflight 已提交：5b18ac8；冲突矩阵测试：d123d60、6f78843、947e072；Runtime identity 契约注释：e481202；对未归一化数组 bounds / 固定长度 String 表达式进一步 fail closed：d066de5。
- 当前同一非空 ArgumentReferenceIdentity 的 ByRef 参数必须声明类型签名一致，冲突在 Host 引用 Read 前拒绝。测试覆盖 Long/Double、Long/Variant、Object/Variant、Long scalar/array，并断言 Read/Write 为 0。
- 下一步不要只比较类型名：研究现有 declared UDT / Enum identity resolver，把 Project identity 纳入 ByRef type key。若暂时无法无歧义解析，遇到自定义类型 alias group 应保守拒绝，不可将跨 Project 同名类型视为相同。
- 对数组 bounds 与固定长度 String 长度表达式，目前使用 AST 节点身份保守拒绝不同声明节点；下一步可评估安全的常量规范化，无法静态证明相同时继续 fail closed。
- 后续补充真实 VBA 源码 parse/execute 的 ByRef alias 测试，以及 Host Adapter 端可选 storage type metadata 的设计评估。
- CI Run 47356968625 / Job 145123971151 failure；steps/logs_url 均缺失，日志 BlobNotFound。本地未运行 Go 工具链，不能声称测试通过。

---

## 2026-12-04 — 下一轮：完善 Host ByRef 声明类型契约

- 本轮提交 5b18ac8：在 Host 引用 Read 之前，按 ArgumentReferenceIdentity 对同一物理位置的 ByRef 形参声明类型做预检；无 Host 静态类型元数据时，只允许声明签名一致的 alias group。
- 测试提交 d123d60、6f78843、947e072 覆盖 Long/Double、Long/Variant、Long scalar/array、Object/Variant；冲突时断言 Read/Write 均为 0。e481202 更新了 runtime 引用身份契约说明。
- 已有相同 Long 声明的别名路径测试覆盖通过逻辑，但本环境没有 Go 工具链，CI 还未对最新提交返回 run；不得宣称测试通过。
- 当前类型签名仍有保守/未完成边界：固定长度 String 只标记 unresolved，尚未比较长度表达式；UDT/Enum 同名异 Project identity 尚未编码到签名；数组当前比较元素类型和维度数量，尚未比较具体 bounds。下一步先完善这些声明身份信息，或在信息不充分时进一步 fail closed。
- 随后评估是否需要可选 Host storage type metadata 接口；若引入，需定义稳定格式、类型身份与数组形状，不得用 Variant 当前值推断。
- 再补真实 VBA 源码调用入口的 ByRef alias 场景，确保 Host API 与解释器源码调用共享同一参数绑定语义。

---

## 2026-12-04 — 下一轮：ParamArray 源码端到端与 ByRef 类型契约

- 显式 Missing 已修复：`693dab3`；测试 `630d913` 验证显式 Missing Optional ByRef 不读取/写回附带 Host 引用，后续 ByRef 参数仍保持正确位置和写回。
- Optional 默认常量表达式：`32309f9`，测试验证 Optional ByRef 参数省略后使用默认值，但默认值属于被调过程本地，不要求 Host 引用；后续显式 ByRef Host 引用正常更新。
- ParamArray 边界：`98baf33`，覆盖零 extras 和拒绝命名绑定 ParamArray，非法绑定发生在任何 ByRef 引用读取之前；此前 `aba65d3` 覆盖多个 extras。
- 下一步将上述 Host API 场景提升到真实 VBA 源码 parse/execute 路径：Optional positional Missing、命名参数跳过 Optional、ParamArray 零/多个 extras，以及非法 ParamArray 命名调用不得产生副作用。
- 随后设计同一 Host ArgumentReferenceIdentity 绑定不同声明类型的契约。Host 引用当前只声明身份，不声明静态 VBA 存储类型；建立 Long/Double、Long/Variant、Object/Variant、数组/标量矩阵，先决定元数据扩展还是在声明冲突时 fail closed，不能按 Variant 当前值猜测。
- CI Run `47355886159` / Job `145120151715` failure，但没有 steps/logs_url；无法判断是否实际执行 go test。本地未运行 Go 工具链。

---

## 2026-12-04 — 下一轮：Optional 默认表达式与 ParamArray 完整边界

- 显式 Missing 修复已提交：`693dab3`。Optional ByRef 形参对应的 HostCallArgument.Value 为 `runtime.Missing()` 时，不能读取/写回即使附带的 ArgumentReference；否则会把缺省参数错误转换为真实 Host 存储。
- 对应测试提交：`630d913`，验证 Missing 引用 Read/Write 均为 0、原值不变，后续 ByRef 参数仍正常写回，updated 快照保留 Missing。
- 下一步：补 Optional 默认表达式在 Host class procedure 中的求值上下文（所属 class/module，不应意外读取 caller 的局部变量），并覆盖默认表达式错误传播与默认值 ByRef 的 forced-ByVal 生命周期。
- 补 ParamArray 0 extras、多个 extras、在 ParamArray 后传命名参数、显式向 ParamArray 名称传参等边界；验证非法组合在执行过程体前拒绝，且不触碰已传入 ByRef Host 引用。
- 之后再进入同一 identity 不同 ByRef 声明类型契约设计，建立 Long/Double、Long/Variant、Object/Variant、数组/标量测试矩阵；当前 Host ArgumentReferenceIdentity 只描述身份，不描述静态存储类型，不得用 Variant 当前值推断类型。
- 最新测试提交 `630d913` 尚未返回 workflow run；本地未执行 Go 工具链。不要宣称测试通过，先跟进 CI 的真实 runner/steps。

---

## 2026-12-04 — 下一轮：Missing 语义与 ByRef 声明类型契约

- 本轮新增 Optional/ParamArray 组合测试提交 `aba65d3`：省略 Optional Variant ByRef 后传后续命名 ByRef 参数；ParamArray extras 与首个 ByRef 引用混用，验证 ParamArray 不参与引用暂存。
- 已有事务失败测试提交 `a73fc15`、`ac0aa5e`：Host Write 失败回滚、回滚失败错误上报、过程执行错误不提交任何 Host 引用。
- 下一步补显式 `Missing` 与 Optional 默认值表达式：区分 omitted Optional、显式 Missing（若当前 Host API 能表示）和真正传入 Variant Empty/Null；核对更新参数快照和位置映射。
- 补 ParamArray 零个/多个 extras、位置参数转命名参数后的非法额外参数、ParamArray 不能被命名绑定等边界，避免仅覆盖两个 extras 就视为完整兼容。
- 随后处理同一 ArgumentReferenceIdentity 被不同 ByRef 声明类型共享的问题。AST TypeReference 有 Name/IsObject/IsVariant/FixedLength，Parameter 有 IsArray；当前 Host 引用契约没有静态存储类型。不可猜测类型兼容规则；先确定是否扩展可选存储类型接口，或对冲突声明 fail closed，并建立 Long/Double、Long/Variant、Object/Variant、数组/标量矩阵。
- CI 仍无可观测 Go Runner：Run `47355025878` Job `145117133198` 无 steps，日志 BlobNotFound；`aba65d3` 暂无 workflow run。本地未运行 Go 测试。

---

## 2026-12-04 — 下一轮：Optional/ParamArray 与 ByRef 引用类型契约

- 已完成 Host ByRef 共享 staging 的重复旧逻辑清理（`412ac2f`），Property Get/Let/Set 三条 Host API 路径的索引参数别名测试（`47ba8d8`、`f606e2d`）。
- 新增写回事务边界测试（`a73fc15`、`ac0aa5e`）：第二个独立引用提交失败时恢复先前已提交引用；回滚本身失败时错误必须显式包含 rollback argument；过程体抛错时不应对任何 Host 引用 Write。
- 下一步先覆盖 Optional 参数省略、显式 Missing、命名 Optional 跳过、ParamArray extras 与 ByRef 引用混用；验证未绑定参数与 ByVal 参数绝不加入 alias group，且原始参数位置快照正确。
- 再研究同一 identity 绑定不同参数声明类型时的合法性。AST `TypeReference` 包含 Name、IsObject、IsVariant、FixedLength，Parameter 另有 IsArray；Host ArgumentReference 当前只声明存储身份，不声明存储的静态 VBA 类型。不要仅凭 Long/Variant 或 Object/Variant 的名称推测兼容性；优先考虑增加可选 Host 存储类型元数据契约，或者在信息不足时明确拒绝同 identity 的声明冲突。先写规范/测试矩阵，再实现。
- 最后把 Host API 测试推进到真实 VBA 源码执行入口。CI Run `47355025878` / Job `145117133198` failure，steps 为空且日志 BlobNotFound；本地没有 Go 工具链执行证据，所有新测试仍待实际执行验收。

---

## 2026-12-04 — 下一轮：Host ByRef 别名类型约束与失败恢复

- 已删除 `invokeNamedProcedure` 中重复残留的旧 ByRef staging/commit 路径；当前只保留按显式 ArgumentReferenceIdentity 分组的共享暂存和单次提交。成功后更新原始 supplied 参数快照。
- Property Get/Let/Set 的 Host API 测试均已覆盖同一引用作为两个 ByRef 索引参数：Get 验证返回值和快照，Let/Set 验证 named 参数乱序和写回一次。
- 重点审查不同声明类型的 ByRef 参数是否能错误地共享同一 Host identity：当前每个形参有自己的 typed cell，但底层 group.value 是单一 Variant；需要明确 VBA 对不兼容 ByRef 类型（如 Long 与 Double）的拒绝规则，并在调用执行前完成类型/声明身份兼容检查，避免写入顺序决定转换结果。
- 再补写回失败测试：第二个独立引用提交失败时，首个已提交引用应尽力回滚；回滚失败必须包含在错误中；过程体执行失败时所有 Host 引用都不应提交。对同一 identity 只提交一次。
- 然后覆盖 Optional 参数、Missing、ParamArray 混用；确认 identity 不应把 ByVal 或未绑定参数纳入别名组。
- 最后把 Host API 测试扩展到真实 VBA 源码解析/执行入口，并获取可观测 Go Runner。当前 CI Run `47354514713` Job `145115369168` failure 且 steps 为空；本地无 Go 执行证据，不可宣称测试通过。

---

## 2026-12-04 — 下一轮：ByRef 别名扩展到索引属性与类型预检

- 已完成可选 Runtime 接口 `runtime.ArgumentReferenceIdentity`，Host 引用可通过 `ArgumentReferenceIdentity() string` 声明稳定身份。
- 已在 `invokeNamedProcedure` 中按身份共享暂存值，保持每个参数独立的 typed cell；同一身份只 Read 一次、只 Write 一次，未提供身份的旧引用仍按独立位置处理。
- 已有测试：同一引用两个 ByRef 参数、命名参数逆序、更新快照一致、Read/Write 次数、无身份引用隔离、ByVal 不参与别名。
- 下一轮优先为 Property Get/Let/Set 的 Host 命名索引参数添加端到端身份别名测试，确认它们都进入同一个 `invokeNamedProcedure` 实现；覆盖两个索引参数同引用、索引参数与 Property Let/Set 值参数同引用。
- 随后检查同一引用绑定到不同声明类型的 ByRef 参数时，参数绑定是否应拒绝不兼容类型，避免共享存储的不同 typed cell 产生未定义转换次序；测试 Long/Variant、Long/Double、Object/Variant 等边界。
- CI Run `47353891005` Job `145113164894` 失败但 Steps 为空且日志 BlobNotFound；仍没有 Go 执行证据。本地未运行 Go 工具链，必须明确报告未验收。

---

## 2026-12-04 — 下一轮：Host ByRef 引用别名

- 从 `P6-HOST-BYREF-ALIAS-IDENTITY` 开始，不要重复实现刚完成的实时快照读取。
- 当前 `invokeNamedProcedure` 为每个 ByRef 形参单独创建 staged cell。先设计可选的稳定引用 identity 契约（优先由 Host 显式提供；不支持 identity 的旧实现保持兼容且按独立引用处理），再让同一 identity 的形参共享暂存存储。
- 回归必须验证：两个 ByRef 形参引用同一变量时，前一个形参的写入可被后一个形参读取；同一变量重复出现的最终写回只提交一次；不同引用不串扰；ByVal 即使携带同一 Reference 也不参与别名；命名参数乱序仍正确映射。
- 扩展到 Property Get 的 ByRef 索引参数与 Property Let/Set 的索引 ByRef 参数；保持实时快照先于类型绑定的既有修复。
- 先查阅 Host Adapter 公开接口和现有测试 helper，再实现完整代码/测试闭环；运行 gofmt、定向测试、`go test ./...`、`go vet ./...`。
- CI 近期 Run `47353037774`、`47353084551`、`47353181850` 均显示 failure，但 Job 没有 steps/logs；先确认 Runner/Actions 初始化问题，不能把无步骤失败归因于 Go 代码。

---

## 2026-12-04 — 多层转发的 ByRef Variant UDT 错误写回

- 新增 `TestByRefVariantUDTFieldMutationSurvivesForwardedErrRaise`（`internal/interpreter/procedure_error_state_test.go`），覆盖 `source.Payload` → `ForwardPayload(ByRef Variant)` → `InnerMutatePayloadThenRaise(ByRef Variant)` 的两层过程转发。
- 内层过程修改 `payload(0).Value = 901` 后抛出错误 705；调用方 `On Error Resume Next` 接管错误，并继续执行 `source.Payload(0).Value = source.Payload(0).Value + 1`。最终断言为 902，证明内层写入已落到原始调用方字段、错误处理后调用方仍能继续使用该字段。
- 同时检查错误 Number/Description/Source 与过程栈、执行深度、变量环境、Resume Next 状态恢复。
- 本轮测试提交：`0355870`。没有修改实现，因为当前已有直接 ByRef Variant UDT 错误写回测试，本轮新增多层转发与错误后继续执行的组合场景，尚待执行结果判断是否存在实现缺口。
- 未运行本地 gofmt/go test/go vet。GitHub Actions 最近的失败 Run 曾显示 `runner_id=0`、`steps=0`，并非实际测试执行；新提交后的 workflow 状态需继续观察。
- 下一步：查看最新 workflow 是否分配 Runner；若仍无法执行，考虑在仓库中补充/调整可用 CI Runner 触发条件，并继续审查 ByRef Variant 字段作为数组元素/嵌套 UDT 字段时的 lvalue 代理组合。

---

## 2026-12-04 — ByRef Variant UDT 写入与运行时错误

- 新增 `TestByRefVariantUDTFieldMutationSurvivesErrRaiseAndCallerResumeNext`（`internal/interpreter/procedure_error_state_test.go`）。测试将含有 `LeafRecord()` 数组的 Variant 字段作为 `ByRef Variant` 传入，被调过程修改 `payload(0).Value = 888` 后主动 `Err.Raise`；调用方使用 `On Error Resume Next` 接管错误。
- 断言调用方仍能读取到 888，且 Err.Number/Description/Source 保留被调过程的错误信息，过程栈、变量环境和调用方错误处理状态正确恢复。
- 本轮未改运行时实现：仓库已有标量 ByRef、数组 ByRef、UDT ByRef 的错误后写入保留测试，本次补齐 Variant 字段代理这一组合路径。
- 测试提交：`6769e8d`。
- 未执行本地 gofmt/go test/go vet；GitHub Actions 之前持续出现无 Runner 的 jobs（`runner_id=0`、`steps=0`），尚无有效测试结果。
- 下一步：检查该测试是否覆盖“嵌套代理链 + 多层转发 + 错误”的边界；进一步检查 On Error Resume Next 在 Variant ByRef 写入后被调用方继续执行时的 Err 状态和 frame 恢复，并争取获得可执行测试环境。

---

## 2026-12-04 — ByRef Variant UDT 字段整体替换

- 新增 `TestByRefVariantUDTFieldReplacesArrayAndKeepsAlias`：ByRef 过程先把 Variant 字段替换为另一个数组，再立即通过同一参数修改数组元素，验证引用代理没有停留在旧数组快照，调用方最终观察到新数组元素 999。
- 新增 `TestByRefVariantUDTFieldCanBeReassignedToScalar`：验证 ByRef Variant 字段允许从数组/Variant 容器语义切换到标量，调用方字段最终得到 123。
- 本轮没有发现必须修改 `udtFieldCell` 的依据；现有代理每次读写都重新读取 parent，写入时更新父 UDT 并沿 parent.assignValue 写回。新增测试用于验证这条链路的整体替换语义。
- 测试提交：`9bd888f`（数组替换后继续修改）、`a07b3e5`（标量替换）。
- 这些测试尚未由 Go Runner 执行；此前 Actions jobs 的 `runner_id=0`、`steps=0` 表示 Runner 未启动，不能当作测试失败或通过。本轮未运行本地 gofmt/go test/go vet。
- 下一步：追查 ByRef 写入遇到后续运行时错误时的可见性，随后把参数绑定与 UDT 字段代理相关测试集中执行并处理真实失败。

---

## 2026-12-04 — ByRef Variant 数组实参与标量负向边界

- 新增 `TestByRefScalarParameterStillRejectsArrayArgument`，确保本轮放宽只适用于 Variant 参数：`ByRef value As Long` 仍不能接收数组实参，并返回 `ErrUnsupportedArgument`。
- 配合 `TestByRefVariantUDTFieldAliasesNestedArrayStorage`，形成正反两侧覆盖：`ByRef Variant` 可以接收 UDT Variant 字段中保存的数组并保持别名；普通标量 ByRef 仍拒绝数组。
- 修复提交：`ec67657`；正向测试提交：`bd7005b`；负向测试提交：`6d48bcf`。
- CI 对应 Job 仍未分配 Runner（`runner_id=0`、`steps=0`），Go 测试未执行；本地未运行 gofmt/go test/go vet。
- 下一步：检查 Variant ByRef 赋值时是否可以将数组整体替换为标量/另一个数组，并确认字段 lvalue 的 write-through 链路对重新赋值同样有效，而不只是数组元素内部变更。

---

## 2026-12-04 — 修复 ByRef Variant 接收数组实参

- 修复 `invokeProcedureDeclaration` 的 ByRef 标量参数检查：仅当参数不是 Variant 时，才拒绝 `ArrayKind` 实参。
- 原逻辑把“标量参数”与“Variant 内容不能是数组”混为一谈，导致合法的 `ByRef payload As Variant` 无法接收 UDT 字段中保存的数组。
- 现在 ByRef Variant 可以通过引用绑定数组值；普通 Long/String 等标量 ByRef 参数仍拒绝数组实参，避免放宽非 Variant 类型约束。
- 配套回归测试：`TestByRefVariantUDTFieldAliasesNestedArrayStorage`，验证 `MutatePayload source.Payload` 后调用方嵌套数组元素变更为 777。
- 修复提交：`ec67657`；测试提交：`bd7005b`。
- CI 尚需真实 Runner 执行确认；未在本地运行 Go 测试，不宣称测试通过。
- 下一步：继续检查 ByRef Variant 的数组整体替换/重新赋值路径，并补充普通标量 ByRef 拒绝数组的负向回归测试，确保本次修复不扩大类型接受范围。

---

## 2026-12-04 — ByRef Variant UDT 字段别名写回

- 新增 `TestByRefVariantUDTFieldAliasesNestedArrayStorage`。
- 测试将 `source.Payload`（UDT 内的 Variant 字段，实际持有 `LeafRecord()`）作为 ByRef Variant 参数传入过程，在被调过程内修改 `payload(0).Value`，随后断言调用方 `source.Payload(0).Value` 已变为 777。
- 这验证了 UDT 字段 lvalue 代理链不只支持 ByVal 深拷贝，也必须在 ByRef 下维持别名语义：对嵌套数组元素的写入应沿字段存储位置写回原 UDT，而不是落在临时 Variant 副本中。
- 本轮只增加回归测试，没有声称该路径已通过；需要 CI Runner 真正执行后确认。
- 提交：`bd7005b`。
- 下一步：补齐 ByRef 对 UDT 字段的标量 Variant 重新赋值、数组整体替换、错误退出后已发生写入的可见性；检查字段代理是否会因父 UDT 的更新而持有过期快照。

---

## 2026-12-04 — ByVal UDT 的 Variant 动态数组隔离

- 新增 `TestByValUDTParameterClonesVariantArrayPayload`，覆盖 UDT 中 `Payload As Variant` 持有 `LeafRecord()` 的情况。
- 测试通过 Host/runtime 边界向 Variant 字段注入带声明身份的 UDT 数组，再以 ByVal 传入过程并修改 `item.Payload(0).Value`；断言调用方数组值仍为 20，嵌套 UDT identity 未变化。
- 该场景补充了此前仅覆盖静态声明 UDT 数组字段的 ByVal 深层隔离测试，确保 Variant 容器中的数组仍遵守值复制，而不是被误当作 Object 引用共享。
- 实现未改动：`Variant.Clone()` 已递归复制数组及 UDT 字段；Object payload 保留引用身份，符合对象引用语义。本轮通过解释器层回归测试锁定此边界。
- 提交：`12bb1e8`。
- CI 需等待本次提交对应的 Actions 结果；本地环境未运行 gofmt / go test / go vet，不能宣称测试已通过。
- 下一步：继续验证 Variant 字段内嵌套 Variant 数组、数组元素中的 Object 引用身份，以及 ByRef 对 Variant 字段的别名/写回行为；优先修复测试揭示的真实缺口，避免重复添加仅验证既有 Clone 行为的测试。

---

## 2026-12-04 — ByVal UDT 深层副本隔离

- 新增 `TestByValUDTParameterDeepCopiesNestedUDTArray`，覆盖 `ByVal ContainerRecord` 参数内部含动态 `LeafRecord()` 字段的情况。
- 过程体同时修改参数的普通字段与嵌套数组元素，调用返回后断言调用方的普通字段、嵌套数组值及 LeafRecord 声明身份均保持不变。
- 该测试用于锁定 VBA ByVal UDT 的值隔离边界，防止未来 Variant/数组存储优化意外引入跨帧共享写入。
- 提交：`c4017d3`。
- 对应 Actions Run `47339153333` 刚触发，当前显示 queued；尚未取得 Runner 执行结果，因此测试未验收。此前失败的 Actions Job 均表现为 `runner_id=0`、无 steps，不能据此判断 Go 测试失败。
- 下一步：继续覆盖 ByVal UDT 的多层嵌套数组、对象/Variant 字段的浅/深复制边界；检查 ByRef 数组参数的元素身份校验和失败原子性，并持续观察 CI Runner。

---

## 2026-12-04 — UDT 数组字段整体赋值与 ByRef 回归覆盖

- 新增 `internal/interpreter/udt_array_field_identity_test.go`。
- 覆盖 `ContainerRecord.Items As ItemRecord()` 整体赋值：拒绝数组元素中嵌套 `LeafRecord` 来自外部 Project 的值，并确认目标字段仍保持未分配状态及原声明默认身份。
- 覆盖合法嵌套 UDT 数组整体赋值，确认元素身份和数据保留。
- 覆盖把 UDT 的动态数组字段作为 `ByRef ItemRecord()` 参数传递，过程内修改 `items(0).Leaf.Value` 后，写回调用方并保留嵌套声明身份。
- 提交：`df2fbfe`（整体赋值回归）、`16dd131`（模拟不安全 Host 注入）、`1e24a92`（ByRef 写回回归）。
- 最新 Actions Run `47338879040` 的 Job `145061230417` 在约 2 秒内失败，`runner_id=0`、`steps=[]`，没有执行 Go 测试；前序相邻 Run 亦同。当前新增测试均未验收，未声称 gofmt / go test / go vet 通过。
- 下一步：检查并补齐 UDT 数组参数的 ByVal/ByRef 复制边界，以及 `Variant`/`Object` 字段作为动态容器时应保留的 VBA 语义；同时排查 CI Runner 无法分配的问题。

---

## 2026-12-04 — ReDim Preserve 回归提交后的 Runner 状态

- Run `47338485254`（提交 `0f1cb12`）仍在 2 秒内以 failure 结束；Job `145059873418` 的 `runner_id=0`、`runner_name` 为空、`steps=[]`。没有 Go 1.23 编译/测试执行证据。
- 本轮新增测试仍处于未验收状态；不可把 Actions 的启动失败表述为测试失败或通过。

---

## 2026-12-04 — ReDim Preserve 嵌套 UDT 身份保持

- 新增 `array_nested_udt_preserve_test.go`，覆盖二维 UDT 数组扩展最后一维时，原有元素的外层/嵌套 UDT declaration identity 与字段值均保持；新增元素继承完整 UDT 默认值身份。
- 新增畸形/旧 Host 写入数据回归：即使数组内部已存在外层 identity 正确、嵌套 identity 错误的元素，`ReDim Preserve` 也必须拒绝，并且不改变源数组。
- 测试提交：`0f1cb12c80df89b4f2da7c516b2689f353492aaf`。
- 对应 Actions Run `47338485254` 当前 queued；前序 Runs 的 Job 没有 Runner/Steps，尚无可读 Go 测试结果。本环境未执行 gofmt/go test/go vet，不标记验收通过。
- 下一步：把同一声明图校验补到 UDT 内部数组字段整体赋值、ByRef 元素代理和属性代理的写回边界；避免仅数组索引写入路径有防护。

---

# 2026-12-04 CI 诊断：Go Actions 未启动 Runner

- Nested UDT array commits `dd7b128` / `aef9d42` 对应的 Go 1.23 Actions Run `47338169281`、`47338194601` 均在 1–2 秒内结束为 failure。
- 两个 Job 均 `runner_id=0`、`runner_name` 为空、`steps=[]`，没有开始时间间隔，也没有可读执行步骤；因此这不是可归因于 Go 编译或测试断言的结果。
- 本轮没有本地 Go 工具链执行环境，不能声称 `gofmt`、定向测试、`go test ./...` 或 `go vet ./...` 通过。代码继续标记为未验收。

---

# 2026-12-04 Runtime nested UDT array identity validation

- `runtime.Variant.SetArrayAt` previously checked only the outer UDT name/identity. A same-identity outer UDT could therefore carry a nested UDT or nested UDT-array value from another declaration.
- Added recursive identity validation through UDT fields and UDT-array fields before committing a typed array element.
- Added `TestSetArrayAtRejectsForeignNestedUDTIdentityAtomically` and `TestSetArrayAtRejectsForeignUDTIdentityInsideNestedArrayField`; both verify rejection and that the original array element remains unchanged.
- Commits: `aef9d42b25e4fd93d1bf0886b699978fd4a30b9b` (runtime fix), `dd7b128765c50587afe7b13b3a8eb974c3dfa787` (tests).
- This environment did not execute `gofmt`, `go test ./...`, or `go vet ./...`; the change is committed but not yet locally verified. CI must be checked before treating it as accepted.
- Next: add coverage for nested UDT identity checks through `ReDim Preserve` and `SetElement`, then run targeted tests, the full suite, and vet when a usable runner is available.

---

# 2026-12-04 A → B → C Project Reference UDT identity

- 新增 `TestReferencedUDTGraphImportPreservesIdentityAcrossProjectReferenceChain`。
- 构造 First Consumer → Second Library → Third Library 的引用链：Second 导出的 `EnvelopeRecord` 字段使用 Third 导出的 `LeafRecord`。
- 从 First 只通过 Second 的直接引用导入 `EnvelopeRecord`，验证导入器递归解析 Second 自己的引用图，并保留 Envelope 与 Leaf 各自所属 Project 的身份。
- 注册模块后执行 `item.Leaf.Value = 137`，验证嵌套 UDT 字段实际可写且身份和值均正确。
- 代码提交：`f50f82e`。
- 之前跨 Project 同名类型冲突与回滚测试：`26f4597`。
- 未执行本地 gofmt、`go test ./...`、`go vet ./...`；测试尚未验收。
- 下一步：补充同名 UDT 在引用链不同层级出现时的遮蔽/绑定测试，检查 resolver 的声明作用域规则；随后继续排查 CI 快速失败。

---

# 2026-12-04 跨 Project 同名 Public UDT 冲突回滚

- 新增 `TestReferencedPublicUDTImportRejectsSameNameFromDifferentProjectsAtomically`。
- 构造两个独立 Project，各自导出同名 Public `SharedRecord`；第二个类型还依赖 `ExtraRecord`。
- 先导入第一个 Project 的 UDT，再尝试导入第二个 Project 的同名 UDT。
- 验证冲突被拒绝，原声明指针与 Project Identity 保持不变，并且第二个导入过程中暂存的 `ExtraRecord` 不会泄漏到 EvaluationContext。
- 代码提交：`3575a98`（测试初版）；`26f4597`（加强为含嵌套依赖的回滚验证）。
- 本轮未执行本地 gofmt、`go test ./...`、`go vet ./...`；测试尚未验收。
- 下一步：继续覆盖不同 Project 同名 UDT 的限定解析和引用链路，随后跟进 CI 的快速失败及 Annotation。

---

# 2026-12-04 CI 复查补记

- `d12200c` 对应 Run `47326967781` 已结束，结论 failure。
- Job `145020495390` 在约一秒内结束，`steps` 为空，`logs_url` 为空；Check Run 有 1 条 annotation，但当前 GitHub fetch 通道不能读取 annotation 端点。
- 该结果不能证明新增测试编译失败或通过；仍无法定位失败阶段。
- 暂无本地 Go 测试执行结果，代码仍未验收。

---

# 2026-12-04 Project Reference Public UDT Variant Property Get

- 新增 `TestReferencedPublicUDTVariantPropertyGetSharesImportedDeclaration`。
- 测试从独立 Library Project 导入 Public `SharedRecord`，由 Class Module 通过 Variant Property Let 保存数组，再通过 Variant Property Get 返回给另一个标准模块。
- 验证目标数组可成功接收，元素身份仍等于源 Library Project 的 `SharedRecord` 声明身份，并验证数组下界和字段值。
- 代码提交：`d12200c`。
- 对应 Actions Run `47326967781` 在记录时 queued，尚未验收。
- 本环境未执行本地 gofmt、`go test ./...`、`go vet ./...`；不宣称测试通过。
- 下一步：补两个不同引用 Project 各自声明同名 Public UDT 时的 resolver/import 身份隔离与冲突行为测试；继续跟进 Actions 无 steps/logs 的快速失败。

---

# 2026-12-04 Project Reference Public UDT Variant 数组共享身份

- 新增 `TestReferencedPublicUDTVariantArrayReturnSharesImportedDeclaration`。
- 从独立 Library Project 导入 Public `SharedRecord` 声明；两个运行时模块分别声明该 UDT 数组，并通过 Variant Function 从 provider 返回数组给 receiver。
- 断言返回前后数组元素均携带源 Library Project 的同一 UDT 声明身份，并验证数组下界与字段值。
- 代码提交：`fd3254a`。
- 对应 Actions Run `47326766732` 在记录时处于 queued，尚未验收。
- 本环境未运行本地 gofmt、`go test ./...`、`go vet ./...`；不宣称测试通过。
- 下一步：补充 Variant Property Get 的跨 Project 正向共享身份路径；随后针对两个不同 Project 中同名 UDT 的 resolver/import 语义补充隔离测试。持续跟进 CI 无 steps/日志问题。

---

# 2026-12-04 UDT 数组类型不匹配的目标原子性

- 扩展 `udt_cross_module_identity_test.go` 中 Variant Function 和 Variant Property Get 的 foreign UDT 数组拒绝测试。
- 不再只验证目标数组未分配时拒绝赋值；现在先分配目标数组并写入哨兵值，再执行同名异声明 UDT 数组赋值。
- 两条路径均断言返回 `ErrUDTTypeMismatch`，且目标数组仍保持原分配状态、原下界/元素及哨兵字段值。
- 代码提交：`29c8fbc`。
- 对应 Actions Run `47326479950` 在检查时仍 queued；尚无测试验收结果。
- 本环境未执行本地 gofmt、`go test ./...`、`go vet ./...`；不宣称测试通过。
- 下一步：跟进本次 CI；继续补跨 Project Reference 的 Public 同名 UDT 声明隔离与 Variant 数组传递测试，并检查类型导入/引用解析边界。

---

# 2026-12-04 Project Reference 嵌套 UDT 数组 Property Get 返回

- 扩展 `TestImportReferencedUserTypeGraphPreservesNestedUDTArrayElementIdentity`：新增 Class 模块，使用 Variant 字段保存 Project Reference 导入的 `Parent.Children()` 数组。
- 通过 Property Let 写入、Property Get 读取，并验证返回数组元素仍保留引用库 `Child` 的声明身份，且字段值可读写。
- 代码提交：`32abcd1`。
- Actions Run `47326186152` 对提交 `32abcd1` 快速失败；Job `145017819203` 的 steps 为空，logs_url 为空。无法确认是否进入 Go 测试阶段。
- 未运行本地 gofmt、`go test ./...`、`go vet ./...`；本轮测试未验收。
- 下一步：调查 check-run annotation 和 Runner/Actions 早期失败；再增加跨 Project 同名 Public UDT 的身份冲突测试，避免仅依赖不同 Private UDT 的已有覆盖。

---

# 2026-12-04 Project Reference 嵌套 UDT 数组 Variant 返回

- 扩展 `TestImportReferencedUserTypeGraphPreservesNestedUDTArrayElementIdentity`：在 Project Reference 导入 `Parent.Children()` 的基础上，新增 Variant Function `GetChildren` 返回该数组。
- 执行 `result = GetChildren()` 并修改返回数组元素，验证 Variant 数组元素仍保留引用库 `Child` 的声明身份，字段值可正常读写。
- 代码提交：`ed27de4`（扩展后的完整测试）；此前基础测试提交 `68d9e6b`。
- 最新 CI Run `47325965287` 在记录时处于 queued；之前的 Job 失败仍没有可读 steps/logs，暂时无法判定测试是否执行。
- 未运行本地 gofmt、`go test ./...`、`go vet ./...`；保持未验收状态。
- 下一步：补同一 Project Reference 嵌套数组通过 Variant Property Get 的路径，以及错误 Project 的同名 UDT 元素拒绝/目标不变断言。

---

# 2026-12-04 Project Reference 嵌套 UDT 数组身份

- 新增 `TestImportReferencedUserTypeGraphPreservesNestedUDTArrayElementIdentity`。
- 通过 Project Reference 导入 Public `Parent`，其字段 `Children()` 为另一个 Public UDT `Child` 的动态数组。
- 注册消费者模块并执行 `ReDim item.Children(3 To 3)` 与字段写入，随后检查数组元素的 UDT identity 等于源库的 `Child` 声明身份，并验证字段值。
- 代码提交：`68d9e6b`。
- Actions Run `47325750666`（提交 `68d9e6b`）仍快速 Failure；Job 未暴露 steps，日志不可读取。本轮未运行本地 gofmt、`go test ./...`、`go vet ./...`，不能验收或宣称测试通过。
- 下一步：在此基础上补跨 Project Variant Function/Property Get 数组往返与 foreign identity 拒绝用例，并继续查明 Actions Job 在无 steps 情况下失败的原因。

---

# 2026-12-04 Variant UDT 数组共享声明正向路径

- 新增 `TestCrossModulePublicUDTVariantArrayFunctionReturnAcceptsSharedDeclaration`：同一 Public UDT 声明在两个模块共享，提供方通过 Variant Function 返回动态数组，接收方强类型数组赋值应成功。
- 正向断言包括：数组分配成功、非零下界 2 保留、元素字段 `Value=42` 保留。
- 同时修正 Property Get 回归测试的结构缩进。
- 代码提交：`83f2489`（正向测试）、`5374a9d`（格式修正）。
- CI Run `47325528467` 对提交 `5374a9d` 在约 3 秒内结束为 failure；Job 没有可读 steps，Run logs 返回空内容。无法据此区分 Runner 启动失败、GitHub 执行服务异常或工作流早期失败；不得把它归因为 Go 测试失败。
- 本轮未执行本地 `gofmt`、`go test ./...`、`go vet ./...`。本任务继续保持未验收。
- 下一步：继续覆盖跨 Project 的嵌套 UDT Variant 数组，并调查 Actions check-suite/job 原始状态；CI 恢复后先执行定向测试，再执行全量测试与 vet。

---

# 2026-12-04 Variant Property Get UDT 数组身份回归

- 新增 `TestCrossModulePrivateUDTVariantPropertyGetArrayRejectsSameNamedForeignElements`。
- 场景：Class Property Get 声明为 Variant，内部返回另一个模块的动态 UDT 数组；调用方拥有同名但独立 Private UDT 声明。
- 预期：`target = holder.Items` 返回 `ErrUDTTypeMismatch`，且目标数组保持未分配状态。
- 代码提交：`2c729f6`。
- 同一任务现覆盖 Variant Function 与 Variant Property Get 两种返回入口；嵌套 UDT 数组递归身份图仍需更多边界用例。
- CI：本轮提交后尚未取得 Go 1.23 Runner 的可观测执行步骤和测试日志；不能宣称测试通过。此前 Actions Job 仍出现 steps 为空/日志 BlobNotFound。
- 未运行本地 gofmt、`go test ./...`、`go vet ./...`；验收保持未完成。
- 下一步：增加跨 Project 的 Variant 数组嵌套 UDT 混合身份测试，随后诊断 Actions Runner。

---

# 2026-12-04 Variant Function 返回 UDT 数组的跨模块身份边界

- 新增 `TestCrossModulePrivateUDTVariantArrayFunctionReturnRejectsSameNamedForeignElements`，覆盖被调用模块以 Variant Function 返回其 Private UDT 动态数组，调用模块将结果赋给同名但不同声明身份的 Private UDT 数组。
- 预期行为：接收端返回 `ErrUDTTypeMismatch`，且目标数组仍保持未分配状态，失败路径不得部分修改目标。
- 相关提交：`ea7dd5e`（测试）、`8bc6d1b`（失败状态断言）、`a653a2b`（导入格式）。
- GitHub Actions Run `47324868670`（Go 1.23）为 failure；Job `145013312367` 没有 steps，日志下载返回 BlobNotFound。当前无法确认 Runner 是否执行测试；本轮未运行本地 gofmt、`go test ./...` 或 `go vet ./...`，因此测试未验收，不声明通过。
- 任务计划新增 `P3-UDT-VARIANT-RETURN-IDENTITY`，覆盖 Variant Function/Property Get 返回 UDT 数组的身份保留、接收端递归验证及失败原子性。
- 当前任务清单：526 / 894，交付完成率 58.84%。该比例只表示已登记任务交付率，不代表 VBA 兼容率。
- 下一步：补充 Class Property Get 返回 foreign UDT 数组的接收端拒绝测试；再覆盖 Variant 数组中嵌套 UDT 的跨 Project 注入/传递边界。继续追查 Go 1.23 Actions Runner 无 steps/日志问题。

---

## 2026-12-04 — Variant Function 返回外部 UDT 的类型边界

- 新增 `TestCrossModulePrivateUDTVariantFunctionReturnCannotAssignToSameNamedCallerType`，覆盖 Variant 返回值实际携带 UDT 时，跨模块赋给同名但不同 Private 声明的强类型 UDT 变量必须失败，并检查 `ErrUDTTypeMismatch`。
- 语义结论：Variant 返回类型本身不预先限定元素/UDT 声明，因此不应在 Function 返回点强行套用某个 UDT 期望类型；但 Variant payload 携带的 UDT identity 不应被抹除，后续赋值到强类型 UDT 时必须验证目标声明身份。
- 该测试与此前 Function / Property Get 返回 Variant UDT 数组的测试互补；尚未覆盖 Variant 数组中嵌套 foreign UDT 的注入/传递，以及 Property Get Variant 返回的跨 Project 身份边界。
- 本轮只新增测试和文档，未修改生产代码；未本地执行 Go 测试。Actions 失败若无可读取日志，不得推断为源码错误。

## 2026-12-04 — Class Property Get 返回 Variant UDT 数组

- 新增 `TestClassPropertyGetReturnsVariantUDTArrayAndPreservesNestedIdentity`：Class 内 Variant 字段保存数组，经 Property Let 写入，Property Get 返回 Variant；调用方接收后修改嵌套 UDT 字段并验证结果。
- 配合 `TestVariantFunctionReturnsUDTArrayAndPreservesNestedIdentity`，目前 Function 与 Class Property Get 两条 Variant 数组返回路径均有测试覆盖。
- 尚未覆盖强类型数组返回语法；ProcedureDeclaration 仍缺少数组返回声明元数据。也尚未证明 Variant 返回数组在跨 Project 身份边界上应如何验证，需先定义 Variant 包含 UDT/数组时的声明身份语义，再设计拒绝用例。
- 本轮只新增测试，未修改生产代码；未执行本地 Go 测试。Actions 日志无法读取时，不应把 Failure 直接归因于源码。

## 2026-12-04 — Variant Function 返回 UDT 数组

- 新增 `TestVariantFunctionReturnsUDTArrayAndPreservesNestedIdentity`，覆盖 Function 返回 Variant 数组、调用方接收、索引访问及嵌套 UDT 字段修改。
- AST `ProcedureDeclaration` 目前只有 `ReturnType *TypeReference`，没有独立 `IsArray`/Dimensions 返回声明字段；Parser 的过程声明也只解析 `As TypeReference`。因此本轮先覆盖可表达的 Variant 数组返回，不将其描述为强类型数组返回支持。
- 需继续补充 Class Property Get 返回 Variant UDT 数组的测试，并研究返回数组中各元素嵌套 UDT identity graph 是否应在 Variant 声明边界执行结构校验。
- 本轮只新增测试，未运行本地 Go 测试。

## 2026-12-04 — Property Let ByRef UDT 数组原子性与二维 Preserve

- 新增 `TestClassPropertyLetByRefUDTArrayRejectsForeignNestedIdentityBeforeMutation`，覆盖 foreign nested UDT 注入后，经 Class Property Let ByRef 参数绑定递归拒绝，并确认 setter body 不执行、源数组不发生部分修改。
- 新增 `TestClassPropertyLetByRefMultidimensionalUDTArrayAfterPreserve`，覆盖二维 UDT 数组扩展最后一维 `ReDim Preserve` 后经 Property Let ByRef 传递；检查旧元素、扩展默认元素及嵌套字段写回。
- 目前这批新增测试尚未本地运行；CI job logs 接口持续返回 BlobNotFound/404，需避免将 CI Failure 直接归因为源码错误。
- 下一步检查 Property Get 的返回数组语义：ProcedureDeclaration 的 ReturnType 目前只有 TypeReference，未见独立数组返回声明元数据；先确认 parser/AST 是否支持 VBA Function/Property Get 返回数组，再决定是否补运行时支持或明确记录当前限制。

## 2026-12-04 — Property Let ByRef UDT 数组拒绝 foreign nested identity

- 新增 `TestClassPropertyLetByRefUDTArrayRejectsForeignNestedIdentityBeforeMutation`。
- 用例模拟 Host 将 foreign nested UDT 注入到本 Project 的 UDT 数组，再经 `holder.Items = records` 触发 Class Property Let ByRef 参数绑定。
- 断言调用返回 `ErrUDTTypeMismatch`，并验证 setter body 没有执行、源数组嵌套字段保持原值，覆盖校验失败原子性。
- 本轮只新增测试，未执行本地测试。CI 如无法获取日志，需保持验收状态未知。
- 下一步：检查 Property Get 数组返回值的数据模型与调用表达式支持情况，并补齐 `ReDim Preserve` 后通过属性/ByRef 的交互验证。

## 2026-12-04 — Class Property Let ByRef UDT 数组

- 新增 `TestClassPropertyLetByRefUDTArrayParameterWritesBackNestedFields`，覆盖 Class Property Let 接收 ByRef UDT 数组，过程体修改数组元素的嵌套 UDT 字段后，调用方数组可观察到写回。
- 用例由标准模块声明 UDT 类型和数组，Class Module 暴露 Property Let，确保跨模块调用链真实经过类属性分派。
- 本轮仅新增端到端回归测试；尚未执行本地 Go 测试。
- 后续应继续覆盖 Property Get 返回 UDT 数组（若当前语言/运行时模型支持），以及 Property Let 在嵌套身份校验失败时的原子性。

## 2026-12-04 — ByRef UDT 数组嵌套 Project Identity

- 新增 `TestByRefUDTArrayParameterRejectsForeignNestedDeclaration`，通过已声明的 UDT 数组和真实过程参数绑定，验证 ByRef UDT 数组入参拒绝“外层声明身份合法、内层嵌套 UDT 来自 foreign Project”的元素。
- 测试模拟 Host 对数组元素的越界注入，确保 ByRef 参数绑定本身仍是身份图安全边界。
- 当前测试尚未本地执行；检查 GitHub Actions 结果后再判断验收状态。
- 下一步：补齐 ByRef UDT 数组参数成功写回嵌套字段的对照测试，并覆盖 Class Property Let 的 ByRef 数组参数传递路径。

## 2026-12-04 — Class Property UDT 嵌套声明身份边界

- `context.go` 保留 UDT 函数/属性返回值递归身份校验，并将错误上下文区分为普通 Function 与 Property Get，便于宿主和调用方准确诊断。
- 新增 Class Property Let / Property Get 端到端回归：Property Let 参数中的嵌套 foreign UDT 必须拒绝；即使 Host 绕过普通赋值直接污染 Class UDT 字段，Property Get 返回时仍必须拒绝。
- 关键测试：`TestClassUDTPropertyAccessValidatesNestedDeclarationIdentity`。
- 当前未获得有效 Go Actions 日志，测试尚未验收。
- 下一步：继续覆盖 UDT 数组经 Property Get 返回、Property Let 整体替换，以及 ByRef 属性参数代理读写的数组声明身份和嵌套身份。

## 2026-12-04 — 多维 UDT 数组 Preserve 身份回归

- 新增二维 UDT 数组端到端回归：初始化二维数组、写入嵌套 UDT 字段、执行 VBA `ReDim Preserve` 扩展末维。
- 验证 Preserve 后数组默认 UDT identity 与既有元素内部嵌套 UDT identity 均保持。
- 对扩展新增的元素尝试写入外层身份正确、内层来自其他 Project 的 UDT，要求 `ErrUDTTypeMismatch`，且失败后元素未污染。
- 本轮是测试覆盖扩展，尚未取得可读 Go Actions 日志，不声明通过。
- 下一步：运行/修复 Go 1.23 CI 的日志与 Runner 诊断；再覆盖 UDT 数组经 Property Get/Let 和 ByRef 参数代理的 Preserve 后写回路径。

## 2026-12-04 — UDT 数组元素嵌套身份写入校验

- `arrayElementCellFromBase.writeValue` 在更新数组元素前递归调用 `validateUDTValueIdentityGraph`，覆盖静态嵌套 UDT 字段与嵌套 UDT 数组字段。
- 此路径用于数组元素 l-value/ByRef proxy，也用于 UDT 内部数组字段的元素代理；外层 UDT 名称和 Project Identity 正确不再足以绕过内部声明身份校验。
- 新增 `TestUDTArrayElementAssignmentRejectsForeignNestedDeclaration`，验证跨 Project 嵌套 UDT 写入被拒绝，且失败后原元素未被污染。
- 待验收：Go 1.23 Actions Runner 尚未提供可读测试日志；取得实际执行结果后再决定是否需要调整实现。
- 下一步：对照多维 UDT 数组的元素代理与 ReDim Preserve，检查默认元素、每个元素及 ByRef 写回在维度变更后是否保留完整声明图身份。

## 2026-12-04 — ByRef UDT 嵌套声明身份回归

- 新增 ByRef UDT 参数测试：外层 UDT 声明身份正确，但嵌套字段携带其他 Project 的 UDT identity 时，ByRef 别名绑定拒绝。
- 同一测试覆盖括号强制 ByVal 的 ByRef 参数路径；两条路径均要求返回 `ErrUDTTypeMismatch`。
- 测试通过直接写入内部 variable cell 构造不可信 Host 输入，确认参数边界自身具备递归防御，而非依赖普通 VBA 赋值阶段。
- 本轮尚未获得 Go 1.23 测试执行结果；CI 日志需核实后再验收。
- 下一步：扩展到 UDT 数组元素的 ByRef/Property 代理访问与二维 Preserve，重点验证数组元素身份在代理读写后不丢失。

## 2026-12-04 — Class 数组事务与跨项目数组元素身份

- 新增 Class 实例数组字段的多目标 ReDim/Erase 提交失败回滚测试：第二个字段 writer 失败时检查第一个字段的 bounds 和元素值恢复。
- `arrayElementCellFromBase` 现在从数组默认元素继承 Enum declaration identity；写入 Enum 数组元素时按目标数组声明标记身份。
- 新增跨 Project 同名 Enum 数组元素测试，确认写入后保留目标 Project 身份；新增跨 Project 同名 UDT 数组元素测试，确认 foreign UDT 被拒绝。
- 生产提交 `c9cca1f`；测试提交 `6491c5f`、`3460a66`、`e76ff50`；测试 import 清理提交 `7d85ada`、`fb4f958`、`008268e`。
- CI Run `47313373080` Failure，Job Steps 为空、日志 BlobNotFound；未运行本地 gofmt/go test/go vet，不作通过声明。
- 下一步：验证数组元素 ByRef 的 Enum/UDT 身份保持、UDT 数组字段代理写回、二维 Preserve 和属性代理写入。
 
---

## 2026-12-04 — 数组提交回滚与引用项目 Enum 数组身份

- 新增两个多目标数组提交失败回滚测试：ReDim 和 Erase 的第二个 cell writer 故意失败，验证前一个数组的 bounds 与元素恢复。
- 扩展项目引用 Enum 测试：consumer 的动态 Enum 数组通过 ReDim/赋值后，数组默认元素和实际元素均保留引用项目的 Enum declaration identity。
- 测试提交 `21c6909`、`f7a9a38`。CI Run `47312406789` queued，尚未验收。
- 上一轮 Run `47311742734` 的 Job Steps 为空，日志 API 返回 BlobNotFound，失败原因未知。
- 下一步：双 Project 同名 Public Enum/UDT 数组身份隔离与 ByRef 拒绝测试；Class 字段写回失败回滚；多维 Preserve 的失败原子性。
 
---

## 2026-12-04 — 多目标 ReDim / Erase 事务一致性

- ReDim 增加重复 cell 目标拒绝；仍先解析、校验并暂存所有目标，再提交。
- Erase 改为同样的预检/暂存/提交流程，避免后续目标无效时前序数组已被清空；提交阶段失败逆序恢复此前 cell。
- 新增多目标 ReDim Preserve 保留原值及重复目标回归；新增 Erase 后续非数组失败原子性、动态/固定数组联合 Erase、重复目标拒绝回归。
- 代码提交 `baaf29d`；测试提交 `f3390f3`。
- CI Run `47311742734` / Job `144968579545` failure；Steps API 为空，日志下载 BlobNotFound，失败原因未知。未声称测试通过。
- 下一步：追查 CI Runner/log artifact 问题；验证 Class 字段和模块数组的 setter 失败恢复；补跨 Project Enum/UDT 数组身份隔离测试。
 
---

## 2026-12-04 — 多目标 ReDim 预检与回滚

- `executeReDim` 改为两阶段：先完成所有 target 的解析、当前值读取、bounds 求值、Variant ReDim 和隔离 cell 类型校验；预检通过后统一提交。
- 提交时某 cell 拒绝写入，逆序恢复此前成功写入的 cell。外部 host setter 可能有不可逆副作用，不能宣称跨外部系统绝对原子。
- 新增 `TestMultiTargetReDimPreflightsEveryTargetBeforeMutation`：后续固定数组目标失败、后续 bounds 失败都不能提前分配首个动态数组；合法多目标正常分配。
- 实现提交 `e3b6006`；测试提交 `5e8935c`。Actions Run `47311366580` 当前 queued，尚未验收。
- 下一步：覆盖 ReDim Preserve 多目标语句、重复目标策略，以及 class field/module array 写回失败回滚；再扩展跨 Project Enum/UDT 数组身份拒绝路径。
 
---

## 2026-12-04 — Class 数组字段的 VBA 语句级生命周期

- 新增 `TestClassTypedArrayLifecycleThroughVBAStatements`：通过 Class 实例公开方法实际执行 `ReDim`、`ReDim Preserve`、`Erase`、再次 `ReDim`，而非直接调用 Variant API。
- 动态 Enum 数组检查新分配元素及 Preserve 扩展元素的 Enum Name/Identity；UDT 数组检查 UDT Name/Declaration Identity。
- 固定 Enum 数组 Erase 后检查原边界保留、元素回到 Long(0)，且 Enum Identity 不丢失。
- 测试提交：`8525f63`。CI Run `47310845115` Job `144965487883` failure，但 Jobs API 未返回 steps/logs_url；已请求重跑。不能据此认定源码失败或通过。
- 下一步：检查多目标 ReDim 的失败原子性；增加跨 Project 同名 Enum/UDT 数组类型身份拒绝；继续排查 CI Runner/日志服务。
 
---

## 2026-12-04 — Class Enum/UDT 数组 ReDim 生命周期

- 扩展 `TestClassArrayFieldsPreserveEnumAndUDTElementIdentity`，通过真实 Class 实例字段 cell 检查 Enum/UDT 数组的 ReDim、ReDim Preserve 扩展、Erase、再次 ReDim。
- Enum 数组每个新元素均检查 Enum Name/Identity；UDT 数组检查 UserDefinedTypeName 与 UserDefinedTypeIdentity。
- 目前测试直接调用 runtime.Variant 的数组生命周期 API，再通过 field cell 读写；尚未覆盖 AST ReDim/Erase 语句分发和固定数组 Erase。生产 ReDim/Erase 代码本轮未修改。
- 测试提交：`82ab97c`。CI Run `47310222143` Job `144963374975` failure，但 steps/logs_url 缺失；已请求重跑，不能据此判定源码失败，也不能标记通过。
- 下一步：在解释器层用 AST ReDimStatement/EraseStatement 对 Class 数组字段做端到端测试；覆盖固定数组 Erase 重置、模块级数组对照，并排查 CI Runner/日志服务问题。
 
---

## 2026-12-04 — Class 字段 Enum/UDT 数组默认值统一

- Class 字段初始化现在调用 `variableDefaultForType`，而非只处理内建类型的 `variableDefault`；使 UDT/Enum 字段能走与局部变量一致的递归默认值构造。
- Enum 数组默认 Long 附加 Enum Identity；UDT 数组默认 Variant 自带 UDT Declaration Identity。数组 cell 不再设置标量 `declaredUDTType`，避免数组被标量赋值校验错误拦截。标量 UDT 字段补充 `declaredUDTIdentity`。
- Class 固定长度 String 数组记录 `arrayElementFixedStringLength`。
- 新增 `TestClassArrayFieldsPreserveEnumAndUDTElementIdentity`：创建含 Enum/UDT/固定长度 String 数组字段的真实 Class 实例，验证元素默认值身份、固定字符串长度元数据及 ByRef 参数接受。
- 实现提交 `c81b9d2`；测试提交 `34bf57c`；固定长度 String 数组补充测试提交 `7cee545`。CI Run `47309260616` Job `144960107376` 与最新 Run `47309630304` Job `144961347282` 均 failure，steps 为空且日志 BlobNotFound；已再次请求重跑，无法归因源码，不能标记测试通过。
- 下一步：验证 Go 1.23；补齐 Class 固定数组与 ReDim/Preserve/Erase 对 Enum/UDT 元素身份的保持，之后继续模块级数组与 Class 数组的声明元数据一致性。
 
---

## 2026-12-04 — Class Module 对象数组字段的 ByRef 类型身份

- 发现局部对象数组声明已设置 `arrayElementObjectType/Identity`，但 Class Module 字段数组只设置 `arrayFixed`；并且把 Class 类型元数据写入标量 `declaredObjectType/Identity`，导致数组 ByRef 校验无法获得完整声明信息。
- 修复 `class_runtime.go`：Class 数组字段现在设置 `arrayDeclared`、`arrayElementDefault`、元素对象类型名/身份；Enum 数组字段也保留 Enum 元数据。标量对象字段仍走标量元数据。
- 新增 `TestClassObjectArrayFieldsPreserveByRefDeclarationIdentity`：真实构造两个项目的 Class 数组持有者，验证 CRM 自身数组可传入 ByRef，而 Billing 项目同名 Customer 数组因 Project Identity 不同被拒绝。
- 实现提交 `f7533fd14e29422f5aebdb09889d7e99b52350f6`；测试提交 `10930aabcd07fdbdf05d5943fa1cc4ec376de99c`。当前 main 指向测试提交。
- Run `47308608274` Job `144957888128` 与测试提交对应 Run `47308614320` Job `144957908736` 均 failure；重跑仍无 steps，日志下载返回 BlobNotFound。无法归因源码或 Runner，不能标记测试通过。
- 下一步：为 Class Module 数组字段补充 Enum/UDT 与固定数组/ReDim/Erase 组合验证；再检查模块级数组声明是否也完整保存相同元数据。持续推进跨项目 Class Identity 语义绑定，不重复实现 Office 内核。
 
---

# 2026-12-04 New 表达式兼容性边界回归

- 补充 `TestNewExpressionKeepsHostFactoryPrecedenceOverClassIdentity`：当 Host Object Factory 与当前项目 Class 同名时，仍由已注册的 Host Factory 优先构造，避免身份化 Class 解析破坏既有 Host Adapter 契约。
- 补充 `TestNewExpressionUsesLegacyClassLookupWithoutProjectIdentity`：未设置 Project Identity 的旧式 EvaluationContext 仍可通过名称索引执行 `New ClassName`。
- 测试提交：`c6a60e0`。尚未获得本地 Go 测试结果；GitHub Actions 需要继续观察。此前 Actions Job 日志下载接口持续返回 BlobNotFound，不能据此判断源码是否失败。
- 当前 `New` 解析策略已覆盖：Host Factory 优先、当前项目身份精确命中、无身份/未命中时兼容旧名称解析。真正的语义绑定 Project Identity、同名 Class 并存注册及全链路类型身份传播仍未完成。

---

## 2026-12-04 — New 表达式按当前项目身份构造 Class

- `EvaluationContext.Resolve` 在执行 `New ClassName` 时，若当前 Project Identity 的身份索引含该 Class，则直接走 `NewClassInstanceByIdentity`，避免 legacy 名称索引指向另一个项目的同名 Class。
- Host object factory 优先级与无身份/未命中时的旧名称回退保持不变。
- 回归测试：`TestNewExpressionPrefersCurrentProjectClassIdentity`，模拟名称索引被 project-B 的同名 Customer 覆盖，验证 project-A 的 New 仍构造 A 实例。
- 实现 `3c2b1b3`；测试 `a1944f6`；状态文档已同步。
- 未有本地 Go 工具链执行证据；本轮提交后的 Actions 仍需检查。之前 `47297018278` 日志不可取，不能把它视为源码失败，也不能声称测试通过。
- 下一步：为 `NewExpression` 增加语义绑定身份，避免仅依赖当前执行项目身份；随后将身份传播到对象声明、成员解析、ByRef/ByVal 参数与返回值，完成同名 Class 的跨项目隔离闭环。

---

## 2026-12-04 — 项目启动引用图装配原子性补强

- `NewEvaluationContextFromProject` 现在先只读预检全部引用项目可达图，再在新上下文内注册全部本地模块，最后才加入共享执行协调器/引用图。
- 避免第二个引用已冻结或模块注册失败时，首个外部项目上下文被意外重绑定。
- 新增测试覆盖：后续冻结引用导致启动失败时，前序引用 coordinator 保持不变。
- 修复 `37cc4dc07a3011aee6e3f309bafdd000e174c8fb`；测试 `a739c82277e3f1338a4afb9123307248194b9b88`、`aca81703ad58bb560db49f9620eeb4b0b23d631d`；顺序修复 `b422b59df7c1f67f6f78ae733fea4d303fbb1a1b`。尚未执行本地 Go 测试，CI 待有效 Runner。
- 后续优先：跨项目 UDT 依赖自动导入与类型身份装配；引用上下文身份一致性校验；测试运行后再完成该工作包验收。

---

## 2026-12-04 — 已验证项目到解释器运行时的启动入口

- 新增 `interpreter.NewEvaluationContextFromProject(model, referencedContexts)`：先运行 `semantic.ValidateProjectSemantics`，成功后设置 `Project.Identity()`，按 `Project.Modules` 顺序注册模块，并按引用别名接入已加载 VBA 项目的 EvaluationContext。
- 启动失败时不返回部分构建的上下文；语义失败保留 `ProjectAnalysis`。VBA Project Reference 需要提供对应运行时上下文，Type Library 引用不需要。
- 测试覆盖身份、模块顺序/AST、Option、跨项目调用、缺失引用上下文和语义错误拒绝。
- 实现 `54c9856071a3054b7815425c32db6211258ab968`；测试 `aa6ec224f648889b17dd7b308f386d02aee03672`。CI 待验收，本地未运行 Go 命令。
- 已知边界：此启动入口尚未自动导入跨项目 UDT；调用方需在本地模块注册前使用 `ImportReferencedUserTypeGraphFromResolver`。下一步应把加载后的项目引用图、UDT 依赖导入与运行时启动整合成原子装配计划，并覆盖 A→B→A 循环引用、同名类型与初始化失败回滚。

---

## 2026-12-04 — 项目级语义验证加载入口

- 新增 `semantic.LoadProjectSources`、`LoadProjectFiles`、`LoadVBAProject`；均先由 project loader 原子解析/索引完整项目，再执行 `ValidateProjectSemantics`，不将语义错误项目返回为可发布 Project。
- 返回分析对象以便调用方呈现完整诊断；解析错误保持底层 loader 的 diagnostics 契约。单模块 `RegisterModule` 不变，避免破坏跨模块常量解析。
- 新增跨模块 Public Const Optional 默认值、Option Explicit 错误拒绝、FS/VBP 入口和语法错误边界测试。
- 实现 `90991732d9a6bfaacfacd0c2aa6fa3c39901eccc`；测试 `5123f01d1b796dabef4983d07ca280552948fb35`。CI 尚待确认，本地未运行 Go 命令。
- 下一步：检查 VBP loader 对声明引用的语义诊断边界，补齐多模块重复/跨引用测试；之后把 validated loader 与运行时模块注册建立明确的转换入口，避免验证过的 Project 在转入 EvaluationContext 时丢失模块顺序、Option 与引用身份。

---

## 2026-12-04 — 宿主公开过程调用 Optional 默认值作用域

- `InvokePublicProcedure` 现在通过 `bindOptionalProcedureArgumentInModule` 在声明模块作用域中求值省略的 Optional 默认值；避免宿主根环境中的同名变量遮蔽模块常量。
- 新增回归：模块 Const DefaultValue=7，执行上下文根变量 DefaultValue=99，宿主调用省略参数应返回 7。
- 提交：实现 `5e3692cf8b9936f3815e94dcc6aab4c9632497b5`；测试 `147bb185f5946ea8502f41e4aa36004c1efbab2e`。
- CI Run `47289165694` failure，但 Job 没有 steps/logs_url，仍无 Runner 验收证据；本地未运行 gofmt、go test 或 go vet。
- 下一步：覆盖宿主公开过程的 Optional Variant/Missing、Optional ByRef 缺省局部化和 ParamArray/命名参数组合；之后从项目加载入口统一接入完整语义分析，不在单模块 RegisterModule 中强制分析。

---

## 2026-12-04 — 类实例 Optional 默认值作用域

- 类实例 Optional 默认值现通过 `bindOptionalClassProcedureArgument` 在实例字段/类成员上下文中求值，恢复调用方上下文；覆盖类方法、Property Let/Set 的 AST 调用和宿主调用参数绑定。
- 新增测试验证调用方同名变量 99 不会覆盖类实例字段默认值 7。
- 不要在 `RegisterModule` 单模块路径直接调用 `AnalyzeProjectSemantics`：项目语义分析需要完整 Project scopes/reference resolver，单模块误用会破坏跨模块常量。下一步检查项目加载 API 的实际入口，再决定在哪里接入完整验证。
- CI Run `47272223122` failure，步骤与日志未返回，暂不能判断测试结果。
- 提交：`f916e1429c9777262f18bfd9370bf464a3c1af19`、`10fde54e38e2f83a7babc9fda8de9533047b543f`、`f9e59d021e0c3e29a214c0e50ee43e2876a1f55c`。

---

## 2026-12-04 — Optional 默认值声明模块作用域修复

- 普通过程省略 Optional 参数现在在声明模块环境中求值，而非调用方环境；求值前临时切换 Variables、Options 和 currentModule，结束后恢复调用方状态。
- 覆盖普通模块、模块限定及跨项目模块限定调用。新增回归测试：调用方 DefaultValue=99、声明模块 Const DefaultValue=7，调用必须取 7。
- 当前只确认标准模块普通过程路径；Property Let/Set、类实例方法和外部过程的独立绑定路径仍待审计。
- 提交：`0dad29646fe2d0f07a82f3cb7cee3c3c99582486`、`72f0a9bae54328e2a196691a91568ed51523a796`、`ff2a53c0a5903976809b7df5630e9cc063272d15`。
- CI 待检查。

---

## 2026-12-04 — Optional 枚举常量默认值语法对齐

- Parser 的 PAR217 现在允许单层 `EnumName.Member` 候选表达式；实际枚举身份和常量依赖仍由 semantic resolver 判定。普通对象成员访问不能通过 SEM026。
- 新增 qualified enum parser 回归，补充 MemberExpression nil 防御。
- 现有 `DiagnoseOptionalParameterDefaults` 已覆盖 Const 递归依赖、Enum、内置常量、跨项目引用、循环检测和参数类型转换，并由 `AnalyzeProjectSemantics` 调用。
- 提交：`1e91cec52dd12f7d0d42ff61eebd5e58a4ef70af`、`1db00e5e665bad104c175070536c5702562c80e5`、`70383829c82e6a23887147be12e2711cee9d94b9`。
- 下一步：确保运行时注册模块也执行统一语义诊断；Optional 默认值应在声明模块环境求值，避免调用方同名变量污染默认值。

---

## 2026-12-04 — Optional 默认表达式语法约束

- Parser 新增 PAR217，拒绝 Optional 默认值中的函数调用、成员访问和 New 等执行型表达式。
- 允许字面量、标识符候选、常量一元/二元运算和括号表达式；新增正反向 parser 测试。
- 重要边界：标识符是否为真实 Const/枚举成员尚未在语义层验证。下一步必须补上模块级名称解析，避免将可变变量误认为合法默认常量。
- 提交：`4040b6d0fcf06690b5d74e4b695a45369cec3798`、`4febf0bf032d2859485ddf6bddb8fc89dbfd6955`、`11a5b03c80ed23dea0472ac6ea07c14641f04679`。
- CI 待验收。

---

## 2026-12-04 — Optional Variant 显式 Missing 与 Empty/Null 区分

- 扩展 `TestStandardProcedureByRefAndOptionalVariantMissingEmptyNull`，覆盖 `CheckOptional(counter,)` 显式 Missing 位置槽位。
- 对照完全省略、显式 Missing、Empty、Null，锁定只有 Missing 状态使 `IsMissing` 为 True；ByRef counter 仍按每次调用写回。
- 提交：`0a7c14f32afccc1530ea50cc0c52e80e6794d64a`；CI 待验收。
- 下一步：审查 Optional 默认表达式合法性和求值上下文；确认常量默认值的类型转换规则，并为非法非恒定默认表达式补充注册期拒绝测试。

---

## 2026-12-04 — 普通过程 Optional ByRef 缺省值隔离

- 新增 `TestStandardProcedureOptionalByRefDefaultIsLocalButSuppliedArgumentAliases`。
- Optional ByRef Long 参数省略时，默认值在被调过程局部使用，修改不得写回调用方；显式命名传入变量时必须继续别名写回。
- 提交：`b9c68a515252cfd480851ddaae321bdb52fa3286`；CI 待验收。
- 下一步：验证 Optional Variant 的显式 Missing 与省略参数、Empty、Null 的区别；再审查 Optional 默认表达式的声明期合法性，避免在调用方上下文中错误求值非恒定表达式。

---

## 2026-12-04 — 普通过程 ByRef 多参数预检原子性

- 新增 `TestStandardProcedureByRefBindingPreflightsAllArguments`：第一个 ByRef Long 实参有效，第二个 ByRef Long 实参实际为 String；绑定必须失败且过程体不得执行，两个调用方变量保持原值。
- 当前实现逐项创建局部 frame 绑定引用，但调用过程体发生在全部参数绑定成功之后；本测试用于锁定该边界。
- 提交：`6faebec4dc9e4106e366893cd8a56665f73b5827`；CI 待验收。
- 下一步：核查 Optional ByRef 的缺省值/Missing 语义以及 Optional Variant 与 Optional typed parameter 的合法性边界；再覆盖宿主 API ByRef 返回快照在失败情况下的可观察行为。

---

## 2026-12-04 — 普通过程 ByRef 命名实参与非变量拒绝

- `standard_procedure_byref_byval_test.go` 新增 ByRef 常量/表达式实参拒绝测试，并检查拒绝后调用方变量未改变。
- 新增命名实参 `Increment value:=counter` 的写回测试，验证命名参数路径仍绑定调用方 cell。
- 提交：`fce8ba4f52711b0996b76a2ab515dbbb25e75d8d`；首次 CI Job 没有 steps/logs，已重跑失败 Job，Run `47270025086` 当前 queued（attempt 2），仍待执行结果。
- 下一步：复核命名参数/Optional/Missing 的参数位置计划与 ByRef cell 绑定交界，补齐多参数调用中后续参数绑定失败时的无副作用保证；再进入宿主过程 ByRef 写回错误语义。

---

## 2026-12-04 — 普通过程 ByRef 同一实参别名

- `standard_procedure_byref_byval_test.go` 新增两个 ByRef 参数传入同一个调用方变量的回归：过程体分别修改 first、second，最终共享变量应累计两次修改。
- 运行时绑定路径使用 `frame.BindReference(parameter.Name, argument.cell)`，当前测试锁定同一 cell 的别名语义。
- 提交：`968120b3e5c3ece29c5de017b87b3fcb9aab8fc3`；CI 尚无可见 Runner 结果。
- 下一步：增加普通过程 ByRef 类型/参数绑定失败的完整测试矩阵，重点验证所有参数预检完成前不执行过程体、也不改变调用方存储；随后覆盖命名参数 ByRef。

---

## 2026-12-04 — 普通过程 ByRef / ByVal 参数绑定对照

- 新增 `internal/interpreter/standard_procedure_byref_byval_test.go`。
- 已注册 Standard Module 的 Sub 调用路径覆盖 ByRef Long 参数修改调用方变量（40 → 41），以及 ByVal Long 参数重新赋值不影响调用方变量（仍为 40）。
- 本轮新增测试，没有改动生产绑定代码；提交 `d47a5bd4cca86d2422dc40fef201163e9c176873`。
- 该提交目前未返回可见 GitHub Actions workflow run，Go Runner 结果待验收。
- 下一步：补充普通过程 ByRef 常量/表达式拒绝、类型不匹配前置原子性，以及命名参数 ByRef 写回测试；再扩展宿主 API 值快照协议。

---

## 2026-12-04 — Property Set ByVal 参数隔离对照

- 新增 `internal/interpreter/property_set_byval_isolation_test.go`。
- Property Set 的 ByVal Long 索引参数和 ByVal Variant 对象值参数在 Setter 内被重新赋值；断言调用方索引保持 4、对象变量仍为 Object。
- 与 `property_set_byref_error_semantics_test.go` 对照：ByRef 写入在 Setter 后续错误时保留；ByVal 重新赋值仅作用于被调过程局部参数。
- 测试提交：`308b3822a42fba96cf2695dc623b97a6e43240bf`。
- 该提交未返回可见的 GitHub Actions Run，当前尚无 Runner 验收证据。
- 下一步：将 ByRef/ByVal 对照扩展到普通过程调用和宿主 API 的命名参数入口，明确宿主侧 ByRef 更新快照与解释器内部共享 cell 的边界。

---

## 2026-12-04 — Property Set ByRef 运行时错误后的写回语义

- 新增 `internal/interpreter/property_set_byref_error_semantics_test.go`。
- Setter 先修改 ByRef Long 索引参数，再将 ByRef Variant 对象实参设为 Nothing，随后调用未定义过程触发错误。
- 测试要求赋值语句最终返回错误，同时调用方索引值仍为 5、对象变量仍为 Nothing。该行为验证 ByRef 是直接别名语义：执行中已完成的写入不会因后续运行时错误自动回滚。
- 测试提交：`9dae73fd8387ac397ad4470399ca280325141a26`。
- 尚未发现该提交对应的 CI Run；因此测试尚未获得 Runner 验收。
- 重要语义边界：绑定/签名校验失败必须在 Setter 执行前拒绝，不产生过程体副作用；Setter 已经开始执行后发生错误，则此前完成的 ByRef 写入保留，不模拟事务回滚。
- 下一步：增加普通过程、Property Let/Set、宿主 API 三种调用入口的 ByRef 与 ByVal 对照测试，确认值隔离和引用别名边界一致。

---

## 2026-12-04 — Property Set ByRef 对象类型与常量实参校验

- 新增 `internal/interpreter/property_set_byref_validation_test.go`。
- 覆盖 Property Set 最终 ByRef 对象形参声明类型不匹配，以及常量作为 ByRef 属性值实参两种拒绝路径；两项测试均通过观察 ByRef 索引变量保持 4，验证 Setter 体没有在绑定失败后执行。
- 测试提交：`6550f88bd6208e14811b158ff61f2a577f4543be`。
- 状态文档提交：见 `docs/DEVELOPMENT_STATUS.md` 本节。
- CI Run 47269269097 为 failure，但 Job 144827562893 未提供 steps/logs_url；日志下载返回 BlobNotFound，无法确认 Runner 是否真正执行测试。因此本轮测试待验收，不得标记为通过或归因为源码失败。
- 下一步：重试 CI；取得有效执行日志后，补充 Setter 执行错误时的 ByRef 写回/回滚语义测试，并审查属性访问器与普通过程参数绑定的一致性。

---

## 2026-12-04 — Property Let ByRef 参数绑定失败原子性测试

- 新增 `internal/interpreter/property_setter_binding_atomicity_test.go`。
- 测试 Property Let 的索引参数和最终 value 参数均为 ByRef；索引实参为 Long，最终 value 实参为 String，而形参要求 Long。
- 断言赋值因 ByRef 类型不匹配而报错，并且 Setter 体内对索引执行的递增没有发生，调用方 `indexValue` 仍为 4。
- 该用例验证所有 ByRef 参数必须在 Setter 执行前完成绑定和类型校验，避免后续参数绑定失败时出现部分副作用。
- 提交：`f59040140fc9be6908544d3561fddb2ae76a6212`。
- CI Run 47264434479（Go 1.23）返回 failure；Job 144811495914 未提供 steps/logs_url，无法取得 Runner 输出。因此本测试仍待验收，不能推断具体失败原因。
- 下一步：扩展到 Property Set 对象形参类型不匹配、常量实参拒绝，并确认运行时参数校验覆盖属性 setter 的 AST 路径。

---

## 2026-12-04 — Property Set ByRef 对象变量替换回归测试

- 新增 `internal/interpreter/property_set_byref_test.go`。
- 测试以 Variant 变量承载对象引用，Property Set 的最终 Variant 参数声明 ByRef，Setter 执行 `Set newValue = Nothing`；调用后断言调用方 `sourceObject` 已变为 Nothing。
- 同一 Setter 的 ByRef Long 索引参数也执行递增，断言 `indexValue` 从 4 变为 5。该用例同时覆盖索引参数和最终赋值参数均为 ByRef 的绑定组合。
- 提交：`1556907b7ed53ddae77c3e04bb59bd2cff93164a`（初始测试），`9e79882c311538e14fb24909e3c3fdc3e220c769`、`30c42d8336da31cce31c18af2523a6633fa8f035`（测试修订）。
- CI Run 47264099653（Go 1.23）返回 failure；Job 144810402020 未返回 steps/logs_url，日志下载返回 BlobNotFound。无法判断是测试失败还是 Runner/日志基础设施异常，不能据此认定该测试失败或通过。
- 下一步：核查测试执行结果；随后增加 ByRef 常量拒绝、对象变量声明类型约束，以及 Setter 出错时是否避免错误写回的测试。

---

## 2026-12-04 — 修复 AST Property Let/Set 最终 ByRef 参数引用传递

- 修复 `classInstance.assignPropertyWithArguments`：新增最终赋值参数 AST 表达式；当 Property Let/Set 最后一个参数为 ByRef 时，通过调用方 `resolveLValue` 获取真实存储 cell，并交给既有 `invokeBound` / `invokeProcedureDeclaration` 参数绑定与写回流程；ByVal 则继续使用已求值 Variant 的克隆值。
- 修复普通成员赋值入口：`item.Value = sourceValue` 过去走值型 MemberLet/Set Writer，现对 GoVBA class instance/interface property setter 走 AST 参数绑定路径。索引属性、默认成员、接口默认属性以及 Property Get 返回对象的默认成员赋值也已传递原始 value expression。
- 保留值型宿主 API（`LetMember` / `SetMember` / `*WithArguments`）原有临时 cell 行为，不改变 Office Adapter 的宿主调用契约。
- 新增 `property_let_byval_test.go`，验证 ByVal setter 内部修改参数不会写回调用方；既有 `property_let_byref_test.go` 现在覆盖相反语义（ByRef 应写回）。
- 生产代码提交：`07f7f959b77e488d73b13c3aeb0ee10e11705f08`、`7b783906ad880e6a03a4d69b1c7a13a5768b7eeb`、`9546f889f3ad06c889a7c277f87ab9ae5eb648bf`、`4ba919f3536ed678ff20b054a0e50a9a7ab57a0f`、`5527d2f52869d819e3a09dac1bbf70134004a6b5`、`1e05b517778188084cb62c65b86816195abe6d0c`。
- 回归测试提交：`2a07e17d3832dc7d758efb3d9ec6a874eed94b29`。
- CI Run 47263664292（Go 1.23）failure；Job 144808973059 未返回 steps，日志下载返回 BlobNotFound。没有有效 Runner 输出，本地也未执行 Go 测试，因此当前不能宣称测试通过。
- 下一步：增加 Property Set 的 ByRef 对象引用替换测试；覆盖 ByRef 参数类型约束、常量拒绝和索引参数与最终 value 参数同时 ByRef 的场景；检查接口视图属性赋值路径的回归。

---

## 2026-12-04 — 定位 Property Let/Set 最终 ByRef 值参数写回缺口

- 审查 `class_runtime.go` 的属性赋值入口后，定位到明确的实现缺口：AST 路径 `assignPropertyWithArguments` 虽然对 ByRef 索引参数调用 `caller.resolveLValue` 并保留 `cell`，但最终赋值参数仍通过 `hostMemberArgument(valueParameter, value)` 创建私有临时 cell；该路径没有取得调用方赋值表达式的 LValue，也没有把 Setter 修改后的 cell 写回调用方。
- 同文件中的 `invokePropertySetter` / `LetMemberWithArguments` / `SetMemberWithArguments` 属于值型宿主 API，ByRef 临时 cell 对宿主调用是合理的；不能将宿主 API 的参数模型直接用于解释器 AST 调用。
- 新增的 `property_let_byref_test.go` 正是针对 AST 调用写回语义的回归测试；由于 CI Job 47262994427 未返回日志，目前不能确认 Runner 是否已执行到该断言。
- 后续实现必须将最终赋值参数的 AST 表达式传入 AST setter binder：ByRef 时通过 caller.resolveLValue 取得调用方 cell，ByVal 时 Evaluate；Setter 成功后由 invokeBound 的既有 cell 写回机制更新原变量。对象 Property Set 也应采用同一规则，同时保留 Nothing/对象类型检查。
- 暂不改造值型宿主 API，避免破坏 adapter 的既有契约。先检查赋值语句 evaluator 的调用点，再以最小签名变更贯通 AST 表达式；补充 Property Set ByRef 对象变量替换测试及 ByVal 不写回测试。
- 本次仅记录实现定位与重构边界，未修改生产代码。

---

## 2026-12-04 — Property Let ByRef 赋值参数写回测试（待 CI 验收）

- 新增 `internal/interpreter/property_let_byref_test.go`。
- 测试定义 ByRef Property Let value 参数，在 Setter 内修改参数值（+1），随后验证调用方变量与属性存储值均反映修改结果，覆盖 ByRef 写回的端到端路径。
- 测试提交：`c12e0c7a35a434c84a18076bc52421519109c125`。
- CI Run 47262994427（Go 1.23）返回 failure，但 Job 144806791283 未提供 steps/logs_url；缺少实际测试日志，不能判断具体失败原因，结果待验收。
- 下一步：增加 Property Set ByRef 对象引用参数的可观察写回测试，并检查属性赋值表达式是否保留源变量的可寻址引用。

---

## 2026-12-04 — Property Set Optional 索引默认值测试（待 CI 验收）

- 新增 `internal/interpreter/property_set_optional_default_test.go`。
- 使用对象属性的 Property Get/Set 配对，索引参数均为带默认值的 Optional Long；执行 `Set holder.Child = child` 时省略索引，通过类内观测方法验证 Setter 实际收到默认值 5，并确认对象引用可由 Getter 读回。
- 测试提交：`1c17e695bcd0183ec38433bc7dd0d2b3f80bcf4a`。
- CI Run 47262752773（Go 1.23）返回 failure，但 Job 144805970744 未提供 steps/logs_url，当前无法判断源码测试结果；测试待可用日志验收。
- 下一步：补齐 Property Let/Set 的 ByRef 参数写回与命名索引调用覆盖；之后统一检查普通过程与属性访问器的 Missing/ParamArray 绑定差异。

---

## 2026-12-04 — Property Optional 索引默认值执行测试（待 CI 验收）

- 新增 `internal/interpreter/property_optional_default_test.go`。
- 覆盖同名 Property Get/Let 的 Optional Long 索引参数均带默认值；省略索引执行 Let 时应用 Setter 默认值，随后省略索引读取时应用 Getter 默认值，并通过最终结果验证两端均生效。
- 测试提交：`a0d773769fdf3aed8a9eb82636b4f5313ff66426`。
- 未取得 Go Runner 执行结果；该测试尚未标记通过。
- 下一步：扩展 Property Set 的 Optional 索引默认值场景，并对 AST 调用、宿主命名参数调用两条路径的参数绑定行为做一致性测试。

---

## 2026-12-04 — Property Get Optional + ParamArray 组合调用覆盖（待 CI 验收）

- 新增 `internal/interpreter/property_optional_paramarray_test.go`。
- 用例一：Optional 固定参数带默认值，调用时用空位置占位省略该参数，后续多个实参进入 ParamArray，验证 Getter 中组合计算结果。
- 用例二：Optional 固定参数与 ParamArray 同时存在，调用时两者均不显式传入，验证默认值生效且空 ParamArray 不影响调用。
- 测试提交：`b49ea070f0412401ce5a2f108d1d4e6b91ef7529`。
- 本次提交查询未发现关联 push workflow run；此前 CI Job 日志多次返回 BlobNotFound。当前没有 Go Runner 执行证据，测试结果待验收。
- 下一步：将相同组合扩展到 Property Let/Set，并审查普通成员调用、属性 Getter、Setter 在命名参数及 ParamArray 绑定上的重复实现和差异。

---

## 2026-12-04 — Property Get ParamArray 调用覆盖（待 CI 验收）

- 新增 `internal/interpreter/property_paramarray_test.go`：构造带 ParamArray Variant() 的 Property Get，验证末尾多个实参被收集为数组并可在 Getter 内按索引读取；另覆盖 ParamArray 非末尾时注册失败。
- 测试提交：`1cb8ef07f616a1cc0647ba7cbe0f61ca777998e2`。
- 运行状态：提交后未发现关联的 GitHub Actions push workflow run；此前 Run 47261941866 的 Job 日志 API 返回 BlobNotFound，无法取得测试执行证据。当前不宣称测试通过。
- 下一步：核对 ParamArray 参数 AST 的数组/Variant 归一化要求，以及 Property Get 的 positional/named invocation 分派；然后补充 Optional 固定参数 + ParamArray 尾参混合调用与零尾参场景。

---

## 2026-12-04 — Property Optional 索引参数执行闭环

- 修正 Class Module Property 注册期约束：Property Get 允许 Optional 索引参数；Getter 的 ParamArray 允许处于末尾位置。Property Let/Set 允许 Optional 索引参数，但最终赋值参数必须 required，Setter 不允许 ParamArray。
- 新增解释器端到端测试：Property Let 写入和 Property Get 读取均省略 Optional 索引参数。
- 生产代码提交：de8de88bfc8ed4b32fd47ea607b8e4c0b5ee62cf；测试提交：aebba78205895c9ae814adc4b3df0732e674606d。
- 本轮尚未取得 Go Runner 执行证据；不得将测试描述为通过。下一步补齐 Getter ParamArray 末尾参数的注册/调用测试，并核对普通过程参数验证与属性访问器是否共享相同的 ParamArray 规则。
- 保留边界：Property Let/Set 的 Optional 索引默认值、命名索引、显式 Missing 和 ByRef 写回仍需分别覆盖；不能用单个省略参数用例代表全部兼容性。

---

## 2026-12-04 — Property Optional/ParamArray 参数规则修正

- 本轮纠正上轮错误收紧：VBA 允许 Property Get 的 Optional 索引参数，也允许 Property Let/Set 的 Optional 索引参数；Setter 最后的 value/reference 参数必须 required。
- Property Get 的 ParamArray 允许作为独立 Getter 的末尾参数；Property Let/Set 无法将 ParamArray 放在索引位置（后面还必须有赋值值参数），赋值值参数本身也不能是 ParamArray。
- samePropertyIndexParameter 已比较 Optional、ParamArray、默认值表达式，因此 Get/Let 配对时 Optional/default 必须一致。
- 新增合法/非法注册期测试，并增加端到端执行测试：省略 Optional 索引后，Property Let 写入和 Property Get 读取均成功。实现提交：25d57245468d82d804adf8a3785d15a8d162f04e；测试提交：93b078651313af2f4b6e8879e73b270eb6460389、0a82794c42685d04361f3eaf03c9fb0f6a7dd7b1。
- 下一步：审查 Property Get ParamArray 与通用参数语义验证是否一致；并为 Optional 索引参数增加真实调用时省略参数的执行测试，而不止注册测试。
- 待有效 Go 1.23 Runner 执行 gofmt -l .、定向测试、go test ./...、go vet ./...。
- CI：Run 47208954832（Go 1.23）已触发重跑；原 Job 144620866479 failure，但 steps/logs_url 均为空，缺少 Runner 执行证据，不能据此判定代码失败或通过。

---

## 2026-12-04 — 混合可见性 Property 签名一致性

- 将 Property Get/Let/Set 同名声明的索引参数校验扩展到所有可见性组合，避免 Private getter 或 setter 绕过签名验证。
- 官方 [MS-VBAL] 规范明确同一模块内同名属性声明的参数列表必须等价，包括参数数量、对应参数名称、类型及参数机制。实现继续复用 samePropertyIndexParameter。
- 新增测试覆盖 Private Getter/Public Let、Public Getter/Private Let，以及参数名称、类型、ByRef/ByVal 不一致。
- 实现提交：c4b55a71eba6d77cc28dead339cfca8a8f894d6e；测试提交：6052e5ea9861f1b0b90f176090a933c0a2d05ac2。
- 下一步：核对 Private/Friend/Public 访问级别合法组合与默认成员路径；注意可见性限制与参数签名一致性是两个不同规则，不能混为一谈。
- 待有效 Go 1.23 Runner 执行 gofmt -l .、定向测试、go test ./...、go vet ./...。
- CI：Run 47208252716（Go 1.23）已触发重跑；原 Job 144618347490 failure，但 steps/logs_url 均为空，缺少 Runner 执行证据，不能据此判定代码失败或通过。

---

## 2026-12-04 — Property Optional/ParamArray 参数限制

- 参考 Microsoft VBA 官方文档补齐 Property Get/Let/Set 参数限制：所有属性访问器参数均不得声明 Optional 或 ParamArray。
- 实现检查覆盖 Getter 参数和所有 Setter 参数；新增六组负向注册测试，以及 required index/value 正向测试。
- 实现提交：2a61b6c36131748a8988e3d7f3e7242bf78b9883；测试结构修正：cf58d05b7efd1834b830dc959ffaef37bf6a2172；测试最终提交：2ba884b902b2dd96834cb2fce5258b5bb531938e。
- 下一步：继续核对 Property accessor 的参数名、ByVal/ByRef、数组声明和类型一致性；现有 samePropertyIndexParameter 已比较这些维度，但需要确认 Getter 单独声明、Let/Set 共存路径都受到相同约束。
- 待有效 Go 1.23 Runner 执行 gofmt -l .、定向测试、go test ./...、go vet ./...。
- CI：Run 47207860169（Go 1.23）已触发重跑；原 Job 144616931384 失败但 steps/logs_url 为空，未提供 Runner 执行证据，暂不能判定为代码失败或通过。

---

## 2026-12-04 — Private Property Set 值类型验证

- 发现上一轮只把 write-only Property Set 类型验证移动到 publicSetters 循环，Private setter 仍被跳过。现将验证移动到全量 setters 循环，Private setter 同样执行类型约束。
- 新增 TestPrivatePropertySetValidatesReferenceValueType：Private Property Set Object/Variant 通过，Long 拒绝；Private Property Let Long 通过。
- 实现提交：843496b42930b521dac31738521c0109d4adac4e；测试提交：776f391f1fbc1e73c4f748023316964c5ae9ca2f。
- 待有效 Go 1.23 Runner 执行 gofmt -l .、定向测试、go test ./...、go vet ./...。
- CI：Run 47207462909（Go 1.23）重跑已触发；原 Job 144615466648 failure，但 steps/logs_url 为空，没有 Runner 运行记录。当前不能据此判定代码失败或通过。
- 后续继续审查 Property Get/Let/Set 访问级别组合、默认成员和命名参数绑定；不要把声明期检查扩展成未经验证的 VBA 规则。

---

## 2026-12-04 — Write-only Property Set 类型契约

- 修复 validatePropertyAccessorContracts 中的验证顺序：Property Set 的最后一个值参数必须始终为 Object、Variant 或已注册类引用，不能因没有 Property Get 而跳过。
- 新增正反向注册测试：write-only Property Set Object/Variant 通过，Long 被拒绝；write-only Property Let Long 仍通过。
- 实现提交：6ed7f41df1ab0311d889d6c7126caa0f502b6a56；测试提交：0f5ab2724ac19fcd777c51e2871f7b78ad963bff。
- 待有效 Go 1.23 Runner 执行 gofmt -l .、定向测试、go test ./...、go vet ./...。
- CI：Run 47207127568（Go 1.23）重跑已触发；原 Job 144614286475 失败且 steps/logs_url 均为空，尚无有效 Runner 执行证据，不能归因为代码失败或宣称通过。
- 下一步：继续审查 Property Get/Let/Set accessor visibility、参数契约与默认成员路径；所有兼容规则必须先用官方 VBA 行为或可复现测试确认，不臆测 scope 规则。

---

## 2026-12-04 — 只读索引对象属性错误映射

- 将 hasReadOnlyScalarProperty 收敛为 hasReadOnlyProperty：只要同名 Property Get 存在且没有声明字段，就不能在缺少对应 Property Let/Set 时退化为数组字段赋值；返回类型为 Object/类引用、Variant 或标量均遵循只读属性路径。
- 原判断只把非 Object 标量返回值视为只读，导致 Object 返回值的索引属性可能落入 writeArrayField，错误类别依赖后续数组写入路径。
- 新增 TestReadOnlyIndexedObjectPropertyRejectsLetAndSet，从 VBA 源码分别执行普通 Let 与 Set，断言两者均映射为 VBA 451。
- 生产代码提交：e44f0b79187dd896066b3818dd8fa2a4713617c6；测试提交：3ed282aec02045cbde351ac5d99abfaeb46f2ff0。
- 测试仍需有效 Go 1.23 Runner 执行 gofmt -l .、定向测试、go test ./...、go vet ./...。
- CI：Run 47206492672（Go workflow）重跑后仍为 failure；Job 144612172757 没有 steps 和 logs URL，未获得 Runner 实际执行证据。该状态不能作为源码测试失败或通过的依据。
- 不将这一局部错误映射修复描述为完整 Property 语义兼容。

---

## 2026-12-04 — 修正统一类型分类的本地遮蔽优先级

- 修正 `resolveVBATypeKind` 的查找顺序：先检查当前模块的 UDT / Enum 声明，再检查项目级 UDT 注册表。
- 这与 `RegisterModule` 的既有语义保持一致：模块内 Private 类型可以遮蔽项目级 Public UDT；否则类型分类器会错误地把同名本地 Enum 判成 UDT。
- 新增回归测试：Private UDT 遮蔽项目 Public UDT、Private Enum 遮蔽项目 Public UDT，均验证大小写不敏感解析。
- 实现提交：`a3ff93198780befca2dc04cf3febead0c2520025`；测试提交：`d3cabf75d5cb1b50554563f5e45069782c0d3703`。
- 这轮仅修复分类器的名称遮蔽顺序，不代表变量、参数、返回值声明已全面接入类型解析器；仍需逐步迁移并增加注册期诊断。
- CI 需要有效 Go Runner 验收，当前不能据 workflow failure 推断代码测试失败。

---

## 2026-12-04 — 统一解释器类型分类入口

- 在 `internal/interpreter/class_runtime.go` 新增统一的 `resolveVBATypeKind`，将类型分类集中为 Intrinsic、Object、Class、UDT、Enum、Unknown 六类。
- Property Set 规则改为消费统一分类结果，只接受 Object 与 Class；不再在自身函数中重复维护内置类型、UDT、Enum 和类名判断。
- 分类覆盖大小写不敏感的项目 UDT / Class 名称、当前模块私有 UDT / Enum、当前类自身名称、Object / Variant、内置标量和未知类型。
- 新增分类矩阵测试与大小写不敏感测试。
- 实现提交：`79689757df1a09bf61533728a02f8407a0754f8d`；测试提交：`d416ccd8d549f746fbfb0850f6542c7c798b89a6`。
- 当前统一分类器先用于 Property Set 注册期校验；变量、参数、返回值及运行期赋值仍有各自现有检查路径，后续逐步迁移，不能将此项描述为全语言类型检查已统一。
- 待真实 Go Runner 执行 gofmt、定向测试、`go test ./...` 和 `go vet ./...`。

---

## 2026-12-04 — 跨项目 Enum 可见性接入 Property Set 类型解析

- 扩展 `hasVisibleEnumType`：按模块访问级别识别 Enum；当前模块自己的 Private Enum 可见，其他模块只将 Public/Global Enum 视为可见类型。
- 遍历 `EvaluationContext.projectReferences`，识别已注册引用项目中的 Public/Global Enum；使用 context visited 集合防止引用环导致递归。
- 修正此前跨项目 Enum 判断边界：引用项目的 Private Enum 不应遮蔽消费项目中同名的已注册 Class Module。
- 新增测试：引用项目 Public Enum 不能作为 Property Set 值；引用项目 Private Enum 不影响本地同名类类型。
- 实现提交：`e14de0d73913a5b28b330a8d9282c530895c1111`；测试提交：`bea014fdacaf1cbea777257ee79e60ea02730cc5`。
- 注意：这是 Property Set 语义检查的可见性解析，不代表已实现完整 Enum 显式导入、枚举成员限定名解析或跨项目 Enum 常量求值。
- 待有效 Go Runner 执行 gofmt、定向测试、`go test ./...`、`go vet ./...`。

---

## 2026-12-04 — Property Set 类型判断接入项目级符号信息

- 将 Property Set 类型判断从单个模块 AST 扩展为 EvaluationContext + 当前类模块上下文，复用已有项目级 Public UDT 注册表、显式导入的引用项目 UDT、已注册模块以及类模块注册表。
- Property Set 最终值参数现在拒绝：当前类模块的私有/本地 UDT、项目级 Public/引用 UDT、当前模块 Enum、其他已注册模块导出的 Public/Global Enum，以及未解析的类名。
- 合法对象类型要求 Object / Variant、已注册的 Class Module、当前类自身类型，或由宿主对象工厂注册的类型。避免把拼写错误或未知类型默认当作类类型。
- 新增跨模块 Public UDT / Enum 拒绝测试、未解析类名拒绝测试、已注册 Class Module 类型接受测试；失败注册均验证无类注册表副作用。
- 实现提交：`01a9c62d7102cd1d361fbe56bbb04d2943fc28a1`、`8c4e0ffb4f2bf2271f280d572b38b8e250e33042`；测试提交：`96bb86e4b79bd6b385f8c88180cfe0a8064df3e8`。
- 注意：跨模块 Private Enum 不应被其他模块的声明直接引用；当前类型解析仅将其作为当前模块局部类型处理。引用项目 Enum 的显式导入路径尚未建立，待语义项目引用类型系统扩展。
- 待有效 Go Runner 执行 gofmt、定向测试、`go test ./...`、`go vet ./...`。

---

## 2026-12-04 — Property Set 明确拒绝 UDT 与 Enum 值类型

- AST 已具备 `UserTypeDeclaration` 与 `EnumDeclaration`，因此无需等待完整项目符号表，就能识别当前 Class Module 内声明的 UDT / Enum。
- Property Set 最终参数检查现在接收所属模块，并拒绝该模块中声明的 UDT 与 Enum；Object、Variant、可能的类类型仍按现有规则处理。
- 新增 UDT / Enum 两类回归测试，并验证非法注册不会污染类注册表。
- 实现提交：`bcedeb96fe0c3f9d84d3aad006161db176dd41ea`；测试提交：`4627b7d4374160a257762b035796960b8303829b`。
- 限制：目前只识别当前类模块内声明的 UDT / Enum；跨模块的公共类型需要后续引入项目级类型索引统一解决。

---

## 2026-12-04 — Property Set 与 Variant 属性签名按 VBA 规范修正

- 对照 Microsoft VBA 文档及 MS-VBAL 规范，发现此前将 Property Set 最终参数类型错误地要求与 Property Get 返回类型完全一致。规范要求 Property Let 最终参数与 Get 返回类型一致；Property Set 最终参数则必须是 Variant、Object 或类类型，可以不同于 Get 返回类型。
- 修正注册期校验：仅 Property Let 与 Get 比较值类型；Property Set 单独校验对象引用类型类别。内置标量类型（Byte/Boolean/Integer/Long/LongLong/LongPtr/Single/Double/Currency/Decimal/Date/String/Error）不允许作为 Property Set 最终参数。
- 同时补齐索引参数名称一致性检查；此前类型、传递方式等均比较，但遗漏了参数名称，而 VBA 属性访问器要求对应索引参数名称匹配。
- 新增测试：Variant Get + Variant Let + Object Set 合法组合；Variant Get + Long Set 非法；Get/Let 索引参数名称不一致非法。
- 实现提交：`7648bf75191c34dfe281806bb76afeed99be7f9e`；测试提交：`38b4c741b28180437f3230f80b147b0b20549205`。
- 注意：当前 class 注册器缺少项目级类型分类元数据，非内置类型暂按可能的类类型接受；后续应在项目级类型表接入后区分 UDT 与类类型。
- 规范参考：Microsoft Learn “Writing a property procedure” 与 “Definitions of property procedures for the same property are inconsistent”，以及 MS-VBAL §5.2.3。
- 待有效 Go 1.23 Runner 执行 gofmt、定向测试、`go test ./...`、`go vet ./...`。

---

## 2026-12-04 — Property Let / Set 全访问级别与索引签名校验

- 修正注册期校验边界：此前 setter 参数合法性只对 Public/Default/Global 访问器生效，Private 类成员可能绕过检查；现在所有 Property Let/Set（包括 Private Implements 实现成员）都执行基础参数约束。
- Let 与 Set 可以并存，但索引参数数量及签名必须一致；赋值值参数仍各自独立。
- 新增测试：Private Property Set 的 Optional 最终值参数必须拒绝；Let/Set 索引类型不一致必须拒绝；失败注册不得污染类注册表。
- 实现提交：`72f12d002ba1be6b564f53b3969169f29ce1ad32`；测试提交：`a3c10153f0e8d178358011afbce773b4a15e7355`。
- 待有效 Go 1.23 Runner 执行 gofmt、定向测试、`go test ./...`、`go vet ./...`。
- 下一步：复核 Property Get 与 Let/Set 在默认成员、对象/标量返回类型以及 Variant 声明下的合法组合，避免将访问器的值类型差异错误地等同于索引签名差异。

---

## 2026-12-04 — Property Let / Set 声明期参数约束

- 审查发现：索引属性 setter 的执行路径会在运行期拒绝 ParamArray 与 Optional 最终值参数，但类模块注册期此前没有统一拒绝，导致非法访问器声明可能先注册成功、直到实际赋值才失败。
- `validatePropertyAccessorContracts` 现在在注册期拒绝 Property Let / Set 的任何 ParamArray 参数、nil 参数，以及 Optional 最终值参数；可选索引参数仍允许保留在最终赋值参数之前。
- 新增注册期负向测试，覆盖 ParamArray 索引、ParamArray 值参数、Optional 最终值参数，并确认失败注册不会污染类注册表。
- 实现提交：`665f8b08ce66b8c4f017fafd985d7d73fc060fff`；测试提交：`cbf0f89c47835c79816e7d951d680d95f14272eb`。
- 待 Go 1.23 Runner 执行 gofmt、针对性测试、`go test ./...` 和 `go vet ./...` 验收。
- 下一步：检查 setter 声明的 ByRef/ByVal 参数一致性、Let/Set 双 accessor 共存规则，以及 parser/semantic 层是否应更早报告相同诊断。

---

## 2026-12-04 — 索引属性 Let / Set 双向分派隔离

- 新增 `TestIndexedPropertyLetDoesNotFallBackToSet`：类模块仅实现 Property Get / Property Set，执行普通值赋值 `item.Item(1) = 7`。
- 断言返回 VBA 错误 451，并通过调用计数确认 Property Set 不会被普通 Let 赋值误调用。
- 与 `TestIndexedPropertySetDoesNotFallBackToLet` 组成双向分派隔离覆盖；同时保留索引属性 Property Set 对象身份端到端测试。
- 本轮新增解释器端到端回归测试，没有修改生产代码；仍需真实 Go 1.23 Runner 执行验收。
- 下一步：继续覆盖索引属性 Let/Set 的 ByRef/ByVal、Optional/ParamArray 与对象/标量值边界；优先解决 Actions job 未分配 Runner 的问题。

---

## 2026-12-04 — 索引属性 Property Set 对象身份测试
- 新增类模块 Property Get / Property Set 端到端测试，覆盖 `Set box.Item(1) = child` 与读取后对象身份一致。
- 提交：2494d67df2df190d4434b3dbde5971570267989b。
- 下一步：扩展索引属性 Let/Set 错误分派测试，确认只实现 Let 或只实现 Set 的属性不会错误调用另一种访问器；调查 Actions job 无 steps 的基础设施问题。

---

## 2026-12-04 — Dictionary 默认成员赋值端到端测试
- 新增 interpreter 级测试，验证 `dict("answer") = 42`、`Set dict("child") = child`、`Set dict("nothing") = Nothing`。
- 验证对象身份、NothingKind 和缺失键自动创建。
- 提交：fb60213164b0813c977571b6a700a1dab9b0463f。
- 下一步：检查本轮 CI 是否真正执行步骤；继续扩展对象属性与索引属性 Let/Set 端到端覆盖。

---

## 2026-12-03 — nil receiver Set 错误优先级
- Collection 与 Dictionary 的 Set 默认成员/索引成员入口先检查 nil receiver，再校验值类型。
- 新增 nil receiver + 标量 Set 的错误优先级测试。
- 提交：00667957、c2de0e3b、7d87b42f、e482e5a2。
- 待有效 Go 1.23 Runner 执行完整测试。
- 下一步：继续定位解释器源码目录与真实 Let/Set 分派入口。GitHub 代码搜索目前未返回结果，不能凭空创建或修改不存在的解释器文件；需通过仓库树/目录清单取得准确路径后再做端到端测试。

---

## 2026-12-03 — nil receiver 覆盖扩展
- 新增 Dictionary 和 Collection 公开操作 nil receiver 回归测试，明确区分应返回错误的操作与安全空值读取/清理操作。
- 提交：5b56a6c8、4e21ff03。
- CI 待有效 Go 1.23 Runner 执行。
- 下一步优先审查 Interpreter 的对象成员调用和 Let/Set 赋值分派；低层 nil receiver 测试不应替代端到端语义验证。

---

## 2026-12-03 — Collection nil 接收者赋值安全

- 修复 `LetMemberWithArguments` 对 nil `*Collection` 未防护导致的 panic；现在返回 `ErrCollectionIndex`。
- `SetDefaultWithArguments` 经共享 Let 路径，因此也得到 nil receiver 保护。
- `internal/runtime/collection_test.go` 新增 nil receiver Let/Set 回归测试。
- 提交：adae6336（生产代码）、1da6ebff（测试）。CI 待有效 Go 1.23 Runner。
- 下一步：检查 Dictionary/Collection 所有公开赋值和成员入口的 nil receiver 一致性；随后回到 Interpreter 端到端 Let/Set 语义。

---
## 2026-12-03 — Collection 默认 Item Let/Set 参数验证

- `internal/runtime/collection_test.go` 新增 LetDefaultWithArguments 标量赋值成功测试。
- 新增 SetDefaultWithArguments 标量拒绝及失败原子性测试：错误为 ErrKindMismatch，原始值不变。
- 这些测试只锁定当前 Runtime API 的约束；不能据此认定 VBA Collection.Item 允许或禁止相同赋值语法。下一步必须先用真实 Office VBA 行为或可信兼容性资料确认，再补 Interpreter 端到端测试。
- 提交：6db314bd。CI 待有效 Go 1.23 Runner。
- 后续优先：追踪 Interpreter Let/Set 的赋值目标分派，确认 Collection.Item 和 Dictionary.Item 的属性可写性、默认成员语义及对象赋值行为。

---
## 2026-12-03 — Collection 对象引用与 Nothing 回归

- `internal/runtime/collection_test.go` 新增对象身份和 Nothing 回归：Add/Item/For Each 均保持宿主对象指针身份；Nothing 在存储、key 读取和枚举时保持 NothingKind。
- 新增 SetDefaultWithArguments 测试，验证对象引用及 Nothing 经默认 Item 属性写入后可正确读取。
- 本轮仅新增语义回归测试，没有改变 Collection 的生产行为；Let/Set 的解释器级完整语义仍待继续验证。
- 提交：c8302f09。CI 待有效 Go 1.23 Runner 验收。
- 下一步：追踪 Interpreter 对 Let/Set 的分派路径，针对 Collection.Item 与 Dictionary.Item 建立端到端差异测试；随后梳理 Err 对象与错误号映射。

---
## 2026-12-03 — Dictionary.Items 错误传播

- Items() 旧实现忽略 d.key(key) 的错误并 continue，可能返回缺项的截断数组，调用方无法区分正常空结果与宿主比较器故障。
- 新增 ItemsChecked() 返回 (Variant,error)，对 comparer 错误和 ordered key/value 索引不一致明确报错；InvokeMember("Items") 使用此 API。
- Items() 保留旧签名用于 Go 源码兼容，但运行时/新集成禁止使用该无错误签名，应统一迁移到 ItemsChecked()。
- 测试覆盖第二个 key 比较失败的错误链传播及正常完整顺序快照。
- 提交：d1805727、12231665、2c5b4b20；Go 1.23 CI 待验收。
- 下一步：盘点其他无 error 返回的视图/属性 API，明确哪些不依赖宿主、哪些必须增加 Checked 变体；继续 Item 的对象引用、Nothing 与 Let/Set 语义。

---
## 2026-12-03 — Dictionary 索引扫描失败原子性

- SetKey 与 Remove 的有序 keys 扫描过去忽略 comparer 错误，存在 map 已删除但 keys 未同步的潜在索引损坏风险。
- 现在均采用先定位、后变更：扫描 comparer 错误使用 %w 包装返回；没有成功定位键时不修改任何数据。
- 新增可按调用次数注入错误的 host comparer 测试，覆盖 SetKey 第三次 comparer 调用失败和 Remove 第二次 comparer 调用失败，并断言 Count、Exists、Item 原样保持。
- 提交：c57e6290、8506d06d。CI 待真实 Go 1.23 Runner 验收。
- 下一步：扩展 comparer 错误注入矩阵至 Items/Keys 视图 API；评估其现有无 error 返回签名是否应引入显式错误视图方法，避免吞错；随后继续 Dictionary Item 对象引用及 Let/Set 的语言级差异测试。

---
## 2026-12-03 — Dictionary comparer 错误链与双工厂回归
- Actions Run 47142580975（Test (Go 1.23)）状态 failure，但 Job steps=null、logs_url=null，未启动有效 Runner；测试结果未知，不得宣称通过或归因为代码失败。

- Dictionary.key 为宿主 comparer 错误增加上下文包装（%w），使上层可以识别具体 provider 根因，同时明确标注错误发生在 Scripting.Dictionary 键比较阶段。
- Runtime 新增失败路径矩阵：Add、Exists、Item、SetItem、SetKey、Remove；验证 errors.Is 可穿透包装，且失败不会创建/修改条目。
- Interpreter 新增双激活名测试：Dictionary 与 Scripting.Dictionary 都使用上下文 comparer，并通过 CompareMode=1033 完成大小写不敏感查找。
- 提交：89bd10d3、74127fc8、e00e340e。
- CI 尚未验收；不得将新测试描述为通过。
- 下一步：查明 GitHub Actions Runner 无步骤启动的问题；随后推进 Dictionary Item 的 Let/Set 对象赋值语义与 VBA Err 编号映射，必须用真实 VBA/Office 参考行为验证错误号。

---
## 2026-12-03 — Dictionary comparer 解释器接入与对象引用
- 复核修正：最初只将 `Dictionary` 工厂切换到 `c.newDictionary()`，`Scripting.Dictionary` 工厂遗漏；已由提交 `2612c341` 修复。后续验证需同时覆盖两种激活名称。

- `internal/interpreter/context.go` 新增 `EvaluationContext.SetDictionaryKeyComparer` 和 `newDictionary`；内置 `Dictionary`、`Scripting.Dictionary` 工厂创建实例时读取上下文 comparer 配置。应在创建 Dictionary 实例前配置；不追溯修改已创建对象。
- 默认行为保持 portable Binary/Text comparer；host comparer 可接管 Option Compare、Access DatabaseCompare、LCID。接口回调运行在 Dictionary 锁内，禁止回调同一 Dictionary。
- `internal/interpreter/dictionary_test.go` 新增配置宿主 comparer 后端到端 `CompareMode=1033` / case-insensitive lookup 测试，以及默认工厂拒绝宿主模式测试。
- `internal/runtime/dictionary_test.go` 新增 Add/SetItem/Item/Items 对象身份测试，验证 Variant.Clone 保留 host object identity。
- 提交：`072f6663`、`ec83362a`、`0701039e`、`ea2fb0e1`。CI 待有效 Runner。
- 下一步：补充 host comparer 错误向 VBA Err/错误号映射；确认 Object Item 在 Let/Set 赋值路径中与普通 Variant 值的区分；审查 factory 配置是否需支持并发初始化或不可变 builder。

---

## 2026-12-03 — Dictionary 宿主键比较器注入

- 新增 `DictionaryKeyComparer` 接口，签名为 `NormalizeKey(value Variant, compareMode int32) (string, error)`。
- 新增 `NewDictionaryWithKeyComparer` 和 `SetKeyComparer`。比较器仅可在字典为空时替换；默认构造仍采用 portable Binary/Text comparer。
- 默认 comparer 只实现 Binary 0 与 Unicode simple-fold Text 1；host comparer 可以接管 -1（Option Compare）、2（Access DatabaseCompare）及 LCID（>2），但具体比较行为完全由宿主实现，不能声称本轮已实现 Windows locale。
- 比较器运行在 Dictionary 锁内，必须确定且不得回调同一个 Dictionary。
- 测试：`TestDictionaryHostComparerEnablesLCIDCompareMode`、`TestDictionaryComparerCannotChangeAfterInsertion`、`TestDictionaryPortableComparerStillRejectsHostModes`。
- 提交：`e3ca5f07`、`7ae475e2`。CI 待有效 Runner。
- 下一步：继续审计 Dictionary 的键 Variant 类型语义、对象 Item 引用赋值和错误映射；再考虑将 comparer 注入接到宿主工厂/激活器配置。

---

## 2026-12-03 — Dictionary TextCompare Unicode simple folding

- 将 Dictionary TextCompare 规范化从 `strings.ToLower` 改为 Unicode simple folding：对每个 rune 遍历 `unicode.SimpleFold` 循环，选取折叠环中最小 rune 作为规范形式。
- 覆盖 Kelvin sign、long s、Greek sigma 等 `strings.EqualFold` 等价类；不做 ß -> ss 多字符扩展。
- 该实现提升 Unicode 一致性，但不是 locale/LCID 比较；后续可给 Dictionary 注入 comparer 接口，由 Host Adapter 实现 Windows 区域规则。
- 测试：`TestDictionaryTextCompareUsesUnicodeSimpleCaseFolding`、`TestDictionaryTextCompareDoesNotUseMultiRuneExpansions`。
- 提交：`e801098f`、`25a274b3`。CI 待有效 Runner。
- 后续：检查 CompareMode comparer 可注入架构、SetKey 类型转换边界，以及 Dictionary Object Item 的引用语义。

---

## 2026-12-03 — Dictionary.CompareMode 宿主相关模式边界

- CompareMode 官方值包括 -1（Option Compare）、0（Binary）、1（Text）、2（Access Database）；大于 2 可作为 LCID。GoVBA 目前只实现 0/1，不能假装支持依赖模块 Option Compare、Access 数据库排序规则或 LCID 的比较。
- 新增明确的 `ErrDictionaryCompareModeUnsupported`，并将 SetCompareMode 作为唯一模式验证入口；属性赋值不再先做不一致的 0..2 范围判断。
- 新增命名常量及拒绝模式不改变状态的测试，覆盖 -1、2、1033。
- 官方依据：https://learn.microsoft.com/en-us/office/vba/language/reference/user-interface-help/comparemode-property
- 提交：`0c3f0b3c`、`03898b99`。CI 待有效 Runner。
- 下一步：继续完善 CompareMode=1 的 Unicode/区域性行为；在没有 locale provider 前，明确标注 strings.ToLower 仅是当前近似实现，不是完整 VBA 本地化比较。

---

## 2026-12-03 — Dictionary.Key 键重命名

- 新增 `Dictionary.SetKey(oldKey, newKey)`，采用写锁保证重命名过程原子性；按当前 CompareMode 规范化查找和冲突检查。
- 重命名保留原有 item 和插入顺序；同一逻辑键仅大小写改变时更新 Keys() 中保存的原始 key Variant。
- 缺失旧键返回 `ErrDictionaryKeyMissing`；新键冲突返回 `ErrDictionaryKeyExists`。
- 接入 indexed property Let：`dict.Key("old") = "new"`。
- 测试：runtime 3 组场景 + interpreter 端到端场景。
- 官方依据：https://learn.microsoft.com/en-us/office/vba/language/reference/user-interface-help/key-property
- 提交：`0ee4eef8`、`99678e1e`、`a000d00a`。CI 待有效 Runner。
- 下一步：检查 Key 重命名为 Variant 非字符串值时的实际 VBScript 行为；进一步完善 Dictionary CompareMode 和错误号映射。

---

## 2026-12-03 — Dictionary.Item 缺失键隐式添加语义

- 修复 `Dictionary.Item`：对不存在的键执行读取时，自动插入该 key，value 为 Empty；使用写锁避免 map/key slice 并发写入。
- 保留 key 的原始 Variant，确保 Keys() 返回输入键，而不是规范化后的 map key。
- 新增 `TestDictionaryItemCreatesMissingKeyWithEmptyValue` 覆盖 Count、Exists、Keys、Items。
- 依据 Microsoft Learn Item 属性文档确认该行为：https://learn.microsoft.com/en-us/office/vba/Language/Reference/User-Interface-Help/item-property-dictionary-object
- 提交：`ddd89e7d`（实现）、`f4ebff27`（测试）。CI 待有效 Runner。
- 后续可继续检查 Dictionary.Key 属性的重命名语义、CompareMode 的文本比较边界，以及解释器中读取默认 Item 属性的副作用是否贯通所有访问语法。

---

## 2026-12-03 — Collection For Each 修改期间快照端到端测试

- 新增 `TestBuiltInCollectionForEachUsesStableEnumerationSnapshot`：在 For Each 遍历 Collection 时每轮执行 Add，验证本轮枚举只遍历创建枚举器时的两个元素，新追加的两个元素留在集合中但不进入当前迭代。
- 该测试覆盖解释器执行路径，提交 `f005cf88`。
- 语义状态：这是 GoVBA 当前实现所承诺的快照枚举策略，尚未通过 Office/VBA 宿主差分确认原生 Collection 在枚举中修改时的行为；不要把当前策略直接宣称为 Microsoft VBA 完全兼容。
- CI 仍需有效 Runner 执行；runner_id=0、steps=0 的失败不是测试结果。

---

## 2026-12-03 — Collection Unicode 键比较回归

- 新增 `TestCollectionKeysUseUnicodeCaseInsensitiveComparison`，使用 Kelvin sign（K）覆盖 Collection 键 lookup、重复检测、Before 锚点、Remove。
- 当前生产实现 `findKey` 使用 `strings.EqualFold`，本次确认并固定 Unicode 大小写折叠行为；未修改运行时生产代码。
- 提交：`6978d96f`。待 CI 验收。
- 仍需解决 GitHub Actions job runner_id=0 / steps=0 的执行环境问题；不要把无 Runner 的失败误报为测试失败或成功。

---

## 2026-12-03 — WithEvents Unicode 标识符后缀提取

- 修复 `internal/interpreter/events.go`：`bindWithEvents` 原先用规范化字段名匹配前缀，却用 `len(fieldName)` 对原始过程名切片。Unicode 大小写折叠可能改变 UTF-8 字节长度，导致事件后缀错误。
- 现在使用规范化后的 `procedureName[len(prefix):]` 提取事件名。
- 新增 `TestWithEventsHandlerSuffixUsesCaseFoldedIdentifier`，以 `Key` / `key_Changed` 验证实际绑定和事件回调。
- 实现提交 `1833ec89`，测试提交 `0612f1c9`。待 CI 验收。
- 注意：最近 Actions run 显示 job runner_id=0，job 无 steps；下载日志返回 BlobNotFound。当前 CI 失败是执行环境未提供 Runner 的迹象，不能据此断言 Go 测试失败，也不能宣称测试通过。下一步继续查 Actions 环境状态，并推进其他独立运行时边界。

---

## 2026-12-03 — 嵌套 WithEvents 错误与外层 Resume Next

- 在 `internal/interpreter/with_events_test.go` 新增 `TestOuterHandlerResumeNextHandlesNestedEventCallbackError`。
- 场景：外层 WithEvents handler 设置 `On Error Resume Next`，调用内层事件源；内层 handler 抛出 `Err.Raise 778`。预期错误由外层 handler 当前调用语句接管，随后继续执行 `lastValue = value + 100`。
- 断言：外层 handler 后续语句执行（7 → 107）、`Err.Number = 778`、错误处理模式不泄漏到根调用方，且根级 procedures/Options/currentModule/currentObject/Variables/执行深度恢复。
- 提交：测试 `b7810d35`。当前尚未取得对应 Actions 运行结果；保持待验证，不宣称 Go 测试通过。
- 下一步：核对该提交的 Actions 与日志；若 Runner 可用，执行 Go 1.23 的 gofmt、go test ./...、go vet ./...。若测试失败，先定位错误是在嵌套事件传播、handler error state 还是 frame restore，再修改生产路径。
 
---

## 2026-12-03 — 多接口视图之间转换与对象身份回归测试

- 扩展 `TestImplementsInterfaceViewDispatchAndIdentity`：在已有同一对象实现 IReader/IWriter 的场景中，增加 `Set writer = reader`，验证接口视图可以重新投影到另一个已实现接口。
- 转换后验证 `writer.Read(2)` 仍然分派到 IWriter 对应的私有实现，而不是误用 IReader 同名成员。
- 验证 `reader Is writer` 为 True，确认接口视图转换不创建新对象，底层对象身份保持。
- 代码提交：`27d43fea`。
- CI Run `47112813561` 已结束且结论为 failure；Job `144275770868` 的 steps/logs 未由 GitHub API 提供，下载日志返回 BlobNotFound。当前不能据此判断失败发生在 gofmt、go test 还是 go vet。需恢复可读日志或本地 Go 1.23 验收。

---

## 2026-12-03 — Implements Property Get/Let/Set 契约一致性

- 新增 `validatePropertyAccessorContracts`：在类模块注册时校验公开属性访问器的组合契约；非法属性声明不会进入类注册表。
- 对有 Getter 的属性，Property Let/Set 必须有最后一个赋值参数；其前置索引参数数量、ByRef/ByVal、Optional、ParamArray、数组形状、默认值和类型必须与 Getter 的索引参数一致；最后一个赋值参数类型必须与 Getter 返回类型一致。
- 写入型属性（无 Getter）允许存在，但 Setter 必须至少声明一个值参数。
- 仅校验 Public/Default/Global 暴露的接口成员，不把 Private 辅助成员误当成接口契约。
- 新增 `TestRegisterClassModuleRejectsIncoherentInterfacePropertyAccessors`（类型不一致、索引类型不一致、缺少值参数）和 `TestRegisterClassModuleAcceptsMatchingIndexedInterfaceProperty`。
- 实现提交：`72adb04c`、`f425f8f2`、`eb3b5c0f`；测试提交：`9d114be5`、`816cfa4e`。
- 当前尚未获得本轮提交的 Actions 结果，也未执行本地 Go 工具链；待 gofmt、go test ./...、go vet ./... 验收。

---

## 2026-12-03 — Implements 实现成员必须为 Private

- 修复类模块接口实现校验：实现类必须以 `Private` 声明 `_接口名_成员名`，不再接受 Public、默认访问级别、Friend 或 Global 成员冒充接口实现。
- 注册时通过 `validateInterfaceImplementation` 校验；接口视图运行时 `contractMember` 再次检查访问级别，防止 AST/注册状态发生变化后绕过约束。
- 新增 `TestRegisterClassModuleRequiresPrivateImplementsMembers`，覆盖 Public、Default、Friend、Global 四种非法访问级别；新增 Private 合法路径测试。
- 实现提交：`e0ab8459`、`a9ba9796`；测试提交：`d835fd9b`。
- 当前 GitHub Actions 尚未返回该测试提交的运行记录；未执行本地 Go 验收，不标记为通过。

---

## 2026-12-03 — Implements 表达式签名比较覆盖完整 AST

- 扩展 `sameExpression`，新增 CallExpression（含命名参数）、MemberExpression、IndexExpression、NewExpression、MissingExpression、CaseTestExpression 的结构比较。
- 命名参数名、成员名、类名按 VBA 标识符大小写不敏感规则比较；参数值、索引表达式和 Case 范围上下界递归比较。
- 新增 `TestSameExpressionCoversCompositeVBAExpressions`，覆盖相同/不同调用参数、成员访问、索引访问、New、Missing 和 Case Range。
- 实现提交：`5a1e2f93`；测试提交：`19f2d304`；测试导入格式提交：`2553dc64`。
- 当前提交未获得可用 Actions 结果；仍需执行 gofmt、go test ./...、go vet ./...。不将其标记为通过。

---

## 2026-12-03 — Implements Optional 字符串默认值大小写语义

- 修复接口签名表达式比较器对所有字面量统一使用大小写不敏感比较的问题。VBA 字符串/日期字面量内容按原始值精确比较；Keyword token 仍按 VBA 语言规则忽略大小写。
- 新增 `TestSameProcedureSignatureKeepsStringLiteralDefaultCaseSensitive` 与 `TestSameProcedureSignatureKeepsKeywordDefaultCaseInsensitive`，分别覆盖字符串值大小写敏感和关键字大小写不敏感。
- 实现提交：`a765ef20`；测试提交：`0b84ca57`。未获得该测试提交对应的 Actions 运行结果；不能视为已通过。

---

## 2026-12-03 — Implements 接口签名比较完整性

- 修复 `sameProcedureSignature` 对参数声明比较不完整的问题：现在纳入固定长度 String 宽度表达式、数组标记/维度上下界、Optional 默认表达式，以及原有的 Passing / Optional / ParamArray / 类型信息。
- `sameTypeReference` 比较 `FixedLength`；新增 `sameExpression` 对字面量、标识符、一元/二元表达式和括号表达式进行忽略源码位置的结构比较。
- 新增测试：`TestSameProcedureSignatureIncludesFixedLengthStringWidth`、`TestSameProcedureSignatureIncludesArrayShape`、`TestSameProcedureSignatureIncludesOptionalDefault`。
- 实现提交：`bf82eaff`；测试提交：`9ff956c4`。未取得有效 CI Runner 结果；必须运行 gofmt、go test ./...、go vet ./... 后才能验收。

---

## 2026-12-03 — Host class method ByRef 参数元数据统一

- 将宿主调用路径中的 ByRef 参数 cell 构造抽取为 `hostMemberArgument`，统一用于 class method 的 `InvokeMember` 与 Property Let/Set；ByRef 临时 cell 携带固定长度 String、对象类型及 UDT identity 元数据。
- 修复此前 class method `InvokeMember` 对 ByRef 值参数仅创建普通 cell、丢失声明类型信息的问题。
- 新增 `TestHostClassMethodByRefPreservesFixedStringMetadata`，通过宿主方法调用验证 `String * 2` ByRef 参数将 `ABCDE` 规范化为 `AB`；前一项 indexed property 测试覆盖 `SetMemberWithArguments`。
- 实现提交：`d33b99f3`；测试提交：`401a8309`。尚未取得该提交对应的有效 CI Runner 结果；不得将测试标记为通过。

---

## 2026-12-03 — Host indexed Property Let/Set 的 ByRef 索引参数元数据

- 修复 `invokePropertySetter` 的宿主成员调用路径：ByRef 索引参数此前仅创建无声明元数据的临时 cell，现与最后一个赋值参数统一经过 `propertySetterArgument`，保留固定长度 String、对象类型及 UDT 声明身份。
- 新增 `TestHostIndexedPropertySetterByRefIndexPreservesFixedStringMetadata`，通过 `SetMemberWithArguments` 验证 `String * 2` ByRef 索引参数接收 `ABCDE` 后在 setter 中按固定宽度存储为 `AB`。
- 实现提交：`5597b964`；测试提交：`f443cb54`。
- 最新 Actions run `47110157882` 显示 failure，但 job steps 为 null，无法读取日志；当前不能据此判定测试执行或代码失败。Go 1.23 的 `gofmt`、`go test ./...`、`go vet ./...` 仍待有效 Runner 验收。

---

## 2026-12-03 — Property Set ByRef 对象值参数回归

- 新增 `TestClassPropertySetByRefObjectValueParameter`，覆盖 `Property Set` 的 ByRef 对象值参数，确认临时 cell 携带声明对象类型后，过程参数绑定接受对象引用，setter 能将引用写入类字段，getter 返回原对象。
- 本轮完整提交：`bf02c648`（ByRef 值参数入口）、`c4cebe7f`（标量/indexed 共用临时 cell 与声明元数据）、`493e86b3`（标量 Property Let 固定长度 String 测试）、`276ba9f3`（indexed Property Let 固定长度 String 测试）、`24639504`（Property Set ByRef 对象测试），以及文档提交 `df6be9ca`、`bba8f237`。
- CI 对代码提交仍显示 failure，但 job steps 为空且日志下载返回 BlobNotFound；无法据此确认编译或测试失败原因，必须保留待验证状态。

---

## 2026-12-03 — Property Let/Set ByRef 参数元数据统一

- 将 Property Let/Set 最后一个值参数构造统一为 `propertySetterValueArgument`，同时用于标量和 indexed property 赋值入口。
- ByRef setter 值参数使用私有临时 cell（赋值 RHS 本身没有可别名的变量存储），并复制声明元数据：固定长度 String 宽度及已规范化值、对象类型、UDT 声明身份。这样 `invokeProcedureDeclaration` 的 ByRef 类型校验不再因临时 cell 缺少声明信息而误拒绝。
- 新增标量 `TestClassPropertyLetByRefFixedLengthStringValueParameter` 与 indexed `TestIndexedPropertyLetByRefFixedLengthStringValueParameter`，两者均验证 `String * 3` 参数接收 `ABCDE` 后属性值为 `ABC`。
- 提交：`bf02c648`、`c4cebe7f`（统一元数据处理）、`493e86b3`（标量测试）、`276ba9f3`（indexed 测试）。前一提交 `8c8cf987` 的临时测试迁移到 indexed_property_test，避免重复。
- CI 仍未提供可读日志；当前失败 job 日志端点返回 BlobNotFound，不能判断测试是否运行。

---

## 2026-12-03 — Indexed Property Let 的 ByRef 固定长度参数

- 修复 `classInstance.assignPropertyWithArguments`：Indexed Property Let/Set 最后一个值参数不再一律拒绝 ByRef；对赋值表达式创建私有临时 cell，ByRef 参数修改不会错误地回写 RHS 原变量。
- 该临时 cell 仍通过统一 `invokeBound` / `invokeProcedure` 参数绑定流程，因此参数声明的 `String * n` 元数据会在过程帧中生效。
- 新增 `TestIndexedPropertyLetByRefFixedLengthStringValueParameter`，验证 `item.Item(1) = "ABCDE"` 进入 `String * 3` ByRef setter 后，读取属性得到 `ABC`。
- 提交：`bf02c648`（实现）、`276ba9f3`（测试）；测试未在本地运行，等待 CI。

---

## 2026-12-03 — 固定长度 String 数组的 ReDim / Erase 生命周期

- 新增 `TestFixedLengthStringArrayReDimPreserveAndEraseLifecycle`，覆盖动态 `String * 2` 数组 ReDim 分配、元素写入、ReDim Preserve 扩展、Erase 释放、释放后默认元素值，以及再次 ReDim 后的新元素默认值。
- ReDim Preserve 与 Erase 最终经 `cell.assignValue` 回写，因此复用数组整体规范化逻辑；固定长度元素的默认值保持空格填充。
- 提交：`f77d9035`。该测试尚未获得有效 Runner 结果。

---

## 2026-12-03 — 固定长度 String 数组整体写入规范化

- 抽取 `normalizeFixedLengthString`，统一标量、数组元素的 UTF-16 code unit 宽度截断及空格补齐逻辑。
- 新增 `normalizeFixedLengthStringArray`：数组整体写入时保留所有维度及上下界，逐元素规范化，并规范化数组元素默认值；未分配动态数组仍保持未分配状态，但其元素默认值会按固定宽度处理。
- `variable.assignValue` 在目标具有 `arrayElementFixedStringLength` 且接收 Array 时统一规范化。该路径同时覆盖普通固定长度字符串数组与 UDT 固定长度字符串数组字段代理。
- 新增 `TestFixedLengthStringArrayWholeAssignmentNormalizesEveryElement`（多维数组、非零/负下界、截断与补空格）和 `TestFixedLengthStringUnallocatedArrayKeepsNormalizedDefault`。
- 本轮提交：`b97446f3`（数组规范化实现）、`3828c651`（整体赋值和未分配数组测试）、`4956e3d0`（多维数组覆盖）。尚无本地 Go 执行结果，CI 待检查。
- 仍需继续：ReDim Preserve / Erase 与固定宽度数组元素的端到端覆盖；Property Let / Set 宿主成员赋值链；BSTR 对孤立 UTF-16 surrogate 的无损表示。当前 Go string 转换对被截断的代理对仍可能替换为 U+FFFD。

---

## 2026-12-03 — CI 状态复核

- 最新 HEAD `dbecdf463dc72320405e758423f1bb947c231cd6` 对应 GitHub Actions run `47102282565`，结论为 failure；job `Test (Go 1.23)` 已结束，但 GitHub 返回的 job steps 为空，日志下载端点返回 BlobNotFound，无法确认失败发生在 runner 分配、checkout 还是测试阶段。
- 因无可读日志和步骤，不将失败归因于代码，也不宣称测试通过。后续应在可用 Runner 环境执行 `gofmt`、`go test ./...`、`go vet ./...` 并记录实际输出。

---

## 2026-12-03 — 固定长度 String 的 ByRef 数组参数与返回值

- ByRef 数组参数识别 `Parameter.IsArray`，不再只依赖显式维度列表；保持已分配数组按声明 rank 检查、动态未分配数组允许后续分配的既有行为。
- ByRef `String * n` 数组参数新增元素宽度一致性检查：调用方数组元素声明宽度必须与形参匹配，防止引用绑定后过程内写入产生宽度语义漂移。
- Function 和 Property Get 的固定长度 String 返回变量现在注册固定长度元数据；过程体内对函数名/属性名的赋值会按长度截断或补空格。
- 新增 `TestByRefFixedLengthStringArrayRequiresMatchingElementWidth`、`TestFixedLengthStringFunctionAndPropertyGetResults`。
- 本轮提交：`fde4741d`、`87adfa51`、`2e19bc76`、`443835e2`。未取得有效 Runner 结果，测试待验证。
- 剩余：固定长度 String 数组整体复制/赋值路径、Property Let/Set 的完整宿主属性调用链差分验证、UTF-16 孤立代理项/BSTR 表示；不要把 Go rune 字符数作为 VBA 固定长度依据。

---

## 2026-12-03 — 固定长度 String 的 UDT 字段与数组元素

- `variable` 增加 `arrayElementFixedStringLength`，让数组元素代理存储单元能继承声明元素的固定宽度。
- 普通固定长度 String 数组声明记录元素长度；数组元素赋值统一经过 `arrayElementCellFromBase`，避免直接 `SetArrayAt` 绕过截断/补空格规则。
- `udtFieldCell` 读取 UDT 字段声明的固定长度：标量字段把长度绑定到字段代理 cell；数组字段把长度绑定到数组元素元数据。
- `convertUDTFieldValue` 对固定长度 String 字段进行字符串转换、UTF-16 单元截断及空格补齐。
- 新增 `TestFixedLengthStringUDTFieldsAndArrayElements`，覆盖 UDT 标量字段、UDT 固定数组字段元素及普通固定长度字符串数组元素。
- 当前仍需补齐：数组整体赋值/初始化路径的逐元素规范化、ByRef 固定长度数组参数宽度校验、属性参数/返回值；代理对边界的 BSTR 语义仍需专门设计。
- 本轮提交：`784c60be`、`3ddf3508`、`2573fd71`、`3a70e90e`、`7d9d718b`、`8ccd0bc3`、`3f9c11fb`。尚无实际 Runner 测试结果，待验证。

---

## 2026-12-03 — 固定长度 String 的过程参数语义

- 新增 `fixedStringLength` 类型声明解析辅助函数，统一校验 `String * n` 的长度表达式及 1..1 MiB 边界。
- ByVal 固定长度 String 参数在进入过程帧时即按声明长度规范化（截断/补空格），并保留长度元数据，使过程体内后续赋值继续遵守固定宽度。
- ByRef 固定长度 String 参数校验实参变量声明长度必须匹配；不匹配时拒绝绑定，避免把不同存储宽度的变量错误别名绑定。
- 新增 `TestFixedLengthStringByValParameterNormalizesOnEntry` 和 `TestFixedLengthStringByRefRequiresMatchingDeclaredLength`。
- 当前仍未覆盖：UDT 字段、固定长度字符串数组元素、属性参数/返回值的元数据传播。Go string 无法无损表示孤立 UTF-16 surrogate，长度恰好切断代理对的行为仍需专门 BSTR 表示或 Office 差分设计。
- 提交：`17fb2ac6`（参数元数据传播）、`626093f2`（入参规范化）、`98c76bab`（测试）。CI 暂无有效 Runner，待验证。

---

## 2026-12-03 — 固定长度 String 赋值补齐与截断

- `variable` 新增固定长度字符串元数据；`Environment.DeclareFixedLengthString` 将声明长度绑定到变量存储单元。
- `assignValue` 对固定长度 String 的 Let 赋值先执行 VBA String 转换，再按 UTF-16 code unit 截断或以空格补齐；不再只在初始化时生成空格。
- `declareLocal` 改用 `variableDefaultForType`，并为模块/过程局部的标量 `String * n` 声明注册长度约束。长度必须为 1..1 MiB 的整数常量。
- 新增 `TestFixedLengthStringAssignmentsPadAndTruncateByUTF16Units`，覆盖超长文本截断、短文本补空格，以及双 UTF-16 code unit 字符。
- 当前范围限制：UDT 字段写入、固定长度 String 数组元素、ByRef 参数/属性参数的固定长度元数据传播仍需后续补齐；UTF-16 边界切断代理对的完整 BSTR 行为也需 Office 差分验证。
- 提交：`bb56dec7`（运行时赋值规则）、`f41ba219`（声明元数据接入）、`2da2c240`（回归测试）。CI 尚无有效 Runner 结果，待验证。

---

## 2026-12-03 — 固定长度 String 默认值初始化

- `EvaluationContext.variableDefaultForType` 现在识别 `String * n` 声明：要求长度是 1..1 MiB 范围内的正整数常量，并在变量/UDT 字段初始化时生成恰好 n 个空格。
- 新增 `TestFixedLengthStringDefaultsAreSpacePadded`，覆盖直接模块变量及 UDT 的多个固定长度 String 字段，验证初始化长度和空格填充。
- 本轮补齐的是声明初始化语义，不代表固定长度字符串赋值时的截断/补齐、Unicode/代码页规则已实现；这些仍需单独设计与 Office 差分验证。
- 提交：生产实现 `a9ad4f25`；回归测试 `bc82832e`。尚无有效 CI Runner 结果，待验证。

---

## 2026-12-03 — ByVal UDT 多字段共享 Host Object 身份

- 新增 `TestByValVariantUDTPreservesAliasedHostObjectFields`：同一个 Host Object 同时存入 UDT 的 Left / Right 两个字段，通过 `ByVal Variant` 传入过程；被调过程分别调用两个字段的 `Increment`，验证两次调用落在同一原始对象上。
- 同时断言 UDT 标量字段修改不会写回调用方，而两个对象字段仍指向原始 Host Object，锁定“值复制 + 对象引用身份保留”的混合语义。
- 本轮仅增加回归测试，不修改生产代码；当前尚无有效 Go Runner 执行结果，保持待验证。
- 提交：`46041374`。

---

## 2026-12-03 — ByVal 具名 UDT 的嵌套 UDT 数组元素隔离

- 新增 `TestByValTypedUDTDeepCopiesNestedUDTArrayElements`：定义 `Drawing`，其 `Points(0 To 1)` 为固定 `Point` UDT 数组；将 Drawing 作为具名 UDT ByVal 参数传入过程并修改两个元素字段，调用方两个元素都必须保持原值。
- 该测试补齐此前 ByVal UDT + 标量/数组字段测试未覆盖的“UDT 字段 → UDT 数组 → UDT 元素字段”递归复制路径。
- 本轮只新增行为测试，不更改生产逻辑；尚未获得有效 Go Runner 结果，测试保持待验证状态。
- 提交：`3eb5d85f`。

---

## 2026-12-03 — ByVal Variant 数组中的嵌套 UDT 深拷贝回归

- 在现有 ByVal Variant 数组隔离测试基础上，新增 `TestByValVariantArrayDeepCopiesNestedUDTValues`：Variant 数组元素包含已声明的 UDT，过程内修改嵌套 UDT 字段，调用方对应字段必须保持原值。
- 覆盖数组元素递归 Clone 不仅复制第一层数组存储，也隔离数组内 UDT 字段映射；同时保留声明类型初始化路径。
- 本轮仅增加源码级回归测试，不修改运行时 Clone 或参数绑定逻辑；未取得 Go Runner 的实际执行结果，暂不计入完成任务。
- 提交：`584f4d0d`（测试初版）、`3775f16c`（修正模块测试初始化）。

---

- 新增二维动态 UDT 数组 codec 回归：验证 `-1 To 0, 2 To 3` 的 bounds、行优先元素访问、字段值与 declaration identity；另验证截断 payload 被拒绝。提交：`2aeecd16`。
## 2026-12-03 — 动态 UDT 数组 ReDim / Erase 生命周期回归

- 新增 `TestDynamicUDTArrayReDimPreserveAndEraseLifecycle`，通过模块声明的 `Point()` 执行 ReDim、赋值、ReDim Preserve、Erase、再次 ReDim。检查旧元素值保留、UDT declaration identity 保留、Erase 释放数组，以及重新分配后的默认字段值和身份。
- 本轮新增回归测试，不修改生产 ReDim/Erase 代码；尚未获得 Go Runner 的有效测试执行结果。
- 提交：`be0e4982`、`1768452c`、`75f6210d`。

---

- 修复 Random 动态 UDT 数组 Get 对记录尾部 padding 的处理：按维度 descriptor 计算预期元素数/字节数并忽略尾部填充；测试改为从未分配动态数组执行 Get，验证重建边界。提交：`e04c3428`、`acd3c995`、`ae7f1114`。
## 2026-12-03 — 动态 UDT 数组 Random Get/Put

- 已实现 Random 动态 UDT 数组 descriptor + 固定 UDT payload 的显式编解码。descriptor 保留 rank、各维 count 和 lower bound；Get 可从未分配的动态数组变量重建 bounds，并保留元素 UDT identity。
- 增加 `TestRandomGetPutDynamicUDTArrayFromSource`，覆盖负下界、多元素字段、identity、记录填充。此格式是解释器当前定义的受控表示，未声称与 Office 原生 UDT 动态数组 ABI 逐字节一致。
- 提交：`959e1b4d`、`56ebd0ac`、`67d6da96`、`571751c5`、`f5360b40`、`64ab368e`。
- 下一步：增加从未分配动态数组 Get 的源级测试、动态数组 ReDim/Erase 生命周期测试；再继续 ByVal UDT 数组与固定长度 String 语义。尚无成功 CI 测试结果。

---

- 新增 Get 目标数组身份错误测试 `TestGetRejectsUDTArrayDestinationFromDifferentDeclarationIdentity`，确保错误发生在读取/赋值前；提交 `181824fdd0bcfa35ab840e4f8e12306455c603f0`。
## 2026-12-03 — UDT 数组文件读写声明身份校验

- 固定 UDT 数组 Binary/Random Put 和 Get 现在逐项校验元素 UDT 名称及 declaration identity，避免同名异声明类型跨项目/模块混用；identity-less host 值仍受现有显式兼容策略控制。
- 新增 Put 拒绝同名异声明元素的测试，确认拒绝发生在写入数据之前。
- 提交：`67f9ecc1d2d1e627ddddfcd1a360a1d790d838af`、`fcfb718f27706ba27654060bdfe4cdf04ee07fda`。
- 尚未获得真实 Go 测试执行结果。下一步补充 Get 目标 identity mismatch、二维 UDT 数组源码 IO 和数组形状不匹配等失败路径，再处理动态 UDT 数组与 ByVal 参数。

---

## 2026-12-03 — 独立固定 UDT 数组 Binary / Random Get/Put

- 已在源码执行路径加入固定 UDT 数组的 Binary/Random 序列化：按元素显式 layout 编码；Get 将内容回写到既有数组元素，保留 identity。多维数组使用 VBA 下标顺序；Random 记录尾部 padding 会被忽略。
- 新增 `TestBinaryAndRandomGetPutFixedUDTArrayFromSource`，验证 Binary 16 字节、Random 20 字节记录（16 字节数据 + 4 字节 padding）、元素字段和声明 identity。
- 实现提交：`185c46c5db61d3199da0754df489f50c86af6fa8`、`bec7ff1d621a2505f1a8caf14c2fdd568e9f78a0`、`cafdb00c989a0743f6760e9458275f712a395b8e`、`3b9de67e3b695fcaecbd0c304f791b89cb4f1329`；测试提交：`0d02b92846e4fc60c1bf1136cbc49935df938b16`。
- 动态 UDT 数组尚未支持；本轮尚无真实 Go 测试结果，不能标记通过。
- 下一步：审查声明数组的初始化/数组下标遍历边界、动态 UDT 数组的 descriptor 与元素布局、ByVal UDT 数组的语义；补充失败场景和多维源码级 IO 测试。

---

## 2026-12-03 — ByRef UDT 数组参数语义回归

- 新增 ByRef UDT 数组参数源码行为测试：被调过程修改调用方数组元素字段后，调用方可见变更。
- 新增不同 UDT 元素类型的 ByRef 数组参数拒绝测试，覆盖 UDT 声明身份约束。
- 测试提交：`d2f7ce34d38fa08a07d16fc963255cb9267a0b9e`、`5f43e887c2838f120fd27d33806548c780a973d6`。
- 代码已有 rank / element kind / UDT identity 检查；本轮是补测试而非新写参数传递实现。CI 仍无 Runner 执行记录，测试未实际验证。
- 下一步：检查 ByVal UDT 数组是否按 VBA 规则拒绝或复制；推进独立 UDT 数组 Binary/Random Get/Put，需要先找到源码级文件 IO 数组分派的扩展点，避免只加 codec 单测。

---

- 追加二维嵌套 UDT 数组 codec 测试：`(-1 To 0, 3 To 4)` 四个 Point 元素，验证坐标读取、32 字节布局及二进制往返一致性；提交 `87e3b681619068765634adab7bdcff831f37cf2b`。
## 2026-12-03 — Binary 模式嵌套 UDT 数组源码回归

- 新增源码级 Binary `Open` / `Put #` / 修改元素 / `Seek` / `Get #` / `Close` 测试；验证 `-1 To 0` 数组边界、两个 Point 元素字段值、父/子 UDT 声明 identity 和 16 字节长度。
- 测试提交：`9bda070066a30707f7110ecb4111cc666e1b2b69`。
- .github/workflows/ci.yml 定义了 Go 1.23、gofmt、`go test ./...`、`go vet ./...`；但当前 Actions Job 创建后立即失败，Runner ID 为 0、steps 为空、没有日志。暂时没有可用测试结论。
- 下一步：推进独立 UDT 数组（非仅父 UDT 字段内数组）的 Binary/Random Get/Put，并检查 `Get #` 的目标数组未分配时 VBA 语义；再推进 UDT 数组参数传递及固定长度 String 声明语义。

---

## 2026-12-03 — Get # 保留嵌套 UDT 数组元素声明身份

- `decodeVBAUDTInto` 遇到 `ArrayElementNested` 字段时，使用目标数组中的现有元素作为递归解码目标，保留每个元素的声明 identity；目标数组必须已分配且每维上下界与布局精确一致。
- 增加直接解码 identity/边界测试，以及源码级 Random `Put #` → 修改数组元素 → `Get #` 回归测试。
- 提交：`189f54d4`、`d55cf73b`、`2a44c93f`、`2b25b142`、`19d21d29`、`4028c76a`、`98c342b7`。
- Actions Run `47090790167` 失败但没有 job steps 或 logs，暂时无法判断原因；没有真实 gofmt / go test / go vet 结果，不能标记验收完成。
- 下一步：排查 GitHub Actions 空 Job/Runner 失败；随后补充 Binary 模式 UDT 数组读取与数组边界错误路径，再推进 UDT 固定 String 变量语义链路。

---

## 2026-12-03 — UDT 固定数组支持嵌套 UDT 元素

- `VBAUDTFieldLayout.ArrayElementNested` 描述固定数组的嵌套 UDT 元素布局；布局验证会深拷贝元数据，元素步长取子 UDT Size。
- Encode/Decode 对每个数组元素调用子布局 codec；resolver 支持 UDT 声明中的固定数组字段，按元素 UDT 的聚合对齐布局。注册阶段校验声明类型和每一维上下界。
- 新增 `Point` / `Drawing.Points(1 To 2) As Point` resolver 与 codec 往返测试。
- 实现提交：`1386269b`、`8019300c`、`4240d418`、`46b3db6e`、`1f20a9a3`；测试：`8fe5b811`、`f00a498c`。
- 尚未取得 Go 1.23 Runner 的真实执行结果；不能声称编译或测试通过。此轮不增加完成率。
- 后续重点：检查 Get # 将数组 UDT 解码到既有目标时是否保留每个元素的模块声明 identity；增加源码级 Random Get/Put 数组 UDT 往返；取得真实 Office 样例校准 ABI/编码。

---

## 2026-12-03 — 固定长度 String 往返一致性补强

- `VBAUDTLayout.Decode` 保留完整固定宽度；新增 encode → decode → encode 字节相等断言，覆盖 padding 空格不被丢失且二次写回不改变记录。
- 修正上一轮注释中的字面 `
` / `\t` 转义文本，改为真实 Go 注释行；不改变执行逻辑。
- 提交：`366fdd2c`、`7b172949`。
- `go.mod` 指定 Go 1.23；本轮 GitHub combined status 与 workflow_runs 均为空，没有真实 Runner 验收证据。先不要把相关测试计入已验收项。

---

## 2026-12-03 — P6 UDT 固定长度 String 解码语义修正

- `VBAUDTLayout.Decode` 不再对固定长度 String 执行 `TrimRight`；按声明宽度完整保留空格。固定长度字符串的填充是值的一部分，不能在二进制读回时静默裁剪。
- 测试现在验证 8 字节字段读回 `"Ada     " 且长度为 8。
- 实现提交 `57728a4d9a7c373d625c64b86da80443ebb04457`；测试提交 `5e7da9d92f3159ec2d2de445f238ceb5f89a929a`。
- CI workflow 查询为空；未确认 gofmt、`go test ./...`、`go vet ./...`，不计入已完成数。
- 后续：先确认此提交的 CI/本地验证；再将固定长度字符串的声明长度语义贯穿普通变量初始化、赋值、参数传递和 Get/Put，而不是只在文件 codec 层保留宽度。

---

## 2026-12-02 — P4-错误处理：跨过程 Resume 重试

### 本轮交付
- 新增调用者错误处理程序使用裸 `Resume` 重试失败过程调用语句的回归测试。
- 被调用过程通过 Static 局部计数器保证第一次调用失败、第二次调用成功；测试验证 Resume 回到调用者原始调用点，而不是在已返回的被调用过程内部恢复。
- 验证重试成功后调用者 handler 退出，Err 公共属性清零。
- 本轮只新增回归测试，未修改生产执行逻辑。

### 提交与验证边界
- 回归测试：`4a88f6a0c8d84f903378766e527e1159068157bd`
- 对该提交查询 GitHub Actions 返回空 workflow_runs；尚无有效 Runner 结果，不能确认 gofmt、`go test ./...` 或 `go vet ./...`。不计入已完成任务数。
- 下一步：审查 Resume label 对跨过程错误调用点的恢复、过程调用参数求值阶段错误的错误处理归属，以及引用项目边界的 Err 状态行为。

---

## 2026-12-02 — P4-错误处理：嵌套过程状态隔离回归

### 本轮交付
- 新增两层嵌套调用错误传播测试：最外层调用者启用 On Error Resume Next，叶过程发生未处理错误，中间过程不吞错，调用者能够恢复执行。
- 新增嵌套局部处理器隔离测试：孙过程使用自己的 On Error GoTo 捕获并 Resume Next；中间过程后续再发生错误时，仍应传播给最外层调用者的错误处理程序。
- 断言调用者的 Resume Next 配置在过程调用返回后恢复；调用者执行 Resume Next 后 Err 公共属性清零。
- 生产代码未改动。本轮是针对既有过程帧保存/恢复实现补齐更深层回归覆盖。

### 提交与验证边界
- 回归测试：`f0924080f2e9ddd9b027cef1b1544facca2df6ca`
- 对该提交查询 GitHub Actions 返回空 workflow_runs；未获得可用 Runner 结果，不能确认 gofmt、`go test ./...` 或 `go vet ./...`。不计入已完成任务数。
- 下一步：继续审查 Err 公共状态跨项目引用、错误处理器重入和 Resume 从跨过程调用点恢复的边界；以可运行 CI 与 Office 差分结果作为验收条件。

---

## 2026-12-02 — P6-09（续）Err 属性清除时序

### 本轮交付
- 将 Err 公共属性清零逻辑集中到 errState.clear；只清除 Number、Description、Source、HelpFile、HelpContext、LastDllError，不覆盖最近一次引发错误的独立记录。
- 执行任何 On Error 语句时清除 Err 公共属性。
- 在活动错误处理程序内部执行任意 Resume 形式时清除 Err 公共属性；Resume 退出错误处理状态后，Error() 仍可查询最近一次引发错误的描述。
- 在错误处理程序内执行 Exit Sub / Exit Function / Exit Property 离开过程时清除 Err 公共属性。
- 修正原先错误的 Resume Next 测试预期，并新增 On Error GoTo 0 清除测试、Exit Sub/Function 清除测试。

### 提交
- Err 状态 clear 方法：c46590b6952657bfa8b22593f1fe7541a006c682
- Resume / On Error / handler Exit 清理：8f6f75153208afab64b4e0fefe1cb309c650e913
- 回归测试：db26dbfee25a5d64687aa8ea2d77738a82e2e526

### 规范依据与验证边界
- Microsoft Learn Err object 明确：Err 属性在错误处理程序中的 Resume Next、Exit Sub/Function/Property 后清零；Clear method 进一步说明任意 Resume 形式及任意 On Error 语句都会自动清除 Err。
- 本轮测试提交尚未获得有效 GitHub Actions workflow；未确认 gofmt、go test ./...、go vet ./...。不计入已完成任务数。

---

## 2026-12-02 — P6-09（续）Error$ 与 HRESULT 兼容

### 本轮交付
- Error$ 通过解释器通用的美元后缀内置函数回退解析到 Error，沿用同一错误目录查询逻辑；两者返回字符串数据值。当前 Variant 表示层尚未单独表达函数声明层面的 Variant/String 返回类型差异，需在类型系统/语义层继续补齐。
- 新增 runtime.VBAErrorNumberFromHRESULT：支持 VBA FACILITY_CONTROL HRESULT（低 16 位编码 VBA 错误号）以及已核对的常见 Automation HRESULT：DISP_E_MEMBERNOTFOUND / UNKNOWNNAME → 438、PARAMNOTFOUND → 448、TYPEMISMATCH → 13、OVERFLOW → 6、BADINDEX → 9、BADPARAMCOUNT → 450、PARAMNOTOPTIONAL → 449、DIVBYZERO → 11。
- Error(number) 对负数执行 HRESULT 映射；未识别的负值（包括普通 vbObjectError + n 用户错误）保留应用定义错误描述，不伪造标准错误号。
- 新增 runtime HRESULT 映射表测试，以及 Error$、FACILITY_CONTROL、Automation HRESULT、未知 vbObjectError 回退测试。
- 未纳入不确定的 HRESULT 映射（例如 E_POINTER）；未知映射继续走应用定义错误文本。

### 本轮提交
- HRESULT 初版：9d47deee11b595c81a0c2f73507b105d4c62082d
- Error HRESULT 查询：43296756bbfaee8140b92d3fa0bf4e9af9c2ff49
- 注册 Error$（后改为通用美元后缀回退解析）：44c8a549104f57be245a7fe779082fe230f42ea4
- 删除未经证实的 E_POINTER 映射：ccb3a45c954d81f19ee8cb1aa15432c72424eb75
- 限定到已核对 HRESULT 集合：0c5b340b3d3d4eec2e7ed02c72cfb2b3e3d4a82b
- runtime 测试：97f35ff2027389ad37510a0c29e4ac86658c391c
- interpreter 测试：5dd8c02bdfba8b6325a2c115d4b58ab791789156
- 美元后缀回退解析：15991f33e228bd7f7ce320b9e7c5da0dfa96cf0e

### 验证边界
- GitHub commit workflow 查询对测试提交 5dd8c02 返回空列表；本轮没有有效 CI 结果，未确认 gofmt、go test ./...、go vet ./...。P6-09 仍不计入已完成数。
- 规范：MS-VBAL Error / Error$ 规定两者语义一致，但 Error$ 声明返回 String；负数错误码允许，标准 HRESULT 映射属实现行为。Microsoft.VisualBasic 参考实现提供 FACILITY_CONTROL 低字映射及常见 Automation HRESULT 对照。
- 下一步：对照实际词法/语义类型系统，补齐 Error$ 声明返回类型；继续完善错误传播、Resume/Exit 的 Err 清除时机及 HRESULT 映射覆盖。

---

## 2026-12-02 — P6-09 VBA Error 函数与最近错误状态

### 本轮交付
- 注册 context-aware 的 `Error` 内置函数，支持 `Error()` 与 `Error(number)`。
- 无参数形式使用最近一次引发错误时记录的描述；它与当前 `Err.Number` 解耦，因此手动写入 Number 或调用 `Err.Clear` 不会覆盖最近错误记录。
- 指定编号时执行 CLng 转换；0 返回空字符串；已知编号返回错误目录描述；未知编号返回 "Application-defined or object-defined error"；负数按 MS-VBAL 规则接受，超过 65535 返回 Overflow（错误 6）。
- 新增测试覆盖无错误初始值、0、已知/未知编号、负 HRESULT、上界溢出、Err.Raise 后修改 Err.Number，以及 Err.Clear 后最近错误记录仍可查询。

### 提交
- Err 状态独立记录：`ae2adb4374e5a51cd80be8cabd002eea2dab33a9`
- 注册 Error builtin：`85f58b145c7f0ead8e5509f20a4d3c11dbc4f079`
- Error 函数实现：`7ef448eff296758a54455cadbf27e072941f73a1`
- 回归测试：`707a834799a48770593043fcb38c8d4c9eaabc0f`

### 规范与验证边界
- 规范依据：MS-VBAL 6.1.2.3.1.15（Error / Error$）；ErrorNumber 先 Let-coerce 为 Long，超过 65535 引发错误 6，负值允许；省略参数使用最近一次引发的错误编号，该编号不一定等于当前 Err.Number。
- GitHub connector 当前未提供 Push 触发的 workflow run 查询；本轮没有有效 CI 结果，尚未确认 gofmt、`go test ./...`、`go vet ./...`。因此 P6-09 暂不勾选，进度不增加。
- 后续需补充 HRESULT 到标准错误编号的映射验证、Error$ 返回类型/词法支持，以及 Error 函数在过程级 Err 状态清除边界下的 Office 差分测试。

---

## 2026-12-02 — P6-28 Val LongLong 后缀宿主位宽隔离

- 将 `vbaValSuffixKind` 的宿主位宽判断抽取为 `vbaValSuffixKindForIntSize`，生产路径仍使用 `strconv.IntSize`；仅在 64-bit host 接受 `^` LongLong 后缀，32-bit host 不把它识别为 LongLong 类型后缀。
- 新增独立回归矩阵，在同一测试宿主内分别验证 32-bit 与 64-bit 分支，并覆盖 Integer、Long、Currency 等不受 host 位宽影响的后缀映射。
- 代码提交：`c66aefe1cf7fdc4fa315ad78a502a522cd8cb4b9`；测试提交：`9d052b6bf5ea4c48b00e8d8c1352bc58face9a07`。
- 当前 CI：提交已推送到 main；截至本记录查询时，GitHub combined status 尚未返回任何检查项，不能视为通过。待确认 Go 1.23 workflow 的 formatting、`go test ./...`、`go vet ./...` 结果。
- 本项只隔离并验证宿主位宽分支，不代表 Windows Office VBA 差分已完成；P6-28 类型后缀整体验收仍未完成。
- 下一步：完成 Val 的符号 + radix 组合参考行为核查；随后进入 Error number 映射层，建立 runtime error → VBA Err.Number 的稳定映射与端到端 Err 对象测试。
 
---

## 2026-12-02 — P6 Str(Date) 区域设置与纯时间转换

- 新增可选 `DateStringLocaleProvider`（扩展既有 Format locale provider，不改变旧接口要求），提供 `FormatDateString(time.Time) string`。
- `EvaluationContext` 注册的 `Str` builtin 改为 context-aware 方法；Date 分支优先使用 provider 扩展，未实现时回退 `InvariantFormatLocale`。
- invariant 格式：`1899-12-30` 仅输出 `HH:mm:ss`；其他日期输出 `yyyy-MM-dd HH:mm:ss`。
- 测试覆盖：自定义 12 小时格式、纯时间日期、invariant 纯时间格式；Null/Error 特殊值测试更新为 context method。
- 规范：MS-VBAL Let-coercion to/from String（`https://learn.microsoft.com/en-us/openspecs/microsoft_general_purpose_programming_languages/ms-vbal/00113388-401b-41c2-8107-dc3fc0485554`）和 Str/Str$（`https://learn.microsoft.com/en-us/openspecs/microsoft_general_purpose_programming_languages/ms-vbal/c4ecaf21-da57-4f88-b5db-0276dd0693de`）。
- 提交：`d26dd8ff`、`ad7a255d`、`5f42aee`、`17ff02d`；随后修复新增测试中误替换出的 `ctx.ctx` 接收者引用，修复提交 `504ab2c9`。
- 验证：未执行 gofmt、`go test ./...`、`go vet ./...`；无本轮 CI 结果。注意检查所有直接调用旧 `builtinStr` 的内部测试是否已迁移至 `ctx.builtinStr`。
- 当前进度仍为 342/522（65.5%），未将待验证测试计入完成项。
- 下一步：继续核查 Val 符号+radix 语义及 LongLong 后缀 32-bit 行为；之后优先接入可验证的 Error number 映射层。

---

## 2026-12-02 — P6 Val 官方示例回归补充

- 在 `internal/interpreter/builtin_functions_test.go` 增加 Microsoft Learn 官方示例回归：`Val("    1615 198th Street N.E.")`、`Val(" 2 45 7")`、`Val("24 and 57")`，并补充空字符串/纯空格输入。
- 实现提交：`ef6be58ba3ffbe09d368ea9c897eabb32fe5eee8`。
- 规范依据：Microsoft Learn Val function（`https://learn.microsoft.com/en-us/office/vba/language/reference/user-interface-help/val-function`）。官方说明确认空白清理、`&O`/`&H` 前缀和遇到首个不可识别字符时停止。
- 验证：未执行 gofmt、`go test ./...`、`go vet ./...`；本轮无 CI 结果，不将这些测试计为验收完成。
- 进度保持 342/522（65.5%），本轮仅增加待验证回归覆盖，不勾选计划项。
- 下一步：优先完善 `Str(Date)` 的 locale/纯时间语义；再核查 `Val` 的符号与 radix 组合以及 32 位宿主的 `^` 后缀边界，所有行为需以规范或 Office 差分证据为准。

---

# GoVBA 会话交接记录

## 2026-12-01 — P3-13 / P3-14 UDT 参数与返回值语义

### 本轮交付

- 新增 `internal/interpreter/udt_return_execution_test.go`：
  - 嵌套 UDT 经 ByVal 参数进入 Function 并作为同类型 UDT 返回；
  - 修改接收返回值的嵌套字段不污染源变量；
  - Function 返回变量拒绝接收不同声明类型的 UDT。
- 修正 `internal/interpreter/udt_parameter_execution_test.go`：
  - ByRef 调用方使用模块级 `Dim record As Record` 建立 VBA 声明类型元数据；
  - 增加 Host API 注入值不会自动获得 VBA 声明类型元数据的边界测试。
- 新增 `internal/interpreter/udt_byval_object_identity_test.go`：
  - ByVal Variant 承载 UDT 时，普通字段修改隔离在值副本内；
  - UDT 内嵌 Host Object 保留引用身份，过程内调用对象成员会作用于同一个宿主对象。

### 提交与 CI

- `90ba1e45916269df180844efd2bffe8f85110b08`：嵌套 UDT ByVal / Function 返回测试。
- `4032122c9c40456180c70097496eea3f3c7d085e`：修正 ByRef UDT 调用方声明类型测试夹具。
- `a8ea08209ed7275bc9868e943aaefac74c4f537a`：Host Object 引用身份测试。
- `7cb676f608dae807b9bb9234c8c35c7d0fd95ba5`：修复测试中的 int64/int32 构造器参数类型。
- P3-13 最终验收：Run `46647632003`，Go 1.23 的 gofmt、go test ./...、go vet ./... 全部通过。
- P3-14 最终验收：Run `46648070939`，Go 1.23 的 gofmt、go test ./...、go vet ./... 全部通过。
- 两次失败的中间 CI 均已根据日志修正，最终以以上通过的 Run 为准。

### 当前进度

- 开发计划：236/385 项完成，约 61.3%。
- P3-13、P3-14 本轮验收项已完成。
- 该比例仅表示已登记任务交付率，不代表 Microsoft VBA 或 Office 兼容率。

### 下一步完整功能链

1. 推进跨模块 UDT 类型可见性与 Public/Private 声明边界，建立模块注册、类型查找、变量初始化、过程参数和返回值的完整链路。
2. 补齐 UDT 数组整体 ByRef、ByVal Variant 数组、数组字段实参的正向/反向/错误路径矩阵。
3. 完成项目引用下 UDT 类型身份、导出过滤和歧义诊断。
4. 后续在 Windows Office VBA 参考环境中进行差分验证。

### 兼容性边界

本轮只验证 GoVBA 内部 UDT 参数、返回值与 Host Object 引用身份语义，不代表跨 Project UDT 可见性、SAFEARRAY/UDT 数组整体参数、完整 VBA UDT ABI 或 Office/COM 结构体互操作已完成。


## 2026-12-01 — P3-15 跨 Project 限定类型解析 API

- 在 `internal/semantic/project_references.go` 新增 `ProjectReferenceResolver.ResolveQualifiedType`，使用 Project alias + module + type name 解析跨项目类型。
- 复用 `ResolveQualified` 的导出边界和模块约束；只接受 Enum、UserType、Class 类型符号，非类型符号返回 `ErrInvalidTypeTarget`。
- 新增测试验证 Public UDT 可解析、Private UDT 不可见、Procedure 不可冒充类型，且解析结果保留声明模块信息。
- 实现提交 `8251873c3bd713742572359e68715bf6c27d6c1b`；测试提交 `5a01a7e4d64620345d563ca1e18da19b0ca4b9e9`。
- CI Run `46648905665` 正在执行，尚未验收；待 gofmt、`go test ./...`、`go vet ./...` 全部成功后再勾选计划任务。
- 限制：当前只提供语义层限定类型解析，不代表 Interpreter 已支持跨 Project UDT 变量实例化或参数传递。


### P3-15 CI 修复补充

- Run `46648905665` 的 gofmt 通过，但测试编译失败。原因是并行文件更新误将测试文件内容写入 `project_references.go`，导致 resolver 实现被覆盖。
- 已在 `eda5d343ec507ef0bd8bd5c35840c324a550accd` 恢复完整 resolver 文件并保留新 API。
- 修复提交 Run `46649136108` 已通过：Go 1.23 的 gofmt、`go test ./...`、`go vet ./...` 全部成功；P3-15 三项验收已完成。


### P3-15 最终验收

- 修复提交 `eda5d343ec507ef0bd8bd5c35840c324a550accd` 的 GitHub Actions Run `46649136108`（Go 1.23）已全部通过：gofmt、`go test ./...`、`go vet ./...`。
- P3-15 三项计划任务已勾选完成。
- 当前登记进度：239/388，约 61.6%。


## 2026-12-01 — P3-16 UDT 声明图完整性验证

- 在 `RegisterModule` 提交模块之前，对本模块暂存的全部 UDT 声明运行完整类型图验证。
- 新增校验：字段声明完整、字段名不区分大小写重复、字段类型必须为支持的内置类型/已注册类/本项目 UDT、前向引用可解析、递归值类型拒绝。
- 失败时注册在提交前终止，不写入 module registry 或项目 UDT registry。
- 回归：未被变量使用的 UDT 也会校验；覆盖未知类型、重复字段、间接递归和前向声明。
- CI Run `46650153763`（Go 1.23）gofmt、`go test ./...`、`go vet ./...` 全部通过。
- 关键最终测试提交：`1e7a8c9ec5fcb1ced73aef9b7c2b7614eea988fa`。
- 当前计划：242/391（61.9%）。
- 下一步：项目内模块级 UDT 名称可见性与身份隔离；随后打通跨模块变量、参数和 Function 返回。需要先定义 Public/Private Type 在 VBA 模块/项目中的实际查找规则，避免仅靠类型名字符串匹配制造伪兼容。


## 2026-12-01 — P3-17 模块级 UDT 注册表与可见性隔离

- 已在 `moduleRuntime` 增加 `userTypes` 模块类型视图。
- `EvaluationContext.userTypes` 现在只提交 Public/Global UDT；Private UDT 仅留在所属模块的类型视图。
- 新增 `lookupUserType`：当前模块声明优先，项目公共类型其次。模块变量初始化、UDT 声明字段解析、字段 lvalue 类型校验已接入此解析路径。
- 两个模块可以各自声明同名但字段结构不同的 Private Type；第三个模块不能因此解析到它们。Public Type 可在后续注册的其他模块中使用。
- 最终代码树提交：`7339eafe656ad14671060f81d317c8eadfb17226`。
- CI Run `46651258654` 已通过；补充 Private 类型遮蔽 Public 类型测试的最终提交 `7339eafe656ad14671060f81d317c8eadfb17226` 对应 Run `46651699584`（Go 1.23）gofmt、`go test ./...`、`go vet ./...` 全部通过。
- 当前计划统计：245/395（62.0%）。
- 下一步：给 UDT 运行时值添加稳定声明身份，贯穿变量、嵌套字段、数组元素、ByVal/ByRef 和 Function 返回；同名不同模块的 Private UDT 必须判定为不同类型。


## 2026-12-01 — P3-18 Runtime UDT 声明身份基础

- `runtime.Variant` 新增 `udtIdentity` 字段。
- 新增 `UserDefinedValueWithIdentity(typeName, identity, fields)` 和 `UserDefinedTypeIdentity()`；旧 `UserDefinedValue` 继续生成空身份，兼容尚未绑定源码声明的宿主值。
- Variant.Clone 对身份字段自然保留；新增 Runtime 回归覆盖同名声明身份区分、Clone 保留和 legacy 空身份。
- 最终测试提交：`b5268f20bb410f1c47513ec3125ce52186d3b248`；CI Run `46652874735`（Go 1.23）gofmt、go test、go vet 全通过。
- 当前进度：246/400（61.5%）。
- 下一步必须完成 Interpreter 身份生成与传播。生成策略：Public UDT 使用声明模块身份，在各模块统一引用；Private UDT 使用所属模块身份。将身份贯穿变量、嵌套字段、数组元素、赋值、ByVal/ByRef 和 Function 返回；同名不同模块 Private UDT 必须拒绝互相赋值/传参。


## 2026-12-01 — P3-18 Environment UDT 声明身份约束基础

- 实现提交：`61bdabec9d8d66e291996743c72ef7b2c6368e21`。Environment 变量单元新增声明身份元数据；新增 `DeclareUserDefinedType`，声明时校验 UDT 名称和 identity，赋值时执行同一声明身份校验。
- 测试提交：`8c9ff9911cc704f72170aea9b2543ddf1a4450e3`。新增环境层测试，覆盖同一声明赋值成功、同名异声明赋值失败、空身份 Host 值拒绝及空声明身份拒绝。
- CI Run `46653782663` 目前为 `in_progress`；必须在后续会话确认最终状态。
- 当前开发计划：246/401（61.3%）；本轮增加一个尚未完成的任务项，未提前勾选。
- **尚未打通：** 模块声明身份生成；Public/Private UDT 身份归属；模块变量默认值/嵌套字段/数组元素身份传播；ByVal/ByRef 参数和 Function 返回值校验。
- **下一步：** 在 `RegisterModule` 的 staging `moduleRuntime` 中构建声明身份表，确保 Public UDT 解析回指声明模块、Private UDT 使用本模块身份；随后将身份传入默认值/UDT layout 初始化及 lvalue 字段 schema，再把 identity 元数据接入模块变量声明和过程参数绑定。


## 2026-12-01 — P3-18 UDT 稳定声明身份功能链完成

- **身份生成：** RegisterModule 在 staging 模块类型作用域中为 UDT 生成稳定 identity。Private 使用所属模块身份；Public/Global 使用声明模块身份，后续模块引用时继承该 identity。
- **身份传播：** UDT 默认值递归创建带身份 Variant；身份覆盖嵌套 UDT 字段、固定/动态数组的元素默认值与实际元素、ByVal 副本。UDT 字段和数组元素代理 lvalue 保存声明身份约束。
- **类型约束：** Environment 变量单元增加声明身份；变量赋值、UDT 字段赋值、数组元素赋值以及 ByVal/ByRef 形参和 Function 返回值使用声明身份，而不只比较 UDT 名称。过程绑定前切换到 callee module 的类型作用域，避免 caller/callee 的同名 Private Type 混淆。
- **Host 兼容：** 无身份 Host UDT 只在唯一声明名和明确 Host 兼容入口下允许；多模块同名声明时拒绝猜测。源码声明的强类型变量仍要求身份。
- **测试：** 同名同结构 Private UDT 的 ByVal/ByRef 跨模块拒绝；同名异结构 Private UDT 的 Function 返回赋值拒绝；Public UDT 的 ByRef/ByVal 跨模块接受；Host identityless UDT 的旧兼容路径保留。
- **最终 CI：** Run `46656951577`（Go 1.23）gofmt、`go test ./...`、`go vet ./...` 全部通过；Run `46656845402` 的扩展测试也全部通过。
- **主要测试提交：** `91bd29b1a54ea3443a9a3a092a81a5301947c2b8`、`c36792a6ded65fa435f9f3058e3f6c6a658bbba8`。
- **文档提交：** P3-18 完成计划 `73eb44efe3aebcb12e53857f0542ad74eeaa9ce3`；状态 `84482e40ee4e163e103402659b57124e70c355c1`；Host 兼容规则 `b6ff1aa1d5f44f64abe9d3fe4268b6392b4ab6e1`。
- **进度：** 251/404（62.1%），按 DEVELOPMENT_PLAN.md 显式复选框计算，仅表示任务交付率。
- **下一工作包 P3-19：** 当前身份仅在单一 EvaluationContext 内按模块唯一。需要将 Project ID 纳入 identity，接通 ProjectReferenceResolver 的限定 Public UDT 解析与 Interpreter 跨 Project 实例化、参数、返回值路径，并验证跨项目 Private 可见性及同名冲突。

## 2026-12-01 — P3-19 Project 身份与语义元数据基础

- `project.Project` 新增 `GUID` 与 `Identity()`；GUID 优先、项目名回退。GUID 缺失时若同名项目可能并存，加载器必须补充稳定 GUID。
- `EvaluationContext.SetProjectIdentity` 设置项目命名空间，必须早于 RegisterModule；设置后不可变。UDT identity 现在为 ProjectIdentity + ModuleName + TypeName。
- Semantic `Symbol`、`ProjectScopes`、`ProjectExportView`、`ResolvedType` 保留 ProjectIdentity。`ResolveQualifiedType(alias,module,type)` 可返回原始目标项目 identity 和声明模块名。
- 最终代码 CI Run `46658994947`（Go 1.23）gofmt、`go test ./...`、`go vet ./...` 全通过。
- 主要提交：Project 模型 `bbe3b699adc809abb36cae1cb2112fa9d57c0427`；Runtime context 项目身份 `35cbe744501c3d81d7a33330d7fddad80fc7d8c4`；语义类型身份 `8891ffc786c28bf21d70cb1a717331883941d242`、`6d4ea6f673bd3711592dc9d73fcf58c184f01f55`、`4c0fd961cadcf3eec1ddf74a201d406a6fd29e7e`、`712ba5e0ee6e905653086561112589896d11ce68`；测试 `1fb6fbd1e1b4c916916f961b3793a731bc1dafbd`、`b3951918fb0701c8f365023ba49f134f3ef1fe01`。
- 当前进度 252/404（62.4%）；P3-19 第一项已完成，跨 Project UDT 的 Interpreter 实例化/ByVal/ByRef/Function 返回和可见性测试未完成。
- 下一步完整功能链：使用 ProjectReferenceResolver 解析出的 ResolvedType.ProjectIdentity/ModuleName，在消费项目运行时建立只读导入的 Public UDT 类型视图；初始化外部 Public UDT 值时保留声明项目身份；验证跨项目 Public 参数和返回值可传递、Private 类型不可导入，以及同名项目/模块/类型不冲突。


## 2026-12-01 — P3-19 Interpreter 外部 Public UDT 导入入口推进

### 本轮实现

- 新增 `EvaluationContext.ImportReferencedUserType(semantic.ResolvedType)`。
- 校验目标必须是 `UserDefinedType` + `UserTypeSymbol`，且声明访问级别为 Public/Global；同时要求有正确的 `*ast.UserTypeDeclaration` 节点、ProjectIdentity 和 ModuleName。
- 导入身份采用来源 ProjectIdentity + 原始声明 ModuleName + UDT 名称。导入结果进入消费 EvaluationContext 的公共 UDT 类型视图，之后注册的模块可以在现有类型查找/默认值初始化链路中解析它。
- 不允许不同来源项目的同名 UDT 覆盖；导入必须先于消费项目的 RegisterModule，以避免已注册模块持有不一致的类型快照。
- 测试覆盖身份保留、Private 拒绝、跨项目同名冲突拒绝、模块注册后禁止导入。

### 提交与 CI

- 实现：`4e766824031be52a7eaf1bba68a96adc5c6c5669`
- 测试：`ca422fc1bfaa94cad65d73e567f6a8483b873a05`
- 格式修正：`756c3933fa9e9b95a50278dff562f4ca045be4b6`、`46ccfee2a2d7bcbd35a1a656548ffaba1b115755`、`cead02935c71a131cc2affe25de1737643f4e5c2`、`d0ada2b87ce978bad281ed885742ac9a22ac6539`
- 最终 CI：Run `46661389067`（Go 1.23）gofmt、`go test ./...`、`go vet ./...` 全部通过。

### 尚未完成（下轮必须继续）

1. 让 Interpreter 的导入 API 直接消费 `ProjectReferenceResolver.ResolveQualifiedType(alias,module,type)`，避免调用方手工拼接/传递未经校验的元数据。
2. 对外部 UDT 字段依赖递归导入并保留每个依赖的原始项目/模块身份；同名不同来源冲突必须给出明确诊断，Private 依赖不得通过导入绕过可见性。
3. 接入跨项目 UDT 的变量默认值、ByVal/ByRef 参数、Function 返回值和跨项目过程调用上下文。
4. 完成 Public 正向、Private 负向、同名跨项目冲突、引用别名/模块/类型错误路径的端到端测试。

**重要边界：** 本轮只建立运行时导入入口，尚未完成 ProjectReferenceResolver 自动接线或跨项目过程调用。P3-19 第二、三项不得勾选。

**当前进度：** 252/404（62.4%），仅表示计划登记任务交付率。


## 2026-12-01 — P3-19 Resolver 驱动的外部 UDT 导入

### 新增能力

- `EvaluationContext.ImportReferencedUserTypeFromResolver(resolver, alias, moduleName, typeName)` 直接调用 `ProjectReferenceResolver.ResolveQualifiedType`，再复用受控的 Public UDT 导入校验。
- 测试构造独立 Library/Consumer 项目，Library 声明 Public Type，Consumer 通过别名导入并声明模块变量；默认值实例化后，Variant identity 必须等于 Library GUID + 原始模块 + UDT 名称。
- 错误路径覆盖未知 alias/module/type、Private UDT 和 nil resolver；语义错误通过 `errors.Is` 保留。
- 实现提交 `169ee9eab969f55c6f27f8618245ac7fceb3a8f4`；测试提交 `25256a2cc1eab89c36a42ac79e180510a3db9ab9`。
- CI Run `46663099932`（Go 1.23）gofmt、`go test ./...`、`go vet ./...` 全部通过。

### 下一轮重点

1. 处理 Public UDT 字段引用其他 UDT 的依赖图：解析依赖声明、验证跨模块/跨项目 Public 可见性、按依赖顺序导入，并检测循环和同名冲突；不能因简单名称查找而错误绑定。
2. 让跨项目过程调用能够在目标项目的模块/类型作用域执行；不能只在消费项目复制过程 AST，因为 ByVal/ByRef/Function 返回必须使用来源项目的身份和声明作用域。
3. 完成跨项目 Public UDT ByVal/ByRef 参数、Function 返回值端到端测试；验证 Private UDT 不可导入，引用链错误信息可定位 alias/module/type。
4. 只有完整调用链与错误路径均通过后，才勾选 P3-19 第二、三项。

**当前进度：** 252/404（62.4%），按 DEVELOPMENT_PLAN.md 任务复选框统计。


## 2026-12-01 — P3-19 外部 UDT 嵌套依赖图导入

### 本轮完成

- 新增 `EvaluationContext.ImportReferencedUserTypeGraphFromResolver(resolver, alias, moduleName, typeName)`。
- 从根 UDT 的字段类型出发，使用 resolver 在同一直接引用项目的导出模块中递归解析嵌套 UDT；Intrinsic/Variant/Object 字段不作为 UDT 依赖。
- 使用来源 ProjectIdentity + 原始声明模块 + 类型名作为访问键；先导入依赖再导入根节点，避免类型声明校验阶段因依赖缺失而失败；重复依赖去重，检测循环依赖。
- Public Parent -> Public Child 端到端测试通过：消费项目实例化 Parent，Nested 字段身份保持为来源项目 Child。
- Public UDT 引用 Private 子类型的测试通过：resolver 不导出 Private 类型，导入被拒绝。

### 提交与 CI

- 实现：`f40962c6f5a6f0e0d566b3f40e5b4c3592737160`
- 测试最终修正：`39d55b24fe5867130ab3447f3c5dc5996afd7742`
- CI Run `46664101015`（Go 1.23）gofmt、`go test ./...`、`go vet ./...` 全部通过。

### 已知边界与下轮任务

1. 依赖图目前只在一个直接引用项目的导出模块内解析，不会自动穿透该项目自己的二级 Project References；需要设计引用链路与身份保留规则。
2. 当前导入函数逐节点提交；若后续某个分支依赖解析失败，可能留下此前已成功导入的依赖节点。下一轮应改为先收集、校验完整依赖图，再原子提交，保证失败不改变 EvaluationContext。
3. 接着打通跨项目过程执行：目标过程必须在来源项目的模块、变量、类型身份和 Static 存储作用域下执行，不能只复制 AST。
4. 以端到端测试完成 Public UDT ByVal/ByRef 参数、Function 返回值、Private 类型拒绝及跨项目错误诊断。

**当前进度：** 252/404（62.4%），任务复选框完成率；本轮没有提前勾选 P3-19 完成项。

## 2026-12-01 — P3-19 外部 UDT 依赖图原子导入完成

- ImportReferencedUserTypeGraphFromResolver 现在在 staging EvaluationContext 中导入所有节点；只有整个依赖图成功后才发布类型声明及身份表。
- 失败路径不会污染正式上下文。新增回归覆盖先遇到 Public Child、后遇到不可导出的 Private Hidden，并验证失败后可继续执行合法导入。
- 最终代码提交：00b73d0bf529b623d1b9cdea50400e11af9bf7bd。
- CI Run 46668102529（Go 1.23）gofmt、go test ./...、go vet ./... 全部通过。
- 当前进度：255/409（62.3%），任务复选框交付率，不代表 VBA/Office 兼容率。

### 下一轮执行顺序

1. 设计并实现跨项目依赖递归：从 A 引用 B、B 再引用 C 时，解析必须沿每一跳 resolver/alias 走，不得把 C 的声明错误归属为 B；检测循环引用并保留完整引用链诊断。
2. 建立 Project 级执行上下文/模块运行时归属，跨项目过程调用应在目标项目的变量、UDT identity、模块成员及 Static 存储作用域中执行。
3. 以完整调用链验证 Public UDT ByVal/ByRef 参数和 Function 返回；同时覆盖 Private 类型拒绝、同名项目/模块/类型冲突和失败原子性。
4. 只有端到端执行和错误路径完成、CI 通过后，才勾选 P3-19 剩余任务。


## 2026-12-01 — P3-19 多级 Project Reference 路径解析

### 本轮实现

- ProjectExportView 增加来源 Project 的只读关联，保留导出快照和原始项目元数据之间的关系。
- 新增 ProjectReferenceResolver.ResolveQualifiedTypePath(aliases, moduleName, typeName)。A -> B -> C 的引用路径由调用方按顺序传入 A 中的 B alias、B 中的 C alias；每一跳都重新基于目标项目构建 resolver。
- 最终类型通过 C 的 export view 解析，ResolvedType.ProjectIdentity 与 ModuleName 保持 C 的真实来源，不将类型归属到 B。
- 新增 Public 成功、Private 拒绝、第二跳 alias 缺失、重复项目循环检测测试。
- 代码提交：ca109579c729f8c312188b81c0b3f0d6a1dda5c1、6ad83792d9176cf5d85a1c92c708a059a64d334e、17e2c83de88fb6b389ba8f7804cb50f71d06f680、d0e20043daa60dff98c003aada0ed1f63a409078。

### 尚未完成与下一步

1. 将 ResolveQualifiedTypePath 接入 Interpreter 的依赖图导入：每个节点必须携带来源 ProjectIdentity、当前 resolver 和完整 alias path，不能继续假设所有字段依赖都来自根节点的直接引用项目。
2. 定义跨项目 UDT 字段类型引用如何从声明项目的 Project References 解析，并覆盖 C 引用 D、C 的 Public UDT 字段使用 D 的 Public UDT。
3. 保持 staging 原子导入：多级链任意一跳失败时，消费 EvaluationContext 不得留下部分 UDT。
4. 随后推进 Project 级执行上下文，完成跨项目过程的 Public UDT ByVal/ByRef/Function 返回端到端链路。

边界：当前交付的是语义层显式多级路径解析 API，不代表 Interpreter 已完成多级依赖图导入或跨项目过程调用。
进度：255/409（62.3%），任务复选框交付率；本轮没有新增完成项。


## 2026-12-01 — 多项目 UDT 依赖图接入 Interpreter

### 已实现

- `ProjectExportView.ResolveType(name)` 只解析项目自身对外公开的 UDT。
- `ProjectReferenceResolver.ReferencedProject(alias)` 返回 alias 对应的加载项目；`ResolveUnqualifiedType(name)` 返回直接引用导出的 UDT 及其真实声明项目。
- `ImportReferencedUserTypeGraphFromResolver` 现在沿声明项目自身的引用图递归解析字段类型。B 的 UDT 字段引用 C 的 Public UDT 时，下一跳从 B 的 resolver 解析；C 的字段再引用 D 时，下一跳从 C 的 resolver 解析。不是简单复制 AST，也不将 C/D 的类型归属改写成 B。
- 所有类型仍先在 staging maps 中完成递归导入与校验，成功后统一提交。
- 测试新增 A->B->C->D 端到端依赖链、每个节点 ProjectIdentity 断言，以及深层 Private 依赖失败原子性断言。
- 代码提交：cfae2f773a0956efa7fcded571bb735b6aa364d2、cc1e7aa90ea37ad3b9af5d13c0daa89253b60df0、5381ddea13d757078c6a6b5630fda3884557434f、50b01a434c33f5cdc091496d5ccffaadebf3abe0、df03acc6f1f1008aceca68417e44a309cb8fca1c、4b612179708c320b1729264b9aea5482c32fb635、5ab1c340d6bac21764c10e94ab601bf61355ac70、e5b909680a4cb8834eaf12bdcdff5778ebc0f0e0、5e5a7c4d44ff76b73bd49a6445aab45f71e055f6、f19cf0b5ee7db6baa3f5d83b242e0a1244d3330c。

### 下一步

1. 等待并确认最新 HEAD 的 GitHub Actions：format、`go test ./...`、`go vet ./...`。
2. 增加同名 UDT 在多个项目间冲突、项目内 Private UDT 名称遮蔽引用类型、同项目 Public UDT 递归、循环字段依赖的边界测试；若发现歧义或遮蔽行为不正确，先修复语义再推进。
3. 再推进 Project 级执行上下文：跨项目过程必须在目标项目模块/变量/Static/UDT identity 作用域执行，不可复制 AST 模拟。
4. 完成 Public UDT ByVal、ByRef 与 Function 返回的端到端跨项目调用后，再勾选相应 P3-19 任务。

**进度：** 255/409（62.3%）任务登记交付率；本轮未新增勾选项。当前代码实现范围不等于 Office VBA 兼容完成度。


### 本轮补充：名称遮蔽

- `resolveReferencedUDTFieldType` 现在在声明项目导出视图查找失败后，先检查声明模块本地类型解析；Private 本地 UDT 会遮蔽同名外部引用类型，必须拒绝，不能错误绑定外部类型。
- 已增加回归测试，确认拒绝后 staging 不会泄漏类型。提交：3898748ff7c84f79fb449d70a73980a580a51027、bfbd01e826b7ed014184d60da059a3212e72a1fb。


## 2026-12-01 — P3-19 Project 级公共过程执行桥接

### 本轮已交付
- 新增 `internal/interpreter/project_execution.go`：`ProjectProcedureArgument`、`VariableReference`、`ReferenceVariable`、`ReferenceModuleVariable` 和 `InvokePublicProcedure`。
- 通过目标 `EvaluationContext` 执行过程，使用目标项目自己的 moduleRuntime、module variables、Options、Static locals、UDT identity 和 Function return constraints；不复制 AST。
- 跨上下文 ByRef 使用调用方原变量 cell；ByVal 使用已有调用帧中的 Clone 与类型校验。
- 回归覆盖目标模块变量状态隔离、标量 ByRef 写回、Public UDT ByVal + Function 返回的 identity 保留、Private 过程拒绝和非法 ByRef 参数拒绝。

### 最终验收
- 核心桥接提交：`801c4b937ef8d3f218429548662f4509d12e67f5`；Option Private 补充最终代码提交：`00fbb2489f62183d2dd45f6d4fb8f9b014d7a885`
- CI Run `46673619710` 与 Option Private 补充 Run `46674351048`：Check formatting、`go test ./...`、`go vet ./...` 全部 success。
- 计划复选框进度：259/416（62.3%）。这是新增 7 项（4 项完成、3 项待办）后的登记任务完成率，不是 VBA/Office 兼容率。

### 明确边界
- 已有能力是 Host/Loader 显式调用 API，不是源码级 `ProjectName.ModuleName.ProcedureName` 自动解析与路由。
- 尚未统一多个 EvaluationContext 之间的调用深度、调用栈和错误帧。
- `Option Private Module` 外部可见性已在 API 路由中拒绝并通过测试；Windows Office VBA 差分未做。
- 不要把当前桥接 API 描述为完整跨项目 VBA 执行链已完成。

### 下一轮优先级
1. 为多项目上下文建立共享调用协调器：统一 call depth、循环/递归保护、错误帧链和 panic/error 恢复，确保嵌套 A->B->A 正常恢复。
2. 接入源码级项目限定过程调用解析；通过 project alias resolver 找到目标 EvaluationContext，再调用其 Public procedure，保留 ByRef cell 和 UDT identity。
3. 完成 Public/Private/Option Private、UDT ByVal/ByRef/Function 返回、多项目同名模块/过程冲突与错误传播端到端测试。
4. 更新计划和状态后再考虑勾选源码级跨项目调用任务。


## 2026-12-01 — 共享 Project 执行协调器与 alias 路由

### 已交付
- `internal/interpreter/project_coordinator.go` 新增 `ProjectExecutionCoordinator`：共享调用深度、运行时错误帧；enter/leave/snapshot 使用互斥保护。
- `EvaluationContext.UseProjectExecutionCoordinator` 允许多个上下文加入同一执行图，并递归传播到已注册的引用后代。
- `RegisterProjectReference(alias, target)` 绑定引用别名与目标 EvaluationContext；`InvokeReferencedPublicProcedure` 通过 alias 路由公共过程。
- 目标过程仍由目标 EvaluationContext 执行，保留此前的目标模块变量、Static、Options、UDT identity、ByRef 引用语义。
- 测试覆盖别名路由、大小写不敏感、重复/未知别名、后代 coordinator 传播、共享调用深度限制；既有 Err.Number 28 测试继续通过。

### 最终验收
- 最终代码 HEAD：`6885027ab806c7c580ea39e32e9592a10a174705`
- CI Run `46677120565`：format、`go test ./...`、`go vet ./...` 全部 success。
- P3-19 当前已交付 Host/Loader alias 路由和共享执行协调器；**尚未接入源码级三段项目限定调用**。

### 下一轮优先级
1. 追踪 AST `CallExpression.Callee` 的三段 `MemberExpression` 结构，在 Interpreter 的 call callback 中识别 `ProjectAlias.ModuleName.ProcedureName`；避免把它当作普通对象成员访问。
2. 参数求值必须保留 ByRef lvalue 引用：不要先把所有实参求值为 Variant；沿用现有 lvalue/argument binder，支持 ByVal clone、ByRef cell、Optional Missing、命名参数和 ParamArray。
3. 调用方需通过 alias registry 路由到目标 EvaluationContext，目标过程的参数/返回类型在目标模块作用域绑定；拒绝 Private 与 Option Private Module。
4. 端到端覆盖 A->B->A、同名模块/过程、UDT ByVal/ByRef/Function 返回、错误传播和调用栈恢复。
5. 对 panic/error 的 context 状态恢复做保护，避免错误退出后 currentModule/Variables/Options/Static 等运行状态残留。


## 2026-12-02 — 源码级 Project 限定过程调用基础接入

### 本轮交付
- 在 `internal/interpreter/context.go` 的 `evaluateCallAt` 中识别 `ProjectAlias.ModuleName.ProcedureName(...)`。
- 仅当 alias 在当前 EvaluationContext 的 `projectReferences` 注册表中存在时进入跨项目路由；未注册的三段成员仍走原有对象/成员解析错误路径。
- 被引用项目的模块与过程在目标 EvaluationContext 中解析。拒绝目标模块 `Option Private Module`、Private procedure、未知模块和未知过程。
- 参数绑定复用调用方已有 binder：ByRef 使用调用方 `resolveLValue` cell，ByVal、Optional Missing、命名参数、ParamArray 仍沿原路径处理；最终在目标上下文调用 `invokeProcedureDeclaration`。
- 新增源码级测试，覆盖跨项目 Function、标量 ByRef 写回、目标项目模块变量状态隔离，以及 Private/Option Private Module 拒绝。

### 最终验收
- 实现提交：`9a06e7b7fb961a58d2fe0ccd4a617581d3fc08a5`
- 测试提交：`4c9fa03a30865e035839540f54488ef7fd8158b8`
- 最终格式修正提交：`267af5a01c1546f103bf53197992aca98818c855`、`893143d3f0e3220c8236e7b59198bf24d1a4a824`
- CI Run `46735628366`（Go 1.23）：Check formatting、`go test ./...`、`go vet ./...` 全部 success。
- 计划进度：`264/423（62.4%）`，只代表任务登记交付率。

### 重要边界
- 本轮接通的是源码级三段项目限定调用基础链路，并已证明标量 ByRef 能从目标过程写回调用方。
- **尚未完成**源码级跨项目 UDT ByVal/ByRef/Function 返回组合；虽然显式 Host/Loader API 已覆盖部分 UDT 身份链路，不能据此替代源码调用验收。
- **尚未完成** A->B->A 源码级嵌套调用、跨项目异常传播与错误帧完整性、panic/error 后状态恢复、Windows Office VBA 差分。
- DEVELOPMENT_PLAN 中仍保留这些待办项，不要提前整体勾选 P3-19。

### 下一轮优先级
1. 增加跨项目源码调用 UDT 正向链：Public UDT ByVal 参数、ByRef 参数写回、Function 返回值；验证目标声明 ProjectIdentity 在调用、赋值和返回全链保留。
2. 补齐命名参数、Optional Missing、ParamArray 的跨项目调用测试；确认参数绑定仍在 caller 作用域求值、callee 作用域做类型绑定。
3. 实现并测试 A->B->A 源码嵌套调用，覆盖同名模块/过程冲突、Private/Option Private 可见性、共享调用深度和错误帧。
4. 审查 `invokeProcedureDeclaration` 的 defer 恢复边界，确保错误/panic 不遗留 currentModule、Variables、Options、Static、错误处理器和调用栈状态。
5. 完成后再更新 P3-19 剩余任务与进度；Windows Office 差分作为单独兼容性验收，不得由 Go 单测替代。


## 2026-12-02 — 源码级跨项目 Public UDT 调用链

### 本轮交付
- 新增 `TestSourceLevelProjectQualifiedCallsPreserveForeignUDTIdentity`。
- 构造 Library 项目（GUID 固定）并导出 `Types.Record`；`Api.Increment` 接收 ByRef Record，`Api.CopyRecord` 接收 ByVal Record 并返回 Record。
- Consumer 使用 ProjectReferenceResolver + `ImportReferencedUserTypeGraphFromResolver` 导入 Public UDT 声明，在模块注册前建立正确类型视图；注册 `Lib` alias 后通过真实源码 `Lib.Api.Increment(source)` 和 `Lib.Api.CopyRecord(source)` 执行。
- 验证 ByRef 字段修改写回 Consumer 变量；ByVal Function 返回的类型 identity 仍为 Library 的 ProjectIdentity + Types + Record；对返回副本修改不影响源变量。
- 代码提交：`fb964e0e4070cb0c5863a1374516f95286abe03f`；格式修正：`05397df33c815495616794812eb4073fa606b920`。
- 最终 CI Run `46736559509`（Go 1.23）Check formatting、`go test ./...`、`go vet ./...` 全部 success。
- DEVELOPMENT_PLAN 进度更新为 265/423（62.6%），只表示显式任务复选框交付率。

### 尚未完成
- 跨项目命名参数、Optional Missing、ParamArray 的端到端组合调用。
- 源码级 A->B->A 嵌套调用与同名模块/过程隔离。
- 跨项目异常传播、共享错误帧完整性，以及 error/panic 后 currentModule、Variables、Options、Static、错误处理状态的恢复。
- Windows Office VBA 差分验证。

### 下一轮优先级
1. 优先增加一个跨项目调用参数绑定集成组：命名参数重排、Optional Missing、ParamArray 尾参打包；至少覆盖 ByRef lvalue 与 ByVal clone 不回退。
2. 构建 A->B->A 三项目/双项目环形引用源码测试，验证每个目标上下文执行、相同过程名不串线、共享深度限制能中止无限递归并完整 unwind。
3. 在测试中主动触发目标过程运行时错误，再执行后续正常过程，验证错误帧与各上下文模块/过程状态没有泄漏。
4. 检查 `invokeProcedureDeclaration` 的恢复边界；如需修复，使用 defer 并补充 panic/error 双路径测试。
5. 更新任务统计时重新计算 DEVELOPMENT_PLAN 复选框；不要将计划交付率表述成 Office 兼容率。

## 2026-12-02 — 跨项目过程调用闭环扩展（最新交接）

### 本轮已完成

- `invokeProcedureDeclaration` 现在用 `defer` 统一恢复调用帧状态；Go panic 会在状态清理后继续传播，不被吞掉。
- 源码级 A→B→A 嵌套调用测试通过；A/B 同名 `Api` 模块不会发生目标上下文串线。
- 跨项目目标过程运行时错误可正确 unwind 共享深度和双方 callStack；随后正常跨项目调用仍可执行。
- 跨项目命名参数重排、Optional Missing 占位、ParamArray 尾参打包组合测试通过。
- 已将每轮扩大为大批量完整功能链推进的要求写入 `docs/DEVELOPMENT_RULES.md`。
- 代码最终提交：`9a07badefef768ae4ff2be05c994809fbb081e72`。
- Go 1.23 CI Run `46737664964`：gofmt、`go test ./...`、`go vet ./...` 全部通过。
- 开发规则提交：`568ba5ffe5b6b9a29fcfc67dc370d23223842699`；计划提交：`5051de6a8d43d536b009db8292d23b481e86ab61`；状态提交：`9817972cf697618750a035185a3f86554a77e030`。

### 当前计划进度

- `DEVELOPMENT_PLAN.md`：268/427（62.8%），为任务复选框交付率，不代表 Office VBA 兼容率。
- P3-19 仍有两项未完成：可控 Go panic 注入测试；Windows Office VBA 差分验证。

### 下一轮按完整功能域推进

1. 设计受控 panic 注入点或内部测试钩子，不污染公开 API；验证 panic 经过跨项目 A→B→A 时，所有 EvaluationContext 的 currentModule、Variables、Options、Static、resume/error handler、callDepth、callStack 与 coordinator frames 均恢复。
2. 将错误帧快照接入可观测的测试断言，验证错误发生时帧顺序包含调用者与目标项目；验证 `Err` 处理/传播后不会残留上一轮项目帧。
3. 扩展跨项目组合参数矩阵：ByRef UDT 与字段/数组 lvalue、ByVal UDT/Variant 复合值、命名参数与 Optional default、ParamArray 空/多元素，以及错误参数绑定不应进入目标过程体。
4. 检查 Project Reference 的生命周期与 coordinator 共享边界：执行开始后禁止变更引用图；同一目标被多个 alias 引用时明确是否允许；循环图注册与重复 coordinator 传播必须保持一致。
5. Windows Office VBA 差分环境不可用时，继续扩展可复现的语义规范测试，但不得把这些测试标记为 Office 差分通过。

### 继续开发约束

用户要求每轮显著增加代码量和推进范围。后续“继续”默认推进上述多个相互关联的任务，优先完成可闭环的代码、集成测试和文档；避免只做单个小测试或单个接口。

## 2026-12-02 — 项目引用图生命周期与跨项目 Panic 验收（最新交接）

### 本轮完成

- ProjectExecutionCoordinator 在第一次 `enter` 时冻结引用图；结束调用不会解除冻结。
- `RegisterProjectReference` 在首次执行后拒绝新增引用，返回 `ErrProjectReferencesFrozen`；已存在 alias 的重复注册仍保留重复 alias 诊断。
- 首次执行前允许多个 alias 指向同一个目标上下文；alias 路由仍共享同一个 coordinator。
- 已执行的目标上下文不能加入另一个项目引用图。
- `UseProjectExecutionCoordinator` 现在先验证整个可达引用图，再统一替换 coordinator，防止部分重绑定。
- 跨项目 Go panic 注入测试覆盖 caller/target 两侧的 Variables、Options、currentModule、Static、On Error 状态、callDepth、executeDepth、callStack 和 coordinator frames 全部恢复。
- 新增 coordinator 事务式重绑定失败测试。
- 最终代码/测试提交：`102512816c2228f37b4326a64ba31379819c8239`；计划提交：`ad6182448463d195edb998d9e870c73c596b27e2`；状态提交：`4510ea79c89c17fd3df8a5dd693693b19d4ac3c7`。
- Go 1.23 CI Run `46739192285` 全部通过：gofmt、`go test ./...`、`go vet ./...`。

### 计划进度

- `DEVELOPMENT_PLAN.md`：272/430（63.3%），只代表已登记任务的交付率。
- P3-19 当前剩余 Windows Microsoft Office VBA 差分验证；Go panic 注入路径已完成内部恢复测试。

### 下一轮大批量功能域

1. **跨项目错误上下文完整性**：验证运行时错误携带的调用栈顺序、错误源项目/模块/过程、跨项目 `On Error` 传播边界，以及错误处理后连续调用不会残留旧帧。
2. **Project Reference 解析一致性**：测试 alias 大小写不敏感、未知 alias、模块/过程缺失、Private/Option Private Module、多个 alias 与同一 target 的可见性结果一致；将语义解析器与 Interpreter 注册表组合成端到端加载测试。
3. **跨项目参数/UDT 组合矩阵**：ByRef UDT 字段与数组元素 lvalue、ByVal 嵌套 UDT/Variant、Optional 默认值、ParamArray 空与多元素、错误绑定不进入目标过程体。
4. **并发与重入边界**：明确一个 EvaluationContext 是否允许并发执行；若不支持，增加明确的运行时保护与文档，不允许 coordinator mutex 被误认为整个 Interpreter 并发安全。
5. Windows Office 差分测试环境尚未确认可用；可继续完善可重复的 Go 语义测试，但不得标记 Office 差分通过。

### 开发节奏

继续遵守大批量完整功能链要求：一次覆盖解析/绑定/运行时/错误/回归相关的成组任务；用户说“继续”时直接推进，不拆成零碎小提交。

## 2026-12-02 — 跨项目错误帧与 Variant 数组 ByVal 验收（最新交接）

### 本轮完成

- 新增活动错误帧快照测试：目标过程执行期间可观察到共享帧顺序为调用者 `Client.Run` → 目标项目 `Api.Fail`；大小写混合的项目 alias、模块名和过程名仍正确路由。
- 目标过程错误传播后，共享 coordinator depth 与 frame snapshot 均归零。
- 新增跨项目 ByVal Variant 数组源码级测试：调用方用 `Array(1, 2)` 构造数组，目标过程修改 `items(0)`，调用方 `payload(0)` 保持原值，验证数组副本隔离。
- 最终代码/测试提交：`6b60adc30e683295cbed33633b37d80d8e5330c7`。
- Go 1.23 CI Run `46740362121` 全部通过：gofmt、`go test ./...`、`go vet ./...`。
- 计划提交：`48ee76d342ebb87d343e88e5bc5605dbd5710104`；状态提交：`dcabf80c8aa82629c8a88d7b3148feb0f26344f6`。

### 当前计划进度

- `DEVELOPMENT_PLAN.md`：274/432（63.4%），是登记任务复选框交付率。
- P3-19 尚未完成的主要外部验收项仍是 Windows Microsoft Office VBA 差分测试。

### 下一轮扩大推进范围

1. **跨项目数组 ByRef 完整链**：支持并验证声明数组作为整个数组 ByRef 参数、数组元素 lvalue ByRef、额外括号强制 ByVal 的差异；同时测试跨项目转发两层过程帧。
2. **UDT/Variant 混合参数矩阵**：跨项目 ByVal 嵌套 UDT/Variant、ByRef UDT 字段与数组元素、同一实际参数同时绑定 ByVal/ByRef；验证身份保留与写回边界。
3. **Optional / ParamArray 完整边界**：Optional 有默认值、Missing、显式 Empty/Null、ParamArray 0/1/N 元素与命名参数组合；错误参数绑定时目标过程体不得执行。
4. **错误处理传播**：区分调用者 `On Error Resume Next` 与被调用项目自身处理器，验证 VBA 错误处理边界与 Go error 返回边界；错误对象 Source/Number/Description 保持稳定。
5. **执行并发契约**：明确 EvaluationContext 的单执行实例线程安全边界。当前不能把 ProjectExecutionCoordinator 的 mutex 视为 EvaluationContext 并发安全；在设计可重入保护前先评估 Go 1.23 运行时 API 与宿主调用方式。
6. Windows Office 差分仍未确认可用；所有 Go 语义测试必须明确标记为内部回归，不可宣称 Office 兼容通过。

### 执行节奏

继续按功能域大批量推进。优先完成跨项目数组参数、复合值身份、Optional/ParamArray 和错误处理的完整组合测试，不再只补单条测试。

## 2026-12-02 — 跨项目数组 ByRef 参数语义（当前交接）

- 新增源码级测试 TestSourceLevelCrossProjectByRefArrayAndElementWriteBack：声明数组整体 ByRef、目标过程修改多个元素、数组元素 lvalue ByRef 写回。
- 新增 TestSourceLevelCrossProjectParenthesizedArrayByRefIsRejected：额外括号传递整个数组不得满足 ByRef 数组形参；调用失败不应破坏调用方数组。
- 最终代码候选提交：67a3fc378df2bb736545b68b93dd6b5c30df3df0。Go 1.23 CI Run 46742724993 已通过：Check formatting、go test ./...、go vet ./... 全部 success。
- 中间失败已记录：46741763177 为尾部空行导致格式检查失败；46742064517/46742173980/46742398037/46742466965 的测试失败最终定位为第二个测试的数组声明遗漏 IsArray=true，已在 67a3fc 修正。不要把中间失败当作最终验收。
- DEVELOPMENT_PLAN 当前登记统计 274/436（62.8%），本轮新增 4 个待验收项，尚未勾选；仅表示任务交付率。

### 下一轮必须完成

1. Run 46742724993 已通过（format/test/vet）；后续开发仍以最终代码提交对应 CI 为准。
2. 完成跨项目数组参数矩阵：动态数组整体 ByRef、二维数组/非零下界、维数和元素类型不匹配、Variant/UDT 数组身份、ByRef 数组两层转发。
3. 验证错误参数绑定不会进入目标过程体，并检查调用后 caller/callee/currentModule/Variables/Options/Static/coordinator 状态恢复。
4. 扩展 ByVal Variant 数组与对象引用混合值的隔离矩阵；对象引用身份应保留，不应深拷贝宿主对象。
5. Windows Office VBA 差分环境仍未执行；不得把 Go 单测描述为 Office 兼容通过。

## 2026-12-02 — 跨项目动态数组转发与参数失败隔离（最新交接）

- 在上一批固定数组 ByRef、数组元素 ByRef 与额外括号拒绝测试基础上，新增 TestSourceLevelCrossProjectDynamicArrayByRefForwardsAcrossProcedureFrames：动态数组 ReDim 后跨项目传给 Forward，再由目标项目内的第二层过程 Mutate 转发，验证非零下界数组元素修改写回调用方。
- 新增 TestSourceLevelCrossProjectArrayTypeMismatchDoesNotEnterCallee：将 String() 传给 Long() ByRef 形参，断言绑定阶段拒绝、目标过程入口计数保持 0、调用方数组内容不变。
- 最新代码提交：63c205ebfa5f00172e455c92545d527e88fd6951。Run 46742954234（Go 1.23）已通过：Check formatting、go test ./...、go vet ./... 全部 success。
- 前一批固定数组/元素/括号测试提交 67a3fc378df2bb736545b68b93dd6b5c30df3df0 对应 Run 46742724993 已通过 Check formatting、go test ./...、go vet ./...。
- 当前计划统计 274/436（62.8%），本轮新增测试属于既有四项未完成任务的验收扩展，没有提前勾选任务。

### 下一步

1. 首先核验 Run 46742954234；如失败，读取 fetch_workflow_job_logs 定位并修复。
2. 完成多维数组、非零下界、Variant/UDT 元素 identity、ByRef 两层以上转发及错误参数组合矩阵。
3. 对 ByVal Variant 数组中的对象字段验证值存储隔离与对象引用身份保留。
4. Windows Office VBA 差分仍未执行；Go 测试不能替代 Office 参考行为验证。


## 2026-12-02 — 二维数组、UDT 数组与对象引用边界（最新交接）

### 本轮实现

- ByRef 数组参数绑定现在校验已分配数组的 rank；实参数组 rank 必须等于形参声明维数。上下界不要求相等，数组原有下界/上界和存储身份保持不变。未分配动态数组的 rank 尚无运行时 bounds，当前不做 rank 校验。
- resolveUDTFieldParent 支持 CallExpression/IndexExpression 作为 UDT 字段的父级 lvalue，打通 items(1).Count 的字段读写链。
- 新增跨项目二维 ByRef 数组测试，覆盖负下界和非零下界；新增 rank mismatch 拒绝且目标过程不进入的测试。
- 新增 Public UDT 数组 ByRef 测试：跨 Project Reference 导入来源 UDT，检查数组元素 identity，并在目标项目修改 items(1).Count 后验证调用方写回。
- 新增 ByVal Variant 数组中宿主对象引用身份测试：数组存储被复制，但宿主对象引用仍指向原对象。

### 提交与 CI

- Rank 校验实现：8f75196bcb5d7624306af3e58dfebd5b799bd45d，CI Run 46768446177 全部通过。
- UDT 数组元素 lvalue 修复：e7da6dc4768e1efcf95cae04f58939de6bc09106，CI Run 46768901567 全部通过。
- 最终测试提交：c3c01698439251faee7d2b90698bcc2c9f6d0506，CI Run 46768939764（Go 1.23）format、go test ./...、go vet ./... 全部通过。
- 中间测试曾暴露 items(1).Count 被误判为 Host Object 成员的问题；已修复 lvalue resolver，并保留直接字段写回回归。

### 当前计划进度与未完成项

- DEVELOPMENT_PLAN.md：276/436（63.3%），任务复选框交付率，不代表 VBA/Office 兼容率。
- P3-19 前两项已完成；剩余数组类型矩阵和绑定失败后的完整状态恢复仍待验收。
- 尚需覆盖：Variant 数组 ByRef、不同 Project 的同名 UDT 数组拒绝、数组上下界/维数的更多负向矩阵、未分配动态数组传递语义、ByVal Variant 嵌套数组副本隔离、错误绑定后 callStack/coordinator/module 状态快照。
- Windows Microsoft Office VBA 差分测试尚未执行，不能把 Go 回归表述为 Office 兼容性通过。

### 下一轮优先级

1. 完成 Variant 数组 ByRef 与 UDT 数组身份错配的正/负向组合；确保 Variant 元素默认类型不误用为静态强类型。
2. 补齐未分配动态数组、不同 rank、上下界和 ReDim 后的参数绑定边界，并核对 VBA 参考语义；对不确定语义保持未验收。
3. 对参数绑定失败增加 caller/callee/currentModule/Variables/Options/Static/callStack/coordinator 的完整状态快照断言。
4. 扩展 ByVal Variant 多层嵌套数组的可变值隔离，同时验证其中对象引用身份保留。
5. 完成后重新计算计划复选框统计，更新本交接记录；Office 差分环境仍需独立验证。


## 2026-12-02 — Variant 数组与参数绑定失败事务（最新交接）

### 本轮新增实现

- ByRef 数组类型检查现在区分 Variant() 与强类型数组：Variant() 参数要求实参的数组元素默认类型为 Variant（Empty default），Long()/String()/UDT() 等强类型数组不再误入；正向 Variant() → Variant() 仍保留元素子类型。
- 未分配动态数组可以作为已声明动态数组 ByRef 实参传入；目标过程可以 ReDim 该引用，分配和元素写入会反映到调用方。
- invokeProcedureDeclaration 不再在参数验证前调用 procedureStaticEnvironment。全部参数成功绑定后才创建 Static-local 环境，避免失败调用留下目标模块/类的 Static-local 状态。
- 状态快照测试覆盖 caller/callee Variables、Options、currentModule、callDepth、callStack、共享 coordinator depth/frames，以及 callee Static-local 未创建和目标过程体未进入。

### 本轮提交与 CI

- Variant 数组类型约束：5252d064b95c27b2d500a46d98d04eef264f3145。
- 未分配动态数组及 Variant 类型矩阵回归：437b14bc7dbac5de7ea9d1a91dfa7c196ccb3dc4。
- Static-local 延迟创建：87f5d1345fe354a85f26ed009d1cd3314130c150。
- 参数绑定状态快照：628d60d31ec227723d3d7143a1ac1401d21ff924。
- Variant 数组正向子类型回归：9587203eb2b0c729aa199cb30242c1942e3d31ad。
- CI Runs 46769726088、46769766242、46769845045、46769890169、46770052920 均通过 Go 1.23 format、go test ./...、go vet ./...。

### 进度与剩余工作

- DEVELOPMENT_PLAN.md 当前 277/436（63.5%）；此为计划任务交付率，不是 Microsoft Office VBA 兼容率。
- P3-19 已完成：跨项目声明数组整体 ByRef（含固定/动态/二维/多层转发）、数组元素与 UDT 字段 lvalue 写回、参数绑定失败状态隔离。
- P3-19 尚未完成：完整数组类型/边界矩阵，尤其是不同 Project 的同名 UDT 数组身份错配、更多数组上下界/Rank 组合、ByVal Variant 嵌套数组副本隔离。
- Windows Microsoft Office VBA 差分测试仍未执行。

### 下一轮优先级

1. 完成不同 Project 同名 UDT 数组的 ByRef 拒绝测试，保证 UDT 声明 identity 不只按名称比较。
2. 完成 Variant()、Long()、String()、UDT() 之间正/负向传递矩阵，覆盖固定/动态/已分配/未分配和 rank 变化。
3. 为 ByVal Variant 嵌套数组补充副本隔离测试，同时验证嵌套对象引用身份保留。
4. 如发现错误绑定状态残留，扩展快照到 module/class Static-local、Options、pendingCallSite 与 coordinator frame 序列。
5. 完成后更新计划复选框统计；Office 参考环境差分测试继续单独跟踪。


## 2026-12-02 — 跨项目数组类型矩阵完成

- 本轮继续在 `main` 上推进 P3-19 数组参数链路，新增 `TestSourceLevelCrossProjectStringArrayByRefTypeAndBoundsMatrix`。
- 测试覆盖 String() 数组 ByRef 正向传递与写回、负下界/非零上界、Long() → Long() 正向、Long() → String() 错配拒绝，以及 ByVal String() 形参拒绝。
- 中间 CI Run `46770810007` 因新增测试前的多余空行导致 gofmt 失败；已按日志修复。最终代码提交 `8e6a9c69ae874250217982aabc1f2debee937277` 对应 Run `46770898967`：Check formatting、`go test ./...`、`go vet ./...` 全部 success。
- P3-19 跨项目数组类型矩阵任务已完成；当前计划复选框统计 **278/436（63.8%）**。
- 后续优先推进：跨项目数组边界错误路径与 UDT identity 错配矩阵；再进入更广的 VBA 参数/数组语义与 Office 差分验证。Go CI 通过不等于 Microsoft Office VBA 兼容性通过。


## 2026-12-02 — 跨项目同名 UDT 数组身份冲突（最新交接）

- 在 `main` 上新增 `TestSourceLevelCrossProjectByRefUDTArrayRejectsSameNamedForeignDeclaration`。
- Library 与 Consumer 两个独立 Project 分别声明结构相同、名称相同的 `Record`。Consumer 的本地 `Record()` 数组传给 Library 的 `ByRef items() As Record` 时，参数绑定按 declaration identity 拒绝；仅同名/同结构不构成可互传。
- 断言 `ErrUDTTypeMismatch`、目标过程未进入（Calls=0）、调用方数组内容不变。
- 最终代码提交：`5ef0af0fa5f6905904ef1866d6bf04e693c3847f`；Go 1.23 CI Run `46771458628` 的 Check formatting、`go test ./...`、`go vet ./...` 全部通过。中间提交 `23b41c1` 的格式检查失败已通过移除多余空行修复，不作为最终验收。
- 当前计划统计：**279/437（63.8%）**。该数字仅表示登记任务交付率，不是 Office VBA 兼容率。
- 下一轮：继续做跨项目 UDT/Variant 混合数组、UDT 嵌套字段与数组字段的 ByRef lvalue 矩阵；之后扩展 Optional/ParamArray 与错误处理组合。Windows Office VBA 差分验证仍未执行。

## 2026-12-02 — 跨项目嵌套 UDT ByRef 写回（最新交接）

- 最新代码提交：5302c751cb4c3dcd53edb5546dde1b743c0a57f9。
- CI Run 46772002165 已完成：Go 1.23 的 Check formatting、go test ./...、go vet ./... 全部 success。
- 新增源码级端到端测试：Consumer 导入 Library 的 Public Invoice → LineItem UDT 依赖图，将 invoice.Item 作为 ByRef 传入 Library；目标过程修改 Count 和动态数组 Values(2)，调用方均观察到写回，identity 保留 Library 原始声明归属。
- 当前计划复选框统计：280/438（63.9%）；该值是开发任务登记交付率，不是 Office 兼容率。
- 下一轮优先完成复合 lvalue 组合：嵌套 UDT 字段内的数组元素直接 ByRef、嵌套数组整体 ByRef、3 层以上 UDT 字段链；同时覆盖类型/Rank 不匹配时目标过程不进入、调用状态与值不被污染。之后进入 Optional/Missing/Empty/Null 与 ParamArray 的跨项目组合。
- Windows Microsoft Office VBA 差分测试仍未执行；Go CI 仅证明内部回归通过。

## 2026-12-02 — 嵌套 UDT 数组字段 ByRef（最新交接）

- 最新代码提交：98a2b91ca150d5218dfc55f24a1cc0df6f1bacf1。
- Go 1.23 CI Run 46772572088 已通过 Check formatting、go test ./...、go vet ./...。
- Consumer 的嵌套字段 invoice.Item.Values 可直接作为跨项目 ByRef Long() 实参；目标过程修改数组元素后调用方观察到写回，且负下界保持。
- Long() → String() ByRef 嵌套数组字段错配在过程进入前拒绝；目标入口计数和调用方数组值均保持不变。
- 当前任务统计：281/439（64.0%），该比例是开发计划登记任务交付率，不是 Microsoft Office VBA 兼容率。
- 下一轮继续覆盖嵌套数组元素作为 ByRef 标量实参（invoice.Item.Values(2)）、三层以上 UDT 字段链，以及失败路径中的调用帧/Static-local 状态隔离。随后进入 Optional/Missing/Empty/Null/ParamArray 组合。
- Windows Microsoft Office VBA 差分验证仍未执行。

## 2026-12-02 — 三层 UDT 嵌套数组元素 ByRef（最新交接）

- 最新代码提交：895a7a762b3fc2b974330f2276f83496317e1a70。
- Go 1.23 CI Run 46773362044：Check formatting、go test ./...、go vet ./... 全部通过。
- 新增端到端源码测试：Consumer 导入 Library 的 Root → Middle → Leaf UDT 声明图，将 root.Middle.Leaf.Values(2) 作为 ByRef Long 参数传给 Library；目标过程写入后，调用方读取到 42，负下界 -2 保持不变。
- 当前计划复选框统计：288/446（64.6%）；这是任务登记交付率，不是 Microsoft Office VBA 兼容率。
- 下一轮优先增加同一深层 lvalue 的拒绝路径：未分配数组元素、越界数组元素、类型不匹配实参；验证调用方数据、callee 入口计数、Static-local 与 call frame 状态不受影响。之后继续 Optional/Missing/Empty/Null/ParamArray 跨项目组合。
- Windows Microsoft Office VBA 差分验证仍未执行。

## 2026-12-02 — 深层 UDT 数组元素 ByRef 失败路径（最新交接）

- 最新代码提交：bce4853d25977be13955836a15abde2f7654a2c4。
- Go 1.23 CI Run 46773952355：Check formatting、go test ./...、go vet ./... 全部通过。
- 扩展 TestSourceLevelCrossProjectByRefThreeLevelUDTArrayElementWriteBack，验证三层 UDT 深层数组元素的越界、未分配及类型不匹配 ByRef 绑定失败。
- 失败调用均不进入目标过程：Long 修改过程入口计数保持 1，String 过程入口计数保持 0；caller 的 callDepth、executeDepth、callStack 恢复。
- 当前计划复选框统计：**292/450（64.9%）**；仅为开发计划交付率，不是 Office VBA 兼容率。
- 下一轮：补齐 Static-local map 的失败绑定前后快照；然后进入跨项目 Optional/Missing/Empty/Null/ParamArray 参数组合，优先按完整调用链测试位置参数、命名参数、缺省值与 ByRef 写回的相互作用。
- Windows Microsoft Office VBA 差分验证尚未执行。


## 2026-12-02 — 深层 ByRef 失败绑定 Static-local 快照（最新交接）

- 扩展 `TestSourceLevelCrossProjectByRefThreeLevelUDTArrayElementWriteBack`：在越界、未分配数组元素、Long→String ByRef 类型不匹配三类失败调用前，对目标模块 `staticLocals` map 做完整快照；失败后比较 map 长度和所有已有 Environment 指针，确认没有新增或替换持久化局部环境。
- 代码提交：`fc1627b753ec5fb9d48f88f41f25e9fdf5ac251b`；Go 1.23 CI Run `46774953003`：Check formatting、`go test ./...`、`go vet ./...` 全部通过。
- 文档提交：见本轮 `DEVELOPMENT_PLAN.md`、`DEVELOPMENT_STATUS.md` 更新。
- 当前计划统计：293/451（65.0%），仅为任务登记交付率，不是 VBA/Office 兼容率。
- 下一轮按完整参数链推进跨项目 Optional/Missing/Empty/Null/ParamArray：优先补 Optional 默认值与 `IsMissing` 的区分，再验证显式 Empty/Null 不被折叠为 Missing、ParamArray 0/1/N 参数和错误绑定不进入目标过程。Go 回归不能替代 Windows Office VBA 差分测试。


## 2026-12-02 — P4-17 Optional / ParamArray 形参约束（最新交接）

### 本轮完成

- `internal/interpreter/context.go`：过程参数绑定新增签名约束。Optional 参数之后不允许出现必需参数；ParamArray 不得与任何 Optional 参数同时出现在同一过程签名中。
- `internal/interpreter/procedure_test.go`：增加非法签名拒绝、Optional Missing 与显式 Empty / Null 区分、ParamArray IsMissing 恒 False，以及 0 / 1 / N 个 ParamArray 元素测试。
- `internal/interpreter/project_execution_test.go`：修正旧跨 Project 测试中的非法 VBA 签名，将 Optional Variant 与 ParamArray 拆分为两个独立过程；分别验证跨项目 Missing / Empty 与 ParamArray 传递。
- VBA 语义依据：Microsoft Learn 的 Sub / Function 形参规则明确 Optional 参数必须连续位于参数列表尾部，且 ParamArray 不得与 Optional 混用；IsMissing 对 ParamArray 恒返回 False。

### 提交与 CI

- 实现提交：`e9e035e05e63dee6e209e548bc77969de6bd261b`。
- ParamArray 单元素覆盖：`c44acc78e5d19d6b716f15067969796605019a9a`。
- 跨 Project 测试签名修正：`4f644e51abddad18b5481ef496ad7ed1c6703911`。
- 测试参数名修正：`f2b767a57e33e2b0212152c5f2006f6cb974a486`。
- 最终 Go 1.23 CI Run `46776771919`：Check formatting、`go test ./...`、`go vet ./...` 全部通过。
- 失败中间 Run 已记录在 DEVELOPMENT_STATUS；最终验收以 Run 46776771919 为准。

### 当前进度与下一步

- DEVELOPMENT_PLAN：**294/453（64.9%）**，仅表示显式任务复选框交付率。
- 下一步完成 P4-17 剩余项：将 Optional 顺序和 ParamArray 互斥规则前移到 Parser / Semantic 阶段，输出源位置诊断；同时保留 Interpreter 运行时保护。
- 随后继续扩展跨 Project Optional 默认值、命名参数、Missing / Empty / Null、ParamArray 组合边界；Windows Office VBA 差分测试仍单独跟踪，Go CI 不等同于 Office 兼容验收。


## 2026-12-02 — P4-17 Parser 层参数签名诊断（最新交接）

### 本轮完成

- `internal/parser/procedures.go`：过程参数列表解析完成后立即校验形参约束。
- `internal/parser/diagnostic_codes.go`：新增 PAR210–PAR216。
- `internal/parser/procedures_test.go`：新增合法/非法过程签名测试，检查诊断码及源码 Span。
- 规则包括 Optional 连续位于参数列表尾部、ParamArray 末位且 Variant、ParamArray 不可与 Optional 混用、ParamArray 不可有默认值/数组后缀、无默认值的 Optional 仅允许 Variant、默认值必须配合 Optional。
- Interpreter 层的同类运行时校验仍保留，以保护宿主直接构造 AST 的入口。

### 提交与验收

- 实现提交：`6793ba1a371300e80556804d324c61275b4e7c7c`。
- 最终格式修正提交：`feb31a9f8a3ccaa008f02f1ae5aa5479882ed140`。
- Go 1.23 CI Run `46777420670`：Check formatting、`go test ./...`、`go vet ./...` 全部通过。

### 当前进度与下一步

- DEVELOPMENT_PLAN：**295/454（65.0%）**，仅表示任务复选框交付率。
- 下一步在 Semantic 模块注册阶段加入相同约束，覆盖宿主直接构造的 AST；诊断使用参数节点 Span，并避免与 Parser 已有诊断重复。
- 随后补 Optional 默认值常量表达式与类型转换语义、跨 Project 命名参数 / ByRef / Missing 转发矩阵。
- Windows Microsoft Office VBA 差分验证仍未执行。


### P4-17 Parser AST 补充 — ParamArray 语法标记（最新代码）

- `ast.Parameter.IsArray` 用于保留形参是否显式写出 `()`，避免空数组后缀在 AST 中与普通标量形参混淆。
- ParamArray 必须显式声明 `()`；PAR213 同时拒绝缺少数组后缀或设置默认值。
- 新增 `ParamArray rest As Variant` 非法签名测试；现有 `ParamArray rest() As Variant` 保持合法。
- 最新代码提交：`d215bd9b1406b69d2ec843d57d3a99fa04bda659`。
- Go 1.23 CI Run `46777673480`：Check formatting、`go test ./...`、`go vet ./...` 全部通过。
- 当前计划统计：**295/454（65.0%）**。


## 2026-12-02 — P4-17 Parser / Semantic / Interpreter 参数签名防线完成

### Semantic 层完成内容

- 新增 `internal/semantic/parameter_signatures.go`，提供 `DiagnoseParameterSignatures(ast.Declaration)`。
- 对 Procedure、Event、External 三类声明检查：
  - Optional 之后不能再出现必需参数；
  - ParamArray 与 Optional 互斥；
  - ParamArray 必须为末位、Variant、显式空数组后缀 `()`，不能设置默认值；
  - 没有默认值的 Optional 参数必须是 Variant；
  - 默认值必须与 Optional 修饰符配合。
- `AnalyzeProjectSemantics` 在模块声明语义分析时执行检查；诊断码 SEM018–SEM025，使用参数节点 Span。
- Parser 已有 PAR210–PAR216 检查保留；Interpreter 运行时参数绑定保护保留。
- 新增 host AST 直接校验测试和 Project 集成测试。

### 验收

- 最新代码提交：`0ea74f189e2f719b4566d4bf26dad1f424a16f90`。
- Go 1.23 CI Run `46779283268`：Check formatting、`go test ./...`、`go vet ./...` 全部通过。
- 计划进度：**296/454（65.2%）**，仅为任务清单完成率。
- 下一步：Optional 默认值常量表达式和类型转换；继续补跨 Project 命名参数、ByRef/Missing 多层转发、ParamArray 数组身份与调用失败后的执行帧恢复。
- Windows Microsoft Office VBA 差分测试仍未执行。


## 2026-12-02 — Optional ByRef 默认值调用绑定

- Optional ByRef 参数被省略时，不存在 caller storage，不能创建伪造 ByRef 引用。现在将默认表达式求值后作为 forced local value 传入 callee frame。
- 显式 ByRef 实参仍使用原 lvalue 引用路径；仅省略默认值使用局部值路径。
- 该路径复用既有 typed argument conversion 和对象/UDT 类型检查。
- 新增测试：Optional ByRef 默认值在过程内修改后，caller 不受影响；Long 默认值 7.8 按声明类型转换为 8。
- 相关提交：`7992c783911f641d9bfa5803cd4c177f1ebafaeb`、`fafccf794aea47da11ffc80db70153fe3f0da5f2`、`b4b5d7591d12016bacc56489fde6912182bb8250`、`9a81bd93b4fd316b56710548b8b272cf708897f8`。
- 注意：最终 gofmt 修复后的 CI 尚待验收；下一步检查最终 CI，再推进 Optional 默认表达式常量约束与 Named/Optional 参数混合调用矩阵。


## 2026-12-02 — Optional 默认表达式常量校验（最新交接）

### 已完成
- `DiagnoseOptionalParameterDefaults(declaration, scope)` 在 Project Semantic 阶段验证 Optional 默认表达式。
- 允许 Literal、Unary/Binary、括号、Const 标识符、Enum.Member（Scope.Symbol.ContainerName 校验归属）、VBA 内置常量。
- 拒绝变量/未知标识符、函数调用、一般成员访问及其他非编译期表达式，输出 SEM026 并定位表达式 Span。
- 相关文件：`internal/semantic/parameter_defaults.go`、`parameter_defaults_test.go`、`scope.go`、`project_scopes.go`、`project_analysis.go`。
- 最新代码提交：`f388dff85cc3c2d88f320665c0f989e69c545b60`；CI Run `46785744190` 的格式、测试、vet 全部通过。

### 当前进度与下一步
- DEVELOPMENT_PLAN：**298/456（65.4%）**，为任务清单完成率，不是 Office VBA 兼容率。
- 下一轮完成 Optional 默认表达式的常量折叠/求值边界、类型转换和溢出诊断；然后继续 Named Arguments + Optional 混合绑定、ByRef/Missing 多层转发、跨 Project ParamArray 转发。
- 注意：目前 SEM026 是表达式类别与符号类别校验，不代表完整常量求值器；不要宣称已实现所有 VBA 常量表达式兼容。
- Windows Microsoft Office VBA 差分验证仍未执行。


## 2026-12-02 — Optional 默认值 Const 依赖闭包（最新交接）

### 本轮代码
- `internal/semantic/parameter_defaults.go`：将默认值合法性从“最外层引用 ConstantSymbol”升级为递归验证声明值。
- Const 链通过 `ConstantDeclaration.Value` 递归展开；用当前递归访问集检测 A→B→A 循环。Const 间接依赖变量、未知名称、函数调用、普通成员访问或缺少初始化表达式均拒绝。
- Enum.Member 继续检查枚举归属，并递归验证显式枚举值；无显式值的枚举成员按隐式 ordinal 常量接受。
- `parameter_defaults_test.go` 新增常量依赖变量和循环引用用例；原有合法字面量/Const/内置常量/Enum.Member 用例更新为真实声明节点。

### 提交与 CI
- 实现：`e219a371eaf9ba69ef4bfac2e6b4a780e5cc7266`。
- 测试：`1dc632a2ae7aacd6efc85cf4279ae292de66796a`。
- CI Run `46787635478`（含本轮完整代码与测试）Go 1.23 的 Check formatting、`go test ./...`、`go vet ./...` 全部通过。实现提交单独触发的 Run `46787629971` 曾因旧测试 fixture 未附 AST 声明节点而失败；补齐 fixture 后最新完整提交通过。

### 下一步
1. 验收本轮 CI，若失败按日志修复。
2. 构建受限 VBA 常量值模型，覆盖数字/字符串/布尔/内置常量和 unary/binary 语义；明确整数除法、浮点除法、拼接、比较、逻辑运算的 token 语义。
3. 在结果求值稳定后增加目标形参类型转换、溢出和非法常量诊断，再补齐 Named Arguments + Optional、Missing 多层转发。

**边界：** 本轮仍未计算常量表达式结果，也未完成参数类型转换/溢出；Go CI 不等于 Office 兼容验证。


- P4-18 Const 依赖闭包任务已验收，计划已勾选。下一步是常量表达式的值模型与运算求值，再做形参目标类型转换/溢出诊断；不要把本轮递归合法性检查描述为常量折叠。


## 2026-12-02 — Optional 默认值常量求值器基础版（最新交接）

### 本轮实现
- 新增 `internal/semantic/constant_eval.go`，提供 `ConstantValue`、`ConstantValueKind`、`EvaluateConstantExpression(expression, scope)`。
- 求值范围：Integer（十进制/十六进制/八进制 token）、Float、String；Const 引用递归与 cycle detection；Enum.Member（通过枚举 AST 定位成员，避免成员名与 builtin function 冲突）、显式枚举值与隐式 ordinal；True/False/Empty/Null/Nothing keyword literal；Empty/Null 与 vbCr/vbCrLf/vbLf/vbTab/vbNullString/vbBinaryCompare/vbTextCompare 内置常量。
- 运算范围：一元 + / - / Not；Integer 加减乘、整数除法、Mod、位运算；Float 数值运算（+ - * / ^）；比较；字符串/基础标量 & 拼接；Boolean Not/And/Or/Xor。
- 失败策略：运行时调用、Date literal、未知标识符、循环 Const 依赖和不支持的类型组合 fail-closed；整数加减/乘法溢出、除零有专用错误。
- 测试通过真实 Lexer/Parser 解析表达式，覆盖优先级、hex、Const、Enum ordinal、boolean、string concat、division by zero、overflow、function call/date/unknown/cycle rejection。
- 最终实现代码提交：`777b78d32414255bcc7b52a63cde37d43676cd7f`；Go 1.23 CI Run `46790462562`：Check formatting、`go test ./...`、`go vet ./...` 全部 success。

### 下一轮优先工作
1. 将求值结果接入 `DiagnoseOptionalParameterDefaults`，增加独立 SEM027/SEM028 诊断（区分不可求值表达式、常量结果不能转换为形参类型/溢出）；不要改变已有 SEM026 的常量依赖闭包语义。
2. 从 Optional 参数 `TypeReference` 和 `ConstantValue` 建立明确转换矩阵：Variant、Boolean、Byte、Integer、Long、Single、Double、String；严格按 VBA 规则处理范围、舍入、Boolean 的 -1/0 和 String 转换。未实现的 Date/Currency/Decimal/LongLong 等先显式保留 unsupported。
3. 扩展运算精度与语义：当前 int64/float64 子集不得直接假设等同 VBA 的 Integer/Long/Single/Double/Decimal/Currency/Variant；补充 And/Or/Xor 的混合类型、Imp/Eqv、Is/Like 等边界前先查证 VBA 语义。
4. 将常量求值与目标类型验证接入 Project Semantic 分析，覆盖 Const 传递链、Enum、内置常量、参数类型范围和源 Span。
5. 完成后更新计划复选框并按实际 checkbox 重算进度；Windows Office 差分仍单独验收。

### 重要边界
- `EvaluateConstantExpression` 当前是独立受限子集 API，尚未被 Optional 参数诊断调用。
- 不支持 VBA 完整数值精度、Decimal/Currency/Date、所有类型后缀和完整 Variant coercion。
- Go 1.23 CI 通过只证明仓库内部测试通过，不代表 Microsoft Office VBA 差分通过。


## 2026-12-02 — Optional 默认值求值与目标类型转换（最新交接）

### 本轮已完成
- `internal/semantic/parameter_defaults.go`：Optional 默认值检查串联三个阶段。SEM026 负责符号/常量依赖闭包；SEM027 负责编译期求值失败；SEM028 负责结果到形参类型的转换失败或范围溢出。三类诊断均指向默认表达式 Span。
- `internal/semantic/constant_conversion.go`：新增 `ConvertConstantToParameterType(value, typeName, isVariant)`。当前受限支持 Variant、Boolean、Byte、Integer、Long、Single、Double、String。
- Byte 范围 0..255；Integer -32768..32767；Long -2147483648..2147483647。整数范围检查采用 `math.RoundToEven`。Single 检查 float32 最大值，Double 检查有限数值。String 支持基础标量和可解析数值字符串转换。
- Variant 接受当前值模型，包括 Null/Empty。当前非 Variant 的 Null/Empty 和不支持的目标类型拒绝并由 SEM028 报告。
- 新增测试覆盖边界、溢出、Boolean 数值、字符串转换、Variant Null、Date unsupported、除零 SEM027。
- 最终代码提交：`f61a3decd7b2873e8a5475e9420437dc0f8d9a07`；Go 1.23 CI Run `46791457487` Check formatting、`go test ./...`、`go vet ./...` 全部 success。

### 下一轮优先级
1. 继续收紧转换语义：VBA Integer/Long/Byte 对浮点数的最近偶数舍入、溢出行为必须用官方资料和 Office 差分验证；当前模型只用于静态预检，不应替代运行时 coercion。
2. 增加常量类型后缀、八进制/十六进制边界、Enum underlying Long 范围与隐式成员递增溢出测试。
3. 对 Optional 参数默认表达式增加跨 Project Const/Enum 引用验证，确认引用解析顺序与实际可见性。
4. 继续 Named Arguments + Optional + ByRef/Missing 混合调用链测试；再进入 ParamArray 和跨 Project 转发。
5. Windows Microsoft Office VBA 差分验证单独跟踪，Go CI 通过不等于 Office 兼容率。

### 当前限制
- SEM027/SEM028 的求值/转换是保守子集；Date、Currency、Decimal、LongLong、LongPtr、完整 Variant 子类型和区域设置敏感转换尚未支持。
- 不宣称已实现完整 VBA 常量表达式或类型转换兼容。


## 2026-12-02 — Enum 常量求值与 Long 范围检查（最新交接）

### 本轮完成
- 新增 `internal/semantic/enum_diagnostics.go`，导出 `DiagnoseEnumValues(*ast.EnumDeclaration, *Scope)`。每个成员必须能求值为整数常量，且落在 VBA Enum 的 Long 范围 -2147483648..2147483647；不满足输出 SEM029，定位具体 EnumMember。
- 在 `AnalyzeProjectSemantics` 模块声明分析阶段调用 Enum 校验，保证普通项目分析即可发现非法枚举值。
- 隐式 ordinal 通过现有 evaluator 从前序成员递增，显式值改变后续隐式成员的基准；覆盖 Long.Max 后的隐式溢出、Long.Min 边界、下界溢出、浮点/字符串值。
- 修复限定 Enum.Member 求值的循环检测：之前每次按 Enum AST 查找成员后创建临时 Symbol，导致 visiting map 无法识别同一成员的重复访问；现在 `findEnumMemberSymbol` 从 Scope 链查找与 AST 成员指针匹配的稳定 Symbol，覆盖限定 A→B→A 循环。
- 最终代码提交：`91e9dc1f432f0b40cf9b4b3ae42460b3910b928f`；Go 1.23 CI Run `46792709471` Check formatting、`go test ./...`、`go vet ./...` 全部 success。

### 下一轮优先级
1. 补跨 Project 导入的 Public Const / Enum 默认值求值矩阵，检查引用顺序、可见性、重名和模块限定访问边界；不能因为 scope 中能 Lookup 就忽略导出规则。
2. 验证 Enum 显式值对跨模块 Const、Enum.Member 的解析顺序及循环检测；补 Windows Office VBA 差分样例。
3. 推进 Named Arguments + Optional + ByRef + Missing 的完整调用链矩阵，覆盖参数重排、显式 Empty/Null 与 Missing 的区分、错误绑定不进入目标过程。
4. 继续完善常量转换的真实 VBA 类型语义；当前 SEM027/SEM028/SEM029 仍是有限静态子集。

### 限制
- 当前 Long 范围按 VBA Enum 的 32 位有符号值模型执行；Go CI 通过并不等于 Windows Office VBA 差分验证完成。
- 常量 evaluator 仍是 int64/float64 的受限模型，Date/Decimal/Currency/LongLong/LongPtr 等和完整 Variant coercion 未实现。


## 2026-12-02 — 跨 Project Const / Enum 默认值求值作用域（最新交接）

### 本轮完成

- `internal/semantic/scope.go`：`Symbol` 增加 `DeclarationScope *Scope`，为跨 Project 导入符号保留原始声明作用域。
- `internal/semantic/project_scopes.go`：模块级声明符号记录所属 ProjectIdentity 与声明模块作用域；Const、Enum、EnumMember 等常量求值相关符号均保留来源作用域。
- `internal/semantic/constant_eval.go`：求值导入的 ConstantSymbol / EnumMemberSymbol 时切回 DeclarationScope；公开常量可以引用其来源模块中的 Private Const，Enum 显式值与隐式 ordinal 也在来源作用域求值。
- `internal/semantic/parameter_defaults.go`：Optional 默认值的常量依赖闭包检查与求值使用同一来源作用域，避免合法的公共导出常量因消费项目看不到其私有依赖而被误判。
- 新增 `internal/semantic/project_constant_defaults_test.go`：验证 Public Const 依赖 Private Const、Public Enum.Member 依赖 Private Const；验证消费项目不能直接引用 Private Const；验证 Option Private Module 对 Public Const 和 Public Enum 的跨项目隐藏。

### 提交与 CI

- 主要实现提交：`939c1109e6c393a214157256e6496b5995356ccc`、`a2e44657d66b6ba23295cc6359a85a9877752119`、`d52becd6787d94038118b99eebce9d5d2a6106df`、`585be3f6fa07ef1c73622312aed2ff857761aca5`。
- 测试提交：`645041671d2eb326b75dbb48f8c5ef98ad8c8a08`；格式与 AST fixture 修正：`9b11fafb4ab4ba7c7e14f4d30e2983f183a93f8a`、`8cfa70d8cce374d3cafc5963b913626f7eebb088`、`22b7ef205d920af14892b194ab9fca991d208a4e`、`fc79636cebcba51457bb19aeef7d384a5944974b`。
- 最终 Go 1.23 CI Run `46793904371`：Check formatting、`go test ./...`、`go vet ./...` 全部通过。
- 文档提交：开发计划 `514f32d77f5e763dc3ba3637dee3d3eef71b2272`；状态 `f7a74e04d821e66ff2a631d3b545e188de7f5b09`；本交接记录提交待写入。
- 当前计划复选框统计：**319/489（65.2%）**；仅表示登记任务交付率，不代表 VBA/Office 兼容率。

### 下一步优先级

1. 为 Optional 默认表达式增加 `ProjectAlias.ModuleName.PublicConst` 及模块限定 Enum.Member 求值；必须走 ProjectReferenceResolver 的导出视图，拒绝 Private / Option Private Module，不能通过裸 AST 节点绕过可见性。
2. 对多引用项目中同名 Public Const / Enum 增加默认值求值歧义与引用优先级测试；区分 unqualified precedence 与显式 alias qualification。
3. 扩展跨 Project Const / Enum 循环引用、跨模块依赖、跨级引用路径的诊断与失败闭包。
4. 随后继续 Named Arguments + Optional + ByRef + Missing 的调用绑定矩阵；Windows Office VBA 差分测试仍独立跟踪。

### 兼容性边界

- 本轮只修复已导入 Public 符号的来源作用域；尚未支持限定别名形式的 Optional 默认值表达式。
- `ConstantValue` 仍为 int64/float64 的受限静态模型；Date、Currency、Decimal、LongLong、LongPtr、完整 Variant coercion 和 Office 编译错误行为未完成。
- Go 1.23 CI 通过不等于 Windows Microsoft Office VBA 差分验证通过。


## 2026-12-02 — P4-22 跨 Project 限定 Const / Enum 默认值解析（最新交接）

### 本轮交付
- 新增 `internal/semantic/qualified_constant_defaults.go`：从 MemberExpression 链提取显式路径，只接受三段式 `ProjectAlias.ModuleName.PublicConst` 和四段式 `ProjectAlias.ModuleName.PublicEnum.Member`。
- 限定名称通过 `ProjectReferenceResolver.ResolveQualified` 解析，不直接查消费项目的普通 Scope；因此导出规则仍由目标 ProjectExportView 控制。
- `DiagnoseOptionalParameterDefaults` 接收可选 resolver；常量闭包检查和受限常量求值均支持限定引用，并支持限定常量参与一元/二元表达式。
- `AnalyzeProjectSemantics` 已把当前项目的 resolver 接入 Optional 默认值诊断。
- 新增测试覆盖 Public Const、Enum 显式值、Enum 隐式 ordinal、来源模块 Private Const 依赖，以及 Private / Option Private Module 负向边界；追加两个引用项目中同名常量的别名隔离、错误模块和缺失成员拒绝。

### 提交与验证
- 实现提交：`2c4ee26b5feec6d6a475e07a23cb586d2e66816f`、`70d8dadce0e632742efca79a575726927e4317f0`、`aaa598d561fe713bc4f70b5917f263b4ef409ef6`、`c794ec8e3e5f4f150b5b3abc5757a434037a80a6`。
- 测试提交：`f9cc9c48795c92b523c0a0d5ac7133e4c3348117`、`7bf382d1a76b66d4400d279248b15c2a66251e15`、`7ad1b98b92e45642a3bfa631fdd16aaefa1c52f1`、`7b0a9a9c471847f8c96758a813f0ce898221fdf8`。
- 格式整理提交：`b3928b9913067ec8229421f54ba321f137ae41fa`、`210632837d07d7ed2bf8af3c46f969f1d52a9a3a`；文档提交：开发状态 `cb9fdb70ed4526aab173692443f4c85a2f2322e8`；开发计划 `4bbc4e0e7e7ab7d7a769627b7a7b4edb30f66eac`；会话交接 `7616485589f0092ec1a990de1d9dce7ce00cd52f`。
- 最新代码提交的 GitHub combined status 暂未返回检查项；当前会话环境没有仓库工作树，未执行本地 Go 命令。不得把 gofmt、`go test ./...`、`go vet ./...` 写成通过。

### 下一轮优先级
1. 先取得本轮 Go 1.23 CI 结果；若失败，依据日志修复并重新验收。
2. 增加多引用项目同名 Const / Enum 的限定别名隔离、未限定引用优先级和歧义测试。
3. 覆盖缺失模块/成员、非 Enum 四段式路径、Const/Enum 循环和跨模块依赖闭包。
4. 推进跨级 Project Reference 路径依赖；每一跳都必须切换到目标项目自己的 resolver 和 export view。
5. 随后推进 Named Arguments + Optional + ByRef + Missing 的真实源码调用矩阵；Windows Office VBA 差分测试继续单独记录。

### 兼容性边界
- 当前仅支持直接引用项目的三段/四段显式路径；不宣称支持任意深度 Project Reference。
- ConstantValue 仍为 int64/float64 为主的受限静态模型；Date、Currency、Decimal、LongLong、LongPtr 和完整 Variant coercion 尚未完成。
- CI 通过也不等于 Windows Microsoft Office VBA 差分验证通过。


## 2026-12-02 — P4-23 调用参数结构预检（最新交接）

### 本轮实现
- 在 `evaluateCallAt` 中，过程参数进入实参求值循环之前调用 `validateProcedureArgumentShape`。
- 新 helper 只检查 AST 结构，不执行表达式；复用现有过程声明约束和参数索引，阻断未知/重复命名参数、命名参数后位置参数、非法 Missing、缺失必需参数等错误路径。
- 新增测试确保即使第一个实参是会修改模块变量的函数调用，只要后续参数结构非法，该副作用也不会发生。
- 保留原有实际绑定逻辑负责求值、ByRef 左值解析、类型转换和调用帧创建，避免将本轮范围扩展到 VBA 全部参数转换规则。

### 提交
- `be1b9b0ae4c58176bd0b1880fbdb28e778bbbd76` — 调用入口预检接线。
- `dc8d3c877bbc51d6b6c1025f461edb427b76889e` — 新增结构预检 helper。
- `20e45f99d1d8cd31ae3bb234a2a6ae5bfa40c9a2` — 首版回归测试（测试夹具未满足 ParamArray/Optional 组合约束，CI 失败）。
- `8a4be66ca2c667ba3de0450ef95f8ec12f0aa3ef` — 修正测试夹具和测试命名。

### 验证状态
- Go 1.23 workflow run `46796816054` 对最终代码提交 `2c9841377fa8a60f8fd0e781e57d05124f7b05ec` 已完成，gofmt、`go test ./...`、`go vet ./...` 全部通过。前一轮失败来自测试夹具错误组合 Optional + ParamArray，已修正。
- 最终代码提交的 gofmt、`go test ./...`、`go vet ./...` 已通过。
- 不把尚未通过的任务计入已完成项；当前登记进度为 322/492（65.4%）。

### 下一步
1. 扩展参数绑定矩阵：显式 Missing 与 Empty/Null、ByRef 写回、ParamArray 0/1/N 和多层转发。
2. 推进跨 Project Optional 默认值的跨级依赖闭包和循环诊断。
3. 加入 Windows Office VBA 差分样例；Go CI 不替代 Office 兼容性验收。


### 补充发现 — Named ByRef 与 Optional 的组合回归待查
- 曾临时加入一条组合测试：具名 ByRef 参数写回，同时检查 Optional Variant 的 Missing / Empty / Null。
- 首版夹具把必需参数放在 Optional 之后，触发已有的“Optional 参数必须尾随”规则；修正参数顺序后，测试仍观察到调用后 caller 变量读值为 0。该组合未能通过，测试夹具已从主测试集撤回，避免把未解决问题混入已通过 CI 的验收集。
- 这不影响已通过的独立 ByRef 写回测试、Named Arguments 测试和 Missing/Empty/Null 测试，但说明三者组合路径仍有缺口或测试访问路径问题，下一轮应单独定位。不要把 Named + ByRef + Optional 的组合描述为已验收。
- 最后一次测试集恢复提交：`d3b1e0ea85bb29399d70650c4058ee53662ce6f5`；其测试文件内容恢复为此前通过 Go 1.23 CI 的版本，恢复提交本身的 run `46797532665` 也已通过 gofmt、`go test ./...`、`go vet ./...`。


## 2026-12-02 — P4-24 Named + ByRef + Optional 组合问题复核（最新交接）

### 结论修正
- 前一轮交接中“调用后 caller 变量读值为 0”的结论不准确。CI 日志显示 ctx.Resolve("counter") 已读到更新后的 Long 值（12、16、21、22、23）；测试失败实际来自直接对 VBA Long subtype 调用 Variant.Int64()，该访问器要求另一数值子类型，返回了 subtype mismatch。
- 已将断言修正为先 runtime.Convert(counter, runtime.LongKind)，再读取整数；因此这不是解释器 ByRef 写回缺陷，而是测试断言类型不匹配。
- 新增标准模块集成测试，覆盖 Named + ByRef + Optional 默认值、Optional Variant Missing/Empty/Null，以及调用方 ByRef 写回。
- 最终提交：da5118a8895f57285e0d7d4bdb7008743b434bef；Go 1.23 CI run 46798100484 已全部通过 gofmt、go test ./...、go vet ./...。
- 最新登记进度：324/494（65.6%）。

### 下一批开发顺序
1. ParamArray 0/1/N：验证空参数数组的边界表示、单元素与多元素索引、UBound/LBound 行为及类型转换。
2. ByRef 多层转发：A -> B -> C 保持同一 storage cell，异常退出和 Static/错误状态恢复不串扰。
3. 跨 Project Optional 默认值：来源项目自身引用的跨级依赖闭包、同名符号歧义与循环常量诊断。
4. Windows Office VBA 差分验证；不要把 Go 单测当作 Office 兼容性结论。


## 2026-12-02 — P4-25 ParamArray 0/1/N 与 ByRef 多层转发（最新交接）

### 本轮交付
- 在 standard_procedure_argument_integration_test.go 增加 ParamArray 基数测试：空调用时 IsArray(values) 为 True；单元素从 values(0) 读取；多元素 values(0..2) 按顺序求和。
- 增加标准模块过程 A → B → C 的 ByRef 转发：ForwardAgain -> Forward -> Increment，最终调用方 Long 变量从 30 更新为 31。
- 最终提交 cb39b5d3965de2935aa84d76e8f5f559e74fef57；Go 1.23 workflow run 46798428379 的 gofmt、go test ./...、go vet ./... 全部通过。
- 当前进度 326/496（65.7%）。

### 下一批
1. 验证零元素 ParamArray 的 LBound/UBound 语义，避免只用 IsArray 证明空参数仍为数组。
2. 覆盖 ParamArray 多层转发、参数元素类型与 ByVal Variant 数组隔离。
3. 为 ByRef 多层转发增加异常退出、错误处理器与 Static 状态恢复回归。
4. 跨 Project Optional 常量默认值继续做跨级依赖闭包、同名冲突和循环依赖诊断。


## 2026-12-02 — P4-26 LBound / UBound 与空 ParamArray（最新交接）

### 本轮实现
- 新增 LBound / UBound 内置函数，接受 1 或 2 个位置参数；第二参数指定 1-based 维度，省略时取第一维。
- 使用 runtime Variant 的 ArrayBounds 读取真实上下界；拒绝未分配数组、非数组、非法维度和超出 Long 返回范围的边界值。
- 标准模块 ParamArray 集成测试覆盖 0/1/N 元素：空数组当前返回 LBound=0、UBound=-1；单元素为 0..0；三元素为 0..2。
- 多维测试覆盖负下界及第二维边界；错误矩阵覆盖未分配数组、非数组和维度 0 / 超维数。

### 提交与验证
- 内置函数实现：`1d5c63abb8c0fb0c51b593b7004b8fee08c54cdb`。
- 集成测试：`e0295c03b7131d1a131eb25f971f8e95d2bf8576`。
- 格式整理：`7945e8b28971a723cbf5a00ecbf828aa920bf40d`。
- Go 1.23 workflow run 46800641957 已通过 gofmt、`go test ./...`、`go vet ./...`。

### 下一步
1. 先取得最新 main 提交的 Go 1.23 workflow 结果；如未触发，检查 Actions 触发配置和运行权限。
2. 若 CI 通过，推进 ParamArray 多层转发、元素类型转换与 Variant 数组隔离测试。
3. 为 ByRef 多层转发覆盖错误处理器 / 异常退出后的执行帧与 Static 状态恢复。
4. 继续跨 Project 常量依赖闭包、循环和歧义诊断；Office 差分单独跟踪。

### 兼容性边界
- 当前 LBound / UBound 只对 runtime 数组上下界提供基础语义；Option Base、动态数组未分配状态和多维数组错误行为需要持续扩展。
- 空 ParamArray 的 -1 上界尚未通过 Windows Microsoft Office VBA 实测确认。


## 2026-12-02 — P4-27 ParamArray 转发与 Option Base 隔离（最新交接）

### 本轮实现
- 移除 `builtin_functions.go` 中重复注册的 LBound / UBound 实现。实际调用先由 `evaluateArrayBuiltin` 接管，重复注册并不能改善执行路径，反而保留两套错误语义。
- 新增 `Option Base 1` 测试，确认 ParamArray 不受模块默认数组下界影响，仍从 0 开始；空 ParamArray 当前约定边界为 0..-1。
- 新增多层 ParamArray 转发测试：外层 ParamArray 读取 0、1、2 号元素后逐项转发给内层 ParamArray，内层以 LBound/UBound 计算数量。

### 提交与验证
- 清理重复 intrinsic 注册：`71cedb5375ca6c309aec49fa4d497ed40dab55d0`。
- 新增转发和 Option Base 测试：`c4aa238179d247cbc21e1f862b8568d9fe7af54b`。
- gofmt 空行修正：`b95f9274f360afbf6da8553c037fba82cc4b3112`。
- 之前的 LBound / UBound 基础实现 CI：run `46800641957` 全部通过。
- 本轮最新 CI：run `46801312925`，当前待验收。首次 run 因新增测试文件多一行空行在 gofmt 阶段失败，已修复并重跑。

### 下一步
1. 验收 run 46801312925；若测试失败，先按实际日志修复，不跳过 gofmt。
2. 补充 ByRef 多层调用中途出错、Resume Next 和 Err 状态恢复的组合测试。
3. 继续跨 Project 常量默认值依赖闭包、循环和歧义诊断。
4. ParamArray 数组本身作为单一实参传递的规则，安排 Office VBA 差分测试后再实现，避免按猜测固化语义。

### 架构约束
- GoVBA 仍只负责 VBA 语言和运行时；Office 对象模型后续通过适配层连接用户已有 Go Office 内核，不在本阶段重造 Office 内核。


## 2026-12-02 — ByRef 异常退出调查

- ParamArray 转发与 Option Base 1 扩展的 Go 1.23 CI run 46801312925 全部通过。
- ByRef 写入后 Err.Raise 的探索性测试曾观察到调用方读取值为 0（预期 31）；该测试夹具尚未排除模块环境和变量解析因素，已撤下，未据此修改生产实现。
- 撤下后的 Go 1.23 CI run 46802151467：gofmt、go test ./...、go vet ./... 全部通过。
- 下一步先建立不经过模块切换的最小调用夹具，比较 ctx.Variables、rootVariables 与 findVisibleVariable 返回的 storage cell 身份，再叠加错误处理状态验证。


## 2026-12-02 — P4-29 跨 Project 常量依赖闭包（最新交接）

### 本轮实现
- Optional 默认值遇到 Middle.Module.PublicConst 或 Middle.Module.PublicEnum.Member 时，先从当前 resolver 找到 Middle 项目，再构建 Middle 自己的 resolver；Middle 的常量表达式因此能够解析 Base.Module.PublicConst，不会错误使用 Consumer 的 alias 命名空间。
- Const / Enum 成员递归校验与求值均继续使用来源项目的 resolver；求值访问集在递归表达式间共享。
- 测试构造 Consumer 引用 Middle、Middle 引用 Base，验证 Public Const 值 22、显式 Enum 成员值 23、后续隐式成员值 24。

### 提交
- 主要实现：e685acdd3ce219a48c5baa54f0f525a8036b549e、3dee48c10f492546b25af0baf3697d79c6457505、dd0842c08cbaef2e9c07e8d9913d9ac7ea8bc6ef、74c1da387b11a4d74ae4ad117f91bf9cfe7df311。
- 测试：eb94170918740d1dc36f6e29ad678c2f47403ba5。
- 格式整理：70c253d9ea74cb59d50c8bf56a4d7094d7ca93f4、b05208255f054246f8c76913b6f9b2062e6663d9、7422e2b06ed7609d45d66b42e00d9204614eb753。

### 验证状态与下一步
- 当前尚无可确认的 Go 1.23 CI 结果；不要将本轮标记为通过。
- 先获取 Actions 运行结果，按真实 gofmt / test / vet 日志修复。
- 通过后继续补充跨 Project Const/Enum 循环、同名 alias 隔离和多引用歧义矩阵；另行推进 ByRef 异常退出 storage cell 诊断。
- GoVBA 仅实现 VBA 语言和运行时；Office 对象模型仍应通过后续适配层连接用户已有 Go Office 内核。


## 2026-12-02 — P4-29 验收结果与下一步

### 已完成并通过 CI
- Consumer → Middle → Base 的多级 Project Reference 常量依赖解析；Const、Enum 显式成员及后续隐式 ordinal 均有集成覆盖。
- Resolver 图共享嵌套 Resolver 和 ProjectExportView 缓存，使每个项目的导出 Symbol 在同一引用图内保持稳定身份。仅缓存 Resolver 对象是不够的：若各 Resolver 各自重建引用导出视图，回边仍会得到不同 Symbol 指针，无法可靠检测循环。
- ProjectA → ProjectB → ProjectA 跨项目 Const 循环被拒绝；新增递归求值器 LiteralExpression 分支，恢复现有字面量与常量表达式行为。
- Go 1.23 CI run `46804771185` 通过 gofmt、`go test ./...`、`go vet ./...`。

### 重要提交
- `ccfbdb9`：嵌套 Resolver 缓存初版。
- `5ec98a4`：跨级引用符号身份保持。
- `70eca76` / `0a16b72`：循环依赖测试与格式修正。
- `7817aba`：跨项目常量符号递归求值实现。
- `e976a9c`：引用图共享 ProjectExportView 快照（循环检测的关键修复）。
- `1b1123c`：递归求值 LiteralExpression 支持。

### 下一步
- 多个 Project Reference 同名符号：验证声明顺序优先级、同一项目内歧义及诊断信息。
- 跨 Project Enum 成员循环和跨 Const/Enum 混合循环矩阵。
- ParamArray 数组变量作为单一实参的语义。
- 继续独立调查 ByRef 异常退出写回；不将正常路径结果外推到异常路径。
- Office VBA 实机差分仍未执行；Go 单测不等于深度兼容验收。


## 2026-12-02 — P4-30 Project Reference 歧义与 Const/Enum 混合循环（最新交接）

### 本轮代码
- `3251961`：补充最高优先级引用项目内部导出歧义时禁止向后回退的回归测试。
- `97668d1`：补充跨项目 Const → Enum.Member → Const 混合循环测试，期望 SEM026。
- 现有 resolver 已按 References 声明顺序查找；同一项目多个模块导出同名符号时返回 ErrAmbiguousReferencedName。新增测试锁定“高优先级歧义不得被低优先级唯一结果掩盖”的行为。
- 混合循环测试复用 P4-29 的共享 Resolver / ExportView 图缓存与统一 visiting 集；需由 CI 验证测试夹具和语义路径。

### 当前验证
- 两个测试提交已进入 main，尚无可确认的 Go 1.23 CI 结果；本地未运行 Go 命令。
- 当前计划进度 341/525（65.0%），P4-30 三项仍未勾选。
- P4-29 原有跨级 Const 依赖闭包及 Const 循环仍以 Go 1.23 run `46804771185` 为已通过基线。

### 下一步
1. 获取 P4-30 最终提交的 gofmt、`go test ./...`、`go vet ./...` 结果；失败则按日志修复。
2. 若通过，勾选 P4-30 并重新计算计划进度。
3. 继续 ParamArray 数组变量作为单一实参的规则；遵循 `DEVELOPMENT_RULES.md`，不把 VB.NET 语义套用到 VBA，需先有 Office VBA 差分证据。
4. 独立建立 ByRef 异常退出的最小 storage-cell 测试，不将正常返回路径结论外推到 Err.Raise 路径。


## 2026-12-02 — P4-30 Project Reference 顺序矩阵补充（最新交接）

- 最新提交 `4d37de9` 增加两个测试：首个引用项目唯一匹配应压过后续项目歧义；首个引用项目没有匹配时才向后查找。
- 连同 `3251961` 的首个项目歧义不得回退测试，现覆盖三种顺序语义：unique-stop、ambiguous-stop、no-match-continue。
- `97668d1` 的 Const → Enum.Member → Const 跨项目混合循环仍待 CI 验收。
- P4-30 验收项已扩为五项；全部未勾选，等待 Go 1.23 CI 的 gofmt、go test ./...、go vet ./...。
- 当前计划统计 341/527（64.7%），仅为 checkbox 完成率。
- 后续仍应继续 ParamArray 数组实参语义和 ByRef 异常退出调查；不要在没有 Office VBA 差分证据时推断数组实参展开行为。

## 2026-12-02 — P4-31 多级类型路径缓存一致性（最新交接）

### 本轮代码
- `2f1f66b`：`ResolveQualifiedTypePath` 在进入下一层引用项目时，改为调用 `current.ReferencedResolver(alias)`。此前每一跳独立调用 `BuildProjectReferenceResolver`，会绕开引用图共享缓存。
- `44433f6`：新增 `TestQualifiedTypePathReusesGraphScopedResolversAndExports`，覆盖 First → Second → Third，检查重复获取 Second Resolver 的指针一致性，以及类型 Symbol 与 Second 导出视图的指针一致性。
- 测试使用 Public UDT 声明，避免把 Procedure 错当作可解析类型。

### 验证状态
- 最新代码提交：`44433f6778879a4fb1039f13e14c4dfb2eece29e`。
- 目前 GitHub combined status 与 workflow-run 查询均未返回可用检查记录；不能据此判断测试通过。本轮未在本地工作树运行 Go 命令。
- P4-30 的五项测试与 P4-31 的三项验收均待 Go 1.23 CI 验收。计划登记暂为 341/530（64.3%），仅代表 checkbox 完成率。

### 下一步
1. 检查最新代码提交是否触发 Go 1.23 CI；若 workflow 未出现，检查仓库 Actions 配置与触发方式，避免把空状态当成通过。
2. 若测试失败，按日志修复类型路径缓存或测试夹具，再更新计划勾选和统计。
3. 继续 ByRef 异常退出的最小 storage-cell 诊断；先隔离普通调用，再叠加 Err.Raise / Resume Next。
4. ParamArray 数组变量作为单一实参的规则仍需 Windows Office VBA 差分证据，不能按 VB.NET 规则猜测。
5. GoVBA 仍只实现 VBA 语言和运行时；Office 对象模型后续通过 Adapter 接入用户已有 Go Office 内核。

## 2026-12-02 — P4-31 类型路径循环身份回归（CI 待验收）

- 新增 `TestResolveQualifiedTypePathRejectsRepeatedProjectIdentity`：构造 First → Second → First 引用环，并尝试解析 Second → First → Second 类型路径。
- 断言路径解析必须通过 ProjectIdentity 访问集识别重复项目，返回可由 `errors.Is(err, ErrCyclicProjectReference)` 判断的循环错误；不得继续到最终模块/类型查找。
- 测试提交：`741e6e982b34978cdd7ca15415ee3505cbdcc730`。
- 验证状态：提交已推送 main；当前 combined status 未返回检查项，且本轮没有可读取的 Actions run 结果。不得标记 gofmt、`go test ./...` 或 `go vet ./...` 通过。
- 计划统计不变：P4-30 / P4-31 尚待 CI 验收；本测试是 P4-31 循环路径的补充回归，不提前勾选任务。

### P4-31 补充 — 同一目标项目的多 Alias 循环识别

- 新增 `TestResolveQualifiedTypePathDetectsSameProjectThroughDifferentAliases`：同一个 Library 同时通过 Primary / SameLibrary 两个别名被引用，路径解析尝试沿两个别名连续进入同一项目。
- 断言循环检测依据 ProjectIdentity，而不是 alias 字符串；两个别名指向同一项目时必须拒绝重复进入。
- 测试提交：`a75175c305c53810747e5bf6f0f6a02bac424819`。
- 仍待 Go 1.23 Actions 的格式、全量测试与 vet 结果；未取得结果前不勾选 P4-31。


### P4-32 — Host/Project Public Procedure 参数绑定扩展（2026-12-02）

- 扩展 `ProjectProcedureArgument`，新增可选 `Name` 字段；外部宿主调用和跨项目调用现在可以按 VBA 参数名绑定，参数名比较不区分大小写。
- `InvokePublicProcedure` 不再要求传入参数数量必须与形参数量完全相同；允许省略尾部或中间 Optional 参数，按声明默认值计算 typed Optional，未提供默认值的 Optional Variant 绑定为 Missing。
- 绑定阶段先解析完整参数形状，再读取 ByRef 引用和计算默认值；拒绝未知名称、重复绑定、位置参数跟在命名参数后、缺失必需参数及非法 Missing。
- 新增测试覆盖命名参数乱序、typed Optional 默认值、Optional Variant Missing，以及参数形状错误。
- 实现提交：`a45e36fcc1f5806d076695096bae2a2cbe0cb550`；测试提交：`f9e612032e661a7640f40787a69699716803bb0d`。
- CI 首次运行被仓库中两份既有语义测试文件的多余空行格式问题阻断（尚未进入 Go test）；已分别提交格式修复 `355916c5242fc8db9415e421f6976b3127c51a19`、`fb9fc06d2816b3c1d7e0da1b321552c8d1d70bbc`。修复后的 Go 1.23 workflow 正在运行，测试与 vet 结果待确认。
- 兼容边界：本轮没有改变 VBA 源码层调用绑定规则；扩展的是公开 Go 宿主调用 API。ParamArray 的逐项展开、跨项目 ByRef 的复杂 lvalue 仍由现有调用桥接路径负责，后续继续补齐和验证。


### P4-32 验收修复与 CI 结果（2026-12-02）

- CI run `46833528138` 首先暴露两个编译错误：`project_execution.go` 漏导入 `strings`，以及参数循环存在未使用索引；提交 `19e5fb148b94746fdab4c11c2cde979f0d66b06f` 修复。
- 同一轮 CI 还证实 P4-31 多 Alias 测试夹具不成立：`SameLibrary` 只存在于 Consumer，而路径已进入 Library，故返回“alias not loaded”而非循环错误。测试改为 Consumer → Library → Consumer → Library，并在第二次进入 Library 时用另一 Alias 命中相同 ProjectIdentity；提交 `02e4a899a3b56d2d080c07a8c58c5f7538417549`。
- **最终验收：** Go 1.23 Actions run `46833911503` 已通过格式检查、`go test ./...` 和 `go vet ./...`。
- 这次 CI 纠错非常重要：此前 `19e5fb1` 的 CI 虽然 interpreter 包测试通过，但 semantic 的多 Alias 测试仍失败；只有最终提交 `02e4a89` 的完整流水线通过，才算本轮验收完成。
- 下一步优先：完善 `InvokePublicProcedure` 的 ParamArray 约束与 ByRef 参数回写测试；随后建立过程异常退出（`Err.Raise` / `Resume Next`）时调用帧和 storage-cell 状态的测试矩阵。Office VBA 差分未完成前，不推断 ParamArray 数组变量的展开规则。


### P4-32 补充 — Public Host Bridge ParamArray（2026-12-02）

- `InvokePublicProcedure` 现在识别最后一个 `ParamArray As Variant` 形参，并把剩余位置实参打包为 `runtime.Array`。固定参数仍按位置绑定，命名参数仍可用于固定参数，但 ParamArray 自身不可命名。
- 空 ParamArray 产生 0-based 空数组（`LBound=0`、`UBound=-1`）；一个或多个实参按顺序写入 Variant 数组。ByVal 引用实参读取当前值并复制，不建立 ByRef 链。
- 增加测试覆盖空/单元素/多元素 ParamArray，以及命名 ParamArray 和无 ParamArray 超额实参拒绝。
- 实现提交：`6a00d723c248ff210e88c3a9435eaf9c57b268b0`；测试提交：`4ea92d7d16f9c4b5b34dc11bdb163f586503b177`；格式提交：`7c961499339f764e6e544ebf1de2538c0977470c`。
- **验收：** Go 1.23 Actions run `46834282527` 通过 gofmt、`go test ./...`、`go vet ./...`。随后仅空行格式修复提交 `ce8a2b0370c3403ed878e55a51b4a636ac2d255e`，其 workflow 仍待最终状态。
- 下一步进入跨 Project ByRef 的调用帧和异常退出写回验证；ParamArray 对象/数组元素与 Office VBA 实机差分仍未完成。

## 2026-12-02 — 下一轮交接：跨项目调用帧错误退出

### 本轮新增
- `TestInvokeReferencedPublicProcedureRestoresFramesAfterRuntimeError` 覆盖跨项目 ByRef 在目标过程抛出 VBA 运行时错误前的写入可见性，以及 caller/target 两个 EvaluationContext 的调用帧状态恢复。
- 错误退出语义：已经发生的 ByRef 写入不会因后续运行时错误自动回滚；调用深度、错误帧、模块指针、执行环境必须恢复。
- CI Run `46835951476`（Go 1.23）gofmt、`go test ./...`、`go vet ./...` 全通过。测试提交 `9655dca71d65e6de38fe9a2cd1141ac0c523fab5`，格式修正 `363176083c81265f6ac279bcbac0564254ffe8fc`。

### 下一步
1. 将相同错误退出恢复矩阵扩展到源码级 `ProjectAlias.Module.Procedure` 调用，而不仅是 Host API。
2. 覆盖 A→B→A 嵌套回调：共享 coordinator 的调用深度/错误帧顺序、各上下文 `currentModule` 与 `Variables` 恢复。
3. 覆盖 `On Error Resume Next` / `Err.Raise` 跨项目边界，明确错误处理器归属调用方还是被调用方，避免错误状态串线。
4. 增加 ByRef UDT/数组参数在运行时错误前后写回的回归，尤其验证类型 identity 与数组 bounds 不被错误路径破坏。

## 2026-12-02 — 源码级跨项目错误恢复交接

### 本轮新增
- `TestSourceLevelCrossProjectByRefRestoresFramesAfterRuntimeError`：从 VBA 源码调用 `Lib.Api.MutateThenRaise(value)`，验证 ByRef 修改和目标模块副作用在 `Err.Raise` 后保留，同时两个独立 EvaluationContext 的执行帧状态正确恢复。
- CI Run `46836661459`（Go 1.23）gofmt、`go test ./...`、`go vet ./...` 全通过。测试提交 `3bb25137ad275d220b614815a72013d24895c00d`，格式规范提交 `4db9ee3db90672f98ec0d1704709a333e82cb4bd`。

### 下一步
1. 增加 A → B → A 跨项目嵌套回调，检查共享 coordinator 的错误帧顺序和两个上下文的模块/环境恢复。
2. 覆盖跨项目 `On Error Resume Next`，验证错误处理器作用域与 `Err` 状态不会错误泄漏到另一项目。
3. 增加跨项目 ByRef UDT、数组在错误退出时的写回回归。

## 2026-12-02 — A→B→A 跨项目 ByRef 回调异常退出回归

- 新增 `TestSourceLevelAtoBtoAByRefCallbackRestoresFramesAfterRuntimeError`，使用真实 VBA 源码建立 Project A → Project B → Project A 的嵌套回调链。
- A 的调用方模块变量通过 B 的公开过程 ByRef 传入，再由 B 回调 A 的公开过程；A 的回调先修改该变量，再触发 `Err.Raise 5`。
- 验证错误向最外层传播时，ByRef 已完成的写入仍保留（10→15），B 项目已执行的模块副作用保留，同时 A/B 两侧的过程深度、调用栈、执行深度、当前模块和根变量环境全部恢复，项目共享 coordinator 深度归零。
- 实现提交：`107895aac67eead5739ae05f82b0bf51ca674b60`。
- GitHub Actions Run `46837293925` 在提交时已创建，尚待完成；只有 gofmt、`go test ./...`、`go vet ./...` 全部通过后才验收。
- 兼容性边界：这是解释器内部跨项目调用/回调的运行时回归测试，不等同于 Office VBA/COM 的完整错误处理兼容。

## 2026-12-02 — 跨项目 ByRef 数组异常写回回归

- 新增 `TestSourceLevelCrossProjectByRefArrayWritesSurviveRuntimeError`，覆盖非零下界 Long 数组跨项目 ByRef 调用；目标过程在 `Err.Raise 5` 前修改两个不同下标并写入模块状态。
- 验证错误传播不会回滚已经发生的数组元素写入或模块副作用，且 caller/target 的执行帧、当前模块、根变量环境与共享 coordinator 深度恢复。
- CI Run `46837976226`（Go 1.23）gofmt、`go test ./...`、`go vet ./...` 全通过。实现提交 `5ac96534e5fbb1975e2476ad6f5430057e6e8f2f`。

### 下一步
1. 扩展跨项目 ByRef UDT/嵌套数组字段的异常退出写回矩阵，覆盖引用左值与类型 identity。
2. 深入验证 `Err` 状态按 EvaluationContext 隔离：调用方捕获被调用方错误后，双方 `Err.Number` / `Description` 的归属与保留规则。
3. 对照 Office VBA 语义明确调用边界的错误状态更新时机；不以当前实现行为替代兼容性证据。

## 2026-12-02 — Err 状态与嵌套 UDT 异常路径交接

- `TestCrossProjectRuntimeErrorIsRecordedInBothProjectErrStates` 验证跨项目 `Err.Raise` 的 Number/Description 在目标项目与捕获错误的调用项目中分别保留；调用方 `On Error Resume Next` 可以读取错误号与描述。测试语法修正后 CI Run `46838945980` 全通过。
- `TestSourceLevelCrossProjectByRefNestedUDTWritesSurviveRuntimeError` 覆盖跨项目嵌套 UDT 字段 ByRef：目标过程修改 UDT 标量字段及其 Long 数组字段后 `Err.Raise`，调用方仍观察到两项修改，UDT 类型 identity 不变，执行上下文完整恢复。
- UDT 测试提交 `fcb06f6bb2da3aa90152b220273fa631d62f7d80`；CI Run `46839077497` 的 gofmt、`go test ./...`、`go vet ./...` 全通过。

### 下一步
1. 扩展到三层嵌套 UDT/数组元素左值的异常退出写回，确保多层引用代理不会在错误路径丢失更新。
2. 检查 `Err.Clear`、过程边界和嵌套项目回调时错误状态的更新/清理时机，明确与 VBA 语义的差异及尚未验证的部分。
3. 继续补齐错误处理器的 `On Error GoTo`、`Resume` / `Resume Next` 跨过程边界测试，避免把 `On Error Resume Next` 的覆盖误当作全部错误处理兼容。

## 2026-12-02 — Err.Clear 跨项目状态隔离

- `TestCrossProjectRuntimeErrorIsRecordedInBothProjectErrStates` 现在还验证调用项目执行 `Err.Clear` 只清空自身的 Err 状态；目标项目的错误号和描述保持不变。
- 这补充确认 Err 状态是每个 EvaluationContext 独立持有，而不是跨项目共享同一个 errState。
- CI Run `46839418513`（Go 1.23）gofmt、`go test ./...`、`go vet ./...` 全通过；修正提交 `8de256d8106776202c177789efdbc619210b4308`。

### 下一步
1. 对 `On Error GoTo`、`Resume`、`Resume Next` 做跨项目调用边界矩阵，覆盖调用方处理器、被调用方处理器和处理器活动状态恢复。
2. 验证 A→B→A 回调中 Err 状态的双向更新和 `Err.Clear` 隔离。
3. 继续扩展三层嵌套 UDT 数组元素 ByRef 异常写回，并保持类型 identity/bounds。

## 2026-12-02 — 跨项目 On Error GoTo 处理器回归

- 新增 `TestCrossProjectUnhandledErrorEntersCallerGoToHandlerAndResumesNext`，覆盖目标项目未处理的 `Err.Raise` 传播到调用方 `On Error GoTo` 标签处理器，读取 Err.Number 后执行 `Resume Next`。
- 验证 Resume Next 从失败调用的下一条语句继续；处理器活动标记和标签清理；调用方错误处理配置未泄漏到被调用项目；两项目执行帧与 coordinator 深度恢复。
- CI Run `46839813950`（Go 1.23）gofmt、`go test ./...`、`go vet ./...` 全通过。最终测试提交 `6202579b08f356dda24c1f0da25e26ab3595b7cd`。

### 下一步
1. 在 A→B→A 回调链中覆盖调用方 `On Error GoTo` 与回调方本地处理器组合，验证 handlerActive/errorLabel 的嵌套保存和恢复。
2. 增加跨项目 `Resume`（重试失败语句）和 `Resume <label>` 测试，确认错误恢复点与 call-site 的对应关系。
3. 继续扩展三层嵌套 UDT 数组元素 ByRef 异常写回。

## 2026-12-02 — 跨项目嵌套错误处理与 Resume 恢复点

### 本轮交付
- A→B→A 回调链中增加三层本地错误处理器组合测试，验证各处理器独立处理各自错误，且 handlerActive、resumeNext、errorLabel 不跨项目泄漏。
- 增加跨项目 `Resume` 重试测试：失败调用第一次抛错，调用方处理后重试同一调用点，目标过程第二次成功。
- 增加跨项目 `Resume <label>` 测试：错误传播到调用方后按调用方标签恢复，标签前语句跳过、标签后语句执行。
- 最终提交 `796b44ba2f7c5afaabf25302214d6b49330fea8e`；GitHub Actions Run `46841053902`（Go 1.23）gofmt、`go test ./...`、`go vet ./...` 全通过。此前测试提交 `94220dce623e0680c14dfc2b5f0d5e50d7917321` 的首次 CI 仅因 gofmt 失败，已修正并以最终 Run 验收。

### 下一轮执行
1. 深入检查嵌套错误处理器状态快照：当 A 的回调处理器内再次调用 B，且 B 发生错误时，验证 A 当前活动处理器不会被错误清理或错误重入。
2. 增加跨项目 `Resume Next` 与 `Resume <label>` 的 ByRef/UDT/数组副作用组合，明确错误恢复不会回滚已发生的写入。
3. 检查 `Err.Source`、`Err.Description`、`Err.Number` 在 A→B→A 多次捕获/重抛时的归属，特别是 `Err.Raise` 显式 Source 与运行时映射错误。
4. 继续推进三层嵌套 UDT 数组元素 ByRef 异常路径和边界矩阵。

### 兼容性边界
本轮验证的是 GoVBA 当前跨项目执行上下文中的错误处理恢复行为；尚未与 Windows Office VBA 实机完成差分验证，不能据此宣称完整兼容。
 
## 2026-12-02 — A→B→A 活动错误处理器跨项目嵌套回归（CI 待验收）

- 新增 `TestAtoBtoAHandlerRemainsActiveAcrossNestedProjectHandler`：A 的回调过程先因 B.Fail 进入本地 On Error GoTo 处理器；该处理器内部再次调用 B.FailHandled，后者触发并自行处理另一个错误后正常返回。
- 回归验证 A 的活动处理器在嵌套进入 B、执行 B 的本地错误处理器并返回后仍可继续执行；随后 A 的 Resume Next 从最初失败的跨项目调用之后继续。
- 断言覆盖处理器进入次数、嵌套处理器处理次数、恢复位置、两个 EvaluationContext 的 handlerActive/resumeNext/errorLabel、模块环境、调用栈/执行深度及共享 coordinator 深度。
- 测试提交：`5bd689ae21b3546e8fc67217bd1caa21b0496d81`；调用语句修正：`408d310409ad79146ab03c84e0401d30f1d204ee`。
- Go 1.23 Actions Runs `46841911541` 与 `46841939647` 已触发，当前仍在运行；不得提前认定 gofmt、`go test ./...`、`go vet ./...` 通过。
- 下一步：等待最终提交对应 CI；若失败，先按日志修正测试夹具或运行时状态恢复，再扩展跨项目 Resume Next / Resume label 与 ByRef UDT/数组副作用组合。随后检查 Err.Source / Description / Number 在多次捕获和重抛时的来源归属。
- 兼容性边界：本项只验证 GoVBA 自身跨项目执行器的嵌套错误处理状态隔离，不构成 Windows Office VBA 差分验收。
 
### P6 补充验收记录 — 格式修复

- 初始提交 `5bd689a` / `408d310` 对应的 CI Run `46841911541`、`46841939647` 均在 Check formatting 阶段失败，原因仅为新增测试文件多余空行及结构体字段未按 gofmt 对齐；Go test 与 vet 因格式步骤失败而跳过。
- 已通过提交 `37559dedb641dbd95524ac09a746421b89f7fbdf` 修复格式。
- 修复提交对应 Run `46842092529` 已触发；截至本记录更新时仍在执行 Go 1.23 workflow，尚无最终 test/vet 结果。后续必须以该 Run 的最终状态验收，不得以格式修复推断测试通过。


## 2026-12-02 — Err Long 边界检查与上一轮 CI 验收

- 上一轮 A→B→A 嵌套错误处理器回归最终已通过：格式修复后的提交 `37559dedb641dbd95524ac09a746421b89f7fbdf` 及其后续交接文档提交 `50543517cb05044e87ccf7b209fa62257e8b9c0b`、`186a5129bcc96a84b1046cce3f8cf15de991ba3f` 对应 Actions Runs `46842196333`、`46842184196` 均成功。此前格式失败的测试提交未执行 go test/vet。
- 本轮发现 `Err.Number`、`Err.HelpContext` 与 `Err.Raise` 参数直接转换为 `int32` 会在超出 VBA Long 范围时回绕，新增 `checkedErrLong` 在窄化前拒绝越界，并保证 `Err.Raise` 参数校验失败时不修改既有 Err 状态。
- 新增边界测试覆盖正/负 Number 溢出、HelpContext 溢出，以及 `Err.Raise` Number/HelpContext 溢出。
- 提交：实现 `daa0b0824f03aad7449ea629020e6835bedd60ac`；HelpContext 保留 int64 后再校验 `0415972c49428c2053e68ca11638f0ce235918de`；测试 `69db820631ee4aff13ccab63ff52d513938dfea8`；格式修复 `4f1a347830fee28e54e31324f23bf58f2a62a8eb`；再次去除 gofmt 检出的多余空行 `1684e069a0a40e2890dbee915bbfd8e7732e6a98`。
- CI：实现 Run `46842490552` 成功；HelpContext 修正 Run `46842508532` 成功；测试 Run `46842548837` 因新增测试文件多余空行失败，日志已确认只在 Check formatting 阶段失败，go test/vet 被跳过；修复提交 Run `46842591012` 触发时仍在运行。后续必须检查最终 Run 的完整结果。
- 下一步：先验收 `1684e069...` 及文档提交对应 CI；若 go test 暴露问题立即修复。之后扩展 Err 元数据的 HostError 边界校验和跨项目 Err.Source 多次捕获/重抛测试，再推进错误编号映射目录；不得宣称已完成 Office VBA 实机兼容。


### Err 元数据边界补充（2026-12-02）

- 扩展 `recordRuntimeError`：HostError/RuntimeError 元数据进入 `Err` 对象时统一校验 VBA Long 范围；Number 超范围映射为 Overflow（6），HelpContext 超范围归零，不再发生 int32 回绕，同时保留 Source/HelpFile。
- 新增 HostError 超范围回归 `TestErrStateDoesNotWrapOutOfRangeHostMetadata`。测试值必须使用 `runtime.LongLong`，不能将超范围常量直接传给 `runtime.Long(int32)`。
- `6fbefbf260525c7d468eb6878f8d71e14bbcde7d` 对应 Run `46842818941` 已通过 gofmt、`go test ./...`、`go vet ./...`。
- HostError 实现提交 `952d8d559b66e88cb9a1939c0518dc5e0eef5ca3` 的首次 CI 因 import 删除尚未提交而失败；后续 `f8127040ae1a7992e64d5175a69ee5d9c5c132d7` 已通过格式检查。测试及格式修复提交 `fb81e28b6acd86b81dcef091ee5a88d9950d1429` 对应 Run `46843039842` 当时已进入 go test 阶段，最终结果待查；本次文档提交也会触发新的 CI。
- 下一步必须先验收 `fb81e28...` 与最新文档提交的 workflow；若 HostError 元数据测试失败，按实际测试输出修复。之后推进跨项目 `Err.Source` 在多次捕获/重抛时的归属与错误映射目录，不扩大 Office 兼容性声明。


### HostError 优先级与元数据保留（2026-12-02）

- `MapExecutionError` 现在先尊重显式 `RuntimeError` 和 `HostError.Number != 0`；只有未指定 HostError Number 时，才将 `ErrProcedureDepth` / `ErrUnknownProcedure` 分类为 28 / 35。
- 解释器专用分类通过 `runtime.MapError` 结果修改 Number，保留 HostError 的 Source/Description/HelpFile/HelpContext/Cause；不再重新包一层丢失元数据。
- 新增三个测试：显式 HostError Number 优先；零编号 HostError + ErrUnknownProcedure 分类为 35 同时保留宿主元数据；RuntimeError 的显式编号不被底层 Cause 覆盖。
- 相关提交：`87fa7c08c0f060badd2ca21453edc2261fd89a73`、`a73a0e3fc93d88f9c45857735410da0c92986312`、`4c3aa055c72b9e6e220c9b44c66063ea53b39186`、`81168f6be04ceae6a3bc685450357f9887be8d22`。
- 注意：前三个 workflow run 快速失败且 GitHub job API 没有提供 steps/logs。已对 Run `46843907401` 触发 failed-job retry，必须先读取 attempt 2 结果。如果仍无日志，需要暂停扩大改动，先检查 GitHub Actions runner/workflow 状态；不可把这批改动报告为测试通过。
- 下一步在 CI 验收后补充端到端跨项目测试：HostError 映射后的 Err.Source / HelpFile / HelpContext 在调用方与被调用方各自 Err 对象中的值，以及 Resume Next / Err.Clear 后的生命周期；然后再考虑扩展错误编号目录。

- CI 根因已进一步确认：Run `46843907401` attempt 2 的 job `143331468519` 返回 `runner_id=0`、空 `runner_name`、`steps=[]`，从创建到结束仅约 3 秒。它没有被 GitHub runner 接管，不是可归因于代码的 gofmt/test/vet 失败；代码验收仍 pending，待 runner 恢复后重跑。


### 跨项目 Err 元数据隔离与 Clear 完整性（2026-12-02）

- 更新 `TestCrossProjectRuntimeErrorIsRecordedInBothProjectErrStates`：目标项目 `Err.Raise` 的 Source/HelpFile/HelpContext 与 Number/Description 一并传至调用项目 Err；调用方 `Err.Clear` 后调用方状态清零，而目标项目的 Err 状态仍保持原值。
- `Err.Clear` 原先遗漏 `lastDllError`，现一并复位；新增 `TestErrClearResetsLastDllErrorAndAllMetadata`，以完整状态结构比较确保没有残留字段。
- 提交：`43c8db0a4f20eb325b2f69c8be4a4da1925e6819`（跨项目测试）、`0dddf0da1a223c6ee571bed6218e6ffb57d313d9`（实现）、`38d93673257d517483260230a3148b373613237e`（测试）。
- CI runner 仍未接管 job：Run `46844486626` 的 job `143333149873` 与 Run `46844518204` 的 job `143333260592` 均 `runner_id=0`、`runner_name` 空、`steps=[]`。最新 Run `46844539619` 当时 queued。不能把本批描述为测试通过；runner 恢复后需重跑 gofmt、go test ./...、go vet ./...。
- 下一步：先验证最新提交 CI。之后扩展 `Err.Raise` 的错误号与 `Err.Source` 默认语义、重复 Raise/Resume Next 的生命周期，以及 Host Adapter 与 VBA 错误编号映射边界；保持不同 EvaluationContext 的 Err 状态隔离。


### Err.Raise 默认 Description 语义（2026-12-02）

- `Err.Raise` 省略 Description 时，现在按错误编号查 `runtime.ErrorDefinitionFor`，已知内置错误使用目录标准描述（如 6 -> Overflow）；自定义编号仍使用 application-defined fallback。
- 回归测试覆盖已知与自定义错误号，检查 Err state 和返回 RuntimeError 一致。
- 提交：`e4be504e9ba747ebffe9b775bb02e17a497661b2`、`08315741d8cbbc31c49d2a7c46963d95a7b29d24`。
- Run `46845045968` job `143335067529` 未被 runner 接管（`runner_id=0`、无 runner、无 steps）；Run `46845078130` 在更新时 queued。仍不能声称 gofmt/test/vet 已通过。
- 下一步：继续梳理 Err.Raise 的 Source 默认值和标准错误号边界，尤其 `vbObjectError` 自定义编号范围；同时完善错误目录覆盖，并在 Actions runner 恢复后完成全量验证。


### P5 — vbObjectError 自定义错误编号基值（2026-12-02）

- 在 `internal/runtime` 导出 `VBObjectError int64 = -2147221504`，对应 VBA `vbObjectError` 标准基值；语义层将其注册为内置常量，并在编译期常量表达式求值中支持 `vbObjectError + n`。
- 扩展常量表达式测试，覆盖基值与加偏移后的负数结果；`Err.Raise` 自定义错误测试改用真实的 `vbObjectError + 1` 编号，不再用普通正数模拟。
- 提交：运行时常量 `6f53c3ef3b9a857077d72e9597b596791550c2ab`；语义内置注册 `45a142fbb371976ea3d8c6774e629c6953979b14`；常量求值 `b6ea976e9c8e672dd4ffa406f6ec67c2ed09da17`；常量测试 `f0ffac483c055166a7c4a280094a73944ca7186f`；Err.Raise 测试编号调整 `bc60931b319d4f33cb185214319b1ae13bddfa8d`。
- **CI 状态：** 上述提交对应 Runs `46846295987` 至 `46846322288` 均在 2–3 秒内结束；对应 Job 的 `runner_id=0`、`runner_name` 为空、`steps=[]`。没有实际执行 gofmt、`go test ./...` 或 `go vet ./...`，本轮代码仍待验收。
- **兼容性边界：** 本轮建立的是标准基值和编译期常量表达式支持；尚未宣称完整实现 VBA 所有错误编号区间、类型库常量导入或 Office 实机差分。
- 下一步：检查 `vbObjectError` 在普通运行时表达式中的解析/求值路径，并补充 `Err.Raise vbObjectError + n` 源码级端到端测试；再核对 Err.Raise 默认 Source 的项目标识语义，不能直接把内部 project identity 当作 VBA Project ID，除非宿主明确提供该映射。


### vbObjectError 实现校正与 CI 诊断（2026-12-02）

- 后续检查发现首批 `vbObjectError` 提交中的换行转义未正确展开，且常量求值与测试变更未完整落入文件；已用后续提交修正，不应把首批提交单独视为可构建状态。
- 修正提交：`ae17eac5dd11c84a35892da2a853d93b643d4cc2`（运行时常量注释/声明格式）、`a928d1eba98562ffafe16e598f412e6bc0755ef2`（语义常量求值和 runtime.VBObjectError 引用）、`e3565f148da7918b646add121abc32d652d151e6`（常量基值与加偏移测试）。当前文件已确认包含正确换行、常量分支和测试用例。
- 最新 Actions Runs `46846496000`、`46846502875`、`46846510940` 仍快速失败；Job 均为 `runner_id=0`、空 runner_name、无 steps。无法据此验证 gofmt、go test 或 vet；必须在 Runner 恢复后执行全量验收。
- 下一步先对源码级 `Err.Raise vbObjectError + n` 做端到端验证，确认运行时标识符求值路径也支持该常量，而不仅是语义层常量表达式求值；随后补充自定义负数错误编号的 Err.Number / RuntimeError.Number 一致性断言。


### P6 — vbObjectError 运行时解析与 Err.Raise 端到端验证（2026-12-02）

- 修复 `EvaluationContext.Resolve` 未提供 `vbObjectError` 运行时值的问题：现在在 `Option Explicit` 环境中可解析为 `runtime.LongLong(runtime.VBObjectError)`，不再被误判为未声明变量。
- 新增 `TestErrRaiseVBObjectErrorExpressionEndToEnd`：先验证 `vbObjectError + 17` 的表达式值，再执行完整错误处理语句 `Err.Raise vbObjectError + 17`，在错误处理标签中读取 `Err.Number`，断言它与 `-2147221487` 一致，并核对上下文内部 Err 状态。
- 提交：运行时解析 `5ff27711df976bb6fe9e122a7487853ae0686066`；端到端测试 `ba1635feace9e732872d399119ac6340bc527683`。
- **CI 状态：** Runs `46846985216` 与 `46846992866` 对应 Job `143341667710`、`143341694738` 均 `runner_id=0`、runner 名称为空、steps 为空，约 2 秒结束。没有执行任何测试步骤，验收仍 pending。
- 下一步：增加 `Err.Raise` 显式 Description / Source / HelpFile / HelpContext 与负数自定义编号的组合回归；再检查 `Err.Number` 通过 Long 变量赋值时的数值类型边界，以及 `vbObjectError` 的可见性是否与 VBA 内置常量作用域一致。


### P7 — vbObjectError 自定义错误元数据端到端覆盖（2026-12-02）

- 扩展 `TestErrRaiseVBObjectErrorExpressionEndToEnd`：执行真实多行 VBA 语句 `Err.Raise vbObjectError + 17, "custom.source", "custom description", "custom-help.chm", 23`，在 `On Error GoTo` 处理程序内读取 Number、Source、Description、HelpFile、HelpContext，并逐项断言；同时校验 EvaluationContext 内部 Err.Number。
- 修正上一版端到端测试中源码字符串换行转义过度的问题，确保解析器收到真正的多行 VBA 源码，而非字面量反斜杠字符。
- 提交：`eb008ff87c0908891cb7b5f22c40c8a6d3677e61`。
- **CI 状态：** Run `46847227863` 的 Job `143342501897` 仍是 `runner_id=0`、空 runner_name、`steps=[]`，约 2 秒结束；本次源码级回归没有在 GitHub Runner 上实际执行。此前 P6 提交也有相同基础设施问题。
- 下一步：在本地/可用 CI Runner 上先执行 `gofmt -w internal/interpreter/err_object_test.go`、`go test ./internal/interpreter -run 'TestErrRaiseVBObjectErrorExpressionEndToEnd|TestErrRaiseUsesCatalogDescriptionWhenOmitted' -count=1`，再执行全量 `go test ./...` 与 `go vet ./...`；确认无误后再扩大错误处理语义改造。另需评估 LongLong 到 CLng 的边界及 Err.Number 作为 Long 读写的类型语义。


### P8 — vbObjectError 的 VBA Long 子类型对齐（2026-12-02）

- `vbObjectError` 在 VBA 中是 Long 常量；运行时解析原先返回 LongLong，数值虽正确但子类型不匹配。现改为 `runtime.Long(int32(runtime.VBObjectError))`，保持 `Err.Raise` 参数转换与 VBA 内置常量类型一致。
- 端到端测试新增 `value.Kind() == runtime.LongKind` 断言，覆盖 `vbObjectError + 17` 的计算结果子类型。
- 提交：运行时类型对齐 `84b636e111a2174224ba8bd5d2cc2afad3d655a4`；类型断言 `43b3433f7887ea9ddfe133e5a0a5ed7e8edddd73`。
- CI 仍待验收：前一轮 Run `46847227863` 已确认没有 Runner 执行步骤；本轮提交需要 Runner 恢复后重新运行全量测试。


### P9 — On Error 与 Err 状态生命周期回归（2026-12-02）

- 新增 `TestErrStatePersistsAfterResumeNextUntilCleared`：通过真实 `Err.Raise` 触发错误，在处理程序中读取 `Err.Number` 后执行 `Resume Next`，再在后续成功语句读取 `Err.Number`；验证错误编号、Description 和 Source 不会因恢复执行或普通成功语句而自动清空。
- 新增 `TestOnErrorGoToZeroInsideHandlerDisablesFurtherHandling`：在错误处理程序内部执行 `On Error GoTo 0`，随后再触发错误；验证后续错误不重新进入已禁用的处理程序，并确认错误模式状态已清空。
- 提交：`36ecd2ae8e4b32a938d011ab2422c9359dfedf8e`。
- **CI 状态：** 最新可见 Actions 仍快速失败，Job `runner_id=0` 且 `steps=[]`，没有执行测试。该提交的测试需在 Runner 恢复后验收。
- 下一步：继续检查过程调用边界上的错误处理器隔离、调用方处理器接管被调用过程未处理错误的语义，以及 `Err.Clear` 对错误对象属性和错误处理状态的边界；不可将 Err 状态清除与 handler 激活状态混为一谈。


## 2026-12-02 — vbObjectError 作用域解析修正（最新交接）

- `EvaluationContext.Resolve` 现在先查找可见变量，再回退到内置 `vbObjectError`；同名过程/模块变量可以遮蔽内置常量。
- 新增测试覆盖同名变量遮蔽和未遮蔽时的 Long 类型/基值。
- 本轮尚未取得本地 Go 工具链或有效 GitHub Runner 的测试结果；CI job 若仍为 `runner_id=0` 且无 steps，必须标记为未执行，而非代码失败或通过。
- 下一步：补齐内置常量与过程参数/局部变量/模块变量的作用域矩阵；检查 `Err`、`Me` 等特殊标识符是否也应遵循 VBA 的名称遮蔽规则（需按语言规范逐项确认，不能直接类推）；继续验证嵌套过程错误处理器的状态恢复与 Err 元数据传播。

## 2026-12-02 — Unicode 字符与反向查找内置函数交接

- 最新 main 已增加 AscW、ChrW、InStrRev 及回归测试。
- 注意 InStrRev 参数顺序与 InStr 不同：InStrRev(stringcheck, stringmatch, [start], [compare])。此前实现/测试曾误按 start-first 编写，已在 72463630a90145ee21669cb96194c49d8bd394f2 与 8063b772a6505ed82ccaaea6bbb967e3f0ef7349 校正。
- 当前最新 CI Run 46848776581 的 Job 143347755201 没有 runner（runner_id=0、steps=[]），所以新增代码尚未经过 CI 测试；先恢复 Runner 并执行 gofmt、go test ./...、go vet ./...，不得把空 steps 的失败解释为测试失败。
- AscW 当前返回首个 UTF-16 code unit 的有符号 Integer；ChrW 的孤立代理项在 Go UTF-8 字符串模型中无法保真，后续若要求完全兼容 BSTR，需要考虑 UTF-16 字符串内部表示。
- 下一步优先做新增测试验收和 InStrRev Unicode/边界测试，再确定 Asc/Chr 的 Host Adapter code-page 契约。

## 2026-12-02 — 字符重复与三角函数交接

- main 新增 Space、String、Atn、Cos、Sin、Tan；负重复长度使用 ErrInvalidProcedureCall，映射 VBA error 5。
- runtime 错误目录 5 已修正为 InvalidProcedureCall，不再错误标记为 ApplicationDefined；MapError 已增加分类。
- 新增 runtime 错误 5 映射测试；解释器测试覆盖基本字符串和三角函数行为。
- CI 仍未真正启动 runner（runner_id=0、steps=[]）。恢复 Runner 后先执行 gofmt、go test ./...、go vet ./...。
- 重点复核 String 对 Null/Empty/错误 Variant 的行为，以及超大字符串分配安全；不要把 Go rune 字符串等同于完整 UTF-16 BSTR。


## 2026-12-02 — Rnd / Randomize 开发交接

- EvaluationContext 当前持有独立 *rand.Rand 和 lastRandom 状态。
- 已注册 Rnd([number]) / Randomize([number])；Rnd 返回 Single，Rnd(0) 重复最近值，Rnd(负数) 重置随机源，Randomize 显式种子可复现，省略种子用当前时间。
- 提交：上下文状态 da687f6cef1f7d5ece1e1026ae86ba75438114bf；函数实现 886c935898657ba9a2ad78cc89217447d08d5866；测试 d775a484096c347c4fda2245396b6e680ebaa867。
- 兼容性：当前 PRNG 是 Go math/rand，不是对 Office/VBA 内部算法的精确复刻；不要宣称随机序列与 Office 相同。
- 下一步优先：
  1. 确认 Randomize 123 无括号语句形式是否被 parser 接受；若不支持，在 AST/parser/interpreter 增加 RandomizeStatement。
  2. 对 Rnd(-1)、Rnd(0)、Randomize 省略参数和显式种子与 Office 行为做差分验证。
  3. 继续实现 Format 的数值/日期格式化子集，并明确区域设置由宿主提供的策略。
  4. 恢复有效 CI Runner 后运行 gofmt、go test ./...、go test -race ./...、go vet ./....
- 本轮尚无真实测试执行结果。


### Randomize 语句形式补齐（2026-12-02）

- AST 已增加 RandomizeStatement；parser 支持 Randomize 123 与 Randomize；interpreter 通过当前 EvaluationContext 执行种子重置。
- 新增 parser 和 interpreter 测试，比较 Randomize 语句与 Randomize(seed) 的确定性序列。
- 提交：AST 70fd632841e07dc2dbdcbd873c8ebf7c67823de4；parser 2cbc150ba7a7d4079f9fca1163d310da8eed2022；执行器 a9369ce3a9596b3041c71ef27106f0f028a4a974；parser 测试 2f0b63f0a8b61cb3c93887e00ee8587d490e583c；执行器测试 e679a946689ce92b46515030a734cd2fb6aba692。
- 需要检查 Randomize 在关键字/标识符解析中的保留字行为；若词法器没有将其列为关键字，当前 parser 按 Lexeme 特判。
- 测试尚未实际运行；有效 Runner 恢复后先 gofmt，再 go test ./...、go test -race ./...、go vet ./....


### Format 数值格式化子集（2026-12-02）

- `Format(expression, [format])` 已注册为内置函数，当前支持数字占位符 0/#、小数位、千位分组、百分比、正负零三段格式；Null 输入传播为 Null，省略/空格式回退到 CStr。
- 实现文件：`internal/interpreter/builtin_format.go`；测试：`internal/interpreter/builtin_format_test.go`。
- 当前格式化为不变区域（. 小数点、, 分组符），尚未注入宿主 Locale；日期/时间格式、货币、科学计数法、条件/转义和完整 VBA 格式字符串规则未实现。
- 提交：实现 516fd6a0c7ac545224f594d22e24edad9426f041；注册 9f816c620fb02e6ecc75e74c3296863d4a50677a；测试 f7d4b76ac201cdb9f54a6efa97cb171ebfb5809a。
- 验收状态：尚未执行 Go 测试；CI Runner 是否恢复需检查 workflow run 的 jobs/steps。下一轮继续扩展格式引擎与宿主区域设置策略，或转向 Variant 类型转换边界。


### 本轮源码检查补正（2026-12-02）

- 复查发现 internal/interpreter/builtin_functions.go 的导入区及 Rnd/Randomize 注册附近存在字面量 \
 / \\t，可能破坏 Go 源码语法；已统一还原为真实换行和制表符。
- 修复提交：13638ccb54334d286ef693b5d7f4ebc07079a000。
- 修复后触发的 Actions run 46851256110 仍以 runner_id=0、steps=[] 结束，Runner 没有执行测试命令。不能据此判断代码测试通过或失败。


### Format 日期/时间扩展（2026-12-02）

- Format 现支持 Date Variant 的常见格式 token：d/dd/ddd/dddd、m/mm/mmm/mmmm、yy/yyyy、h/hh、n/nn、s/ss、AM/PM、A/P；支持双引号字面量与反斜杠转义。
- `m`/`mm` 根据相邻小时/秒上下文区分月份和分钟。英文星期/月名称目前是固定实现，尚未由宿主区域设置驱动；不应视为完整 VBA Format 兼容。
- 日期格式测试新增在 internal/interpreter/builtin_format_test.go。关键提交：日期格式器 38c307be0449586f1ae1fa76f89e39dc807bb90e；修正 92218dfac9868b01f82b68919c28218ce064e4c8；路由 6b992fa1e4311e4e2b3bd9e45a33ba72008a289c；测试 a46ef01cd1cccdf799ab3add93335d9b45c99750。
- 继续前先检查 Format 实现的 gofmt 和边界情况；Actions Runner 当前仍需要确认是否实际接管。


### Format 日期格式边界修正与当前验收状态（2026-12-02）

- `m/mm` 的月份/分钟判定已修正：小时字段之后或紧邻秒字段之前按分钟；日期字段之后按月份。重点回归格式为 `yyyy-mm-dd hh:mm:ss`、`h:mm AM/PM`、`mm:ss`。
- Date Variant 无格式参数或空格式时使用固定 `yyyy-MM-dd HH:mm:ss` 表示，避免依赖当前尚不支持 Date 的通用 String 转换。
- 日期格式器、数值格式器及测试已整理为标准 Go 格式布局；由于 Actions Runner 不接管，尚未由 gofmt 命令实测。
- 最新相关提交：5e7dc49df91d2db19cfb657eb8a9947de30c7ff3、9c1031eb15b0a5a42d878e0ed7ac7aaf5d4973a0、d075e809587d36690be4356ce62972674ee8919e、5d44773c3ebb9d9e46e5bda128ad11420d89c917、6409455ddf036897f8e37a0d60fc97d0445d481f、1aea6a5ee1e05e167ec425ddbbf3e2fb1f81d8c8。
- Actions run 46853895841 job 143365334176 已结束但 runner_id=0、steps=[]；没有测试结果。最新 main HEAD 在追加本交接文档后继续更新。


### Date Variant 强制转换与 Format 小时制修正（2026-12-02）

- Format 的 `h`/`hh` 在无 `AM/PM`、`A/P` 时输出 24 小时制；存在 meridiem 标记时输出 12 小时制。测试覆盖下午 16 点、午夜 00 点及 12 AM。
- `Convert(Date, StringKind)` 输出 invariant `YYYY-MM-DD HH:mm:ss`；Date → 数值类型先走 `DateToOADate`，再使用已有数值转换路径（含 ties-to-even）。测试覆盖 Date → String、Double、Long、Currency。
- 相关提交：b1ea3a2bc0c3a3e80f5530d3ba154ac17c1e4174、cf1015d6fc2f695518757ce22f2dd3ba4f5444f2、c57bcd433665624ce7e85bc2d399e74d107f6446、a506e985e3036eb609919e492890c1095d5b78cd、2cdee71eb4c216ed2a35915034e99f4a9844413c、fc1ce238707cac50c779f63e8ebbcf30c3d595bd。
- 最新 Actions run 46854389843 对应 job 143367035314，当前查询状态 queued、runner_id=null、steps=[]；尚未执行测试。后续需再次查询最终状态，必要时获取 job 日志。
- 后续建议：先核验上述 Date 转换及 Format 修改；随后扩展格式 section lexer（正确处理引号、转义、分号），并引入 Locale Provider 配置接口；再补齐 Missing/Null/Error 转换传播及内置函数错误号映射。


### Format section lexer and literal handling（2026-12-02）

- `splitFormatSections` now splits semicolons only outside quoted literals and skips backslash-escaped characters; doubled quotes inside quoted literals are preserved as one literal quote.
- Numeric prefix/suffix literals have quote delimiters removed and escaped characters emitted literally. Placeholder range detection skips quoted and escaped content, preventing digits inside text literals from being mistaken for `0`/`#` placeholders.
- Date format quoted literals now decode doubled quotes; backslash escapes remain supported.
- Regression tests cover quoted semicolons, escaped semicolons, digits inside literal text, doubled quotes and escaped date separators.
- Commits: 6e8d0195174af125c382058be017e686cca5eefd, 2f7f44e43ec684b4b552ec60233d2f31f075701a, 0f3c15213049563860959ee76bc8634b502e3168, 7434e638f2ed8672c0aa8d8d17c931e2844e9c6e, ef19bfc41e332da8cd5c4b168ff0b9d33a4419c5, 68a037680305c47ca361c4be059df05dbf4d55ae.
- Still bounded: no malformed-format diagnostics, conditional/color sections, locale-aware separators, scientific notation or full VBA grammar. Tests have not been executed locally in this environment; inspect latest Actions runner before claiming verification.


### Format 条件段与颜色指令（2026-12-02）

- selectNumericFormatSection 根据数值和 section 前缀条件选择格式；支持 >=、<=、<>、>、<、= 六种比较运算符，以及未命中条件时的无条件 fallback。
- 识别八种命名颜色与 [Color 1..56]，在 Format 文本结果中剥离颜色/条件控制指令；颜色仅是格式元数据，不会渲染到纯文本。
- 条件指令前允许颜色指令，已覆盖 [Red][>=100]0.0。
- 新增测试：条件匹配、fallback、颜色指令、四段格式及颜色前置条件。
- 提交链：3fa780e47b1dd9d18110f9a84be5776d708550c7 → c77903977783a6e22f4c3646f2aafc220cad411c → 1c7becf7ba9c69b5cd8ccdee59d9c31e1642198f → d0868f8f8a68f4b82d2a26c30cfb84e6c685f262。
- CI Run 46855880054 对应最新代码，创建时为 queued；需要后续检查是否由 Runner 接管并实际执行 gofmt、go test ./...、go vet ./...。未取得成功结果前不宣称测试通过。
- 下一步：修复/验证 Format 条件与颜色 directive 的词法边界，推进科学计数法与货币/百分比占位符；随后设计宿主注入的 Locale Provider。


### 科学计数法 Format（2026-12-02）

- `formatScientificPattern` 在普通数值格式路径前识别 E+/E- 模式，生成科学计数法结果；百分比缩放先于科学计数法计算。
- 覆盖 `0.00E+00`、`0.0E+0`、`0.00E-00`、负数及百分比组合。
- 提交：实现 `00d9346e6e99b9025483982a3b4f872045c345cc`；测试 `4ac6b01e4df0dd6e90b9bef93a2c1161d3274392`。
- CI 多次在创建后数秒内结束为 failure，Jobs API 返回 `steps=null`、`logs_url=null`，无法取得测试失败原因；这不是可据以判断代码测试失败的有效日志。最新 Run 46856554810 对应当前 HEAD，仍为 queued。
- 下一步：Locale Provider 设计和数值格式 token 化；同时继续检查 CI runner 失败是否为仓库外部运行环境问题。

### 2026-12-02 — P6 Format 转义控制符修正

- 修复 `Format` 数值格式中转义百分号被误当成百分比缩放指令的问题；普通百分号仍执行百分比缩放。
- 将千位逗号和小数点识别统一为忽略双引号字面量及反斜杠转义的扫描逻辑。
- 增加源码级回归：`Format(12.5, "0\\%")` 应输出 `13%`，而 `Format(0.125, "0.0%")` 仍输出 `12.5%`。
- 提交顺序：实现 `5e1fc715618d133bf47d0448f7d8bea5b4f29b35`；测试 `b46f6febb07e4e8a0857fd62e5962567063dfcb4`；修正测试源码中的反斜杠数量 `c9a89f8376f7de3b9e1f4b6458fd48e9da0a581d`。
- GitHub connector 的 commit-workflow 查询未返回关联运行；当前未取得有效 Runner 执行记录，本地也未执行 Go 工具链。验收状态为 pending。
- 下一步按 P6-20 继续：完整 token 化 Format 数值格式，随后设计 Locale Provider（由宿主注入，语言核心不自行猜测用户区域设置），再扩展货币/日期格式与 Windows Office VBA 差分用例。


### 2026-12-02 — P6 Format 科学计数法 token 边界修正

- 将科学计数法 E/e 识别改为使用引号/转义感知的 token 扫描器，避免引号内 E、反斜杠转义 E 等字面量误入指数格式路径。
- 尾数小数点识别也改为忽略引号字面量；指数段包含转义或未知字符时明确不匹配。
- 新增 TestFormatScientificIgnoresQuotedAndEscapedExponentMarkers，覆盖引号内 E、转义 E、引号内点号和带字面点号的科学计数法。
- 提交：实现 d1e8f03d0caea6058529c447d38cc83a451e25b6；测试 0c3a3c00f9a451a68a9642d8125b752aad8e917f。
- 尚无可验证的 CI Runner 结果；不宣称测试通过。下一步继续完整 Format tokenizer 和 Locale Provider 注入设计。


### 2026-12-02 — Host Locale Provider 首批接入

- 新增 internal/interpreter/format_locale.go：FormatLocaleProvider 提供 DecimalSeparator / GroupingSeparator，InvariantFormatLocale 作为默认实现。
- EvaluationContext 增加 SetFormatLocaleProvider；Format 内建函数通过闭包访问当前上下文，数值和科学计数法输出均按宿主分隔符渲染。
- 回归覆盖小数逗号/分组点号、科学计数法本地化、nil/重复分隔符和执行中更改配置。
- 变更提交：37c4a2f、e4d1296、b190ab2、1a75f72；补充测试提交见本次后续 commit。
- 日期/月名/星期名和货币区域化未在本批实现；测试仍需 CI Runner 实际验证。


## 2026-12-02 — Format 日期名称 Locale 接入

- 在 FormatLocaleProvider 上增加可选扩展接口 FormatDateLocaleProvider，提供 MonthName(month, abbreviated) 和 WeekdayName(day, abbreviated)。
- 既有仅实现数字分隔符方法的 Provider 不受影响；日期名称扩展未实现或返回空字符串时回退英文名称。
- Format(Date, pattern) 的 ddd/dddd/mmm/mmmm token 现从 EvaluationContext 的 Locale Provider 取值；增加西班牙语名称和旧 Provider 回退测试。
- 变更提交：721892778b2cfc48b775403c7506976676007514、3a340254043c0fdd24021a824a1b45d87d03836d、c7051c8653f9f742468f3baed50b6eecd89b5925、cf49ea6d9a48192a5069f44a891d037fd2cd988b。
- 测试尚未由本地 Go 工具链或有效 GitHub Runner 执行。后续需先验收本批，再继续日期分隔符、AM/PM、货币和区域日期解析；不要把当前日期名称支持描述为完整区域化。


## 2026-12-02 — Format 日期标点与 AM/PM 区域化

- 新增可选 FormatDatePunctuationProvider：DateSeparator、TimeSeparator、AMDesignator、PMDesignator。未实现扩展的既有 Provider 保持兼容。
- Format 日期格式字符串中，未引用/未转义的 / 与 : 由宿主提供分隔符；引号内容与反斜杠转义内容保持字面值。
- AM/PM 与 A/P 现在使用宿主设计符，空值或未实现扩展时回退英文。
- 修复上一批日期名称代码遗漏 time 包导入的问题；本轮修正日期格式测试用例中的转义写法。
- 变更提交：09149ab2dd728271299568f1808625d566c25984、dc4853b85ee59ed298029731557ebf714dd56ffd、c773804d83adb5b9318c64703b7fa2be8ae4e79d、d359647032911446d9e4ddaa3f5654cf769b9fde、09149ab2dd728271299568f1808625d566c25984、dc4853b85ee59ed298029731557ebf714dd56ffd、c773804d83adb5b9318c64703b7fa2be8ae4e79d、d359647032911446d9e4ddaa3f5654cf769b9fde、6e03fd9ccc734a54d316ea8ce44dab921e569299、287db2a4e05b0e0e728ff648cc09bec19c05ee9a、a395279053794387473d028260a08587c975817c、55fe485664341cea275dca6f6a29725f714e53f1、04dabf7e49019052b2b68d8c5a79749cc6a76f10、51750134933585e1a11f4f8ea5d6d857f3c5c2b4。
- 增加了 AM/PM token 检测，忽略引号和反斜杠转义字面量，并补充相应扫描器测试。当前未取得有效 CI Runner 结果，尚不能声称 gofmt、go test 或 go vet 通过。下一批优先审查 Format 默认日期输出及日期区域解析，再推进货币格式；所有宿主区域策略仍由调用方注入。


## 2026-12-02 — Format 货币符号宿主化

- 新增可选 FormatCurrencyLocaleProvider.CurrencySymbol()；不改变 FormatLocaleProvider 的必需方法，因此旧 Provider 无需改动。
- 数值格式 section 的前缀/后缀解析改为感知 locale：未引用、未转义的 $ 替换为宿主货币符号；引号包围和反斜杠转义的 $ 保留为字面量。
- 新增测试覆盖 € 区域符号、正数/负数 section、货币符号后缀、引号/转义美元字面量和未实现扩展时的旧行为。
- 提交：42d206c36dc0550f436c5e6689e9175c18f22920、7a7e33edc0d3e1e27444fe9125fe99f24bda15a5、9674119a7a5a367cd93c198fe53bb54234bb8227、e1a6cf6e3cead2eea5bd083a03302c76e44da32e、e902d1b9227269bb79137bd658753df3394c0992、7da84c4b7f9c80638fb48c3418fcdaa3f3651283、259ca057524484217d6569c1b10e941732b0ce54。
- 尚未执行本轮 gofmt / go test ./... / go vet ./...，未取得有效 CI 结果。实现范围仅覆盖 $ 占位符，不代表完整 VBA 区域货币格式。


## 2026-12-02 — P6-26 数值文本内置函数首批

- `builtin_functions.go` 新增并注册 Hex、Oct、Str、Val。
- Hex/Oct 当前按 Long 32-bit 转换，负值输出补码；Str 当前采用 invariant 点号格式，非负数前置空格；Val 当前支持十进制/指数、&H、&O，并按最长前缀解析。
- `builtin_functions_test.go` 新增表达式级测试：正负 Hex/Oct、Str 正负零、Val 空白/正负、十六/八进制前缀、指数、无效前缀和逗号停止。
- 提交：`1908d97b481dd21840c8b56ba1a67d6e209c0363`、`9b156c6893958b7beb14eaf094b75b1527e6ba7b`。
- 未运行 gofmt / go test ./... / go vet ./...，当前 workflow 查询无可用结果；本轮实现等待 CI 与 Windows Office VBA 差分验收。
- 下轮重点：校正 Hex/Oct 对不同 Variant 数值子类型的位宽与溢出语义，扩展 Val 的类型后缀/边界；随后处理 DateValue/TimeValue 字符串解析的宿主区域策略。


### P6-26 提交后整理

- 修复 builtin_functions_test.go 原有 import 区域中的字面量转义换行，恢复为正常 Go import 声明：6937695d2084fa0bfc08e74e6c95ef37a3ec0a35。
- 整理 builtin_functions.go 标准库 import 顺序：6a990a27c101d11c244bbdb0168236ea4e599a16。
- 以上仅做源码整理；未运行本地 Go 工具链，不能据此宣称编译或测试通过。


## 2026-12-02 — P6-27 DateValue / TimeValue 区域化字符串解析首批

- 新增可选 `DateParseLocaleProvider`，通过 `DateLayouts`、`TimeLayouts`、`DateTimeLayouts` 提供 Go time layout 列表；它是 `FormatLocaleProvider` 的可选扩展，不改变旧 Provider 的必需方法。
- `DateValue` / `TimeValue` 注册为 EvaluationContext 闭包，String 输入使用当前 locale provider；Provider 未实现解析扩展时回退 `InvariantFormatLocale`。非 String 输入仍走原有 `runtime.Convert(..., DateKind)` 路径。
- DateValue 支持日期和日期时间输入，最终只保留年月日；TimeValue 支持时间和日期时间输入，最终归一到 1899-12-30。解析前去除首尾空白。
- 新增 invariant ISO/斜线日期、24h/12h 时间布局，以及自定义 `dd.mm.yyyy` / 时间格式测试和未配置格式拒绝测试。
- 代码提交：`5fbd5152d3055428fbf677f61ab766a8ec5f05f4`、`d2c6fadc718ae474b55e5dc9e43b4b9bda2a177c`、`fc5837d8ab5927dc904bfb74f1620c5a32a95be7`、`da84c33e5a4c9c9b6f529cf8ef3ca01ec99e6e16`、`05e07e48d817a82d3e97d607fd51c8c2cf2377a4`、`bd9e02e1fdbe0cacb2f975a897db8e58bbfc314a`。
- 验收状态：尚无可验证的 CI status checks（combined status 返回空），当前不能宣称 gofmt / go test / go vet 通过；未进行 Windows Office VBA 差分。P6-27 暂不勾选，开发进度保持 342/522（65.5%）。
- 后续优先：取得可执行的 CI 验收，补齐更多 invariant 日期时间组合与错误语义；再继续 P6-26 的 Hex/Oct 类型宽度和 Val 后缀规则。


## 2026-12-02 — P6-26 Hex / Oct / Val 语义校正

- 依据 Microsoft MS-VBAL 的 Hex / Oct Runtime Semantics 修正此前“按输入子类型分别输出 Byte/Integer/Long 位宽”的错误实现：只有 LongLong 输入保留 64 位；其他输入先转换为 Long。Long 负数 -32767..-1 使用 16-bit 补码，-32768..MinLong 使用 32-bit 补码；LongLong 负数使用 64-bit 补码。正数无前导零。
- Hex / Oct 对 Null 返回 Null、Empty 返回 "0"。新增 LongLong、16/32/64 位负数边界、Null/Empty 测试。
- Val 按官方说明移除空格、Tab、CR、LF 后再解析，新增 `Val("2 45 7") = 2457`。
- 提交：`d1321b1d3c9998606d4411ec101f9c1e7d6cba30`、`64c4bbfabcf3455255f8c019d97b85804040cfe6`、`18db6a22a5e1ab9ea27e8e8c610e20e60e42b3fc`、`00c1dc6a509e4ba77f1bb4c33bfb965d8f6a25e8`、`22cd8f5f0e757b87c207399ff511605be30db191`。
- 本轮通过代码检查和 Microsoft VBA 规范资料进行语义校准；尚未执行 Go 编译、gofmt、go test 或 go vet，也没有有效 CI checks，不能宣称测试通过。
- 下一步优先处理 Val 的类型后缀（%、&、^、!、@、#、$）和错误/Null/Empty 传播，再处理 Str 的精度与科学计数法输出。


## 2026-12-02 — P6-28 Val 基数前缀有符号解释

- `parseVBANumericPrefix` 在解析 `&H` / `&O` 后调用 `signedVBARadixValue`，按 16/32/64 位有符号整数区间将高位为 1 的补码解释为负值；补充官方示例 `Val("&HFFFF") = -1` 及 32 位 Hex、16 位 Oct 回归用例。
- 文档依据：Microsoft Learn Val 页面说明 `&HFFFF` 返回 -1，且 Val 会剥离空格/Tab/换行；MS-VBAL Hex/Oct 规范定义 Long / LongLong 转换与补码输出规则。
- 提交：`0123006b7e13e3b8139b8eb0afd3fad26965a114`、`e81b76100ce24669b0ad89429fe8dac3659b69e6`。
- 仍未运行 Go 工具链或取得 CI checks；不要宣称编译或测试通过。下一步优先实现 Val 的类型后缀语义与类型冲突错误，再处理 Str 的科学计数法/有效数字规则。


## 2026-12-02 — P6-28 Val 数值类型后缀首批

### 本轮交付

- builtinVal 在数值前缀后识别紧邻的类型后缀：% / Integer、& / Long、^ / LongLong、! / Single、# / Double、@ / Currency、$ / String。
- 使用 runtime.Convert 对目标类型进行转换校验，但函数结果仍为 Double，符合 Val 的声明返回类型。
- 对 Integer / Long / LongLong 后缀增加小数拒绝，覆盖官方示例 Val("50.5%") 的 Type mismatch 方向。
- 测试增加 50%、12&、12^、12!、12#、12@ 正常路径，以及 50.5%、12.5&、12.5^ 错误路径。

### 提交

- 实现：8d6524db4538a4bc15530e2051a6b6579978edc8。
- 测试：4d4cb3cfa9bd5b2a739c5a80628701440b7196f9。
- 文档：4387e988f870d7bd0da2907499f9633de87dfa34（状态）、3d8b29fb8169e50f34c89da12709ba8445734cf8（计划）。

### 验收与限制

- 尚未执行 gofmt、go test ./...、go vet ./...；最新代码提交的 workflow runs 和 combined status 均为空，不能视为 CI 通过。
- 当前进度保持 342/522（65.5%），本轮实现未验收，不增加完成数。
- 需重点检查整数后缀小数错误、超范围值、LongLong 32-bit host 行为、$ 后缀语义，以及 &H/&O 与类型后缀组合；随后执行 Windows Office VBA 差分。


### 2026-12-02 — Str 有效数字与科学计数法边界

- `Str` 的数值输出改为按 Double 的 15 位有效数字规则格式化；整数部分不超过 15 位时使用普通记数法，超过 15 位时使用大写 `E` 科学计数法。
- 小数绝对值较小时仍使用普通记数法，不再直接沿用 Go `FormatFloat('f', -1)` 的无限位小数输出；正数仍保留 Str 规定的前导空格，负零归一为正零。
- 新增 15 位整数边界、16 位整数科学计数法和小数小量精度回归用例。
- 依据 MS-VBAL 5.5.1.2.4 的 numeric-to-String 规则（Double 最多 15 位有效数字，整数部分超过上限时科学计数法）以及 Str 的正数前导空格规则。
- 提交：实现 `a4f900578d472bb4f24c51bbbeddfb3b6bffdfb3`；测试 `64d667d6ebb89db52bbcd2fd895c5838488aeff4`。
- 尚未运行 `gofmt`、`go test ./...`、`go test -race ./...` 或 `go vet ./...`，也未取得有效 CI Runner 结果；本批不计入已验收任务数。需继续用 Windows Office VBA 对边界值进行差分验证。


## 2026-12-02 — P6-28 Val 后缀解析器结构修复

### 本轮发现与修复
- 审查 main 分支最新源码时发现 vbaValSuffixKind 的 $ case 在上一轮提交后被截断，残余代码落在 parseVBANumericPrefix 之后，形成不完整 switch 和重复的 signedVBARadixValue / parseVBANumericPrefix 定义。不能仅继续叠加功能，必须先恢复完整、唯一的解析器实现。
- 重建 builtinVal 至文件末尾：恢复 %、&、^、!、#、@、$ 映射；将整数小数检查前置于目标类型转换；保留 Val 返回 Double 的外部结果。
- vbaNumericPrefixEnd 无有效数字时返回 -1，阻止 Val("%")、Val("-&H%") 将孤立后缀当作有效数值后缀。
- 新增 Val("12$")、孤立后缀、无效 radix 前缀与 Integer/Long 后缀范围错误测试。
### 提交
- 解析器修复：d56d468245b0ed2dc7831dd24fc1e14d4bc09711
- 回归测试：1920144479533394be12f2516fedffdea24fc840
### 验收
- 尚未运行 gofmt / go test ./... / go vet ./...；尚无有效 CI workflow 结果。
- 任务交付率保持 342/522（65.5%），未验收实现不计入完成数。
### 下一步
- 先验证 Val 的进制前缀 + 类型后缀组合、正负号组合和 LongLong host 位宽。
- 随后处理 Str 的真实 VBA 输出规则差分，并补齐 P6-26 / P6-28 的 CI 验收。


## 2026-12-02 — Val 数值前缀扫描器统一

- 发现 Val 的数值转换与类型后缀边界由两套独立扫描实现维护，存在对小数点、指数、符号和进制前缀规则逐渐漂移的风险。
- 新增 `scanVBANumericPrefix`，统一返回数值前缀结束偏移和基数；`parseVBANumericPrefix` 与后缀识别共用同一结果。
- 新增测试覆盖完整/不完整指数、负十六进制、八进制非法数字终止、空进制前缀、无数字输入，以及兼容包装函数与共享扫描器边界一致性。
- 根据 Microsoft Learn Val 文档确认类型后缀行为：Val 识别 %、&、^、!、@、#、$；例如 `Val("50.5%")` 应发生类型不匹配。文档同时明确 Val 会剥离空格、Tab 和换行，并仅使用句点作为小数分隔符。
- 提交：实现 `21b915af3a3751fd320c9ee550db519e4935c627`、`ff7949a092f93f4493729f76076001e38094c2ea`；测试 `9cb613cd8b7016cffed2474166bf988d073cd7f8`、`99df1be83953475328ce5fa37b8ed624aa8bc432`。
- 未执行 gofmt / go test ./... / go vet ./...；CI status/workflow 尚未验证。进度仍为 342/522（65.5%），本轮不计入已验收任务数。
- 下一步：继续核查符号与基数前缀组合、超 64-bit radix overflow、LongLong 在 32-bit host 的行为，以及后缀转换错误映射；随后补齐 P6-26/P6-28 的 CI 验收。


## 2026-12-02 — Val 基数宽度与溢出回归

- 增加 Val 十六进制和八进制输入的 16/32/64 位边界测试，包括 &H8000、&H80000000、&H8000000000000000、&HFFFFFFFFFFFFFFFF 和 64-bit 全 1 八进制位型。
- 增加超过 uint64 的十六进制/八进制输入错误测试，以及基数输入与 % / & 后缀组合时的目标类型溢出测试。
- 64-bit host 增加 &HFFFFFFFFFFFFFFFF^ 路径，验证 LongLong 后缀与 64 位补码值协同工作。
- Microsoft Learn Val 文档说明 &HFFFF 返回 -1，并列出废弃后缀及 ^ 仅适用于 64-bit host；MS-VBAL Hex/Oct 规范定义 16/32/64 位补码宽度。超 uint64 的 Val 错误行为尚未由 Windows Office 差分确认。
- 测试提交：5382957262b9ed8b21ca7d3366c675309958a8ca、54ec44ef84706320e5e6f67ea6701363ed466bc4。
- 尚未执行 gofmt、go test ./...、go vet ./...；无有效 CI Runner 结果。进度仍为 342/522（65.5%），本轮未验收测试不增加完成数。
- 下一步：复核 Val 对正负号与 radix 前缀组合的 Office 实际行为、^ 在 32-bit host 的处理和错误编号；再处理 Str 的 Single/Double 类型精度差异及非有限数值行为。


## 2026-12-02 — Str Single 有效数字精度

- 修正 Str 对 Single 子类型的精度处理：Single 按 7 位有效数字输出，Double 按 15 位有效数字输出，避免 Single 提升到 Double 后展示超过 Single 规范精度的数字。
- 科学计数法阈值及定点小数精度统一由有效数字位数推导；正数前导空格与小量普通记数法行为保留。
- 测试覆盖 Single 7/8 位整数边界、浮点舍入、小量格式；实现提交 ee1f5288dcecfc5f9048dac817676c4ca2448fdd，测试提交 c552be9d744e2bc9f694cd075c7b204cd99eb404。
- 尚未执行 gofmt、go test ./...、go vet ./...；无有效 CI Runner 结果。开发进度保持 342/522（65.5%），未验收工作不计入完成数。
- 下一步：核查 Str 的 NaN/Infinity 错误行为、Currency/Decimal 输入精度，以及 Val 在 32 位 host 的 LongLong 后缀和错误编号。


## 2026-12-02 — Val 单次前缀扫描

- 消除 `builtinVal` 的重复词法扫描：同一次 `scanVBANumericPrefix` 的结果同时用于数值转换和后缀定位；转换 helper `parseVBANumericPrefixAt` 接收已验证的边界。
- 保留 `parseVBANumericPrefix` 包装入口，避免改变其他调用方语义；新增预扫描路径与包装路径的一致性测试。
- 实现提交 696267fc9c28e8a19a1c6dfd4e847e69b2e068b1；测试提交 d3ac3dd736090ce0b0587c45608ca9e60202a6ef。
- 未执行 gofmt、go test ./...、go vet ./...；GitHub 无有效 CI Runner 结果。进度保持 342/522（65.5%），未验收不计入完成数。
- 下一步：集中检查 Str 对 Currency/Decimal 的转换路径，并审查 Val 正负号与进制前缀组合的 Office 实际兼容行为。


## 2026-12-02 — Str 特殊 Variant 与固定点数值规则

- 根据 MS-VBAL 6.1.2.3.1.20 补齐 Str 对 Null、Error、Date 的分派：Null 传播；Error 生成 `Error n`；Date 使用 Variant 到 String 的 Let-coercion。
- Currency/Decimal 仍走 numeric-to-String，而非 Currency 格式化或保留完整固定点位数。规范明确固定点类型也按数值转换，最多 15 位整数/有效数字规则；测试覆盖 Currency 及 Decimal 大整数、小数精度边界。
- 实现 b5d6d5b6a83b0f448d11bcff3ca22f93029b9ab8；特殊值测试 1e2eb9bc6c3e7b3a58209196a9a6280254fcde54；固定点行为修正 cb8e663509a2bf3ca039712b3708b00d58cd7a08、92cee6f9be12a6b73a017381cf6d50f02b1f53c5。
- 尚未执行 gofmt、go test ./...、go vet ./...，且没有有效 CI Runner 结果。进度保持 342/522（65.5%），未验收工作不计入完成数。
- 后续：继续核对 Str 的 Date 时间格式/日期仅时间特殊情况，以及 Error 值格式；再推进 Val radix sign 和错误编号差分。


## 2026-12-02 — Val 后缀目标类型转换回归扩展

- 扩展 Val 的后缀回归矩阵：%、&、!、#、@、$ 成功路径，后缀后的尾随文本边界，以及 &HFFFF% 组合。
- 明确检查 Val 的公开返回 Variant 仍为 Double；后缀只用于目标类型语义校验，不改变函数声明返回类型。
- 增加 Single 与 Currency 的超范围输入错误用例，覆盖先解析为 Double、再执行后缀目标类型转换的路径。
- 测试提交：`f8d2f895fdd38ecbbbd765d97810b82fb486456c`、`0c6c5fcc393463732fc09895abedefa41d09963b`。
- 未执行 gofmt / go test ./... / go vet ./...，未取得有效 CI Runner 结果；不能宣称测试通过。进度保持 342/522（65.5%）。
- 下一步：在可运行的 Windows Office VBA 环境中差分验证符号与 radix 前缀组合、32-bit host 的 ^ 后缀行为，以及运行时错误编号；再据实调整实现。


## 2026-12-02 — Val 空白与进制前缀回归补充

- 新增 Val 数字中间真实制表符用例，确保空白剔除发生在整个输入而非仅首尾。
- 新增小写 &h、&o 前缀用例，以及逗号处停止解析的用例。
- 一轮编辑曾产生错误转义的测试字面量，随后已修正并移除无效 CR 转义用例；最终文件已重新读取检查相关行。
- 提交：2d0348e1c2597f44ea72b0f4dbf0c39960f85797、be31319ff0a2ad7338e26d7057a5bcf61849fe03、56739b9f6e7b35962346daf647350f793983a27c、2bf04ef52da0ef94195dbd5d485091841cdf2bad。
- 未执行 gofmt / go test ./... / go vet ./...；无有效 CI Runner 结果。进度保持 342/522（65.5%）。
- 后续重点：验证 Val 的符号与 radix 前缀组合、32-bit host 的 ^ 后缀行为；对错误映射目录补充基于 MS-VBAL 的覆盖，而不是仅凭错误字符串猜测编号。

## 2026-12-02 — P4-05 运行时错误映射描述修正

- 审查现有 MapExecutionError 时发现一个实际缺陷：解释器哨兵错误（例如过程调用深度超限、未知过程）先经 runtime.MapError 映射为通用应用错误，随后虽覆盖了 VBA 错误编号，却没有同步覆盖 Description，导致可能出现 Err.Number=28 但 Description 仍是 Go 内部错误文本的矛盾状态。
- 修复策略：当解释器错误被识别为已登记的 VBA 错误，且 HostError 未提供自定义 Description 时，统一采用 ErrorDefinition 的规范描述；HostError 显式提供的 Description 仍优先保留。Source、HelpFile、HelpContext 和原始 Cause 继续由 runtime mapper 负责保留。
- 新增回归：HostError 未指定 Number、由其 Cause 推导为 ErrUnknownProcedure 时，检查编号 35、规范描述、宿主来源/帮助信息和错误链同时保留。
- 实现提交：11870bad0d02615e09084e022bcdc083cb10e2a9；测试提交：bdb123a426f6ab71b34480d1d350ae9da181e35a。
- CI：Run 46887141489 已结束为 failure，但 Job 的 runner_id=0、无执行 steps，日志下载也返回 BlobNotFound；因此没有可用证据表明失败发生在 gofmt / go test / go vet 阶段。不得把它当作代码测试通过，也不能据此断言代码测试失败。需要在有效 Runner 上重跑。
- 本轮不增加完成数，累计登记进度保持 342/522（65.5%）。
- 下一步：先取得有效 CI 执行结果；随后继续 Val 的 radix/sign Office 差分，不对未有规范证据的符号组合擅自定行为；再扩展 P4-05 的错误编号覆盖矩阵。

## 2026-12-02 — P4-05 Err.Raise 可选参数状态继承

- 对照 MS-VBAL 6.1.3.2.1.2 Raise 规范，发现现有 Err.Raise 每次都把未传入的 Source、Description、HelpFile、HelpContext 重置为空/零，与 VBA 的 Err 状态继承规则不符。
- 现在只把 MissingKind 视为未提供参数；未提供参数继承当前 Err 状态。Empty 是显式传入值，会经过正常 Let-coercion 并覆盖旧值。新 Description 仅在未提供且当前 Err.Description 仍为空时，才回退到已知 VBA 错误目录或应用定义错误文本。
- 新增两组直接运行时回归：遗漏参数继承旧元数据；显式 Empty/0 清除旧元数据。现有 Err.Raise 默认错误描述、vbObjectError、溢出不修改状态等测试保留。
- 实现提交：0e1959bfbe5a59cd685607ad261c25bd2e16ef9e；测试提交：00493e8ddfcafd06cf158babd8c525c6ffde1708。
- 规范依据：MS-VBAL Raise 说明未指定参数时，Err 对象中尚未清除的属性值用于新错误；Microsoft Learn Err object 说明 Clear 与 Resume Next/Exit 相关状态清理行为。
- CI Run 46887773061 初次与 Attempt 2 重跑均失败；两次 Job 都未分配 Runner（runner_id=0、steps 为空），没有执行 Go 检查。需要 Runner 服务恢复后再次验证。
- 本轮不增加完成数，进度仍按 342/522（65.5%）记录，等待有效 CI 验收。
- 下一步：继续 Err.Raise Number 范围、vbObjectError 自定义错误及 Error(number) 规则矩阵；再补充 Err 状态在 Resume/Resume Next/Exit Sub/Function 的清理生命周期端到端测试。


## 2026-12-03 — FileCopy / Kill 文件系统能力推进

- FileSystem 保持只读基础接口不变，新增可选 FileSystemMutator（CopyFile / RemoveFile），以能力接口方式开放文件变更，避免破坏既有 provider。
- 注册 VBA FileCopy 与 Kill 内置函数；参数、路径、目录、能力缺失及 provider 错误均有明确处理。
- 增加测试文件 builtin_filesystem_test.go，覆盖复制/删除、源文件缺失、目录拒绝、目标已存在和只读 provider。
- 实现提交 e7c5491aa6885ab3f2c8c29dae3a52eff7bd8256；测试提交 41639b7e382ed658cc8255dcd588c394b5244564。
- CI 尚未有效验收：实现 Run 46977518368 无 steps；测试 Run 46977543312 当时仍 queued。任务暂不计入完成数。
- 已知限制：Kill 暂不支持 * / ? 通配符；后续需设计可枚举、可删除的可选 provider 能力并补充语义测试。
- 后续优先级：先确认当前 CI Runner 是否恢复；再实现 Kill 通配符删除、FileCopy 目标路径冲突/目录语义；继续 P4 跨过程 Resume 的生产逻辑，而不是仅增加测试覆盖。


## 2026-12-03 — FileCopy / Kill 文件变更能力扩展

- 基础 FileSystem 继续保持只读；FileSystemMutator 是可选扩展，负责 CopyFile / RemoveFile。
- FileSystemPatternMutator 是另一个可选扩展，负责 Kill 的 * / ? 通配符删除；模式解释、目录隔离、权限和沙箱由 provider 决定。
- FileCopy 先 Stat 源路径，拒绝不存在路径和目录源，再调用 provider 复制；Kill 单路径拒绝目录，通配符调用 provider 批量删除。
- 测试覆盖复制/删除、通配符、无匹配、缺失源、目录源、目标冲突、只读 provider 能力拒绝。
- 最近提交：实现 e7c5491aa6885ab3f2c8c29dae3a52eff7bd8256、6cec44446e449188860128c3e67dc4e89aeacb9e、e1fe3268d2b3fe92344823c4bb97d6cc92c582a8；测试 41639b7e382ed658cc8255dcd588c394b5244564、ac3915008c6487ab58fa8f426384d0427dd5c7f0、63b8d6a16f3d8af6928e46d48bf8a3aec0e53bde。
- Actions 当前无法给出有效执行记录：Jobs 返回 steps=null，不能据此宣称 Go 测试通过；该批未计入验收完成数。
- 下一步先在 Runner 可用后验证整仓，再扩展文件系统 provider 契约测试；P4 跨过程 Resume 的生产逻辑仍是下一项核心工作。


## 2026-12-03 — MkDir / RmDir / ChDir 与 Dir 游标修复

- 新增可选 FileSystemDirectoryMutator（MakeDir、RemoveDir、ChangeDir），实现 VBA MkDir、RmDir、ChDir；RmDir 先校验目标为目录，ChDir 先校验目标为目录，具体创建/非空删除/工作目录切换规则由 provider 执行。
- 保持 FileSystem 只读基础接口不变，所有文件系统能力仍由注入式 provider 提供，不直接访问宿主 os.*。
- 修复 Dir 新 pathname 搜索失败后旧 cursor 残留的问题：新搜索在参数验证前清除旧游标。
- 测试覆盖目录创建/删除/切换、非空目录错误、文件路径拒绝、缺少可选能力、Dir 非法 pattern 后不再返回旧枚举结果。
- 实现提交 dc19be88、2c00ca25；测试提交 fa037128、15db5ed4。
- 尚未获得有效 Actions Runner steps；本批 gofmt / go test / go vet 未能确认，不计入验收完成数。
- 后续：先取得有效 CI 验收，再继续完善 Dir 属性组合、目录遍历边界和跨过程 Resume 的生产逻辑。


## 2026-12-03 — Dir("*.*") 扩展名通配符边界

- 修复 Windows 风格 Dir("*.*") 对无扩展名文件的漏匹配：将该精确模式归一化为 "*"。
- 新增测试目录项 README（无扩展名），验证 Dir("*.*") 连续枚举时能返回该文件。
- 提交：实现 3cacf40c；测试 b40d6e9d；测试断言修正 e4b27eb6。
- CI 尚未提供可执行的 job steps；测试未验收。


## 2026-12-03 — ChDrive / CurDir(drive) 能力扩展

- 在 `FileSystem` 基础接口之外新增可选 `FileSystemDriveMutator`：`ChangeDrive` 与 `CurrentDirForDrive`。
- 注册 `ChDrive`，接受一个盘符字母或字母加冒号，规范化为大写字母后交给 provider；不支持驱动器的 provider 会返回明确能力错误。
- `CurDir()` 与 `CurDir("")` 保持既有行为；`CurDir("C")` / `CurDir("C:")` 通过可选 provider 能力查询指定盘符的当前目录。
- 新增测试覆盖 ChDrive 切换、CurDir 无参/指定盘符、大小写和冒号规范化、非法盘符、provider 未知盘符。
- 提交：实现 `0e9686aec10a6fd888d5d03390e6c270eecc3f23`；测试 `31f8aa7f6577a1877a1f446559e8ad0341456215`。
- 尚未获得有效 Actions job steps；不得宣称 gofmt / go test / go vet 通过。
- 下一步：取得 CI 可执行日志；复核 Dir 属性过滤和路径分隔符/相对路径语义，再继续 P4 跨过程错误恢复生产逻辑。

- 后续修正与格式提交：`7c515874319dc8531d4e93a8a11c6888cbbd3e52`（CurDir 错误变量作用域）、`463566dc082b3737897cf688581ef85d62b77b6b`（实现格式整理）、`34e9b38c24bb26a1a83ee2576252631f752fedf4`（测试格式整理）。
- 最新 Actions Run `46987691155` 对应测试提交，但 Job steps 为空；尚无可核实的 gofmt / go test / go vet 执行结果。


## 2026-12-03 — Dir 目录属性一致性修复

- `VBAFileEntry` 有两种目录表达：`IsDir` 和 `Attributes` 中的 `vbDirectoryAttr`。旧逻辑只依据 `IsDir` 过滤目录；现统一以 `entry.IsDir || (entry.Attributes & vbDirectoryAttr != 0)` 判定目录。
- 新增 `TestDirDirectoryAttributeIsHonoredWithoutIsDirFlag`，验证仅靠属性位识别目录，并验证未请求 `vbDirectory` 时不返回该目录。
- 实现 commit `00369f3a7cc25a2719fc329def55a97683f15660`；测试 commit `ec042c7840d0809c0b239df558c7c5c405500d36`。
- CI 尚未取得有效执行步骤或日志；Run `46989840156` queued，Run `46989833450` failed without useful steps. 不得声称测试通过。
- 下一步优先检查 Go 1.23 workflow 的实际失败原因/runner 分配状态，再推进 Dir 路径语义和 P4 Resume 执行流程。


## 2026-12-03 — P6 Dir 路径解析委托给 Provider

### 本轮交付
- 新增可选接口 `FileSystemDirPathResolver.ResolveDirPath(pathname)`。Dir 枚举优先由 Provider 解析原始 VBA 路径，返回 Provider 命名空间目录和文件名模式；未实现接口的 Provider 保留旧的通用路径拆分行为。
- 这样可以支持 Windows 盘符、UNC、虚拟文件系统及 Office 自有存储路径，而不让解释器用宿主 `path/filepath` 规则破坏路径身份。
- 新增测试覆盖 Windows 反斜杠路径原样传递、自定义目录命名空间，以及 Provider 解析错误后旧 Dir cursor 不会残留。

### 提交
- 实现：`3ffb89a545eb139ad247e09ea9557a2bcfd2e000`
- 测试：`80f2eb98c192ab485af2a0b7bb53d8708eab91bd`
- 测试路径字面量修正及状态文档随后提交；以 GitHub main 最新提交为准。

### 验证边界
- 最新已查询的 Actions run `46989909935` 对应 Job `143853748970`，状态 failure，但 jobs 响应无 runner_id、steps、logs_url；单独查询 steps 也返回空数组，无法确定失败原因。
- 本轮尚未获得可执行 Runner 的 gofmt、`go test ./...`、`go vet ./...` 结果，不得标记为通过。

### 下一步
- 为 Dir 补齐 VBA 通配符规则（特别是数字占位符 `#`、字符集/反向字符集）并明确跨平台大小写与排序行为；需用官方 VBA 语义/Office 差分测试校准，避免把 Go `path.Match` 当作 VBA 规则。
- 继续 P4 错误处理边界审查，优先定位并修复生产执行逻辑问题，而不是仅增加重复测试。


## 2026-12-03 — P6 Dir 通配符扩展

### 本轮实现
- 新增 `matchVBADirPattern`，支持 VBA Dir 常见模式：`*`、`?`、`#`、`[abc]`、`[a-z]` 和 `[!abc]`。
- `#` 转换为单个 ASCII 十进制数字匹配；VBA 反向字符集 `!` 转换为 Go `path.Match` 的 `^` 形式。大小写不敏感策略保持不变。
- 新增数字、字符范围、反向字符集、大小写与 malformed class 测试。
- 这属于 VBA Dir 常见 wildcard 子集适配，不宣称覆盖 Windows 旧式 DOS 8.3 alias / 扩展通配符的全部历史规则；需要 Office 差分环境进一步验证。

### 提交
- 实现：`3d5a510e30ce23655ca24eb7bbbcf10e6ca02db9`
- 测试：`ed95101cabb06c82472783ed09cfdfe33d1f4250`

### 验收
- 本轮未获得本地 Go 执行环境或有效 Actions Runner 步骤，尚不能声明 gofmt、`go test ./...`、`go vet ./...` 通过。
- 最近 CI Job 仍以 runner 未分配、steps 为空的形式结束；需要修复/恢复 Runner 后做完整验收。

### 下一步
- 对 `Dir` 模式语义补充 VBA 官方文档 / Windows Office 差分用例，尤其确认反向字符集与边界转义行为。
- P4 继续检查 `Err` 状态跨过程恢复；重点观察 `invokeProcedureDeclaration` 对调用者 `Err` 对象状态的继承/清除策略，避免只看控制标志的保存恢复而忽略 Err 对象生命周期。


## 下一轮交接 — P4-28 ByRef 异常退出

- 当前 main 已新增 `internal/interpreter/procedure_error_state_test.go`。
- 覆盖：标量 ByRef 在 callee 修改后 Err.Raise；两层过程转发的 ByRef 动态数组在最内层修改后 Err.Raise；调用方 On Error Resume Next 捕获；Err Number/Description/Source 保留；调用帧、调用栈、变量环境和 Resume Next 状态恢复。
- 相关提交：`b8bd1f54567b088d1319dff66c354da6f3d1c86f`、`293f4c4e126205c32c6a76c2aec62ac54c17db3b`。
- 尚未运行 Go 测试。下一步先核对测试代码是否可编译、查看最新 Actions Job 是否真正分配 Runner；如 CI 仍无 steps，继续静态检查并避免声称通过。
- 若回归通过，继续扩展 UDT 字段 ByRef、ByRef 参数转换失败前后写入边界，以及 Resume / Exit handler 后 Err 属性时序。只有确认生产代码存在语义缺陷后再修改执行逻辑。


## 2026-12-03 — P4-28 ByRef UDT 异常退出回归扩展

- 在既有标量与动态数组 ByRef 异常退出测试之外，新增 UDT ByRef 多层转发场景：最内层过程修改 UDT 字段后执行 Err.Raise，最外层调用方通过 On Error Resume Next 捕获。
- 验证调用方 UDT 字段仍保留已完成的写入，并检查 Err.Number / Description / Source 以及调用深度、执行深度、调用栈、变量环境和 Resume Next 状态恢复。
- 测试提交：`0b572db3d61f90e517e44d12e2adee48691cdc53`。
- 本项仍待有效 Go CI 执行与 Office VBA 差分；不提前计入已验收任务数。


## 2026-12-03 — VBA SetAttr 继续开发

- 已在 main 增加 provider-backed `SetAttr(pathname, attributes)`。
- 新增可选 `FileSystemAttributeMutator`，保持原 `FileSystem` 接口兼容；宿主 Provider 执行实际属性修改并负责路径沙箱。
- 当前允许的可变属性位为 ReadOnly / Hidden / System / Archive；Directory / Volume / 未知位会被拒绝。
- 实现提交：`55fb52c53156e90ef08793d74b283f53889b9ef7`；测试提交：`35cffc1df80cba282da2e25ae576e35361c17fa7`。
- 尚未获得有效 GitHub Actions Runner 执行步骤，未确认 gofmt / `go test ./...` / `go vet ./...`；本项待验收。
- 下一步：复核 SetAttr 的 Office VBA 属性边界；继续推进文件系统标准函数，并保持所有宿主文件访问都通过注入式 Provider。


## 2026-12-03 — P6：Dir 文件属性筛选兼容修正

- 对照 Microsoft Learn VBA Dir 官方文档，修正只读、隐藏、系统、目录属性筛选。
- 默认不返回带 ReadOnly / Hidden / System / Directory 属性的条目；对应属性标志用于在普通文件基础上扩展匹配。
- vbVolume 为独占筛选：只请求 vbVolume 时只返回卷标；与其他属性组合时忽略 vbVolume。
- vbArchive 不属于 VBA Dir 的属性参数集合；普通归档文件仍按普通文件匹配，Dir 显式传入 32 会报错。
- 新增只读/隐藏/卷标组合回归测试，并更新原先错误期待只读文件默认返回的测试。
- 提交：实现 `b12c9cc`、`6594235`；测试 `4cd963e`、`cab901a`、`d9f9848`。
- 尚无有效 Actions Runner 日志；未确认 gofmt、`go test ./...`、`go vet ./...`。本项待验收。
- 规范来源：Microsoft Learn Dir function、Dir/GetAttr/SetAttr constants。
- 下一步：继续核对 Dir 的排序、路径匹配、重入限制及跨平台行为；再补齐 VBA 文件操作错误编号。


## 2026-12-03 — P7：文件系统 Provider 错误映射

- `MapExecutionError` 新增 io/fs sentinel 映射：`fs.ErrNotExist` → VBA 53、`fs.ErrExist` → VBA 58、`fs.ErrPermission` → VBA 70。
- 在 runtime 错误目录加入规范错误描述。
- 宿主显式 HostError.Number 仍具有最高优先级；Number=0 时可按 cause 分类，同时保留宿主 Description、Source、HelpFile、HelpContext。
- FileSystem Provider 文档要求包装 io/fs sentinel，或通过 `runtime.NewHostError` 提供明确的宿主错误编号及元数据。
- 实现提交：`163a8ef`、`504e11e`、`6c5a6a8`；测试提交：`9c04321`、`148109a`。
- 尚未获得有效 Runner steps/logs；未确认 gofmt、`go test ./...`、`go vet ./...`。
- 下一步：将错误映射扩展到文件句柄操作，并以真实执行脚本验证 `On Error Resume Next` 下的 `Err.Number`、`Err.Description` 和 HostError 元数据。


## 2026-12-03 — P8：文件句柄错误与 Err 状态

- VBA 错误目录新增 52（Bad file name or number）、55（File already open）、62（Input past end of file）。
- 文件句柄未打开、文件号无效映射到 52；重复打开已占用的 VBA 文件号映射到 55。
- `Input #` / `Line Input #` 读到 EOF 时转换为 VBA 62。
- 增加真实解释器脚本回归：`On Error Resume Next` 后读取到 EOF、重复 Open 文件号、调用 `EOF(99)`，再读取 `Err.Number` / `Err.Description`。
- 实现提交：`6f162dc`、`754f7f1`、`4e0ade9`、`5eae97b`、`de2fa70`、`779052a`、`539c074`；测试提交：`b3b3fb7`、`896f3fb`。
- 未获得有效 Actions Runner steps/logs；尚未确认 gofmt、`go test ./...`、`go vet ./...`。
- 下一步：补齐 Open 模式/权限组合的标准 VBA 错误分类，并核查文件读写失败、短写、随机记录越界的错误号及 Resume Next 行为。


## 2026-12-03 — P9：文件模式与短读写错误映射

- 增加 VBA 54 Bad file mode、61 Disk full；将 `io.ErrShortWrite` 映射到 61，将 `io.EOF` / `io.ErrUnexpectedEOF` 映射到 62。
- Open 模式/访问组合非法、Input 写入、Output 读取、Binary/Random 操作模式不匹配，映射为 54。
- Binary Get 短读错误映射为 62；Print#/Put 的底层短写由 `io.ErrShortWrite` 映射为 61。
- 增加错误号表测试、文件模式集成测试及 Binary Get EOF 断言。
- 主要提交：`5258194`、`0fa1511`、`aa842a1`、`2209da4`、`165c514`、`53c04a7`、`78417f9`、`98b30f4`、`b0fa2a1`、`908c8be`。
- 未执行本地 Go 验证；CI 必须确认 runner 实际执行 gofmt、`go test ./...`、`go vet ./...`，否则保持待验收。

### 下一步

1. 为 Put/Print# 构造短写与底层写入失败 Provider，验证 61 与 HostError 显式编号优先级。
2. 为 Close/Append seek/Size/Seek 失败建立 Provider 错误矩阵，避免未分类 I/O 错误全部落入应用程序错误。
3. 复核 Random Get/Put 记录长度、越界与文件扩展行为，确认 Office VBA 的真实错误号和部分写入语义。
4. 对 Open 的 Shared/Lock/Access 参数补齐语法层与运行时层语义；避免只做错误号而未覆盖实际共享控制。

- 最新追加 Provider 级短写回归：通过包装 Stream 模拟 `Write` 返回部分字节且无底层错误，覆盖 `WriteFileNumber` 与 `PutFileBytes` 到 VBA 61 的映射；测试未执行，待有效 CI。


## 2026-12-03 — P10：Close 文件句柄清理确定性

- `Close` 无参数时按 1..511 数值顺序关闭所有句柄，避免 map 遍历造成关闭顺序不稳定。
- 仍遵循尽力关闭策略：某个 Close 失败后继续关闭其他句柄；失败句柄保留，成功句柄移除。
- 新增 Provider 跟踪测试覆盖确定性顺序、失败继续和失败句柄保留。
- 修复 `context.go` 随机数成员附近的异常字面量换行；未将源文件修复等同于编译验收。
- 提交：`298cd7d`、`d22c1cb`、`f44a72b`。
- CI 尚未提供真实 Go 执行步骤；本项待验收。

### 下一步

1. 为 Close / Seek / Size / Append 定位失败补充 HostError 与 io/fs 分类测试。
2. Open 语法增加 Lock/Shared 参数模型之前，先定义 Provider 可选共享锁能力，保持旧 FileSystemIO 实现兼容。
3. 复核 Random Get/Put 越界、短记录与部分写入行为，尤其避免将随机文件记录 EOF 与文本 Input EOF 混为同一错误语义。

- 后续完整修复了 `context.go` 中最后一处字面量 `\
`，最新提交 `3ae3a41`；重新检查该文件后未发现残留的字面量换行转义。该检查仅验证文本修复，不替代 Go 编译。


## 2026-12-03 — P11：Line Input 前瞻回退与文件查询错误传播

- `Line Input #` 在 CR 后前瞻读取非 LF 字节时，若 Seek 回退失败，现返回错误而非忽略错误造成数据丢失；前瞻读取的非 EOF Provider 错误也向上传播。
- `EOF` / `LOF` / `Loc` / `Seek` 对 Provider Seek/Size 失败添加文件号和操作上下文，并保留 `%w` cause 链，供 `errors.Is`、`HostError` 和 VBA 错误映射使用。
- 新增 CR 回退失败注入测试，以及 LOF/EOF 权限错误映射 70 测试。
- 提交：`40e63a1`、`338cd8e`、`0e2af0c`。
- 未获得有效 CI Runner steps；本轮未确认 gofmt、`go test ./...`、`go vet ./...`，不计入已验收数。

### 下一步

1. 检查 `ReadLineFileNumber` 的 CRLF 前瞻在 Provider 返回 `n>0, err!=nil` 时的字节语义与恢复策略。
2. 为 Seek/Size/Close 注入 HostError Number、Description、Source 测试，确保宿主元数据在上下文包装后仍保留。
3. Open 的 Shared/Lock 参数需增加 AST 模型和可选 Provider 能力接口，避免破坏既有 FileSystemIO 合约；按微软 VBA 语法与共享语义分阶段接入。


## 2026-12-03 — P12：HostError 包装保真与 Random 记录边界测试

- 增加 HostError 经多层 `%w` 包装后的元数据保真测试：分类型 HostError 保留宿主描述和 Help 元数据；显式非零 Number 不被底层 cause 覆盖。
- 增加 Random 记录偏移溢出测试，以及短记录 Get 的 EOF 错误号映射测试。
- 提交：`5d2128e`、`bcf52b5`、`23f719c`。
- Actions 最近运行 `47016308748` 返回 job `steps=null`；日志接口也未提供可读日志，无法定位实际失败阶段。本轮未宣称测试通过。

### 下一步

1. 继续检查 Random Get/Put 的文件位置和短写 Provider 故障注入。
2. 将 HostError 保真测试扩展到真实 Close/Seek/Size 调用路径，而不只测统一错误映射器。
3. 解决 Actions runner 可观测性，确保测试结果有实际执行证据。
4. 再推进 Open Shared/Lock：先查证 Microsoft VBA 语法与共享锁语义，再设计可选 Provider 能力接口，不破坏现有 FileSystemIO。


## 2026-12-03 — P13：Provider HostError 真实调用链与 Random Put 短写

- 使用可注入 Close / Seek / Size / Write 错误的 Provider stream，新增真实文件 API 调用链测试。
- Close 显式 HostError 440 保留 Number、Description、Source、HelpFile、HelpContext 和 cause。
- Seek、LOF 的 HostError.Number=0 按 `fs.ErrPermission` 映射为 VBA 70，同时保留宿主描述和 Help 元数据。
- Random `PutFileRecord` 短写返回 `io.ErrShortWrite` 并映射 VBA 61。
- 提交：`e8ef0c0`、`382d270`、`668332b`。
- 当前无有效 CI steps / logs，未执行测试验收，不计入已验收数。

### 下一步

1. 核验 `ReadLineFileNumber` 在 Reader 返回 `n>0, err!=nil` 时的字节消费语义，并增加 Provider 测试。
2. 检查 Open AST 与 Parser 的 Lock/Shared 语法扩展点，先查官方 VBA 语法和共享模式定义。
3. 为 Random 文件定位、LOF Long 边界、Put 失败后的文件位置增加端到端测试。
4. 排查 Actions run 为何没有 steps/logs；workflow YAML 本身配置了 checkout、setup-go、gofmt、go test、go vet，但目前不能确认 runner 是否真正启动。


## 2026-12-03 — P14：Provider 错误调用链与 Line Input 前瞻边界

- P13 增加真实 Close / Seek / LOF 调用路径的 HostError 元数据保真测试，覆盖显式 440 与基于 `fs.ErrPermission` 分类的 VBA 70。
- 增加 Random `PutFileRecord` Provider 短写映射 VBA 61 测试。
- 增加 Reader 合法返回 `n>0, io.EOF` 的 Line Input lookahead 测试，验证 CR 后非 LF 字节回退后仍能由下一行读取。
- 提交：`e8ef0c0`、`382d270`、`668332b`、`96b123c`、`ee66960`、`7ffb3d9`。
- 仍无有效 Actions steps/logs，尚未验收。

### 下一步

1. 检查并补充 CR lookahead 返回 `n>0, non-EOF error` 时的回退与错误传播测试。
2. 核查 Random 记录写入部分失败后的文件位置和重试行为。
3. 查证微软 VBA Open 的 Shared / Lock 参数语法与语义，再确定 AST 和可选 Provider 接口。

## 2026-12-03 — 文件元数据目录标志统一

- 新增内部辅助函数 `vbaFileInfoIsDir`，统一识别 `VBAFileInfo.IsDir` 与 `Attributes & vbDirectoryAttr` 两种目录表达。
- 修正 FileLen、FileCopy、Kill、目录管理等依赖目录判断的内置函数，避免 Provider 只设置 VBA Directory 属性位时被误判为普通文件。
- 新增集成回归：仅通过 `vbDirectoryAttr` 标识的目录必须被 FileLen、FileCopy、Kill 拒绝；Kill 不得删除该目录，FileCopy 不得复制该目录。
- 实现提交：`5f1f5ccfb4c7a1ad3ccdeb5781d434623a068a13`；测试提交：`148ab2fc27d6024ccb132d1a63ca9006ffc1489d`。
- 尚未取得有效 Go Runner 执行记录；本项未宣称 gofmt、`go test ./...` 或 `go vet ./...` 通过。
- 下一步：审查所有 FileSystem 元数据消费者是否统一使用该判定；补充 Provider 错误矩阵及 Open Shared/Lock 的可选能力设计，并在 Runner 恢复后执行全仓验收。


## 2026-12-03 — 文件目录属性消费点回归扩展

- 扩展 `builtin_filesystem_test.go`：目录 Provider 元数据仅设置 `vbDirectoryAttr`、不设置 `IsDir` 时，验证 `GetAttr` 返回目录属性位，`RmDir` 能正确删除目录，`ChDir` 能正确切换到该目录。
- 同步修正测试用 `testFileSystem` 的目录识别方式，使其与 Provider 元数据契约一致，避免测试替身自身只认 `IsDir` 而掩盖解释器行为。
- 本轮未修改生产逻辑；前一轮 `vbaFileInfoIsDir` 的统一判断已覆盖上述路径。本次新增回归用于锁定 GetAttr / RmDir / ChDir 的行为。
- 测试提交：`2994068`。CI 仍需取得真实 Runner 执行步骤后才能验收；未宣称 gofmt、`go test ./...` 或 `go vet ./...` 通过。

### 下一步

1. 继续审查 FileSystem 元数据与 Provider 行为边界，重点检查 `Kill` 的通配符删除与目录条目过滤是否统一识别属性位。
2. 设计 Open 的 Shared / Lock 扩展时保留现有 `FileSystemIO` 源码兼容性，通过独立可选能力接口实现。
3. 处理 Actions Runner 未分配问题，取得有效的测试执行证据。


## 2026-12-03 — Kill 通配符目录安全契约

- 明确 `FileSystemPatternMutator.RemoveFiles` 的 Provider 契约：通配符删除不得将目录作为普通文件删除；目录可由 `VBAFileInfo.IsDir` 或 `Attributes` 中的 `vbDirectory` 位表示。
- 更新测试 Provider 的通配符删除过滤逻辑，统一调用 `vbaFileInfoIsDir`。
- 新增 `Kill("*.txt")` 回归：普通匹配文件应删除，仅通过 `vbDirectory` 标识的 `directory.txt` 必须保留。
- 契约提交：`67fec55`；测试提交：`3652eb1`。CI 尚未提供真实 Runner 执行证据，不宣称测试通过。

### 下一步

1. Open Shared / Lock 语法和 Provider 扩展仍需按微软 VBA 定义核验后再实现。
2. 继续处理文件 I/O 的 Provider 故障注入和端到端错误状态验证。
3. 检查 Actions Runner 分配问题；在有效环境执行 `gofmt`、`go test ./...`、`go vet ./...`。


## 2026-12-03 — Open Shared / Lock 子句与访问组合约束

- 依据 Microsoft VBA Open 语法及 [MS-VBAL] 5.4.5.1，AST 增加 `VBAFileLock`，解析 `Shared`、`Lock Read`、`Lock Write`、`Lock Read Write`；未写锁子句时默认为 `Shared`。锁模式的外部访问语义由宿主实现定义，不在解释器中假定 OS 锁机制。
- 新增可选 Provider 扩展 `FileSystemIOLocking.OpenFileWithLock`。具备该能力的 Provider 会收到锁模式；旧 `FileSystemIO` Provider 继续支持未显式写锁子句的旧代码，以及无额外限制的显式 `Shared`；显式请求限制性锁模式时，如果 Provider 不支持扩展则明确报错，不静默忽略。
- 修正 `OpenFileNumber` 的 Access 组合校验：Input 仅允许 Read；Output 仅允许 Write；Append 允许 Write 或 Read Write；Binary / Random 保留 Read、Write、Read Write 组合。
- 新增解析器测试覆盖四种锁模式、默认 Shared 和非法 Lock 子句；新增运行时测试覆盖锁模式传递、旧 Provider 兼容边界、Input/Output/Append 的 Access 组合。
- 实现提交：`ead34e9`、`20c87ec`、`74db0cd`、`b66bf3a`、`b016098`、`76e8396`、`307393d`、`1592379`、`a3f2aa7`、`29890a5`。尚未取得真实 Go Runner 执行日志，不宣称测试通过。

### 规范参考

- Microsoft Learn — Open statement: https://learn.microsoft.com/en-us/office/vba/Language/Reference/User-Interface-Help/open-statement
- Microsoft Open Specifications — [MS-VBAL] 5.4.5.1 Open Statement: https://learn.microsoft.com/en-us/openspecs/microsoft_general_purpose_programming_languages/ms-vbal/29a62f38-5bf6-4e08-9dae-0094e377058b

### 下一步

1. 补充 `Lock` / `Unlock` 语句本身的语法和文件区间锁定能力（Binary 字节区间、Random 记录区间），继续复用独立 Provider 能力接口。
2. 核验并补齐 `Open` 缺省 mode clause（规范允许省略时默认为 Random）与 Len 在 Binary / 顺序文件模式下的规则。
3. 取得真实 Go 测试执行环境，运行 gofmt、`go test ./...` 和 `go vet ./...`。


## 2026-12-03 — Open 锁能力兼容性与格式整理

- 明确旧 `FileSystemIO` Provider 在默认 Shared 与显式 Shared 下均可继续工作；只有 `Lock Read` / `Lock Write` / `Lock Read Write` 等限制性模式需要 `FileSystemIOLocking`。
- 完成 AST / parser 字段格式整理，相关提交：`7e49ddc`、`d692e79`、`5a6370d`。
- 当前最新 Actions Run `47019623173` 查询时处于 queued，之前失败 Run 仍显示 runner_id=0、steps=[]；需继续观察是否分配 Runner。


## 2026-12-03 — Append 缺省 Access 语义修正

- 按 [MS-VBAL] 5.4.5.1 的隐含 Access 表，Append 未指定 Access 时应默认为 Read Write（Output 才默认 Write）。修正 parser 原先将 Append 默认成 Write 的行为。
- 新增 parser 测试和解释器源码集成测试，验证 `Open ... For Append As #n` 的句柄 Access 为 ReadWrite。
- 提交：`7093b81`、`83c2a08`、`764d917`。CI 尚未获得真实 Runner 执行步骤。

### 下一步续接（2026-12-03）

- Open parser now accepts omitted `For <mode>` and defaults to `Random`; omitted Access defaults to `Read Write`. The interpreter already assigns Random's default record length of 128, so this path is exercised end to end.
- Added parser cases for omitted mode with no extra clauses, `Shared`, and explicit `Access Read Write`; added interpreter coverage asserting Random / ReadWrite / 128.
- Commits: parser `176b6c0`; parser tests `14a0dfc`; interpreter integration test `69e22f8`.
- Validation remains pending: no local Go toolchain execution in this session. Check Actions for a real runner before claiming tests pass.
- Next implementation batch: add `Lock #` / `Unlock #` AST, parser, execution and optional provider range-lock capability. Preserve exact-pair matching and close-time lock cleanup; sequential Input/Output/Append modes treat range locks as whole-file locks per MS-VBAL.

### Open Len 规范边界补充（2026-12-03）

- `Open ... For Binary ... Len = expr` 按 MS-VBAL 忽略 Len，解释器不求值该表达式；新增测试确保未声明变量也不会因此触发错误。
- Random 模式显式 Len 的上限从错误的 Long 上限修正为 VBA 规范上限 32767；新增 32768 拒绝及不残留文件句柄测试。
- 当前 Provider I/O 契约尚未暴露顺序文件的缓冲区大小配置，因此 Input/Output/Append 显式 Len 仍明确报告暂不支持；不能将其误认为已完整实现。后续应扩展可选 Provider 能力，而不是静默忽略。
- 实现提交：`cb01cba`；测试提交：`b97f1e9`。


### Lock / Unlock 范围锁第一阶段（2026-12-03）

- 新增 AST：`LockFileStatement`、`UnlockFileStatement`、`FileRecordRange`。
- Parser 支持 `Lock [#] filenumber` / `Unlock [#] filenumber`，可选 `, record`、`, start To end`、`, To end`（省略 start 默认 1）。
- Interpreter 将范围表达式 Let-coerce 为 Long，校验 1 <= start <= end；Random 模式解释为记录范围，Binary 模式解释为字节范围。
- 新增可选 `VBAFileRangeLocking` stream capability，不改变原 `VBAFileStream` / `FileSystemIO` 接口。provider 负责实际 OS/宿主锁机制；`(0,0)` 表示整文件锁，Close 必须释放该 stream 所有锁。
- Interpreter 跟踪每个 file number 的活动锁，支持多个同时存在的区间；Unlock 区间必须与同一 file number 上之前 Lock 的起止范围完全一致。无范围 Unlock 清除该 file number 的全部锁。
- Input / Output / Append 按 VBA 规则忽略区间并锁定整文件；Random 区间为记录号，Binary 区间为字节位置。
- 新增 parser 测试和 interpreter 测试：单点/区间/省略起点语法、Lock/Unlock 配对、整文件和顺序模式、范围倒置、重复 Lock、Unlock 不匹配。
- 规范依据：[MS-VBAL] 5.4.5.4 / 5.4.5.5；Microsoft Learn Lock/Unlock。
- 本阶段尚未完成 CI 验收；未执行本地 `gofmt` / `go test ./...`。下轮优先核对 parser / runtime 测试与 CI，再补充 provider 不支持能力和 Close 锁清理边界。

- Follow-up tests added after the initial Lock/Unlock batch: omitted-start range (`Lock #n, To end`) defaults to 1, and closing a file releases all provider-side ranges. Latest test commit: `22a95bf`.

- 规范复核追加修正：Binary 模式 Len 不仅不求值，也不再错误调用 Random 记录长度 setter；Input/Output/Append 的 Lock/Unlock 区间参数按规范视为不存在，且不求值其表达式。新增未声明变量用例覆盖顺序模式锁语义。相关提交：`2598d7e`、`19e04f7`、`2ec72c5`。


### Name 文件重命名语句（2026-12-03）

- 新增 AST `RenameFileStatement`；Parser 支持 `Name oldPath As newPath`，并拒绝缺失 As / 新路径的输入。
- 新增可选 Provider 能力 `FileSystemRenamer`，由宿主处理路径解析、同卷约束、目标存在策略及沙箱权限，不向解释器暴露 OS 路径。
- Interpreter 执行前校验源/目标路径非空，并拒绝重命名当前仍由 VBA file number 打开的源文件（映射 VBA 55）；provider 负责源存在、目标冲突和具体 rename 操作。
- 新增 Parser 与 interpreter/provider 集成测试，覆盖正常重命名、打开文件拒绝、目标已存在错误。
- 提交：AST `d20bd32`、Parser `c2b5d17`、Provider `5b4ba0d`、Interpreter `6b5b766`、测试 `330ce7a`、测试导入修正 `0da81c8`。
- 未运行本地 Go 测试；等待 GitHub Actions 实际执行。下一步：补 Name 路径/卷语义与错误号映射，再实现文件属性与时间能力的边界校验。

- 规范复核补充：`Name` 的 old/new pathname 不得为空，也不得包含 `*` / `?` 通配符；违反时包装 `ErrBadFileNumber`（VBA 52）。新增 wildcard / 空路径错误映射测试。提交：`fdd2867`、`f7bf1b4`。
- Microsoft Learn 说明 `Name` 的目标名不能已存在、不能用于打开文件，且不接受通配符；目标冲突和平台/卷限制由 `FileSystemRenamer` Provider 实施，Provider 应返回 `fs.ErrExist` / `fs.ErrPermission` 等可映射错误。


## 2026-12-03 — Name 语句的 Provider 路径身份

- 新增可选 FileSystemPathIdentity 能力，由文件系统 Provider 定义 SameFilePath，避免解释器用字符串完全相等判断打开文件身份。
- Name old As new 的打开文件保护现在优先调用 Provider 的路径身份策略；未实现该能力的 Provider 保持原有精确字符串比较，接口兼容。
- 新增回归测试：Provider 将反斜杠/正斜杠和大小写映射为同一逻辑路径时，Name 必须识别该文件仍处于打开状态并拒绝重命名。
- 提交：437d451（Provider capability）、41c6559（Interpreter 接入）、720cd82（回归测试）。
- 验证边界：本轮尚未获得可确认的 Go 1.23 CI 成功结果；未声称 gofmt、go test ./... 或 go vet ./... 已通过。此项属于实现与测试已提交、待自动化验收。
- 兼容边界：Provider 必须对自己的路径命名空间实现身份比较；解释器不自行调用宿主 filepath.Clean，避免破坏虚拟路径、UNC 或区分大小写文件系统语义。


### 下一轮建议

1. 查询本轮代码提交对应的 Actions run；如果仍然没有实际 Runner/步骤，修复 workflow 触发配置或 runner 资源问题，但不要把无步骤失败误判成 Go 测试失败。
2. 为 Name 补充 Provider 缺失 Rename capability、源文件缺失、目标已存在、目录重命名和 Provider 路径身份差异的测试矩阵。
3. 继续完善文件系统错误语义：Provider 应使用 io/fs 标准错误或 runtime.NewHostError，确保映射为正确 VBA Err.Number；核对 52/53/55/58/70/74/75 的现有映射后再改动，避免重复错误注册。
4. 后续仍以 Provider capability 接口承载路径、卷、沙箱和平台差异，不把宿主 OS 路径规则写进解释器核心。


### 2026-12-03 后续批次：文件系统错误编号

- ErrDifferentDrive 映射 VBA 74；ErrPathFileAccess 映射 VBA 75。FileSystemRenamer 契约要求 Provider 在对应场景包装这些 sentinel，宿主专属错误仍可使用 runtime.NewHostError。
- 新增 runtime_errors_test.go 的 74/75 描述与编号断言。
- 提交：43ff9ce、d57980a、5ed732f、50c5357。
- 继续时优先为 Name 建立 Provider 端到端错误映射测试，并检查 FileCopy/Kill/MkDir/RmDir/ChDir 是否把错误路径统一映射到 VBA 52/53/58/70/74/75。
- CI 仍无 Runner steps；当前不能宣称 Go 测试通过。

- 补充 runtime.VBAErrorCatalog 中 74/75 的规范名称和描述，确保 MapExecutionError 能取得稳定的标准描述，而不是仅返回 sentinel 的 Go 文本。提交：79f6108。


## 2026-12-03 — Name Provider 错误映射端到端测试

- 最新 main 提交：`ee5be410f3a2d62d70b157aa080b9414bc43d7a7`。
- 新增文件：`internal/interpreter/builtin_filesystem_rename_errors_test.go`。
- 测试覆盖 Name 语句完整调用路径中 Provider 错误到 VBA Err.Number 的映射：NotExist=53、Exist=58、DifferentDrive=74、PathFileAccess=75。
- 覆盖 FileSystemRenamer capability 缺失，以及显式 HostError 的完整元数据保留。
- 尚未实际运行 Go 测试；不要将已提交测试描述为已通过。

### 下一批建议

1. 扩展 FileCopy、Kill、MkDir、RmDir、ChDir、SetAttr 的 Provider 错误注入矩阵，确认每个入口保留 `%w` cause，并按 fs.ErrNotExist / ErrExist / ErrPermission / HostError 正确映射。
2. 复核 FileCopy 目标已存在、Kill 通配符无匹配、RmDir 非空目录等错误应由 Provider 还是解释器分类；不要把所有 Provider 自定义错误强行映射到同一 VBA 错误号。
3. 研究 VBA 76（Path not found）是否需要独立 Provider sentinel；只有能可靠区分“目标文件不存在”和“父目录不存在”时再引入，不能简单把所有 `fs.ErrNotExist` 从 53 改成 76。
4. 继续保持 FileSystem 能力可选扩展与既有接口兼容；所有 OS/虚拟路径、卷和沙箱细节归 Provider。
5. 查询新提交 Actions 的实际 job/steps；如果 runner 未启动，继续记录为平台执行问题，不能据此推断源码编译失败或成功。


## 2026-12-03 — 文件系统变更 Provider 错误矩阵

- 最新新增测试提交：`c7f5bc09d61894e70ebbf73bb04b2232b1cc8479`。
- 文件 `internal/interpreter/builtin_filesystem_mutation_errors_test.go` 覆盖 FileCopy、Kill、MkDir、RmDir、ChDir、SetAttr 的 Provider 错误传播及 VBA 53/58/70 映射；也覆盖 Kill 通配符路径和多层错误包装。
- 连同上一批 `builtin_filesystem_rename_errors_test.go`，Name 与常用文件系统变更入口已建立首轮错误矩阵。尚未执行 Go 测试，不可宣称通过。

### 后续实现重点

1. 检查各 Provider 错误接口的真实契约和 VBA 语义，尤其 Kill 无匹配、RmDir 非空、FileCopy 覆盖目标，不要仅凭测试替身错误文本决定错误编号。
2. 核查 VBA 76 Path not found 是否需独立 sentinel；需要保留 53 File not found 与 76 Path not found 的区分，不能直接重映射 `fs.ErrNotExist`。
3. 继续完善 Name 目录重命名、目标路径打开句柄及同卷约束的行为矩阵。
4. Actions 若仍以无 Runner / 无 steps 失败，记录平台状态；仍需寻找真实 Go 1.23 执行环境验证全仓。


### Name 跨驱动器行为校准

- Microsoft Learn 的 Name 语句文档说明：文件可以移动到不同驱动器；已有目录/文件夹只能在 oldpathname 与 newpathname 位于同一驱动器时重命名。不要把“跨驱动器”笼统等同于 VBA 74。
- Provider comment 已修正：仅在具体操作违反宿主适用的卷限制时返回 `ErrDifferentDrive`；文件跨驱动器移动若 Provider 支持则应允许。
- 参考：https://learn.microsoft.com/en-us/office/vba/language/reference/user-interface-help/name-statement
- 提交：`2c6f9ad357e6af2f42a6c4f4773444e3ba0814d8`。


## 2026-12-03 — VBA 53 / 76 路径错误区分

- 最新代码提交：`b27a38b730b0b0c66133c26c521699c99fa13c86`，新增 `internal/interpreter/builtin_filesystem_path_errors_test.go`。
- 新增 `ErrPathNotFound` → VBA 76，保留 `fs.ErrNotExist` → VBA 53；Runtime catalog 增加 76。
- `RmDir` 和 `ChDir` 对目标路径 Stat 失败且属于 `fs.ErrNotExist` 时，保留原始 cause 并追加 `ErrPathNotFound`；`MkDir` Provider 可直接返回 sentinel 指示父目录缺失。
- Microsoft Learn 76 文档列举 Open、MkDir、ChDir、RmDir 等路径解析失败场景：https://learn.microsoft.com/en-us/office/vba/language/reference/user-interface-help/path-not-found-error-76
- 重要：不要将所有 `fs.ErrNotExist` 全局改为 76；普通文件缺失仍为 53。对于 Open/FileCopy 等，Provider 应按操作上下文区分文件不存在与路径组件不存在。
- 本轮尚未成功执行 gofmt / go test / go vet。代码新增提交待 Go 1.23 实际执行验收。

### 下一轮建议

1. 审查 `Open`、`FileCopy`、`Kill` 的缺失路径分类：文件本身不存在 53，路径组件不存在 76；优先通过 Provider sentinel / HostError 明确表达，不猜测宿主路径。
2. 补充 FileCopy、Kill 对已打开文件的 VBA 55 行为。微软文档明确 FileCopy 与 Kill 操作打开文件会报错 55。
3. 校准 MkDir 目标已存在、RmDir 非空目录等 75/58 场景，优先允许 Provider 返回 HostError 指定精准 VBA Err.Number。
4. 追踪 Actions runner；当前历史失败 Job 的 `steps=null`、`logs_url=null`，不能据此判断源码通过或失败。


## 2026-12-03 — FileCopy / Kill 对打开文件返回 VBA 55

- 新增实现提交：`8cbcf59d793412ae6034c625d99b6baf2d067ca3`；回归测试提交：`69f175a904ab1c80c3b0dce9d43b90863f65e024`；修正测试 Provider 类型提交：`9130811181d8fa4c4e40083306e442d49563df0e`。
- `EvaluationContext.filePathIsOpen` 通过当前 openFiles 与 Provider 的 SameFilePath 能力判断路径身份。
- FileCopy 检查源和目标；Kill 普通路径检查目标；打开文件返回 ErrFileAlreadyOpen → VBA 55。
- Kill 通配符的具体匹配由 Provider 完成，FileSystemPatternMutator 契约要求 Provider 对任何命中的打开文件返回 ErrFileAlreadyOpen。
- Microsoft Learn 参考：
  - https://learn.microsoft.com/en-us/office/vba/language/reference/user-interface-help/filecopy-statement
  - https://learn.microsoft.com/en-us/office/vba/language/reference/user-interface-help/kill-statement
- 尚未实际执行 Go 工具链。

### 下一批建议

1. FileCopy/Kill 的 open-file guard 已覆盖直接路径；补充 wildcard Kill Provider 错误 55 的回归测试。
2. 继续完善 Open/FileCopy 的 53/76 分类：Provider 应在路径组件缺失时返回 ErrPathNotFound，在目标文件缺失时返回 fs.ErrNotExist。
3. RmDir 非空目录及 MkDir 已存在的 VBA 错误语义，需要结合 Office VBA 文档与 Provider HostError 契约继续校准。
4. 查询 Actions runner 结果；当前失败 Job 仍可能没有真实 steps，不能宣称测试通过。


### Kill 通配符打开文件错误测试

- 最新测试提交：`fe28ad2e7a073527bd77ae35baf44916fb7da4b4`。
- `TestKillWildcardPreservesProviderOpenFileError` 覆盖通配符 Kill 命中打开文件时 Provider 返回 `ErrFileAlreadyOpen`，映射 VBA 55。
- 目前直接路径由解释器基于 openFiles 和 Provider PathIdentity 预检；通配符匹配集合由 Provider 负责检测。
- 尚未运行 Go 测试。

### 2026-12-03 — Open 53 / 76 Provider 错误分类

- 新增 internal/interpreter/builtin_file_io_open_path_errors_test.go，覆盖 Open provider 返回 fs.ErrNotExist → VBA 53、ErrPathNotFound → VBA 76。
- 覆盖 %w 包装与 errors.Join 后仍保留 76 分类，并确认失败 Open 不会注册残留 file number。
- FileSystemIO 接口注释补充契约：Provider 必须区分目标文件缺失（53）与父路径组件缺失（76）；解释器不根据宿主路径字符串猜测，因为路径可能属于虚拟文件系统或 Office 存储适配器。
- 提交：测试 b993130；Provider 契约文档 117abbc。
- 尚未执行本地 Go 工具链；等待 GitHub Actions 有真实 Runner steps 后再确认测试结果。

#### 下一批

1. 为 Open 增加 parser-to-interpreter 的 Err.Number 集成覆盖，而不只调用 OpenFileNumber API。
2. 为 FileCopy 目标父路径、目标文件冲突建立区分测试；Provider 返回的错误必须保持语义。
3. 核验 MkDir 已存在与 RmDir 非空目录的错误号，结合 HostError 契约，不做全局 sentinel 猜测。
4. 继续检查 Lock/Unlock 失败后的本地锁状态与 Provider 状态一致性。

- CI 跟踪补充：提交 48f78e6 对应 Actions Run 47028445812 为 failure，但 Job Test (Go 1.23) 的 steps=null、logs_url=null，未进入可见的 checkout/setup-go/test 步骤；这不能作为源码测试失败的证据，也不能作为测试通过的证据。Workflow 配置使用 ubuntu-latest，后续需查明 Runner/平台级失败原因。


## 2026-12-03 — 文件系统端到端错误与锁状态回归（待验收）

### 本轮交付
- `TestOpenStatementPropagatesProviderClassificationToErrNumber`：从 VBA 源码经过 Lexer / Parser / Interpreter，使用 `On Error Resume Next` 读取 Err.Number；覆盖 fs.ErrNotExist → 53、ErrPathNotFound → 76、`%w` 与 `errors.Join` 包装，并验证失败 Open 不留下文件句柄。
- `TestFileCopyPreservesMissingDestinationPathClassification`：目标父路径缺失保留 ErrPathNotFound → VBA 76。
- `TestRmDirPreservesProviderSpecificNonEmptyDirectoryError`：非空目录错误由 Provider 显式返回 HostError 75，验证 Number / Description / Source / Cause 保留；不在解释器核心根据错误文本猜测目录非空的错误号。
- `TestLockUnlockProviderFailuresDoNotCorruptLocalLockState`：覆盖 Lock 失败不登记、Unlock 失败不删除、Unlock-all 失败不清空，以及 Provider 恢复后重试成功的状态一致性。

### 提交与验证
- 测试文件提交：`0bcd011c4929201ca4ef76c8f1ccdb1caaca9f12`。
- 清理 HostError cause 断言：`7129015e8613ceb3666ba11dd3bd898b638f0057`。
- 截至查询时，`7129015` 没有可见 GitHub Actions workflow run 或 combined status；未执行本地 gofmt / `go test ./...` / `go vet ./...`。不能声称测试通过，新增用例不计入完成率。
- 总体登记进度沿用 342/523（65.4%）；本轮仅增加待验收测试覆盖，未勾选开发计划任务。

### 下一批
1. 取得真实 Go 1.23 执行环境，运行 gofmt、`go test ./...`、`go vet ./...`；若 Actions 仍无 Runner，先定位 runner/平台层故障，不把空 steps 的 failure 当作源码失败。
2. 扩大 Open 集成矩阵：重复 file number、无效 file number、模式与 Access 组合、Len 求值/回滚，以及 Provider 返回显式 HostError 的 Err.Number 传播。
3. 继续补齐文件 I/O 语句端到端错误路径（Print/Input/Write/Get/Put/Seek）与 On Error / Err 状态交互。


## 2026-12-03 — Sequential Open Len Provider capability（待验收）

### 本轮实现
- 新增可选 stream 接口 `VBAFileSequentialBufferSizing`：`SetSequentialBufferSize(size int) error`。
- Input / Output / Append 的 Open Len 作为顺序 I/O 缓冲长度传递给 Provider；Random 的 Len 继续作为记录长度；Binary 的 Len 保持忽略且不求值。
- 长度在 Open 前校验 1..32767；Provider 不支持或配置失败时关闭新 stream，避免泄漏 file number。关闭错误会与配置错误一起返回。
- 新增测试覆盖 Input / Output / Append 三种模式、能力缺失、Provider 设置失败及 cause 保留、长度上限和失败回滚。

### 提交与验收
- `5d34828510c5cf0cfe213ad0f99783e032dea065`：新增可选 capability。
- `20887fe626f2ab81582deb8ca3ed200ac56e04bc`：Parser/Interpreter Open Len 集成。
- `d7be5b515529754f430baaf956a9d8e1f8898901`：新增测试。
- Run `47030045179` 的 Job 以 failure 结束，但 `steps=null`、`logs_url=null`，未进入可见执行步骤；不能视为源码失败或通过。本轮未执行本地 gofmt、`go test ./...`、`go vet ./...`。
- 当前登记进度仍为 342/523（65.4%）；待实际 Go 1.23 执行后再更新已验证完成数。

### 下一批
1. 在真实 Go 1.23 环境运行 gofmt、`go test ./...`、`go vet ./...`，优先排除本批新增测试的编译/格式问题。
2. 补充 Open Len 配置失败且 Close 也失败的双错误保留测试，确认句柄仍可被 Close 重试。
3. 校准 Input / Output / Append 的缺省缓冲长度与 Provider 约定，避免把 Random 默认 recordLen=128 误当作所有 Provider 的硬编码缓冲实现。
4. 继续推进 Print/Input/Write/Get/Put/Seek 的 On Error 与 Err.Number 端到端矩阵。


- 补充测试提交 `02d3123a767c496aa2aa78d07c35d0330d702fa1`：buffer 设置与 Close 同时失败时同时保留两条错误；Close 失败保留 file number 供重试，Provider 恢复后关闭成功。
- 对应 Run `47030182832` 的 Job 无 steps/logs，不能作为源码测试失败或通过的证据。


## 2026-12-03 — Binary/Random Get/Put 部分读写诊断（待验收）

### 本轮交付
- Binary Get / Random Get 在读取不足时保留实际读取字节数、目标长度；Random 错误额外保留记录号。
- Binary Put / Random Put 在 Provider 同时返回部分写入和非空错误时，诊断包含已写入/目标字节数；%w 保留 Provider cause，错误映射仍可识别原始错误。
- 新增四个回归测试：Binary 部分读、Binary 部分写 + Provider cause、Random 部分读、Random 部分写 + Provider cause。
- 提交：实现 83ed4b73de587dc2784bf7eee3e2379ff1a172ea；测试 3db411842b44f4968f39a457d170d9ac892415c2；开发日志 b351e6fee09df86df4ff1f6abc4d1f2f2d2795d9。

### CI 与进度
- Go 1.23 Run 47076913286 failure；Job steps=null、logs_url=null，未分配到可见 Runner 步骤。对先前 Run 47074840480 的重跑也未能获得实际执行。当前无法确认 gofmt、go test ./...、go vet ./...。
- 任务 P6-08-IO-ERR-DIAG 已登记但未勾选；总体登记进度 342/524（约 65.3%），不代表 VBA/Office 兼容率。

### 下一步
1. 优先恢复 Go 1.23 CI Runner 的真实执行能力；不要把无 steps 的 Job failure 归咎于代码。
2. 取得有效测试结果后修复格式/编译/行为问题，再验收本批诊断任务。
3. 继续扩展 Get/Put 的访问模式、EOF、记录边界及 Err.Number / Description 端到端矩阵。


## 2026-12-03 — Get/Put 短写入 Err.Number 端到端测试（待验收）

- 新增 Binary / Random 两种模式的 VBA 源码级 Put 短写入测试：执行 Open，注入返回 n<len(data) 且 err=nil 的 Provider stream，再通过 On Error Resume Next 执行 Put。
- 两个用例均断言 Err.Number=61，覆盖 MapExecutionError 的 io.ErrShortWrite 到 VBA 错误对象的完整路径。
- Random 记录长度使用 4，与 Long 的序列化长度一致，确保实际触发 Writer 短写入分支。
- 测试提交：b6c3c84afc6840b0ac3063eef9e795bb36880e5c；清理提交：2cd9f475f95b6c135e10f71bfdc9f20e0cdcdbce、b98fd67ca4e1386636310a96983ac243c955a517。
- 尚无有效 Go 1.23 Runner 执行证据；不宣称测试通过，不增加已完成任务数。下一步继续覆盖 Get/Put 的 EOF、Access、记录边界及 Err.Description。


### 后续修订与 CI 复查

- 将 Get/Put 端到端测试中的 Go 源码换行转义修正为实际换行，避免测试输入包含字面量反斜杠+n。
- 修正 Random Put 用例 Len=4，使其与 Long 序列化长度一致，确保测试能进入 Provider Writer 短写分支。
- 清理测试表误插入文本并整理 Binary/Random I/O 实现与测试文件格式。
- 修订提交：241555431e4f153e39edb30dabfe7c68803e9f2a（测试源码换行）、9fddc9f43d30050fd756275a9e7c701d42d85203（实现格式）、2f65e78b18a371a9f0f813addb74ca6de5f4e510（测试 import 格式）。
- Go 1.23 Run 47077466011 仍为 failure，Job steps=null、logs_url=null；无 Runner 执行证据。新测试未得到真实编译或运行结果，不计入已验收任务。

### 下一步
1. 取得可用 Go 1.23 Runner，实际执行 gofmt、go test ./...、go vet ./...；当前 Actions failure 是无 steps 的 Runner 分配问题，不能推断源码失败。
2. 运行本批 Binary/Random Put Err.Number 测试；若失败，先修复编译与运行时问题，再扩大 Get 的 provider short-read Err.Number / Err.Description 覆盖。
3. 补齐 Get/Put 对 EOF、记录边界、Access 权限、UDT/数组序列化和 Office 参考行为的差分测试。


## 2026-12-03 — Sequential Write 部分写入诊断（待验收）

- 修改 internal/interpreter/builtin_file_io.go 的 WriteFileNumber：Provider 返回部分写入并附带错误时，错误信息包含文件号、已写入字节数和目标字节数，并通过 %w 保留 Provider 原始错误。
- Provider 返回 n<len(data)、err=nil 时，统一包装 io.ErrShortWrite，同时保留实际写入计数；MapExecutionError 仍可映射 VBA 61（Disk full）。
- 新增两组回归：短写入映射 VBA 61；Provider 部分写入错误通过 errors.Is 保留 cause 且诊断包含字节计数。该公共底层路径覆盖 Print # / Write # 的写入诊断。
- 实现提交：c2bbe80364f170dbbaf5149aaef12d4e841afe6e；测试提交：9ada2750594ad4754bab3238b58339a738725c60。
- 本批尚未取得 CI workflow run（查询为空）；不宣称 gofmt、go test ./... 或 go vet ./... 已通过，不增加完成任务数。登记进度保持 342/524（约 65.3%）。

### 下一步
1. 在有效 Go 1.23 Runner 上执行 gofmt、go test ./...、go vet ./...；CI run 查询为空，仍需查明 Actions 触发/执行状态。
2. 对 Sequential Write 新增 Print # / Write # 源码级 On Error Resume Next + Err.Number 测试。
3. 扩展 Input#/Line Input#、Binary Get、Random Get 的 EOF / partial-read / Err.Description 矩阵，再推进 UDT/数组文件布局。


## 2026-12-03 — Print # / Write # 短写入 Err.Number 覆盖（待验收）

- 新增 TestSequentialPrintWriteShortWritesReachVBAErrNumber，通过 VBA 源码打开 Output 文件并分别执行 Print #、Write #；将 Provider stream 替换为短写入实现，在 On Error Resume Next 后验证 Err.Number = 61。
- 测试覆盖 WriteFileNumber 公共底层写入路径的两种语言语句入口，确保 Print # / Write # 能继承部分写入诊断及 Disk full 错误映射。
- 测试提交：9c4259a2f74cc0446e4f8c036305c68bc78c1a48。
- 最新 Actions Run 47078122556 仍然 Job failure，Job 144154628219 的 steps=null、logs_url=null；没有 Runner 实际执行证据。不能据此判断新测试源码失败或通过。
- 总体登记进度保持 342/524（约 65.3%），新测试未计入已验收任务。

### 下一步
1. 获取有效 Go 1.23 Runner 执行结果；重点查明 Job 在分配 Runner 前失败的原因。
2. 在真实执行环境验证 Print # / Write # 新增短写入用例，以及前批 Get/Put、Sequential Write 测试。
3. 继续完善 Input # / Line Input # 部分读取与 EOF 的 Err.Number / Err.Description 行为。


## 2026-12-03 — 显式布局 UDT 文件 codec（实现层，待 Office 差分验收）

- 新增 internal/interpreter/vba_udt_file_codec.go：使用 Host/VBA 布局解析器提供的字段偏移、字段 Kind 和记录总长编码/解码 UDT；不使用 Go struct 内存布局，也不自行猜测 Office 对齐规则。
- 当前 codec 支持固定宽度标量字段，保留 UDT 类型名与 destination identity；支持显式 padding；校验字段重名、字段区间越界、字段重叠、值/布局类型不一致及截断记录。
- 新增 vba_binary_codec_test.go 测试：显式偏移与 padding 往返、UDT identity 保留、重叠/越界/重复字段拒绝、类型不匹配及截断记录拒绝。
- 代码提交：e5eec44（codec）、7af18c7（测试）。尚未接入 VBA Put/Get 语句执行链；尚未使用 Microsoft Office 实测确认具体 UDT 字段偏移/对齐，也不覆盖固定长度 String、数组字段、嵌套 UDT、指针/对象字段。
- 该工作属于 codec 基础能力，不登记为完整 UDT 文件 I/O 兼容项；总体验收进度保持 342/524（约 65.3%）。
### 下一步
1. 获取有效 Go 1.23 Runner 结果，验证 UDT codec 与之前 Print/Write/Get/Put 测试是否可编译通过。
2. 将 AST UserTypeDeclaration 字段类型解析为显式 vbaUDTLayout；先处理标量字段，明确拒绝尚未支持的字符串/数组/嵌套 UDT 字段。
3. 接入 Binary/Random Get/Put 前，先对照 Office 样例确认 UDT 字段偏移、对齐和记录长度；禁止根据 Go struct layout 推断。
4. 扩展固定长度 String、数组字段及嵌套 UDT 布局。


## 2026-12-03 — UDT Random 记录读写接入

- 清理上一轮重复新增的 `vba_udt_file_codec.go` 及其重复测试，统一使用既有 `VBAUDTLayout`（支持固定宽度标量、明确声明的 ASCII 固定长度 String、定界固定数组、嵌套 UDT）。
- 新增 `EvaluationContext.PutFileUDTRecord` / `GetFileUDTRecord`，通过 Random 记录 API 读写 UDT；要求布局长度与 Random 记录长度严格一致，避免隐式 ABI 对齐或补齐。
- Get 更新目标 UDT 的现有字段，不整体替换 destination，因此顶层和嵌套 UDT 的 declaration identity 得以保留。
- 新增 Random UDT 读写往返、嵌套 identity、记录长度不匹配、类型不匹配测试。
- `NewVBAUDTLayout` 增加 16 MiB 记录上限，避免恶意/错误大 offset 导致超大内存分配，并添加边界测试。
- 尚未接入 VBA 源码 `Get #` / `Put #` 语句 AST 执行链，也未通过 Office 实测确认 ABI 布局；本次是可供执行层调用的 typed Random I/O API。

### 下一步
1. 先跑 `go test ./internal/interpreter -run 'VBAUDT|RandomFileUDT'` 和全量测试；当前 CI 无可用 Runner 日志，不能据此判定通过。
2. 把 `UserTypeDeclaration` 的字段 AST 与 ProjectScopes 解析结果转换成显式布局；偏移必须来自明确的 VBA ABI 规则/配置，未确认的布局继续拒绝，不按 Go struct 推断。
3. 接入执行器 `Get #` / `Put #` 对 UDT 变量的序列化分支，并测试 `On Error` / Err.Number 映射。
4. 建立 Office 32-bit / 64-bit 实际文件样例，确认 String 编码、Boolean 宽度、字段对齐、记录长度和嵌套 UDT 语义。


## 2026-12-03 — VBA 源码 Get/Put 的 UDT identity 修复

- 检查发现 UDT 的显式布局已能在 `executeGetFile` / `executePutFile` 使用，但 Get 分支调用 `DecodeVBAUDTValue` 创建匿名新 UDT，随后赋值会丢失原目标声明 identity（嵌套 UDT identity 也可能丢失）。
- 修复 `executeGetFile`：改为 `decodeVBAUDTInto(layout, current, data)`，在既有目标 UDT 副本上逐字段更新，并递归复用嵌套目标字段，从而保留顶层及嵌套 identity。
- 新增源代码级 Random `Put #` / `Get #` 集成测试，覆盖嵌套 UDT、记录长度大于布局长度的 padding、读回字段值和两层 declaration identity。
- 当前 UDT Get/Put 仍依赖显式 `RegisterVBAUDTLayout`；尚未从 `UserTypeDeclaration` 自动解析字段偏移。布局 ABI、String 编码与 Office 32/64 位差分仍待验证。
- 本轮只修复已存在的 UDT Get 路径，不增加兼容任务完成计数；登记进度沿用 342/524（65.3%），仅为历史登记任务交付率。

### 下一步
1. 运行 `go test ./internal/interpreter -run 'UDT|GetPut'` 与 `go test ./...`；当前只能看到 Actions Job 没有 steps/logs 的失败状态，不能据此归因代码。
2. 检查并完善 UDT 目标表达式：目前 Get 仍限定简单标识符，评估成员变量/数组元素作为目标的合法性与 lvalue 写回方式。
3. 自动解析 UserTypeDeclaration 的字段 TypeReference、数组维度与嵌套类型；offset 使用可配置 ABI profile，未验证的字段组合拒绝自动布局。
4. 通过真实 Office 样例校验固定 String、数组、嵌套 UDT、padding、记录长度和 Get/Put 的实际字节流。


## 2026-12-03 — UDT Layout 与声明字段类型一致性校验

- `RegisterVBAUDTLayout` 不再只核对字段名称；现在同时校验字段声明类型、数组/标量形状，以及嵌套 UDT 声明名称。
- 新增 intrinsic 类型名到 runtime Kind 的明确映射（Boolean、Byte、Integer、Long、LongLong、Single、Double、Currency、Date、String，含已支持的类型后缀）。未知别名、Variant/Object 字段和无法确认的类型不会被猜测成某种二进制布局。
- 新增测试覆盖同字节宽度但语义不同的 Long/Double 字段布局误配，以及数组声明被错误注册为标量布局。
- 这项校验仅验证声明类型契约，不推断字段 offset、alignment、固定字符串长度或 Office ABI；这些仍需显式布局或后续 ABI profile。未增加登记完成任务数。

### 下一步
- 完善 UDT 数组字段的维度/上下界核对（当前本轮仅核对数组与标量形状及元素类型）。
- 引入显式 VBA ABI profile 描述字段 offset/alignment 与 String 编码，避免把 packed 布局误当作 Office ABI。
- 再推进从语义解析结果生成 layout 的安全路径；跨模块/引用项目 UDT 必须使用既有语义解析身份，不可按同名字符串猜测。


## 2026-12-03 — 基于显式 ABI Profile 的 UDT Layout Resolver

- 新增 `VBAUDTLayoutProfile` 与 `BuildVBAUDTLayout(moduleName, typeName, profile)`，可从模块已注册的 UDT 声明递归构建标量字段和嵌套 UDT 的显式布局。
- 字段偏移按调用方提供的 FieldAlignment 计算，聚合对齐由 StructAlignment 与字段最大对齐共同确定；profile 必须显式提供，且对齐值限制为 1/2/4/8/16。没有默认 Office ABI，避免把未经验证的假设写入兼容层。
- 当前仅自动布局固定宽度标量和嵌套 UDT。数组、String（AST 尚无固定长度元数据）、Variant、Object、未知类型均明确拒绝；LongPtr 也不自动编码，因为现有文件 codec 尚无明确目标位数表示。
- 新增测试覆盖递归嵌套布局、字段 offset、结构尾部 padding、缺失 ABI 对齐配置，以及不支持字段元数据的拒绝行为。
- 该 API 目前构建并返回布局，不自动注册到全局 UDT layout registry；调用方应确认 ABI profile 后再显式注册。没有计入 VBA/Office 兼容完成任务。

### 下一步
- 先确认新 resolver 在 Go 1.23 下编译和测试；GitHub Actions 近期反复出现无 steps/logs 的 Runner 异常，不能从该状态推断测试结果。
- 为数组字段解析常量边界（使用现有语义常量求值器），并将固定长度 String 的长度表达式/编码元数据补入 AST。
- 让布局结果携带 ABI profile 标识及字段来源信息，防止不同 Office 目标的布局被混用。
- 将 resolver 产物与模块/项目级 UDT identity 绑定后接入 Get # / Put #，避免相同私有类型名在不同模块冲突。


## 2026-12-03 — ABI 尾部 padding 注册一致性修复

- 修复 `RegisterVBAUDTLayout` 重新校验布局时丢失 ABI profile 聚合尾部 padding 的问题。现在重新校验字段跨度后，会保留调用方显式给出的合法 aggregate size，并拒绝小于字段末端或超过 16 MiB 的尺寸。
- 增加测试确保 Byte 字段在 8 字节结构对齐 profile 下，构建得到的 8 字节布局注册后仍为 8 字节，而不是缩回 1 字节。
- 自动布局计算也增加对齐后记录尺寸上限检查。


## 2026-12-03 — UDT 固定数组与固定长度字符串元数据

- AST `TypeReference` 新增 `FixedLength` 表达式，解析器支持 `As String * N`，保留长度表达式与源码跨度。
- UDT 字段解析现在正确标记数组字段 `IsArray`。
- UDT Layout Resolver 支持纯整数/一元负号/括号包裹的整数数字面量数组边界，并生成多维数组布局；不执行任意表达式，也不擅自读取模块常量。
- 支持 `String * N` 的受限布局路径，但必须由 ABI profile 显式选择当前 codec 支持的 ASCII 编码，并提供 String 字段对齐；长度作为固定字节宽度。此限制不代表已验证 Microsoft Office 的所有字符串 ABI。
- `RegisterVBAUDTLayout` 校验数组维度数量、上下界与声明一致；固定 String 长度与布局字节宽度一致且编码为 ASCII。
- 新增解析、数组/字符串布局及注册测试。需要 Go 1.23 CI 正常执行后才能确认编译/测试通过。

### 下一步
- 为 UDT layout 增加项目/模块类型身份元数据，解决嵌套同名私有类型引用和布局 registry key 冲突。
- 评估 `String * N` 的 Office 实际编码与文件记录长度语义；ASCII 仅是现有 codec 可用的显式 profile 子集，不能作为 Office 默认。
- 将固定数组、固定 String 布局端到端接入 Random `Get #` / `Put #`，增加源码级读写回归测试。
- 增加数组边界表达式对溢出、空数组、极端上下界的专项测试。

- CI 复查：Run 47090004144 初始 Job 144196129576 为 failure 且 `steps=null/logs_url=null`，没有实际 Runner 步骤；已触发该失败 Job 重跑，查询时 Run 状态为 queued。重跑完成前仍不作编译/测试结论。


## 2026-12-03 — Class lifecycle 声明注册期校验

- 新增 `validateClassLifecycleProcedures`，在类模块注册阶段检查保留生命周期成员 `Class_Initialize` / `Class_Terminate`。
- 两者必须各自唯一声明为无参数 `Sub`，不允许以 Function、Property Get/Let/Set 或带参数/返回类型的形式出现；避免错误声明被静默忽略，导致对象创建/释放时生命周期回调缺失。
- 新增注册失败不污染类注册表的负向测试，以及合法参数零个的 Sub 正向测试。
- 代码提交：`a01c8bf484c974a0bed20798bb9d0bb38ccac608`；测试提交：`29c3da953f41ba84ed68e43921a845803e0cccbf`。
- 尚未获得 Go 1.23 Runner 的有效执行证据；必须继续验证 `gofmt`、`go test ./...`、`go vet ./...`，不得将本轮标记为测试通过。

### 后续
1. 补齐 Class_Initialize 部分初始化失败时的字段/WithEvents 清理测试，尤其是初始化过程中已建立订阅后再抛错的情况。
2. 验证 Class_Terminate 执行失败时仍解绑所有 WithEvents 与外部监听器。
3. 明确显式 `ReleaseObject` 与 VBA 变量引用生命周期的边界；在没有引用计数/确定性清理设计前，不实现 Go finalizer 或隐式析构。


## 2026-12-03 — 初始化失败与终止失败的 WithEvents 清理

- `Class_Initialize` 执行失败时，原实现只设置 `disposed` 并调用 `detachWithEvents`；现在统一调用 `finishDispose`，同时清理 WithEvents 订阅、实例事件监听器和静态局部运行状态。
- 新增 `TestClassInitializeFailureDetachesWithEventsSubscriptions`：初始化先将全局事件源赋给 WithEvents 字段并建立订阅，再触发错误；验证构造失败后源对象监听器已清零，后续 RaiseEvent 不会残留回调。
- 扩展 WithEvents 释放测试：让 `Class_Terminate` 主动失败，验证错误返回后仍解绑订阅，且第二次 ReleaseObject 幂等。
- 调整旧的非法 Class_Terminate 参数测试：现在签名在注册阶段即被拒绝，与新增生命周期契约一致。
- 生产代码提交：`2cb605d754f1778ff59dde30c1f80869889b3111`；测试提交：`c0f056a89d12c99f1081d271c79b926d4556c9ae`、`f1172be9f6eb240b4221aa1ecd42f1579e58f8eb`、`55c0c6e6103928fa5ffd598c815614038268934d`、`78af9dbe7c0e3f08c9f574ce09ad3f73dee71549`。
- Actions Run `47114294831` 失败，Job `144281009841` 仍无 `steps` / logs URL，不能作为测试失败原因诊断，也不能视为测试通过。本轮代码尚待真实 Go 1.23 执行验收。

### 后续
1. 为 Class_Initialize 在创建 `As New` 对象字段期间失败的路径增加清理覆盖。
2. 检查事件 handler 运行中主动释放 source/sink 时的重入和订阅迭代安全。
3. 继续梳理对象变量赋值覆盖 `Set x = Nothing` 时的引用释放语义；不在缺少确定性引用模型前启用自动析构。


## 2026-12-03 — 类实例构造失败的统一清理

- `newClassInstance` 新增 `constructed` 成功标记；字段声明、固定数组边界计算、`As New` 声明等任一阶段提前返回错误时，defer 统一调用 `finishDispose`。成功完成初始化后才设置 `constructed=true`。
- 保留 `Class_Initialize` 失败时显式清理；由于 `finishDispose` 幂等，构造 defer 与既有失败路径可安全重叠。
- 新增 `TestClassConstructionFailureRestoresEvaluationContext`，在类字段数组上界求值失败时验证调用方 `Variables` 与 `Options` 被恢复。
- 生产代码提交：`55d59edf`；测试提交：`f768c7a0`。
- 本轮尚未获得 Go 1.23 本地或 Actions 测试通过证据；待运行 `gofmt`、`go test ./...`、`go vet ./...`。

### 后续
1. 对 `As New` 类字段建立可追踪的延迟实例状态，明确对象由字段创建、字段置 Nothing、父实例释放时的确定性终止语义；不要直接把普通对象字段当作独占所有权。
2. 增加事件回调中重入释放对象的测试，确认监听器快照/解绑不会破坏当前事件分发。
3. 评估赋值覆盖与 Nothing 对象引用语义；在实现完整引用模型前，显式 `ReleaseObject` 仍是确定性析构入口。


## 2026-12-03 — 类实例释放路径统一收敛

### 本轮交付
- `classInstance.dispose` 的未初始化分支与无 `Class_Terminate` 分支统一复用 `finishDispose`。
- 新增无终止回调实例的释放测试，验证 WithEvents unsubscribe、listeners/static locals 清理和重复释放幂等。
- 提交：`548c0e94`、`54e4d402`、`14207586`、`2dfdcf47`。

### 验收状态
- 尚无有效 Go 1.23 Runner 执行证据；不得宣称 gofmt、go test 或 go vet 通过。
- 最新 Actions 的历史模式为 Job 在 Runner 启动前失败（`steps=null`、`logs_url=null`）；需要继续排查执行平台，不能归咎于源码。
- 本轮任务暂不计入已完成数。

### 下一步
1. 取得 Go 1.23 实际执行环境，运行 gofmt、针对性生命周期测试、`go test ./...`、`go vet ./...`。
2. 继续推进 `As New` 类字段的延迟实例化与所有权/释放语义；先设计可追踪状态，不把普通对象字段错误视为独占资源。
3. 补充事件回调期间重入释放对象的安全测试，确认监听器快照与解绑顺序。

## 2026-12-03 — As New 类字段重置与别名生命周期回归

- 扩展 `TestAsNewClassFieldLazilyCreatesInstance`，覆盖重复读取、类型不匹配赋值不污染原字段、Set Nothing 后重建、外部别名保留及父实例释放不隐式析构子对象。
- 提交：`2ccc7b02`。
- 这是语义边界测试，不代表实现了引用计数或自动析构。GoVBA 仍以显式 `ReleaseObject` 作为确定性释放入口。
- Actions Run `47132750032` 失败，Job `144346599393` 没有 steps/logs URL；尚无真实 Go 1.23 执行证据。不得标记测试通过。
- 下一步：检查测试在 Go 1.23 的实际编译与执行；随后增加 As New 子类构造失败后可重试的覆盖，再处理事件回调中重入释放的快照安全。

## 2026-12-03 — RaiseEvent 分发快照与订阅变更

- `internal/interpreter/events.go`：RaiseEvent 在执行用户回调前快照当前 handler 列表，并按 listener ID 升序执行。
- 当前批次期间的订阅新增/取消只影响下一次事件分发，避免 map 在用户回调重入修改时产生不稳定语义。
- 新增 `events_dispatch_test.go` 验证取消后续 handler 与新增 handler 的批次边界。
- 提交：`22f6e7b9`、`80fac5b8`、`f7f325ae`。
- 测试仍待 Go 1.23 实际 Runner 验收。下一步补充 handler 中重入释放 source 的测试，审查 WithEvents 绑定替换时旧订阅与新订阅的原子性。

## 2026-12-03 — Event Handler 重入释放事件源

- `executeRaiseEvent` 在每次调用快照 handler 前检查 `instance.disposed`；handler 重入调用 `ReleaseObject(source)` 后，立即终止本轮剩余回调。
- 新增 `TestRaiseEventStopsDispatchWhenHandlerReleasesSource`，验证首个 handler 可重入释放 source，后续 handler 不执行。
- 提交：`fcfa894a`、`bfa61833`。尚待 Go 1.23 Runner 验收。
- 下一步：检查 WithEvents 绑定替换失败时的旧订阅保留语义，并验证回调重入执行时 EvaluationContext 的 currentObject/currentProcedure 状态恢复。

## 2026-12-03 — WithEvents 绑定替换失败回滚

- `bindWithEvents` 已采用 prepare-then-commit 顺序：建立新源全部事件订阅 -> 写入 WithEvents 字段 -> 移除旧订阅 -> 更新 generation。准备或字段赋值失败会清理新订阅，旧绑定保留。
- 新增 `TestWithEventsFailedReplacementKeepsPreviousBinding`，通过新源缺少第二个事件，覆盖部分新订阅建立后失败回滚；验证旧源两项订阅仍有效且新源无泄漏。
- 提交：`15d7fb04`、`dd686a99`、`a81cf209`、`3f0bdf1d`，文档提交随后记录。
- 尚未取得可用 Go 1.23 Runner 测试结果。
- 下一步：补齐成功替换后旧源不再触发、generation 过期回调被忽略的测试；检查事件 handler 中嵌套调用/错误返回时 invokeBound 的上下文恢复。

## 2026-12-03 — WithEvents 成功替换与类调用上下文恢复

- WithEvents 测试现覆盖失败替换回滚以及后续成功替换：旧源订阅全部移除、新源订阅生效；旧源触发不再修改 sink，新源触发能正常更新 sink。
- `classInstance.invokeBound` 使用 defer 恢复调用方 Variables、procedures、Options、currentModule、currentObject。
- 新增类过程执行失败后的调用上下文恢复测试。
- 提交：`2e9e9c31`、`f78f7958`、`e3034042`、`2e2c1ebc`。
- 测试仍待有效 Go 1.23 Runner。
- 下一步：继续检查嵌套事件回调的执行帧隔离、回调错误传播和 As New 初始化失败重试。

## 2026-12-03 — 事件回调错误传播与 As New 构造重试

- 新增事件 handler 错误传播测试：RaiseEvent 包装返回错误但保留 errors.Is 链；错误 handler 使当前分发短路；取消故障订阅后下一轮分发可恢复。
- 新增 As New 类字段构造失败重试测试：子类字段数组边界首次依赖缺失导致失败，补齐依赖后再次读取成功并缓存同一实例。当前实现的 stored 赋值在 newClassInstance 成功之后，因此无需增加重复的状态变量。
- 提交：`56ea5734`、`9ec39b22`。
- 测试仍待真实 Go 1.23 Runner 验收；最近 Actions Job 仍可能在 Runner 启动前以无 steps/logs 失败。
- 下一步：补充 WithEvents handler 嵌套触发另一个对象事件的上下文隔离测试；验证回调错误返回后 currentObject/currentModule/Variables 恢复，再检查错误处理语句 On Error Resume Next 与事件回调边界。

## 2026-12-03 — WithEvents 嵌套回调执行帧隔离

- 新增 `TestWithEventsNestedCallbacksRestoreOuterClassFrame`，构造两个 WithEvents 事件源；外层 handler 触发内层事件，内层 handler 返回后外层继续写入字段，验证嵌套回调执行帧恢复。
- 本轮仅补充测试，没有发现需要修改事件分发器的实现问题；上下文恢复依赖 `classInstance.invokeBound` 的 defer。
- 提交：`c00637a2`；后续文档提交见主分支。
- 测试待有效 Go 1.23 Runner 验收。下一步重点：测试 WithEvents handler 错误后上下文恢复，以及 On Error Resume Next 与事件回调边界的语义。

## 2026-12-03 — WithEvents 回调错误与调用方 Resume Next

- 新增 `TestCallerResumeNextHandlesUnhandledWithEventsCallbackError`：WithEvents handler 执行显式 `Err.Raise 777`，由触发事件语句所在调用方的 `On Error Resume Next` 接管。
- 断言事件调用后的语句继续执行、`Err.Number` 保留为 777、调用方 Resume Next 状态未泄漏/丢失，根 Variables 与调用深度恢复。
- 提交：`2b2966bf`、`3e60946a`。本轮仅新增回归测试，没有修改错误处理器生产逻辑；尚未获得 Go 1.23 Runner 测试证据。
- 下一步：补充事件 handler 自身声明 `On Error Resume Next` 时的局部错误处理测试；再覆盖嵌套事件中内层 handler 错误被外层 handler 的 Resume Next 接管，以及 handler 错误后 `currentObject/currentModule/Options/procedures` 的恢复。

## 2026-12-03 — WithEvents handler 局部 Resume Next

- 新增 `TestWithEventsHandlerResumeNextHandlesItsOwnError`：handler 自身执行 `On Error Resume Next`，抛出显式 `Err.Raise 777` 后继续执行字段赋值。
- 测试检查事件调用成功返回、handler 后续语句执行、局部 resumeNext 不泄漏到调用方，以及根 Variables/执行深度恢复。
- 提交：`8d73fd3f`；本轮仅新增测试，未修改生产错误处理逻辑。待 Go 1.23 Runner 实际执行。
- 下一步：测试嵌套事件中内层 handler 出错，由外层 handler 的 Resume Next 接管；同时检查错误后 `currentObject/currentModule/Options/procedures` 的逐层恢复。

### handler-local Resume Next 的完整调用帧断言

- `TestWithEventsHandlerResumeNextHandlesItsOwnError` 进一步检查调用方 procedures 注册表规模、Options、currentModule、currentObject 类型，以及根 Variables/执行深度恢复。
- 补充提交：`86d7d4d8`。注意目前只验证调用方帧的关键字段，不要描述成对 procedures map 指针身份的严格验证。
- 下一步仍是嵌套事件中内层 handler 错误由外层 Resume Next 接管，并增加 currentObject/currentModule/Options/procedures 的逐层恢复断言。

## 2026-12-04 — 索引属性 Let/Set 分派隔离
- 新增 `TestIndexedPropertySetDoesNotFallBackToLet`：类模块仅提供索引 `Property Get + Property Let` 时，`Set item.Item(1) = Nothing` 必须报 VBA 451，不能错误调用 Property Let。
- 测试同时检查 setter 调用计数，确保失败分派没有产生副作用。
- 本次仅增加解释器端到端回归测试，没有修改运行时生产行为。
- GitHub Actions 当前 Job `runner_id=0`、`steps=[]`，属于未获得有效 Runner 的执行结果；本次提交仍需在有效 Go 1.23 Runner 上执行 `gofmt -l .`、`go test ./...`、`go vet ./...`。
- 下一步：继续检查只读索引属性的 Let/Set 错误映射，并优先恢复可观测的 CI 验收结果。


## 2026-12-04 — Property Optional/ParamArray 规则纠正
- 重要纠正：上一轮将 Optional 索引参数和 Property Get ParamArray 判为合法的结论已撤销。微软 Property Get/Let 语法页显示的是通用 arglist 语法，但属性专属编译错误说明明确把 Optional/ParamArray 属性过程列为非法定义。
- 当前 class registration 对 Property Get/Let/Set 的每个参数统一拒绝 Optional 与 ParamArray。
- 新测试覆盖六种非法组合（Get Optional/ParamArray、Let Optional/ParamArray、Set Optional/ParamArray）以及 required Get/Let 正向用例。
- 实现：81c515562143031eea58e06c22662ed87580e5ae；测试：b37fd3458175bf62c484a15f62790130680fc85f。
- 后续优先：用 MS-VBAL 规范和 Office 编译器 fixture 验证该规则；然后继续默认成员 VB_UserMemId=0 的元数据提取、读写分派，不扩展 Office kernel。
- CI 需要可观测 Go 1.23 Runner 执行 gofmt、定向测试、go test ./...、go vet ./...。

- CI：Run `47209449881`（Go 1.23）原 Job `144622594655` 为 failure，但 `steps=null` 且 `logs_url=null`；已触发失败 Job 重跑，当前尚无重跑后的可观测结果。该状态不能作为代码测试失败或通过的证据。


## 2026-12-04 — 默认成员 VB_UserMemId 注册期校验

- 当前已存在默认成员的基础提取和调用/转发代码：classDefinition.defaultMember、invokeDefault、invokePropertyGetDefault、assignThroughPropertyGetDefault。本轮重点补足 Attribute 注册验证。
- resolveClassDefaultMember 校验 *.VB_UserMemId 数值；0 值目标必须存在于 class procedures，且存在非 Private、可调用的 Sub/Function/Property Get 声明；仅 Public Let/Set 不构成可调用默认成员；重复或多个 0 值属性报错。非零 ID 保留，不参与默认成员选择。
- attributeNumber 支持数值字面量与一元正负号；测试含 -4，避免将常见非零 DISPID 误判为默认成员。
- 实现 commits：03bcb12809b6475da92857c4ff3d8234790278c2、65eada83a2bff521093ca5f05b5e8f1b57857fbe、58d1b8226ae59b96a7131a8763e09128901b4436；tests：a7f6542817b3d8309e695346e6dc4b4dbc9a6700、28d558eeff357a978b12ad8e35e3378bc2998362。
- 下一步：补默认成员真实读写调用链测试（包括 obj(index)、obj(index)=value、Set obj(index)=reference），以及对象属性转发路径；确认 default attribute 对 Property Get/Let/Set 同名组合的绑定语义。
- 先检查 Go 1.23 CI job 是否提供有效 steps/logs；无有效 runner 证据不得声称测试通过。


- CI：Run 47210674400（Go 1.23）原 Job 144626906434 显示 completed/failure，但 steps 为空、logs_url 为空；直接读取 steps 仍返回空数组，下载日志返回 BlobNotFound。已触发失败 Job 重跑，尚无重跑结果。该信息不足以判断 Go 代码测试是否失败或通过。

- 最新 CI：Run 47210928142（Go 1.23）Job 144627797403 为 completed/failure，但 steps 与 logs_url 均为空；已触发失败 Job 重跑。仍无可观测 Runner 输出，不能据此判定代码测试失败或通过。


## 2026-12-04 — 默认成员实际调用链集成测试

- 新增 TestClassDefaultIndexedPropertyReadAndLetWrite，类定义的 Item Property Get/Let 以 VB_UserMemId=0 标记默认成员；VBA 语句 item(3)=27 和表达式 item(3) 验证默认索引属性写入/读取。
- 该测试覆盖 context.go 中 IdentifierExpression + CallExpression 的默认成员 dispatch 路径。
- Commit：4ba4e10eef3fff7d33d0092bd5224c719641dd38。
- CI Run 47225955815 Job 144680197015 completed/failure，但 steps=[]、logs_url=null，无法从 CI 确定失败原因；不得将其解释为测试失败或通过。
- 下一轮：增加 object-valued Property Get Child 的 child(index) 默认成员委派测试，包含读与 Let/Set；再覆盖 ByRef、命名参数及循环/递归保护。检查 CI 可观测性。


## 2026-12-04 — 对象值属性默认成员委派测试

- 新增 TestClassObjectValuedPropertyDelegatesToChildDefaultMember：子类 Child 以 Item Property Get/Let 为默认成员；Parent.Child 为零参数 object-valued Property Get，Set parent.Child=child 后，验证 parent.Child(2)=63 与读取。
- 覆盖 classInstance.invokePropertyGetDefault 和 assignThroughPropertyGetDefault 委派路径。Commit：822990f26191d14072895bbea143b3ba7dea3c43。
- 下一步扩展 Set 默认成员对象引用、ByRef 索引参数回写、命名索引参数；之后检查委派递归/循环保护是否缺失。CI 的 job logs/steps 多次不可用，需继续确认新提交是否能取得真实 runner 输出。


## 2026-12-04 — 默认 Property Set 对象引用测试

- 新增 TestClassDefaultIndexedPropertySetPreservesObjectReference：验证 Set item(1)=child 走默认 Property Set，并且 item(1) 读回对象保持同一引用。使用独立 testHostObject fixture。
- Commit：26843df8a88fc9418599e55b82bad4f9b60c73c9。
- 下一步继续补命名索引参数、ByRef 索引回写；随后复核默认成员委派递归的终止/深度保护。


## 2026-12-04 — 默认成员命名参数与 ByRef 索引回写

- 新增 TestClassDefaultMemberNamedByRefIndexArgument：ByRef 索引参数通过命名参数 item(index:=indexValue) 传入，默认 Property Get 修改参数，验证返回值与调用方变量均从 8 变为 9。
- Commit：459a3459f60a0aaf0aeca2224b40c50c1d0cf81。
- 下一步补默认 Property Let/Set 的命名索引参数测试，再检查递归默认成员委派的保护。

- CI 可观测性：Run 47226341968（Go 1.23）Job 144681881231 completed/failure，steps=[]、logs_url=null；已再次触发失败 Job 重跑。此 CI 记录对应较早提交，最新命名 ByRef 测试提交 459a3459 尚未取得对应 workflow run；因此本轮新增测试均未宣称通过。

## 2026-12-04 — 根包公开 Host Adapter 首版

- 根包新增公开 `Session`、`Value`、`ValueKind`、`CallArgument`、`AssignmentKind` 与 `HostObject`，签名不泄漏 internal AST/runtime 类型。
- `Session.RegisterClassModule` 解析并注册 Class Module 源码；`Session.NewObject` 创建实例并返回公开包装对象。
- 公开 HostObject 转发属性/方法/命名参数/索引属性/默认成员调用；ByRef 参数通过公开 CallArgument 返回。
- Value 增加常用标量、Decimal、Date、Object、Array、基础 UDT 构造器与读取，数组 ReDim/Erase、UDT 字段/元数据、枚举元数据、AsHostObject 和 Clone；跨 API 参数边界执行 Variant 克隆。
- 增加宿主对象工厂注册入口 `Session.RegisterObjectFactory`，根 README 链接 `docs/HOST_ADAPTER.md`。
- 测试新增公开 Session 类注册/对象创建/属性读写/方法调用、非法源码、AssignmentKind、数组边界/元素、Date/UDT 字段和对象 Variant 往返。
- 主要提交：`e8ee9791`、`3f8ffa50`、`5685bc36`、`e43e7745`、`ab53de2a`、`13af997d`、`9f9f53ea`、`aab65f59`、`0895e65f`、`89c93f79`、`bb3a36d6`、`19082f92`。
- CI Run `47234360567` Job 返回 completed/failure，但 `runner_id=0`、`steps=[]`，无 Go 测试执行证据。不能声称 gofmt、go test 或 go vet 通过。
- 下一轮：增加公共 API 的 typed interface 对象创建/解析能力，补齐标准模块/项目加载生命周期；定义可注入宿主对象工厂与公开 HostObject 的运行时分派契约，并持续排查 CI Runner 不启动的问题。

## 2026-12-04 — 公开宿主互操作与多项目过程调用

- 修复公开 `Session.RegisterObjectFactory` 的关键边界：工厂返回的公开 `HostObject` 不再直接作为不透明 runtime.Object 塞入解释器，而是由 `publicHostAdapter` 转换为 Variant 成员读取、方法调用、Let/Set、索引属性和默认成员协议。
- 新增编译期接口断言，约束 publicHostAdapter 同时满足 interpreter.HostObject 和 runtime 各成员协议。
- 新增端到端测试：VBA Class Module 使用 `New ExternalWidget` 创建宿主对象，并读取其属性、调用其方法及写入属性。
- 根包新增标准模块 `Session.RegisterModule`、`SetProjectIdentity`、`ReferenceVariable`、`ReferenceModuleVariable`、`InvokePublicProcedure`、`RegisterProjectReference`、`InvokeReferencedPublicProcedure`；公开 `VariableReference` / `ProcedureArgument` 隔离内部引用类型，同时保留 ByRef cell 写回。
- 新增测试覆盖标准模块注册、ByRef 参数写回和跨 Session 项目别名调用。
- 更新 `docs/HOST_ADAPTER.md`、`docs/DEVELOPMENT_STATUS.md`、`docs/DEVELOPMENT_PLAN.md`。
- 本轮提交：`4a409e50`、`5a8c9810`、`52cf9d9a`、`ce8eb7bd`、`b7cbb389`、`964403e1`、`7beb303c`、`001a1d7b`、`b76d7a1f`。
- 待验证：本环境未执行本地 `gofmt` / `go test` / `go vet`；必须继续检查 GitHub Actions 是否分配 Runner 并产生真实步骤日志。公开 Session 仍不是完整工程文件加载器，事件连接和源代码级项目限定名调用也待完善。

- 后续补充默认成员适配：`InvokeDefault` 调用公开默认成员接口；Let/Set 默认成员写入改为调用 `AssignDefaultPropertyWithNamedArguments`，不再错误地退化为普通命名属性写入。测试加入 VBA 的 `host(index)` 读取和 `host(index) = value` 赋值。
- 跨项目测试继续增加源码级 `Lib.Math.Twice(21)` 调用，验证并非只有宿主直接 API 可用。
- 新增提交：`6be503ed`、`76d3eb62`、`32100105`、`9efbc523`、`1ac281ad`、`7a6ea337`。

- 新增公开 `Value.Is` 与宿主 Object Variant 身份透传：`Object(*hostObject)` 解包原始类对象，外部 HostObject 使用 `publicHostAdapter`；适配器实现 `runtime.ObjectIdentityProvider` 并返回底层宿主对象，确保重复包装同一宿主指针时仍符合 VBA `Is` 语义。新增同一对象、不同对象和 Nothing 身份测试。
- 相关提交：`0898d11e`、`68d16fb8`、`fc5245d2`、`d37bc57f`、`4f7e5d2e`、`49ff5069`。

- 增加 typed-nil HostObject 工厂返回值防护：使用 Variant 对象构造路径判断接口中封装的 nil 指针，避免仅用 `object == nil` 漏检 typed-nil 并在后续成员调用时 panic；新增工厂拒绝测试。
- 修正 `docs/HOST_ADAPTER.md` 的当前能力边界说明，并将 P5-07/P5-08 计划条目重新分层，避免把公开 HostObject 适配、多项目调用误记到初版 façade。
- 新增提交：`0f3a8a32`、`1e6b9f7d`、`a03343fa`、`88687088`、`a8d36f2b`。

## 2026-12-04 — 默认成员 Property Let/Set 命名参数与 ByRef 回写

- 新增 `TestClassDefaultPropertyLetAndSetBindNamedByRefIndexArguments`，分别覆盖默认 Property Let 与 Property Set 的命名索引参数调用。
- Let 用例执行 `item(index:=indexValue) = 41`；Set 用例执行 `Set item(index:=indexValue) = child`。两个 setter 都修改 ByRef 索引，并验证修改写回调用方变量。
- Let 用例验证标量值最终写入；Set 用例验证读取结果与原对象保持相同引用身份。
- 测试提交：`2e2e4e9a`；声明切片类型修正：`ea7ec76f`。
- 本轮没有修改生产代码；GitHub workflow 对该提交尚未返回可观测 Go Runner 结果，因此测试状态为待验收。
- 下一步：检查该提交对应的 Actions run/job；若仍无 Runner steps/logs，先定位执行平台问题。取得可用 Runner 后执行 gofmt、该测试、`go test ./...`、`go vet ./...`，再根据真实失败继续扩展默认成员/对象属性委派链路。

## 2026-12-04 — P2-01-LOAD-01 事务式多模块源码装载

- 新增 `internal/project/loader.go`：`ModuleSource{Name, Kind, Path, Text}` 与 `LoadSources(name, guid, sources)`。
- 装载过程先完成所有模块的 Lexer/Parser，聚合词法/语法诊断；只有全体模块无 Error 诊断时才构造并返回 Project。
- 任一源文件存在词法/语法错误时返回 nil Project；重复模块名（大小写不敏感）与空模块名返回错误；模块输入顺序、SourcePath、Project GUID 和过程索引均保留。
- 新增 loader 测试覆盖标准模块/Class Module 混合工程、索引、语法/词法失败原子性、重复名称与空名称。
- 提交：`288d8cb6`（实现）、`af6cacf3`（测试）、`e0c41905`（在解析阶段预检重复模块名，避免无效源文件先触发不相关语法诊断）。
- 未实现磁盘扫描、VBE 导出文件格式/编码识别、.vbp 项目元数据解析、References 解析和语义绑定；不可将当前能力描述为完整 VBE Project Loader。
- 下一步：补齐装载器的文件系统边界和可测试的 SourceProvider；先定义 .bas/.cls/.frm/.vbp 元数据模型，明确 UTF-8/Windows-1252/本地代码页的解码策略，再引入目录装载与引用图解析。
- 验收：当前没有 Go Runner 实际测试证据；执行 gofmt、project/parser/lexer 定向测试、go test ./...、go vet ./... 后更新状态。

## 2026-12-04 — P2-01-LOAD-02 fs.FS 文件源装载

- 新增 `internal/project/filesystem.go`：`SourceProvider.ReadFile`、`FSProvider{FS fs.FS}`、`LoadFiles(name, guid, provider, paths)`。
- 仅支持明确列出的 .bas/.cls；扩展名大小写不敏感，分别映射 StandardModule/ClassModule，模块名由 basename 得到，SourcePath 原样保留。
- UTF-8 BOM 剥离；非法 UTF-8 拒绝并要求调用者先完成旧代码页解码。没有做不可靠的编码自动探测。
- .frm/.vbp 目前显式拒绝，避免错误解析窗体设计内容；不包含目录自动发现、VBP 元数据、References 或旧代码页转换。
- 测试使用 `testing/fstest.MapFS`，覆盖混合文件加载、BOM、扩展名/路径校验、编码失败、缺失文件和 nil provider。
- 提交：`4b6ec4dc`（实现）、`7e02b34b`（测试）。
- 验收仍待有效 Go Runner；需要执行 `gofmt -l .`、`go test ./internal/project ./internal/parser ./internal/lexer`、`go test ./...`、`go vet ./...`。
- 下一步：实现目录扫描时只纳入受支持文件并稳定排序；随后设计独立 VBP parser，把 project name/GUID/Module/Class/Document/Reference 元数据解析为 manifest，再将 manifest 交给现有 LoadFiles。不要在此阶段解析 .frm 的控件二进制/设计片段。

## 2026-12-04 — P2-01-LOAD-03 递归源码发现

- 新增 `internal/project/discovery.go`：`DiscoverSourceFiles(fsys, root)` 递归发现 .bas/.cls；扩展名不区分大小写，其他文件忽略，结果按路径字典序排序。
- 新增 `LoadDirectory(name, guid, fsys, root)`，把目录发现交给 LoadFiles，后者再调用 LoadSources，保持全工程解析成功后才发布 Project 的原子语义。
- root 为空时按 `.` 处理；拒绝非法 fs 路径；根目录不存在或 WalkDir 遇到读取错误时返回错误。
- 测试使用 MapFS 覆盖嵌套目录、混合大小写扩展名、非源码文件过滤、稳定模块顺序、ClassModule 识别、缺失根目录及 nil FS。
- 实现提交：`85b48f88`；测试提交：`51517fb6`。
- 待有效 Go Runner 执行 `gofmt -l .`、项目包定向测试、`go test ./...` 和 `go vet ./...`。
- 下一步：实现 .vbp Manifest 解析（保留原始属性与顺序，识别 Module/Class/Form/Document/Reference）；解析后先建立文件清单，再由装载层按明确策略处理 .frm，不将设计器文本直接送入 VBA Lexer。

## 2026-12-04 — P2-01-LOAD-04 VBP Manifest 解析

- 新增 `internal/project/vbp.go`：`ParseVBP(io.Reader)`、`VBPManifest`、`VBPEntry`、`VBPFile`、`VBPFileKind`。
- Manifest 保留所有 key/value 原文（去除外围空白）、行号、输入顺序；Properties 索引键名小写化并保留重复值；未知属性不丢弃。
- 识别 Module/Class/Form/UserControl/PropertyPage/Designer/Document 声明；将文件路径反斜杠转换为 slash，拒绝绝对路径、盘符路径和目录穿越。
- Reference 只保留原始字符串和顺序，尚未解析引用格式或加载 TLB/其他项目。不要把当前 VBP parser 描述成完整工程加载器。
- 测试覆盖 BOM/CRLF、属性查询、重复键、未知属性、各种文件声明、Reference 原文和非法路径。
- 提交：`f4575abb`（实现）、`51c1178a`（测试）、`113bea43`（盘符绝对路径安全修正）。
- 待有效 Go Runner 执行 `gofmt -l .`、`go test ./internal/project`、`go test ./...`、`go vet ./...`。
- 下一步：实现 `LoadVBP`：读取并解析 manifest、按 VBP 声明顺序加载 Module/Class，暂时对 Form/Document/Designer 文件保留 manifest 项并明确报告未支持；解析失败或任一模块错误时不发布 Project。随后再实现 Reference 结构化解析与 .frm 代码区抽取。

## 2026-12-04 — P2-01-LOAD-05 VBP → Project 装载集成

- `Project` 新增 `VBP *VBPManifest` 字段，保留原始工程描述信息。
- 新增 `LoadVBP(manifestPath string, provider SourceProvider)`。
- 从 manifest `Name` 读取 Project 名；为空时使用 VBP 文件名。
- 按 VBP 声明顺序加载 Module（.bas）和 Class（.cls），使用 VBP 声明名作为模块名；相对文件路径以 VBP 所在目录为根。
- Form/UserControl/PropertyPage/Designer/Document 暂时只保留元数据，不将设计器文件误解析成普通 VBA 源码。
- 任一文件读取/扩展名问题均不发布 Project；解析诊断 Error 沿用 LoadSources 契约，返回 nil Project + diagnostics + nil error。
- 测试覆盖模块顺序/逻辑名/相对路径、非代码文件保留、Name 缺省、缺失文件和语法错误的原子性、错误扩展名及 nil provider。
- 提交：`7fbae023`（Project Manifest 字段）、`6d7a1543`（LoadVBP）、`52cbee06`（测试）。
- 未取得有效 GitHub Actions Runner 结果。下一步：检查 VBP 解析的边界与路径模型，补充 Reference 的结构化解析（保留 Raw，按已知语法提取 GUID、版本、LCID、路径、描述；不把外部路径当作安全文件路径），并设计 Reference 到 Project.Reference 的后续解析/绑定层。随后评估 VB6 .frm 的代码区与设计器区分离；不要将 VB6 .vbp 等同于 Office VBA 的 OLE 工程容器。

## 2026-12-04 — P2-01-LOAD-06 VBP Reference 结构化解析

- `VBPManifest` 新增 `ParsedReferences []VBPReference`；原 `References []string` 保留兼容。
- `VBPReference` 保留 Raw/Prefix；识别已知 `*\\G{GUID}#version#LCID#path#description` 格式并提取 GUID、Version、LCID、Path、Description；GUID 采用标准分段和十六进制校验。
- 未知/损坏格式以 Parsed=false 保留原始内容，不因 Reference 解析失败中断整个 VBP。
- `Project.Reference` 增加 Version、LCID、Raw、Kind；LoadVBP 把解析引用加入 Project.References，别名优先 Description，其次 GUID，再次 Raw。
- 引用 Path 仅作为声明元数据，不读取该路径、不假定它相对 VBP，也不宣称已加载类型库或完成绑定。
- 重复引用别名按现有 Project.AddReference 规则报错，并且 LoadVBP 不返回半成品 Project。
- 测试新增标准字段、未知格式、错误 GUID、工程登记、重复别名等场景。
- 提交：`cf58da11`（VBPReference）、`bbb640ab`（Reference 元数据）、`5cd2fed8`（装载登记）、`0e892916`（测试）、`a29a2d3e`（GUID 校验）、`c990b641`（回归测试）。
- 尚无有效 Go Runner 测试结果。
- 下一步：检查 Reference alias 语义和重复描述兼容性，设计独立的 ReferenceResolver/TypeLibraryProvider 接口；随后处理 VBP 文件路径与旧代码页解码，继续区分 VB6 VBP 与 Office OLE VBA 项目容器。

## 2026-12-04 — Type Library Provider 与 Project 加载首版

- 新增 `internal/typelib`，保持与操作系统、COM/OLE 和具体 Office 内核解耦。
- 核心模型：`Identity{GUID, Version, LCID}`、`Library`、`Type`、`Member`、`Parameter`；类型分类覆盖 Enum、Record、Interface、Dispatch、CoClass、Alias、Module。
- `Library.Validate` 检查空名称/GUID、重复类型名、重复成员名和空参数名；FindType/FindMember 按名称不区分大小写查找。
- `Provider.LoadTypeLibrary(ctx, identity)` 是宿主接入点；`Registry` 是内存 Provider，可用于测试、嵌入数据或适配器预加载元数据。
- Project 增加 `TypeLibraries []*typelib.Library`；`ResolveTypeLibraries` 按 References 顺序加载 GUID 引用，跳过 Target 非空的 Project 引用与无 GUID 的 opaque 引用，验证返回身份，去重并事务式发布。加载失败、无效元数据、身份不匹配或 context 取消均不发布部分结果。
- `FindExternalType` 可在已加载库中按引用顺序查找类型；还没有把这些类型/成员映射到 semantic Scope，故不能称为 VBA 源码已经可直接调用外部 COM 成员。
- 当前没有 Windows OLE/注册表/TypeLib 文件 Provider，也没有调用用户已有 Go Office Kernel；未来可通过 Provider/Adapter 接入，不在 GoVBA 重复实现 Office 内核。
- 提交：`285ce668`（模型）、`1f0634d2`（Provider/Registry）、`f87e8f60`（模型测试）、`61e028b8`（Project 集成）、`282ad6f6`（Project 测试）、`591e2173`（集成测试）。
- 测试尚无有效 Go Runner 执行记录。
- 下一步：先建立 typelib → semantic 导出符号的映射（Enum 常量、CoClass/Interface、方法/属性签名、DISPID/InvokeKind 等），并保留引用别名和优先级；随后实现 Windows Provider 或可注入的外部 TypeLib Provider。不要让 semantic 包反向依赖 Project，先检查现有 Scope/TypeSymbol API。

## 2026-12-04 — Type Library 导入 Semantic Scope

- `internal/semantic/scope.go` 增加 `ExternalTypeSymbol` / `ExternalMemberSymbol`，Symbol 保留 `*typelib.Library`、`*typelib.Type`、`*typelib.Member` 指针，避免复制丢失 DISPID/InvokeKind/参数等元数据；后续 P2-02-TLIB-03 已补齐 DISPID 与 COM 参数标志。
- `ProjectScopes` 增加独立 `TypeLibraries` Scope。构建时遍历 `Project.TypeLibraries`，按库顺序导入类型和库级常量；同名声明首个优先，后续跳过。模块作用域链在原有项目引用和引用别名之后接入类型库 Scope；本地模块声明和已加载 Project 引用仍优先。
- `ResolvedType` 增加 ExternalLibrary/ExternalType 指针与 `ExternalLibraryType` 分类。ResolveTypeReference 可解析外部类型；具体枚举/接口/记录等类别仍由 `ExternalType.Kind` 提供。
- `ResolveEnumMember` 支持外部 Enum 的 MemberConstant；新增 `ResolveExternalMember(moduleName,typeName,memberName)` 读取外部方法/属性/常量的原始签名；新增 `ResolveExternalConstant` 查询库级常量。
- 测试文件 `internal/semantic/external_typelib_test.go` 覆盖外部类型、Enum 成员、Dispatch 方法签名、库级常量、大小写不敏感查找及同名类型按类型库顺序优先。
- 提醒：当前并未自动解析 AST MemberExpression，也没有执行外部 COM Invoke/PropertyGet/Let/Set；DISPID 字段和真实 OLE TypeLib Provider 尚未实现。不能宣称 VBA 源码已经能直接调用外部 Automation 对象。
- 实现提交：`e6ba203b`（Symbol 外部元数据）、`af9d1926`（外部类型分类）、`90200b0a`（TypeLibrary Scope）、`de8bb341`（分析查找链）、`18b3ee0d`（外部成员 API）、`2da57ccf`（AST TypeReference 修正）、`f36ee6f0`（外部 Enum 成员）、`9d1c7804`（同名引用优先级）、`8a78a559`（语义测试）。
- 下一步：将现有 Semantic Member 元数据传递给运行时 BoundHostMember/AutomationCall，并实现 Property Get/Put/PutRef 分派；不要让 semantic 直接依赖 COM 或 Office 内核。
- 当前无有效 Go Runner 执行记录。



## 2026-12-04 — Automation 元数据与命名参数宿主调用

- `internal/typelib/model.go`：
  - 新增 `InvokeKind` 强类型及 `InvokeMethod`、`InvokePropertyGet`、`InvokePropertyPut`、`InvokePropertyPutRef`。
  - Member 增加 `DISPID int32`、`HasDISPID`、`HelpString`、`Hidden`、`Restricted`。
  - Parameter 增加 Direction（In/Out/InOut）、IsRetval、IsLCID、IsParamArray；保留 Optional/ByReference/HasDefault/Default。
  - Type 增加 DefaultInterface、SourceInterface、Hidden、Restricted。
  - Validate 检查类型类别、成员类别、调用类别、参数方向；拒绝同一参数同时为 retval 与 LCID；检查全局常量只能是 MemberConstant 且不能重名。
- `internal/runtime/members.go` 新增 `NamedArgument{Name,Value}` 和 `NamedMemberInvoker`。这是中立运行时接口，不依赖 typelib 或 COM。
- `internal/interpreter/context.go` 在对象成员调用路径中识别 NamedMemberInvoker，保留 AST 参数的 Name 和顺序并传入 Adapter；若 Adapter 仅实现旧的 MemberInvoker，则仍支持纯位置参数，但命名参数明确报错。
- 新增 `TestAutomationMemberPreservesDispatchAndParameterFlags`、`TestLibraryValidateRejectsInvalidAutomationMetadata`、`TestHostMemberInvocationSupportsNamedArgumentsThroughAdapter`。
- 当前边界必须保留：NamedArgument 只有 Variant 值，暂未传 ByRef 引用；运行时调用尚未接收 Semantic Binder 解析出的 DISPID/InvokeKind/参数签名；属性 Get/Put/PutRef 的统一调度和 COM VARIANT 转换尚未实现。
- 提交：`092ba4aa`、`ab7eeb32`、`c327ec50`、`765472c0`、`9f90fdd2`、`ba2cf531`、`e9197be9`、`9d4ba126`、`a4dfd62e`。
- 本轮没有可读的 Go Runner 结果，不能宣称 gofmt/go test/go vet 已通过。
- 下一步优先实现带元数据的 BoundHostMember/AutomationCall：由语义层提供 member identity、DISPID、InvokeKind、ReturnType 和参数定义；解释器执行时将 AST 参数绑定为按签名排序的参数槽，保留 Missing/Optional 和 named 参数；随后增加 Property Get/Put/PutRef 独立入口。ByRef 需要额外设计稳定 l-value 引用，不能通过复制 Variant 假装支持。


## 2026-12-04 — Type Library Registry / Project 快照隔离
- 新增 `internal/typelib/clone.go`：`Library.Clone()` 复制类型、成员、参数和全局常量的结构切片。
- Registry 注册时复制输入；每次加载返回独立结构快照。修改源 Library 或某次读取结果不会影响后续读取。
- Project.ResolveTypeLibraries 对 Provider 返回值及已有库建立 Project 自有快照；原子发布和引用顺序保持不变。
- 测试覆盖 Registry 输入隔离、读取结果隔离，以及 Project 不再直接持有 Provider 返回指针。
- 提交：`c231d687`、`cb5f1c65`、`851e4872`、`d49f01d6`、`7db3049d`。
- 限制：只做结构切片复制；`Member.Value` / `Parameter.Default` 是不透明 `any`，未做任意对象深拷贝。宿主 Provider 必须保证这些 payload 不可变，或自行提供副本。
- 当前 CI 的失败记录仍表现为 `runner_id=0`、`steps=[]`，没有 Go 测试执行证据；本轮不宣称测试通过。
- 下一步：实现 BoundHostMember / AutomationCall，将 Semantic Member 的 DISPID、InvokeKind、参数签名传入运行时；再补 Property Get/Put/PutRef 与 ByRef 参数引用回写。

- 回归测试同步调整：`TestRegistryRegistersAndLoadsByIdentity` 不再要求返回注册时的原始指针，而是验证 identity 相同且返回值独立；提交 `9c13a338`。
- 按 DEVELOPMENT_PLAN 复选框重新统计：451/752（60.0%）；仅为任务登记完成率。


## 2026-12-04 — Automation 外部成员签名绑定
- 新增 `internal/semantic/external_binding.go`：
  - `BoundExternalMember` 是稳定调用描述符，复制成员参数切片并携带 Type/Library identity、DISPID、InvokeKind、ReturnType。
  - `BindExternalMember` 验证调用元数据和参数签名，拒绝重复参数名、无效 ParamArray 和不合法的 Optional 顺序。
  - `BindArguments` 把位置/命名参数绑定为声明顺序的参数槽，命名匹配不区分大小写；检查未知参数、重复赋值、过量位置参数和缺失必需参数。
  - Optional 缺省用 Missing 标记，显式 nil 保持为已提供值；LCID/retval 为隐藏 Adapter 槽；ParamArray 汇集剩余位置参数。
- 新增 `internal/semantic/external_binding_test.go`，覆盖 descriptor 参数快照、命名参数顺序、Optional Missing、隐藏槽、错误路径、ParamArray。
- 提交：`1cde2211`、`5b4d6823`、`c02a8ce1`。
- 边界：参数值目前为 opaque `any`，尚未转换为 runtime.Variant；ByRef 尚未携带 l-value 引用；Optional Default 的值转换由后续 Host Adapter 执行。未取得有效 Go Runner 测试日志，不宣称测试通过。
- 下一步：把 BoundExternalMember/参数槽接入 interpreter HostObject；实现 Property Get/Put/PutRef 调度和 ByRef 引用回写。

- 后续增加元数据一致性约束：Method 只允许 InvokeMethod；Property 不允许 InvokeMethod；ParamArray 必须是最后一个 Variant 参数且不能 Optional/Default；HasDefault 要求 Optional。测试覆盖这些非法组合。
- 新提交：`5a468d9e`、`c90fc14d`。
- 当前计划统计 456/761（59.9%，按 DEVELOPMENT_PLAN 复选框计算）。当前代码提交没有可用 CI status；没有本地 Go Runner，本轮不声称测试通过。

## 2026-12-04 — 外部 Automation 参数绑定边界修正
- `BoundExternalMember.BindArguments` 现在追踪是否已出现命名参数；后续位置参数立即报错。
- ParamArray 不允许命名传入，只能由尾部位置参数收集。
- 新增回归测试：`TestBindExternalArgumentsRejectsPositionalAfterNamed`、`TestBindExternalArgumentsRejectsNamedParamArray`。
- 提交：`49171a0f`、`78394bf7`。未取得实际 Go 测试运行结果。

## 2026-12-04 — Host 调用参数预检
- 新增 `validateHostCallArgumentShape`，在 Host Object 调用路径求值参数前运行。
- 预检拒绝 nil/缺失参数节点、重复命名参数（大小写不敏感）、命名参数之后的位置参数。
- 新增 `TestValidateHostCallArgumentShape` 表驱动测试。
- 实现/测试提交：`f1f27fdf`、`fcfbd1bc`、`ac786faa`。
- 未取得 Go 测试实际执行结果；后续可进一步增加参数表达式副作用测试。

## 2026-12-04 — Host 参数预检执行顺序测试
- 在 `host_member_test.go` 增加 `TestHostCallArgumentPreflightRunsBeforeArgumentEvaluation`。
- 使用重复命名参数和未知表达式组合，验证结构校验先于参数表达式求值，并确认 Adapter 未调用。
- 提交：`f1af5ce7`。测试未实际运行。

## 2026-12-04 — Automation Dispatch 契约接入交接
- 运行时新增 `internal/runtime/dispatch.go`：
  - `DispatchRequest`：LibraryIdentity/LibraryName/TypeName/MemberName/DISPID/HasDISPID/InvokeKind/Arguments。
  - `DispatchArgument`：Name、Value、Missing、ByReference、Direction、Optional、HasDefault、Default、Variadic。
  - `DispatchMemberInvoker.InvokeDispatch` 为可选接口。
- `EvaluationContext.evaluateCallAt`（Host Object 分支）现在先查找 DispatchMemberInvoker；若支持则传递 Method 调用、成员名及参数槽；否则退回 NamedMemberInvoker / MemberInvoker。
- 新测试 `TestHostMemberInvocationPrefersDispatchContract` 检查 Dispatch 优先级、Method 类型、源参数顺序和命名参数。
- 提交：`6270af36`（runtime contract）、`7a8b0d7a`（interpreter integration）、`4f6bc726`（test）。
- 当前 Type Library metadata 还未进入该调用路径，因此 Library/Type/DISPID 暂空；ByRef/Direction/Optional/Default 槽位先建立承载结构，未声称已实现回写。
- 未获得有效 Go Runner 测试结果。下轮优先审查 Type Library external symbol 如何在 Project/semantic resolution 中关联到 receiver/member，再把 BindExternalMember 输出映射到 DispatchRequest；同时扩展 Property Get/Put/PutRef 写路径，不能把当前普通 Call 的 Method 默认值误用于属性赋值。


## 下一轮交接：外部 Dispatch 元数据映射（2026-12-04）
- 最新实现：`BuildExternalDispatchRequest(bound, slots)` 位于 `internal/interpreter/external_dispatch.go`。
- 它将 semantic BoundExternalMember/BoundExternalArgument 映射到 runtime DispatchRequest；runtime DispatchArgument 现在额外携带 ParameterType、IsLCID、IsRetval、IsParamArray。
- 该 mapper 不自动连接 EvaluationContext。当前 EvaluationContext 不持有 ProjectScopes 或 external symbol resolver，且 receiver/member AST 尚未做静态类型绑定。下一步先设计显式注入的只读 resolver/Project execution context，避免在每次调用时全局猜测同名成员。
- 参数值必须是 runtime.Variant；opaque any 被明确拒绝。LCID/retval 标记为隐藏槽并填充 Missing sentinel，Adapter 决定 LCID 注入及 retval 输出处理。
- 属性 InvokeKind 映射已由纯函数覆盖，但解释器 property read/assignment 尚未接入 DispatchMemberInvoker。
- ByRef 仅传递声明标志，尚无稳定 LValue handle 或调用后回写。
- 本轮 Go 测试未运行，不能声称通过。先对 mapper/测试执行 gofmt、定向测试和全量测试，再继续扩展。


### 最近补充（2026-12-04）
- BuildExternalDispatchRequest 现在支持零元素 ParamArray：Variadic 为空切片，Value 为 Empty；新增回归测试。
- 最新 main HEAD：`dea04a0b087fa44bc90b6e88a07607b982b867ad`。
- 该 HEAD 的 Go Actions run #4051 在检查时为 queued；更早 HEAD 的 run #4049 为 failure，但 job log 拉取超时，原因未知。不可将 queued/failure 描述成测试通过。
- 计划清单统计：471/780（60.4%，任务登记完成率）。


## 下一轮交接：外部 Type Library 方法调用已接入（2026-12-04）
- 新增 `EvaluationContext.RegisterExternalMemberBinding(symbol *semantic.Symbol)`，调用方从 `ProjectScopes.ResolveExternalMember(moduleName, typeName, memberName)` 获得 symbol 后注册。
- 宿主对象必须实现 `runtime.ObjectTypeProvider`（`VBATypeName() string`）和 `runtime.DispatchMemberInvoker`。执行时用 VBATypeName 与注册时 Type Library Type.Name 匹配，再将已签名绑定传入 DispatchRequest。
- 普通 Host Object 方法调用现在优先走该注册绑定，调用顺序：参数结构预检 -> 表达式求值 -> BoundExternalMember.BindArguments -> BuildExternalDispatchRequest -> InvokeDispatch。
- 默认值支持 nil、runtime.Variant、bool、string、Go 整数、浮点、time.Time 的显式转换；未知类型报错。
- 集成测试在 `internal/interpreter/host_member_test.go`：`TestRegisteredExternalMemberUsesTypeLibrarySignatureDuringVBAInvocation`。
- 注意：仅 Method 真实接入；属性读取和赋值分支还没有接入 Dispatch。不要声称 TypeLib 全自动解析；当前由调用方显式解析 symbol 并注册。外部 ByRef 参数只保留元数据，没有 l-value 写回。
- 下轮建议：实现 host property read 的 PropertyGet 分派，再实现 PropertyLet/Set 的 Put/PutRef；之后引入 LValue reference slot。继续保留无注册绑定对象的原有 Dispatch/NamedMemberInvoker/MemberInvoker fallback。
- 最新相关实现提交：`578c9100`、`4bdb8d26`、`053708a0`、`9db3cdb9`；最终 HEAD 以最新 GitHub 查询为准。
- 最新 HEAD 的 Go Actions #4060 状态为 failure；Job 返回 completed/failure 但 steps 为空，日志接口返回 BlobNotFound，当前无法判断是代码测试失败还是 Runner/基础设施故障。已请求 rerun 该 job，仍待结果。

- CI 复核补充：文档 HEAD `392188fd` 对应 Go Actions #4062 初始 failure（job steps 为空、日志 BlobNotFound），已重新触发并在复查时变为 queued；不能据此判断代码编译或测试失败。


## 下一轮交接：外部属性分派（2026-12-04）
- `readRegisteredExternalMember` 接入无参数 Property Get；`obj.Item` 在注册类型绑定存在时进入 DispatchInvokePropertyGet。
- 普通成员赋值接入 Property Let/Set；`obj.Item = value` 对应 PropertyPut，`Set obj.Item = object` 对应 PropertyPutRef。
- 索引属性赋值 `obj.Item(3) = "changed"` 将索引实参和最终赋值值按 Type Library 参数签名绑定后分派。
- 测试位于 `internal/interpreter/host_member_test.go`，新增 Property Get、indexed Property Let、Property Set 覆盖。
- 重要限制：注册表当前 key 为 Type+Member，一个属性的 Get/Put/PutRef 不能同时注册；需要改成 Type+Member+InvokeKind，读写上下文选择具体绑定。当前 setter 的 value 一律作为最后一个位置参数；命名参数 value/ByRef l-value 回写尚未支持。
- 需要先验证 Actions job 日志或运行环境，再继续处理注册表多 InvokeKind 与 ByRef。

- 注册表现为 Type+Member+InvokeKind 三层键，同一属性 Get/Put/PutRef 可以共存；方法调用优先 Method，若无 Method 则尝试 PropertyGet，属性读取只选 PropertyGet，Let/Set 分别选 PropertyPut/PropertyPutRef。
- Setter 的 value 实参按 Type Library 最后一个可见参数名称传递，支持前面的索引参数使用命名实参。
- `semantic.ExternalArgument.Missing` 已加入并由 BindArguments 保留；显式 Missing 不能用于非 Optional 参数。

- 最新代码提交 `ec4bceeb` 的 Actions #4086 失败，job steps 为空、日志 BlobNotFound；重跑后仍无 steps/logs，不能据此确认 Go 源码失败原因。需要可读 CI 日志或可运行 Go 1.23 的本地/远程 runner。
- 当前计划统计：479/794（60.3%）。


## 下一轮交接：外部 Automation ByRef 引用与回写（2026-12-04）
- 新增 runtime.DispatchReference 接口，见 `internal/runtime/dispatch.go`；`DispatchArgument.Reference` 是真正的调用方存储句柄，不是仅供描述的 ByReference bool。
- `semantic.ExternalArgument.Reference` 和 `BoundExternalArgument.Reference` 传递 opaque 引用；`BindArguments` 会将引用放到正确的签名槽。
- `evaluateExternalArguments(arguments, bound)` 通过参数名/位置映射识别 Type Library ByReference 参数；常规 l-value 使用 `resolveLValue`，并在进入 Adapter 前读取当前值。
- `externalVariableReference.Read/Write` 桥接到 variable.currentValue/assignValue。Adapter 可在同步 `InvokeDispatch` 内读写引用，写回覆盖普通变量、数组元素、属性和 UDT field 等 resolveLValue 已支持的目标。
- 对括号表达式（如 `host.Mutate((counter))`）创建隔离临时引用，模拟 VBA 强制 ByVal；不会将 Adapter 的修改写回原 counter。
- 非 l-value（例如 `1 + 2`）、常量和无引用句柄的非 Missing ByRef 槽会报错。
- 新增测试位于 `internal/interpreter/host_member_test.go` 与 `internal/interpreter/external_dispatch_test.go`；尚未运行 Go 1.23 测试，不能声称通过。
- **Adapter 实现要求：** 读取参数请使用 `request.Arguments[i].Reference.Read()`；需要回写时使用 `Reference.Write(value)`。单独改写 request.Arguments[i].Value 不会自动写回 VBA 变量。必须在 InvokeDispatch 返回前完成写回。
- 下一步：检查最新 Actions 日志；然后将外部 Type Library resolver 注入 ProjectExecutionCoordinator/ProjectExecutionContext，解决显式注册的手工步骤，并继续补齐默认成员、索引属性 Get 和异步/并发边界策略。

- 后续扩展：`resolveLValue` 的 Host Object 分支已接入 `registeredExternalPropertyCell`。对于已注册的属性，读取走 PropertyGet，写入根据 Let/Set 选择 PropertyPut/PropertyPutRef；索引属性保留 AST 参数并在读写两端分别按各自 Type Library 签名绑定。
- 测试 `TestRegisteredExternalByRefPropertyLValueWritesThroughPropertyPut` 覆盖将 `host.Value` 作为 ByRef 实参，Adapter 调用引用的 Write 后通过 PropertyPut 写回宿主属性。
- `evaluateExternalArguments` 对 ParamArray 的额外位置参数会持续映射到尾部 ParamArray 槽。

- CI 最新复核：HEAD `79b825d8` 对应 Actions #4106 failure；job 无 steps/logs，日志 API 返回 BlobNotFound。Go 1.23.2 本地环境存在，但当前网络 DNS 无法解析 github.com，不能拉取仓库执行测试。
- 不要把 #4106 failure 归因为源码失败；目前没有可读执行步骤/日志，结论未知。


## 2026-12-04 — 索引 Automation 属性 ByRef 回写回归覆盖

- 新增 TestRegisteredExternalIndexedPropertyByRefWritesThroughGetAndPut：将 host.Item(5) 作为 Automation 方法的 ByRef 实参，验证解释器先按索引参数执行 PropertyGet，Adapter 对引用写入后再按相同索引执行 PropertyPut。
- 测试同时检查最终值、索引值和 Dispatch 顺序（PropertyGet → Method → PropertyPut），用于防止索引参数在 l-value 代理闭包中丢失或被错误重排。
- 提交：454e9a6082a22c3b32813ed445b93d15032d2f1c。
- 本次提交触发 Actions Run #4108（47249414650），结果为 failure，但 job 的 runner_id=0 且 steps=[]；没有 Go 命令执行记录或可读日志。不能据此判定新增测试通过或源码失败。
- 后续应优先取得可工作的 Go 1.23 Runner，执行 gofmt -w internal/interpreter/host_member_test.go、定向测试 go test ./internal/interpreter -run TestRegisteredExternalIndexedPropertyByRefWritesThroughGetAndPut -count=1，再执行 go test ./... 与 go vet ./...。
- 下一步实现重点：将 Type Library 解析结果注入 ProjectExecutionCoordinator/ProjectExecutionContext，减少调用方逐个注册 Symbol 的手工步骤；随后补齐默认成员的静态/运行时解析、索引属性 Get/Put 的命名参数与 ByRef 语义，并定义 DispatchReference 的同步调用生命周期约束。


## 2026-12-04 — Type Library 批量注册与属性访问器模型

- 修正 `typelib.Library.Validate` 的成员唯一性规则：现在以“成员名 + InvokeKind”作为唯一键，允许同一 Automation 属性同时包含 PropertyGet、PropertyPut、PropertyPutRef；仍拒绝同名同 InvokeKind 的重复描述。
- 新增 `EvaluationContext.RegisterExternalTypeLibrary(library)`：一次性绑定一个 Type Library 内所有方法和属性访问器；先完成 Library.Validate 与所有 semantic.BindExternalMember，再检查既有注册冲突，最后统一提交，保证失败时不留下部分注册。
- 保留 `RegisterExternalMemberBinding(symbol)`，现有逐成员集成代码无需迁移。
- 新增 `internal/interpreter/external_registry_test.go`：覆盖 Get/Put/PutRef 同名属性共存、方法批量注册、无效签名失败不产生部分注册、已有成员冲突失败不产生部分注册，以及重复 accessor identity 检查。
- 相关提交（均在 main）：`de46904e823a3c7d17b641a9aa6d298d87801412`、`698c0de74a787607e6bdc143bd7eb91cf8c5cd30`、`195ee5c127fa2c5eb3a607d7dfd7e2d7366f26a1`。
- Actions 对三个提交均触发失败，但最新 job 未提供可读步骤/日志（此前同一 workflow jobs 的 runner_id 为 0，日志下载返回 BlobNotFound）。目前没有 Go 编译或测试执行证据；不得声称通过。
- 后续优先在有效 Go 1.23 环境执行 `gofmt`、`go test ./internal/typelib ./internal/interpreter`、`go test ./...` 和 `go vet ./...`。随后再实现 Type Library Provider/Resolver 到 ProjectExecutionContext 的生命周期集成；本轮批量注册 API 是底层运行时接口，不等于已完成自动加载。


## 2026-12-04 — 项目引用图级 Type Library 注册

- 将 `RegisterExternalTypeLibrary` 提升为项目引用图级操作：遍历当前 `EvaluationContext` 可达的 `projectReferences`，在每个上下文写入相同的外部成员绑定。
- 注册过程先校验全部库、构建全部绑定，再对整个运行时项目图预检冲突，最后统一提交；新增跨项目图冲突测试，确保引用项目发生冲突时调用方上下文也不会留下部分注册。
- 使用 `ProjectExecutionCoordinator.mu` 串行化注册与过程入口；一旦执行图冻结或调用深度非零，禁止注册，避免检查与提交之间出现过程入口竞态。
- 新增 `RegisterProjectTypeLibraries(root *project.Project)`：遍历已加载项目及其 `Reference.Target` 图（支持循环引用），收集已解析 `TypeLibraries`，再一次性安装到运行时项目引用图。按 Type Library Identity 去重，避免同一 GUID 库被多个项目引用时重复注册。
- 新增测试：运行时项目引用图传播、冻结后拒绝注册、跨运行时上下文原子性、项目模型引用图遍历/循环引用及重复库去重。
- 相关提交：`62ca4c1b60c01b63c19a5c8c7928baedcd245bc5`、`229544466276f779f4b029ab41832b6820b5e03b`、`9b442083e4e11d049e0ab30c678a61ee92ddd9a2`、`15cce54d396e90fd69354b9fb1df3157e577b816`、`257a5101dd079bfd0ea3712e6b364709ba37d61a`、`34fb7767ed6460de0de621c5096cac01678a20fe`、`23c4a0133dfe3fdd6ecec336b3d5399a72b924d8`、`ce8f6397a9c641fa6cf226cfdfb8b5744f15289d`、`b0bb093da62e022ef60fc27c1c2f0021c8070fd3`。
- 验证限制：本地 `git clone` 失败，执行环境无法解析 `github.com`；GitHub Actions 最新 job `Test (Go 1.23)` 为 failure，但 job 无 steps，日志下载返回 BlobNotFound，无法判断 Go 编译/测试是否实际运行。不得将其报告为源码测试失败或通过。
- 下一步：在可用 Go 1.23 环境运行 `gofmt`、`go test ./internal/interpreter ./internal/typelib`、`go test ./...`、`go vet ./...`。之后继续把 `Project.ResolveTypeLibraries(ctx, provider)` 与 `RegisterProjectTypeLibraries` 串接为统一 Project Runtime 初始化入口，并处理类型库常量/枚举、CoClass 默认接口和 ProgID/CLSID 实例化映射。

- 补充一致性约束：旧的 `RegisterExternalMemberBinding` 也已串行化到同一 ProjectExecutionCoordinator，并在执行图冻结后拒绝注册，避免单成员兼容 API 绕过批量注册的生命周期限制；新增对应回归测试。
- 后续 API 使用顺序：先建立全部运行时 `RegisterProjectReference` 边，再确保 `project.Project.ResolveTypeLibraries(ctx, provider)` 已成功，最后调用 `EvaluationContext.RegisterProjectTypeLibraries(root)`。不要在第一次过程执行之后修改项目引用或外部成员注册表。
- 补充提交：`fbdd6108b43f0ab8b616ff347c366537bc605bc9`、`25f5f61418f9c1297a2534cfa28d37bfd3675a22`。

## 2026-12-04 — 项目引用图级 Type Library 原子解析

- 新增 `Project.ResolveTypeLibrariesGraph(ctx, provider)`：从根项目遍历完整 `Reference.Target` 图，支持循环引用；GUID 类型库引用按 Identity 全局去重，Provider 每个不同 Identity 最多调用一次。
- 对每个项目分别构建拥有独立结构快照的 TypeLibraries staging slice；只有整个图全部解析、验证成功且 context 未取消时，才统一发布所有项目的结果。深层项目解析失败不会改变根项目或其他项目已有的 TypeLibraries。
- 新增 `countingTypeLibraryProvider` 测试：覆盖循环引用、跨项目共享库去重、Provider 调用次数、每项目快照隔离，以及深层失败时整个项目图不发布部分结果。
- 相关提交：`903b248a9cda76b0a178aadd7cd7bde8794e022b`、`c06ec751d5c456bb5544f34f7c72a7b729ec2628`。
- 使用顺序：先 `root.ResolveTypeLibrariesGraph(ctx, provider)`，成功后建立运行时 `RegisterProjectReference` 图，最后 `runtimeContext.RegisterProjectTypeLibraries(root)`。现有 `ResolveTypeLibraries` 保留为单项目兼容 API。
- 本轮未获得本地 Go 编译/测试执行环境；需要在 Go 1.23 环境运行 `gofmt -w internal/project/typelibraries.go internal/project/typelibraries_test.go`、`go test ./internal/project ./internal/interpreter ./internal/typelib`、`go test ./...` 和 `go vet ./...`。不得把 GitHub Actions 的无步骤 failure 当成源码测试结果。


## 2026-12-04 — 外部 Type Library Enum 成员与常量求值

- `BuildProjectScopes` 现在将已导入 Type Library 中 Enum 的常量成员作为 `ExternalMemberSymbol` 注入 `TypeLibraries` scope；遵循现有 `seenExternalNames` 和 Type Library 引用顺序，避免后续库的同名符号覆盖先出现的定义。成员符号保留 Enum 名称、ExternalType、Library 和原始 Member 元数据。
- `EvaluateConstantExpression` 支持 `EnumName.MemberName` 与可见的未限定外部枚举成员；支持整数、有符号/无符号整数、float32/float64、string、bool 的标准化常量载荷。超出 int64 范围的 uint64 返回 overflow；未知宿主载荷 fail-closed，不做字符串化猜测。
- 同步扩展 Optional 参数默认值的常量判定和求值路径：外部 Enum 成员可用于常量默认表达式，不只是在普通常量求值 API 中可用。
- 新增测试覆盖外部 Enum 成员进入 scope、未限定成员求值、限定成员求值、Optional 默认值求值以及不支持的宿主载荷拒绝。
- 实现提交：`b10a1c422d6d1ed02bb94d2990994902c2afc234`、`ae89c85682d23bcebd785b3fdb176f808f041584`、`cae77b4960153e613d6ad615ded0daf4fd556f1c`、`8fcaa1f5c7deb4660f309bf7601aef9f2bb3198a`；测试提交：`196d564f7e385081fd688e6be6114cd76df04cfa`、`e4b0e0c21f82b025c479e0cd5aafbbf577d021fe`。
- 边界：该改动完成的是 ProjectScopes/compile-time constant 语义层注入，不代表解释器运行期已把所有 Type Library 常量注册进 `EvaluationContext.Variables`；后续需基于现有执行入口明确连接语义分析结果与运行时环境，并处理本地声明遮蔽及 Option Explicit 的一致性。
- 待真实 Go 1.23 环境执行 `gofmt -w internal/semantic/project_scopes.go internal/semantic/constant_eval.go internal/semantic/qualified_constant_defaults.go internal/semantic/parameter_defaults.go internal/semantic/external_typelib_test.go`、定向测试、`go test ./...` 和 `go vet ./...`。当前未实际执行，不能宣称通过。

 
## 2026-12-04 — Type Library 常量与 Enum 运行时接入

- `EvaluationContext.RegisterExternalTypeLibrary` / `RegisterProjectTypeLibraries` 现在除 callable member bindings 外，还会把 Type Library 全局常量和 Enum 常量注册到每个可达项目上下文的根 Environment。
- 导入常量以只读 Environment cell 保存；模块 Environment 是根 Environment 的子作用域，因此模块局部声明自然优先于外部常量，外部常量不能被赋值。
- 新增运行时 Enum 注册表，支持 `EnumName.MemberName` 限定访问；Enum 值要求符合 VBA Long 的有符号 32 位范围，并附带 `WithEnumType` 的类型名和 Type Library identity。
- 标准常量转换支持有符号/无符号整数、Single/Double、String、Boolean；超出 LongLong 范围的 UInt64 和未知宿主载荷拒绝转换。所有常量在提交任何外部成员绑定前完成转换验证。
- 注册仍沿用项目引用图事务：检查所有可达上下文的执行冻结状态，预检已有 callable/Enum 冲突，随后发布 bindings、Enum registry 和常量 cells。
- 新增测试：运行时全局常量和 Enum 限定成员读取、Enum identity 保留、常量不可赋值、项目引用图中向所有上下文传播，以及不支持常量载荷时不发生部分 callable binding 注册。
- 实现提交：`8026723`、`3d2e262`、`7d95568`、`a2193a2`；测试提交：`c7adfb5`、`95121d6`。
- 尚未在本地 Go 环境执行格式化或测试。需要运行 `gofmt -w internal/interpreter/context.go internal/interpreter/external_registry.go internal/interpreter/external_registry_test.go`、`go test ./internal/interpreter ./internal/semantic ./internal/typelib`、`go test ./...` 和 `go vet ./...`。GitHub Actions 若无 runner steps，不视为测试结果。

- 后续边界修正：Enum 常量转换也接受 Byte 载荷（并检查其 32 位范围），避免无符号 8 位值被误判为非整数；提交 `5006237`。

 
## 2026-12-04 — Type Library CoClass 工厂与对象创建入口

- 新增 `EvaluationContext.RegisterTypeLibraryCoClassFactory(library, coClassName, progID, factory)`，将经过验证的 CoClass 注册到现有 object factory registry。
- 注册时校验目标类型确实是 `KindCoClass`、具有 CLSID、声明默认接口，且默认接口存在并且是 Interface/Dispatch 类型。
- 注册别名包括 CoClass 名称、CLSID 和可选 ProgID；所有别名先统一预检冲突，再一次性写入，避免重复工厂导致部分别名发布。
- 新增 `CoClassActivation` 元数据，工厂回调可获得 Type Library identity/name、CoClass name、CLSID 和 default interface；实际 COM/Office 激活仍由宿主 Adapter 实现。
- 激活返回对象必须实现 `runtime.ObjectTypeProvider`，并匹配默认接口名或通过 `runtime.ObjectInterfaceProvider.ImplementsVBAType` 声明支持默认接口。
- 已接入现有 `New CoClassName` 和 CLSID/ProgID factory alias；新增 `CreateObject("ProgID")` 内建入口，但它只激活已显式注册的 Adapter factory，不调用系统 COM、不创建隐式进程内 COM 服务。
- 新增测试覆盖类名、CLSID、ProgID、New、CreateObject、默认接口校验及注册失败不发布别名。
- 实现提交：`31689f1`、`8c3ec1b`、`29f2025`；测试提交：`860fe19`、`e1a629c`、`7d1de18`。
- 验证仍待可用 Go 1.23 环境：执行 gofmt、`go test ./internal/interpreter ./internal/typelib ./internal/semantic`、`go test ./...`、`go vet ./...`。不得将没有执行步骤的 GitHub Actions failure 解释为源码测试失败或通过。

 
## 2026-12-04 — GetObject 运行中对象引用解析

- 新增 `ObjectReferenceResolver` 和 `EvaluationContext.RegisterObjectReferenceResolver`，为宿主提供独立的运行中对象查找入口。
- 新增 VBA 内建 `GetObject(pathname, class)`，支持 0–2 个语法参数并在运行时要求至少提供 pathname 或 class；省略参数以 `runtime.Missing()` 传给 Adapter，保留 Missing 与 Empty 的区别。
- GetObject 与 CreateObject 严格分离：GetObject 只委托给 host reference resolver，不调用 CoClass factory；CreateObject 仍只调用显式注册的工厂。
- resolver 必须返回 Object Variant；返回标量或未配置 resolver 时给出明确错误。宿主查找失败错误原样向 VBA 调用方传播。
- 新增测试覆盖 pathname/class 参数、已存在对象身份、无 resolver、空参数、Missing 参数保留、非法返回类型和 resolver 重复注册。
- 提交：`109eaca`、`28e7e65`、`bb710d0`、`944b392`、`992ccf2`、`e076977`。
- 待验证：gofmt 与 Go 1.23 测试。建议先执行 `gofmt -w internal/interpreter/context.go internal/interpreter/builtin_functions.go internal/interpreter/object_reference.go internal/interpreter/external_registry_test.go`，再执行 `go test ./internal/interpreter ./internal/runtime ./internal/typelib`、`go test ./...`、`go vet ./...`。

 
## 2026-12-04 — 外部 Automation 对象接口视图

- 新增 `externalInterfaceView`：为外部宿主对象创建静态 VBA 接口视图，视图的 `VBATypeName()` 返回所查询的接口名，成员绑定因此可以按接口 TypeName 命中。
- 新增 `EvaluationContext.QueryExternalInterface(value, interfaceName)`：只接受 Object/Nothing；Nothing 保持 Nothing；必须由宿主对象的 `runtime.ObjectInterfaceProvider` 明确报告支持目标接口，否则拒绝查询。
- 视图转发 `runtime.DispatchMemberInvoker.InvokeDispatch` 到原始宿主对象，保留原始 DISPID、InvokeKind、TypeName 和参数请求；通过 `runtime.ObjectIdentityProvider` 保持 VBA 对象身份不变。
- 这是一种 host-neutral 接口查询 contract，不直接依赖 COM IUnknown/QueryInterface，也不假设 GoVBA 管理 COM 引用计数。宿主可在自己的 `ImplementsVBAType` 中桥接真实接口查询。
- 新增测试覆盖接口视图静态类型、原始对象身份、DispatchRequest 转发，以及 Nothing/不支持接口/标量/空接口名拒绝行为。
- 提交：`6416347`、`417e093`，以及后续断言修正提交。
- 注意：本 API 是宿主可调用的显式接口视图入口；目前还没有把所有 VBA 变量声明的接口类型自动转换接入此入口。后续需要在类型赋值和参数传递时统一接入 QueryExternalInterface，同时补上 Type Library 接口注册校验。
- 待验证：Go 1.23 环境执行 gofmt、解释器测试和全量测试。

- 后续格式整理：`8547098`，统一 `external_interface_view.go` 的 Go 格式。
- 集成边界说明：当前接口视图可被宿主显式取得，并可直接承载已注册到接口 TypeName 的外部成员绑定；尚未自动把 VBA 声明类型、函数参数/返回值的接口强制转换统一路由到 `QueryExternalInterface`。继续开发时应优先补齐这一层，再扩展事件源接口与多接口属性访问。

 
## 2026-12-04 — 外部接口视图接入 Set 类型赋值

- 扩展 `interfaceViewValue`：外部宿主对象实现 `runtime.ObjectInterfaceProvider` 并声明支持目标接口时，赋值给 `As InterfaceName` 变量会自动包装为 `externalInterfaceView`。
- 已有 class module 的 `classInterfaceView` 路径保持原样；外部对象和内部类接口视图继续分开处理，避免破坏内部 Implements 的契约成员解析。
- 外部接口视图再次赋值到另一个接口类型变量时，会从现有视图解包到原始对象，再验证并创建目标接口视图，避免错误地保留旧静态接口名。
- 新增测试覆盖普通 Set 赋值自动视图转换、目标接口静态类型、对象身份保持、Dispatch 调用，以及跨接口视图重新赋值。
- 提交：`a92c630`、`1bbc33b`、`19348a9`，测试格式整理提交随后追加。
- 当前仍未把函数参数/返回值的所有类型转换路径统一接入，也未通过 Go 编译测试；需要 Go 1.23 环境执行 gofmt 和测试。

## 2026-12-04 — 外部接口视图的括号强制 ByVal 参数转换

- 检查了 invokeProcedureDeclaration 的参数绑定路径：普通 ByVal 参数已调用 interfaceViewValue；函数/Property Get 返回值也已有接口视图转换；但 ByRef 参数通过额外括号强制 ByVal 的隔离分支此前只做 validateObjectType，没有包装静态接口视图。
- 修复 internal/interpreter/context.go：强制 ByVal 分支在验证宿主对象支持目标类型后，调用 interfaceViewValue，使过程帧中的临时值具有目标接口的静态 TypeName，同时保留宿主对象身份。临时值仍然隔离，不会将参数修改写回调用方变量。
- 新增 TestForcedByValExternalInterfaceArgumentCreatesTypedView：注册接口类类型，使用实现 ObjectInterfaceProvider 的外部对象，调用 EchoInterface((widget))，断言过程返回值具备 IWidgetAdvanced 静态类型并保持原始宿主身份。
- 提交：实现 d6f3c6156b07f2f182570625825c106d4a88b82a；回归测试 24b17e88a4d9abbea584a26ad8adf7a763d20a5c。
- 验证限制：Go Actions run #4173（Go 1.23）failure；Job 144779870878 返回 steps: null、logs_url: null，日志下载为 BlobNotFound，无法据此判断源码或测试是否失败。尝试本地克隆仓库时执行环境无法解析 github.com，未能运行 gofmt/go test/go vet。因此该修复和测试已提交，但尚未验证通过。
- 下一步：继续检查 Type Library 外部接口类型能否从已加载 Project/Reference 的声明类型解析到 declaredObjectType；随后实现 ByRef 对象接口参数的类型兼容规则，不能简单将调用方变量的声明类型改写为被调过程接口类型，以免破坏真正的 ByRef 存储别名语义。

## 2026-12-04 — Type Library 外部对象类型进入声明类型系统

- `EvaluationContext` 新增 externalObjectTypes 注册表；批量注册 Type Library 时，将 KindInterface、KindDispatch、KindCoClass 作为外部对象类型登记，并沿 Project Reference Graph 原子传播。
- `declaredObjectType` 现在能够解析已注册的外部接口/Dispatch/CoClass 类型；`variableDefaultForType` 将其识别为对象类型，默认值为 Nothing。因而 `Dim x As IWidget`、过程参数 `ByRef x As IWidget` 和函数返回类型不再被误判为未知 UDT/不支持类型。
- 注册前对整个项目引用图进行冲突检查：拒绝与 VBA Class/UDT、已注册 Enum 冲突的外部对象类型，并拒绝多 Type Library 之间同名对象类型的歧义；校验完成前不写入任何上下文。
- 新增测试覆盖 Type Library Dispatch 类型解析、Nothing 默认值、与 VBA Class 冲突时无部分注册，以及外部接口类型作为 ByRef 过程参数的端到端声明/赋值/调用与对象身份保持。
- 提交：ce2d956f（类型解析）、1afd67fa（Type Library 注册）、d8857046（基础测试）、8443052d（ByRef 集成测试）、89590583（歧义类型校验）。
- 验证：Go Actions run #4180 当前 queued；此前连续 runs #4176–#4179 均快速 failure，Job 没有返回 steps/logs，不能判断源码编译/测试结果。尚未取得有效 Go 1.23 gofmt/go test/go vet 结果。
- 下一步：为外部类型声明补充 Type Library BaseType/继承链解析和接口兼容性验证；继续检查 CoClass 默认接口与 SourceInterface/WithEvents 的类型关联，避免把所有 COM 类型都简单视为互相可赋值的对象。

- 后续冲突边界补充：外部对象类型注册现拒绝与本地/外部 Enum 同名，也拒绝重复注册同名外部对象类型；新增 Enum 冲突原子性回归测试。提交 d9fbdd8b、efa544d9、ee6bcfa7。
- 最新 Actions run #4185（Go 1.23）为 queued；此前 #4180–#4184 仍是 failure 且无 steps/logs。验证状态仍未确定，必须在取得可读 Runner 日志或本地 Go 1.23 执行结果后才能判断。

## 2026-12-04 — Type Library 接口继承链

- EvaluationContext 新增 externalObjectBases，批量注册 Type Library 时记录 Interface/Dispatch/CoClass 的 BaseType。
- registeredExternalMember 从宿主对象的 VBATypeName 开始查找成员；当前类型没有对应 InvokeKind 时沿 BaseType 逐级回溯，因此派生接口可调用基接口声明的方法和属性访问器。
- 注册前执行继承图 DFS 循环检测；循环继承会在任何类型、基类型或成员绑定写入前失败。未知基类型允许保留，以兼容 IUnknown/IDispatch 等未随 Type Library 一同提供的 Automation 基接口。
- 新增派生接口继承基接口成员、循环继承注册原子性测试。
- 提交：5b9cc75d（继承元数据）、6ab21ed6（继承成员查找）、497daad6（BaseType 注册/循环检查）、e1540e09（类型声明修正）、ba3f30a5（回归测试）。
- 验证：本轮提交后的 Go Actions 结果待查询；之前 runner 仍返回无 steps/logs 的 failure，尚无可确认的 go test 结果。

- CoClass 的默认接口已纳入同一成员解析链：当 `KindCoClass.DefaultInterface` 非空时，以该默认接口作为 CoClass 的成员继承入口；否则保留 `BaseType`。新增 CoClass 默认接口成员绑定测试。提交 d2c78bcc、412cd968。

## 2026-12-04 — CoClass SourceInterface 元数据接入

- `typelib.Type` 增加 `SourceInterfaces []string`，用于表达 CoClass 实现的事件源接口列表；既有 `SourceInterface` 标志用于标识事件接口本身。
- Type Library 注册预先建立类型索引，并校验 CoClass 的每个 SourceInterfaces 项均指向同一注册批次中声明为 Interface/Dispatch 且标记 SourceInterface 的类型；拒绝空名称、未知类型、非事件接口和重复引用，校验失败不提交 CoClass、成员或事件元数据。
- EvaluationContext 新增 `externalSourceInterfaces`，沿项目引用图传播；新增 `ExternalSourceInterfaces(coClassName)` 查询 API，返回副本，避免调用方修改注册表。
- 新增 SourceInterface 正常注册/防御性副本测试和非法事件接口原子拒绝测试。
- 提交：c1d0e67e（Type Library 模型）、fc878eaf（运行时注册表）、d0b4d716（注册与查询）、f470d771（回归测试）。
- 说明：GoVBA 已有 runtime.EventSource、SubscribeEvent 与 WithEvents 绑定/解绑机制；本轮先把 CoClass 事件源接口声明接入元数据层。下一步将把事件源接口签名与 WithEvents handler 签名校验、EventSource adapter 绑定整合起来。

- SourceInterface 模型校验进一步前移到 `typelib.Library.Validate`：`SourceInterface` 标志只能用于 Interface/Dispatch，`SourceInterfaces` 列表只能用于 CoClass，名称必须非空且大小写不敏感去重。新增模型层表驱动验证测试。提交 e00e6594、ee778e9e。

- `typelib.Library.Clone` 已同步深拷贝新增的 `Type.SourceInterfaces` 切片，避免快照副本与原始库共享底层数组；新增 Clone 隔离测试。提交 efdf9520、69d33d8b。

## 2026-12-04 — External Type Definition 运行时快照

- `typelib.Type.Clone()` 新增类型级深拷贝，包含成员参数和 CoClass SourceInterfaces 切片；`Library.Clone()` 复用该实现。
- EvaluationContext 新增 `externalTypeDefinitions`，在批量注册 Interface/Dispatch/CoClass 时保存类型定义快照，并提供 `ExternalTypeDefinition(typeName)` 防御性查询。查询结果保留事件成员的 DISPID、InvokeKind、ReturnType、参数 Direction、ByReference、Optional 等元数据。
- 新增回归测试验证源接口事件签名可查询、参数元数据完整，以及调用方修改查询结果不会污染注册表。
- 提交：94ddcc84（Type.Clone）、1c4cbfa4（运行时存储）、1bd0fb6f（注册与查询）、b23ff596（签名快照测试）、e5376191（Clone 实现复用）。
- 该 API 是事件签名校验和宿主 Adapter 的元数据基础；尚未宣称已完成 WithEvents 与外部 COM Connection Point 的实际连接。

## 2026-12-04 — 外部 WithEvents 处理器签名校验

- ClassDefinition 保存每个 WithEvents 字段声明的类型名；绑定事件时，根据字段类型定位 CoClass 的 SourceInterfaces，并从已注册 Type Definition 中解析事件成员。
- 外部事件处理器校验事件是否真实声明、是否跨多个源接口产生歧义、参数数量是否符合 required/trailing optional 约束，以及参数类型是否兼容。Variant 处理器参数可接收任意源类型；Automation 类型名映射了 BSTR/String、LONG/Long、I4/Long、I2/Integer、R8/Double、VARIANT_BOOL/Boolean 等常见别名。
- 参数比较明确暂不把 COM ByReference 标志直接等同 VBA ByRef：Type Library 文档模型已指出两者语义并非完全一致，需要结合实际 Automation 调用约定另行处理。
- 新增签名校验测试，覆盖 Long/BSTR 别名、可选尾参数、错误类型、过多参数和不存在的事件。
- 提交：35b879a4（保留 WithEvents 字段类型）、4e959b3a（签名校验）、fc536799（测试）、4bf56df9（Automation 类型归一）、2283c666（可选参数位置校验）。
- 限制：当前校验发生在运行时绑定阶段；尚未接入完整的编译期诊断，也尚未实现真实 COM Connection Point adapter。

## 2026-12-04 — Automation 事件参数 ByRef 写回

- 在 `internal/runtime/events.go` 新增 `AutomationEventArgument` 与可选接口 `AutomationEventSource`，保留原有 `EventSource` 的 `[]Variant` 兼容契约。
- `WithEvents` 绑定优先使用 `AutomationEventSource`。事件回调将参数交给现有 `invokeNamedProcedure` / `bindHostMemberArguments`，复用过程参数绑定、ByRef 临时单元和写回语义；当处理器参数为 ByRef 且宿主事件参数提供 `DispatchReference` 时，将修改值写回宿主引用。
- 写回错误会返回到事件分发方，并包含 WithEvents 字段、事件名和参数名。宿主未提供引用时仍可按 ByRef 局部临时变量执行，不会伪造宿主写回。
- 新增 `TestWithEventsAutomationEventWritesBackByRefArgument`，以 LONG [in,out] 事件参数验证处理器对值加 5 后写回宿主引用。
- 提交：d342c407（runtime 引用型事件契约）、49f75026（解释器写回）、5673835d（测试）。
- 兼容性边界：旧 `EventSource` 继续只传值；要实现 COM Connection Point 的真实 ByRef 传递，平台 Adapter 必须实现 `AutomationEventSource` 并提供可读写 `DispatchReference`。

## 2026-12-04 — Automation 事件参数方向与元数据

- 扩展 `runtime.AutomationEventArgument`，补充 Name、Direction、Optional、ParameterType、HasDefault、Default，避免 Adapter 为传递事件签名元数据另建解释器依赖；Direction 使用 Automation 的 `in` / `out` / `inout` 字符串约定。
- 明确 `AutomationEventSource` 的同步回调约束：订阅处理器必须在底层事件回调返回前完成执行，以保证 ByRef 引用写回在事件派发期间完成；unsubscribe 必须可重复调用。
- 修正写回条件：仅当 VBA handler 参数为 ByRef、Automation 参数 ByReference=true 且方向为 out/inout 时写回；[in] 参数即使以可引用形式传入，也只能修改 VBA 临时单元，不得写回宿主。
- 扩展回归测试覆盖 [in,out] 写回与 [in] 不写回，并修正测试中重复触发导致预期值变化的问题。
- 提交：4f48355b（事件参数元数据）、caa3332f（方向控制写回）、ccc5a7e9（方向测试）、36613141（修正重复派发测试）。
- 仍需后续完善：Out-only 参数的初始值处理、多个 ByRef 参数的写回失败策略，以及真实 COM Adapter 的参数封送。

## 2026-12-04 — 多参数事件 ByRef 写回失败保护

- 将 Automation 事件 ByRef 写回逻辑提取为独立函数：先收集符合 ByRef + ByReference + `[out]`/`[in,out]` 条件的目标，再读取所有目标的旧值；任何快照读取失败时，不会开始写入。
- 写入按事件参数顺序执行。任一写入失败时，从失败目标开始逆序尝试恢复旧值，尽量避免多个 ByRef 参数只更新一部分；若恢复也失败，错误会同时包含原始写回失败和回滚失败信息。该机制是尽力回滚，不构成宿主多引用的原子事务保证。
- 新增 `TestAutomationEventByRefWriteBackRollsBackEarlierWrites`，覆盖第二个引用写入失败时第一个引用恢复旧值。
- 提交：f5f26f14（提取并实现回滚保护）、b001f119（回滚测试）、516d5cc7（同时恢复失败目标）。
- 仍未实现 Out-only 参数的类型化初始值生成；目前不应把 `Empty`/零值策略假定为所有 VBA 类型都正确，后续需按 VBA 类型系统统一实现默认值构造。

## 2026-12-04 — Type Library Property accessor 显式解析

- ProjectScopes.ResolveExternalMember 过去对同名成员返回首个条目；对于同名 Property Get/Put/PutRef，这种行为依赖 Type Library provider 的声明顺序，可能把 getter 错当 setter。
- 新增 ResolveExternalMembers(moduleName, typeName, memberName)，返回同名所有 invocation 形式并保留声明顺序。
- 新增 ResolveExternalMemberForInvokeKind(...)，按明确的 typelib.InvokeKind 选择单个 accessor；不存在或重复 invocation 都返回错误。
- 原 ResolveExternalMember(...) 现在只接受唯一声明；同名多 accessor 返回 ErrAmbiguousExternalMember，要求调用者显式选择。
- 新增三 accessor 测试：Get/Put/PutRef 均能独立解析，大小写不敏感，未指定 kind 的查询被拒绝。
- 提交：9f4339590c2340198cc3d546b4799d4e0547e179（实现）、db4df37308527caad65aea508d5079da5f211228（测试）。
- 验证待办：尚无有效 Go 1.23 Runner 测试日志；下一步检查 CI job logs，再补充 Property 默认成员与索引参数绑定回归。
## 2026-12-04 — Automation Default Member metadata and resolution

- Type Library Member 新增 DefaultMember bool。该标记由 Provider 按真实 Type Library 元数据填充（通常对应 DISPID_VALUE）；核心不直接根据 DISPID=0 猜测，以免把不完整/不规范元数据解释成默认成员。
- Library.Validate 限制默认成员必须是 Method/Property；一个 Type 仅允许一个逻辑默认成员名称，但同名属性的 Get/Put/PutRef accessor 可同时标记。
- Type.FindDefaultMember(invokeKind) 按指定 invocation kind 找 accessor。
- ProjectScopes.ResolveExternalDefaultMember(moduleName, typeName, invokeKind) 解析显式默认成员；CoClass 优先进入 DefaultInterface，再按 InvokeKind 选 accessor。
- 测试覆盖 default property Get/Put/PutRef metadata、非默认成员隔离、重复逻辑默认成员拒绝、常量不得作为默认成员，以及 CoClass 默认接口解析。
- 提交：dc69cf21（模型）、68dccbab（模型测试）、607a08f4（语义解析）、e09c7226（CoClass 测试）。
- 后续：把语义解析接入 Interpreter 的隐式默认成员读/调用/赋值路径，并确保 Provider 映射 default metadata；当前尚未声称已实现完整 VBA 默认成员语法。
## 2026-12-04 — Interpreter default-member execution integration
- external_registry.go 增加 registeredExternalDefaultMember，沿外部对象类型及 base/default-interface 链查找 Type Library 中显式标记的 default accessor，并使用准确的 InvokeKind 查找注册绑定。
- evaluateCallAt 对 object(args) 增加外部默认成员 dispatch：优先 Property Get，其次 Method；不再要求宿主对象自己实现 runtime.DefaultMemberInvoker 才能执行 Type Library 已声明的默认成员。
- resolveLValue 对变量对象的 object(args) 增加默认索引属性 lvalue；写入时严格区分 Property Put / PutRef，索引参数由 Type Library setter 签名绑定，最终赋值参数按其真实参数名补入。
- 回归测试 TestExternalDefaultMemberCallAndIndexedAssignment 构造 fake Automation Host，验证 getter/Let dispatch、DISPID、索引值及 setter value 参数。
- 提交：e62ed0f3、dc8092d8、41021d9f、6b708e92。
- 未验证边界：无括号的隐式默认值转换、默认属性链式表达式、PutRef 的对象身份写回、多个继承接口出现同名 default metadata 时的歧义诊断。
- CI 最新 run 47260027372 仍显示 failure，但 jobs API 没有 steps 且日志不可下载；目前没有有效的 Go test/gofmt/vet 结果，不得声称通过。
## 2026-12-04 — Default Property Set identity regression
- Added TestExternalDefaultMemberPropertySetPreservesObjectIdentity to exercise `Set items(4) = child` through a CoClass default interface and default Property PutRef accessor.
- The fake Automation host verifies DISPATCH_PROPERTYPUTREF selection, index argument value, and pointer identity of the final rhs object. This guards against accidental Let coercion or object cloning at the dispatch boundary.
- Test commit: cb7199b3.
- Remaining work: Nothing handling; named/optional index arguments; provider-level DISPID_VALUE mapping; default member expression chains and broader inherited-interface conflict semantics.
## 2026-12-04 — Write-only default Automation properties
- `registeredExternalDefaultPropertyCell` now supports setter-only default properties. A default property LValue is created when any of Get/Put/PutRef is present; write operations resolve the appropriate setter independently.
- Reading a setter-only property returns a clear `ErrUnsupportedMember` stating that Property Get is unavailable. The read closure checks for a nil Get binding before binding/evaluating arguments.
- Added `TestExternalWriteOnlyDefaultPropertyCanBeAssigned`, covering `Set items(7) = child`, PutRef selection, index and object identity, plus the expected read error.
- Commits: fix `4cd0c8c1`, guard `20a09f80`, test `9a02ed2a`.
- Next: broaden setter-only coverage for Property Put/Let, named and optional indices; then tackle context-sensitive implicit default-value coercion without breaking object identity contexts.

## 2026-12-04 — Setter-only default Property Put
- Added TestExternalWriteOnlyDefaultPropertyLetAssignment for a Type Library default property exposing only Property Put (no Property Get).
- Executing `items(9) = 11` dispatches Property Put, with the index and rhs value in their expected argument slots. Together with the prior PutRef test, both setter-only assignment kinds are now covered.
- Test commit: 51818c33.
- Next: test named index arguments and optional parameters on setter-only defaults; then verify ByRef/optional binding and proceed to context-sensitive implicit default-value coercion.

## 2026-12-04 — Named and Optional default-property arguments
- Added TestExternalDefaultPropertyNamedIndexAndOptionalParameter.
- Real VBA source `items(index:=9) = 11` targets a Property Put signature with required index, Optional Variant locale, and final rhs.
- Assertions cover parameter declaration order, named index mapping, Missing preservation for omitted locale, and correct rhs placement.
- Commit: fb78febd. Next: add explicit Missing placeholder and ByRef index tests; inspect ParamArray edge cases before implementing context-sensitive implicit default-member coercion.

## 2026-12-04 — ByRef index write-back for default properties
- Added TestExternalDefaultPropertyByRefIndexWritesBack for `items(index) = 11`.
- The fake Automation host writes through DispatchArgument.Reference; the test verifies ByReference metadata, initial argument value, and that the caller's VBA variable is updated.
- Commit: 8bfb96a4. Next: cover explicit Missing placeholders and clarify ParamArray support for indexed property setters, then investigate implicit default-member scalar coercion.

## 2026-12-04 — Explicit Missing placeholders in default-property assignment
- Added TestExternalDefaultPropertyExplicitMissingOptionalIndex for `items(9, ) = 11`.
- Covers parser MissingExpression -> runtime.Missing -> semantic slot -> DispatchArgument.Missing, while preserving the required index and final Property Put rhs positions.
- Commit: 20cebeae. Next: define/reject the Property Put + ParamArray signature edge safely (the assignment rhs is not a ParamArray element), then continue scalar-context default-member coercion.

## 2026-12-04 — Property Put + ParamArray boundary
- `assignRegisteredExternalMember` now rejects a setter whose final visible parameter is ParamArray. The assignment RHS must occupy the setter's final value slot, while ParamArray itself must be final; treating RHS as a named ParamArray argument would be incorrect.
- Added TestExternalDefaultPropertyPutRejectsParamArrayAsValueSlot and verified by assertion that the host is never dispatched.
- Commits: 3ca1f268 (guard), 46930ec8 (test).
- Next: proceed to context-sensitive implicit default-member coercion; first map current scalar conversion paths and preserve object identity/Set semantics.


# 2026-12-04 New 表达式 Project Identity 端到端绑定

- 已在 `main` 提交 `39dc2b7e`：`ast.NewExpression` 增加 `ProjectIdentity`；语义解析在 `ClassSymbol` 命中时绑定 `Symbol.ProjectIdentity`；解释器把身份编码进内部解析请求，`EvaluationContext.Resolve` 按身份调用 `NewClassInstanceByIdentity`。
- 身份绑定优先于当前执行上下文的 Project Identity，解决 Consumer 代码通过引用项目构造同名 Class 时误选 Consumer/其他项目类的问题。Host Object Factory 仍保持最高优先级；未绑定身份的旧 AST 继续兼容旧解析。
- 回归覆盖：语义解析身份绑定；执行项目为 `project.billing`、AST 绑定 `project.crm` 时，`New Customer` 必须实例化 CRM 类。
- 下一步：把 Project Identity 绑定扩展到声明类型、成员访问、ByRef/ByVal 参数兼容与函数返回值的统一类型身份链；同时恢复可用 CI Runner，取得 gofmt、`go test ./...`、`go vet ./...` 的真实结果。在没有执行日志前不得宣称测试通过。

- 后续补充 `TestIdentityBoundNewExpressionKeepsHostFactoryPrecedence`，直接覆盖带 Project Identity 的 New AST 仍优先走 Host Object Factory；提交 `00fd8c6c`。格式整理提交为 `471b0b32`。


# 2026-12-04 过程参数和局部符号 Project Identity

- 已提交 `5172c999`：过程参数、过程局部变量及局部常量符号现在携带 `ProjectIdentity`、`ModuleName`、`DeclarationScope`。递归遍历过程控制流时显式传递所属模块和项目身份，确保嵌套块中的局部声明不丢失上下文。
- 新增测试验证参数 `customer` 与嵌套 If 中的局部变量 `cached` 均继承 `Orders` 模块及当前 Project Identity，并归属同一个 ProcedureScope。测试格式整理提交 `3144c756`。
- 后续应把 TypeReference 解析为明确的类型符号绑定，并基于绑定结果将 Object Identity 写入参数/局部变量运行时 cell；当前提交只补齐符号归属元数据，不代表 ByRef/ByVal 类型兼容已经完成。


# 2026-12-04 TypeReference 符号绑定

- 已在 `main` 增加 `Symbol.DeclaredType` / `Symbol.ReturnType`，并在 `BuildProjectScopes` 完成所有模块声明索引后调用 `bindDeclaredTypes`。
- 当前绑定覆盖模块变量、模块常量、过程参数、过程局部变量/常量、函数/Property 返回类型及 UDT 字段；类型解析成功时保留完整 `ResolvedType`，Class 类型包含所属项目身份和原始 Class Symbol。未知/歧义类型继续由既有诊断阶段报告，不在 Scope 构建阶段吞掉或改变错误语义。
- 回归测试 `TestBuildProjectScopesBindsDeclaredClassTypes` 验证模块变量、参数、局部变量、函数返回值均绑定到同一 Customer Class Symbol 和 Project Identity。
- 下一步：将 `ResolvedType` 真正接入解释器变量创建和过程参数绑定，重点处理 `Object` / `As New` / `Nothing`、ByRef 别名单元格，以及跨项目 Class 实例的身份兼容；不要仅靠类型名字符串比较。


# 2026-12-04 As New 运行时身份修正

- `declareAsNew` 的惰性对象 cell 已补上 `declaredObjectIdentity: c.declaredObjectIdentity(declaration.Type)`。普通 `variable.assignValue` 会在调用 As New 的 `writeValue` 前执行 `validateObjectType` 和 `validateObjectTypeIdentity`，因此显式 Set 替换对象也受到项目/类身份约束；Set Nothing 保持允许，后续读取仍惰性重建。
- 最近提交：`db489e5e5d3db8190716d14d768d2cf1e17e6a14`。
- 最新 CI Run `47303274769` 失败，工具未能取得 Job steps 或 logs；需要后续修复 CI 可观测性或从可执行环境复现，不能假定失败由本次变更造成。
- 下一步：继续处理过程参数绑定。特别是 ByRef 参数必须保留原始 cell 的声明对象身份；ByVal/强制 ByVal 参数应在创建独立 cell 前验证参数类型及身份。随后补充函数返回值身份校验与对应跨项目同名类测试。


# 2026-12-04 核心文件恢复与对象身份链路

- 关键事故：提交 `7fe6e5ed` 令 `internal/interpreter/context.go` 增加 24,606 行，出现多处重复 `package interpreter`。已确认其父版本 `af17fc7a` 是正常源文件版本。当前 `main` 已用父版本重建该文件，并重新应用后续有效改动，避免回退其他文件或项目进展。
- 已保留：`classesByIdentity` 索引；legacy `New` 当前项目优先；语义绑定 `New` 的项目身份分派及 Host Factory 优先级；As New identity；并补齐模块变量、参数、函数返回 cell 的 Class identity 绑定。ByRef 标量对象参数检查调用方 cell 的声明身份，ByVal 和 forced ByVal 检查实参对象身份。
- 新增 `TestDeclaredObjectVariablesEnforceProjectIdentity`，验证普通变量与 As New cell 拒绝跨项目同名 Class 实例并接受所属项目实例。
- `context.go` 已确认约 161,835 字符，只有一个 package 声明。Symbol 字段格式已修正。
- 最新 CI Run `47304812614` 仍失败，GitHub Jobs API 未返回 steps/logs。由于核心文件恢复后仍失败，需要继续排查其他格式/编译/测试问题；不能将本次变更描述为已通过 CI。
- 最新提交：`e7259c14258f5fc1e3fff8afd56af5d3e285b2de`、`a3bcc27785e3f82128e531b826c0e3822c3baefa`、`51ee61239df739f5365ebc0dae7b6b500e916138`。
- 后续优先：检查 `gofmt -l .` 失败来源；在能获得日志或本地执行环境后复现 `go test ./...`。再扩展跨项目 ByRef/ByVal 参数和函数返回值的端到端回归。


## CI 无 Runner 分配的诊断

- 最近 Run `47305241317` 与 `47305390905` 的 Job API 返回 `runner_id=0`、`runner_name=""`、`steps=[]`，从 started 到 completed 约 1 秒。说明 Job 未实际进入 Runner 执行阶段；日志 URL 和 Steps 均为空。
- 不应再把这类 Run 直接归因为 Go 编译/测试失败。先检查 GitHub Actions Runner/仓库执行配置或等待可分配 Runner，再重新执行 `gofmt -l .`、`go test ./...`、`go vet ./...`。


## 2026-12-04 ByRef 对象数组身份校验

- `internal/interpreter/environment.go` 的 variable cell 增加 `arrayElementObjectType` / `arrayElementObjectIdentity`。
- `declareLocal` 创建数组变量时写入元素对象类型和项目身份。
- `invokeProcedureDeclaration` 的 ByRef 数组分支在数组形态/rank 检查之外，先检查元素 Class 类型名称与 Project Identity；不同项目的同名 Class 数组必须拒绝。
- 新增 `TestByRefObjectArrayParameterEnforcesProjectIdentity`，构造 CRM/ Billing 两个项目同名 Customer 数组，断言外部项目拒绝、本项目接受。
- 提交：`aa75a2cd`、`317df659`、`93d1a012`、`bdfe8af1`。
- 下一步：扩展数组元素身份到 ByVal 数组复制/赋值语义；检查 ReDim Preserve、数组返回值与 Property Get 是否保留数组声明元数据；然后补齐 Property Set/Let 参数的类型身份测试。

---

# 2026-12-04 引用项目 UDT 同名遮蔽规则

- 新增 `TestReferencedUDTGraphImportPrefersDeclaringProjectLocalType`。
- 构造 Consumer → Declaring Project → Dependency 的引用链；Declaring Project 与 Dependency 均导出同名 `LeafRecord`，而 `EnvelopeRecord.Leaf` 应绑定 Declaring Project 的本地声明。
- 测试检查导入身份、被遮蔽的依赖声明不得泄漏，并通过真实解释执行修改嵌套字段，验证字段类型身份和值。
- 代码提交：`36ec4ba`。
- 本轮未执行本地 `gofmt`、`go test ./...`、`go vet ./...`；测试尚未验收。GitHub Actions 既有快速失败无 steps/logs 的问题仍需单独诊断。
- 下一步：取得该提交的可观测 CI 结果；继续检查同名类型在多层引用链及限定名解析中的遮蔽/歧义规则，避免只验证导入图而遗漏语义解析。

---

# 2026-12-04 多级引用链同名 UDT 的终点解析

- 新增 `TestQualifiedTypePathSelectsTerminalDeclarationAcrossSameNamedTypes`。
- 构造 Consumer → Intermediate Library → Terminal Library；两个 Library 都导出同名 Public UDT `SharedRecord`，但字段分别为 `IntermediateValue` 与 `TerminalValue`。
- 验证直接限定到中间项目时绑定中间项目声明；显式路径 `SecondAlias.ThirdAlias.Types.SharedRecord` 必须绑定终点项目声明。
- 额外检查两条解析路径的 Symbol 指针不同，且源 AST 声明节点确实来自各自项目，避免仅比较类型名或 ProjectIdentity 字符串。
- 提交：`439aa18`（测试初版）；`a4b7b6e`（修正 AST 节点字段访问）。
- 本轮未执行本地 `gofmt`、`go test ./...`、`go vet ./...`；CI 尚待确认，不宣称通过。
- 下一步：继续验证多级引用路径中同名 Class/Enum 的终点绑定，以及在语义绑定阶段消费该 ResolvedType 时是否保留原始 Symbol 和 Project Identity。

---

# 2026-12-04 多级引用链同名 Enum 的终点解析

- 新增 `TestQualifiedTypePathSelectsTerminalEnumDeclarationAcrossSameNamedTypes`。
- 构造 Consumer → Intermediate Enums → Terminal Enums；中间与终点项目均导出同名 Public Enum `SharedMode`，但成员集合分别为 `IntermediateOnly` 与 `TerminalOnly`。
- 验证单级限定解析绑定中间项目，多级限定解析绑定终点项目；两者均保留 `EnumType`、独立 Symbol、正确 ProjectIdentity 和原始 Enum AST 声明。
- 提交：`7d0c245`。
- 本轮未执行本地 `gofmt`、`go test ./...`、`go vet ./...`；需 CI/本地执行验收。
- 下一步：先取得本测试 CI 的 Runner/日志可观测状态；再验证 Enum 成员值解析是否沿用同一个 Enum Symbol，避免只保留 Enum 类型身份而成员常量被同名全局成员覆盖。随后推进跨项目 Class 类型的构造与成员解析闭环。

---

# 2026-12-04 Enum 成员与 Class 类型的跨项目身份闭环

- 新增 `TestQualifiedEnumMembersKeepDeclaringProjectIdentityAndValues`：两个引用库各自导出同名 Enum `Mode`，成员同名但显式起始值不同；验证 `First.API.Mode.Value/Next` 与 `Second.API.Mode.Value/Next` 分别得到 11/12 和 21/22，并且解析出的 EnumMemberSymbol 保留正确的 ProjectIdentity。
- 修复 `ProjectScopes.ResolveEnumMember`：解析导入 Enum 成员时此前只返回名称、AST 和模块名，丢失所属 Enum、ProjectIdentity 与 DeclarationScope。现在补齐 `ContainerName`、`ProjectIdentity`、`DeclarationScope`，后续常量求值/诊断可继续沿声明来源追踪。
- 同步修复 `ResolveUDTField` 的字段符号元数据，保留所属 UDT、项目身份和声明 Scope，避免跨项目 UDT 字段同样丢失来源。
- 更新 `TestResolveImportedEnumMembersAndUDTFields`，明确断言导入 Enum 成员及 UDT 字段的完整声明来源。
- 新增 `TestQualifiedTypePathSelectsTerminalExposedClassDeclaration`，覆盖引用链中间/终点项目同名且均显式 VB_Exposed 的 Class Module。
- 修复 `ProjectReferenceResolver.ResolveQualified`：Class Module 自身作为公开类型导出，但不是标准模块，原逻辑只接受标准模块名，导致导出的 ClassSymbol 无法经限定类型路径解析。现在允许精确匹配 ClassSymbol 自身，不会把类实例成员平铺导出。
- 提交：`f017f9d`（跨项目 Enum 成员值隔离测试）、`2ee422b`（类型成员来源元数据）、`1973d4d`（来源断言）、`22f795d`（Class 多级引用测试）、`8e7f59b`（公开 Class 类型限定解析）。
- 尚未取得本地 Go 执行结果；必须由可观测 CI Runner 验证 `gofmt`、`go test ./...` 与 `go vet ./...`。此前 CI Job 缺失 steps/logs 的问题仍需关注。
- 下一步：将跨项目 Class 类型身份进一步用于接收者成员解析（不能只按类名查找当前项目 ClassScope），并补齐 Class 成员可见性、跨项目同名类隔离及运行时实例的端到端测试。

---

# 2026-12-04 跨项目 Class 实例成员解析

- 新增 `ProjectReferenceResolver.ResolveQualifiedClassMember(alias, className, memberName)`。解析过程先从指定引用别名的 export snapshot 中确认显式公开的 ClassSymbol，再进入该引用项目自己的 ClassScope 查找实例成员；不再借用消费项目中同名 Class 的 Scope。
- 跨项目可见性严格限制为 `PublicAccess`。Private 与 Friend 成员均不通过项目引用边界泄漏；同名成员组若产生多个 Public 候选则返回歧义错误。
- `ProjectExportView` 现在保留构建导出视图时对应的 `ProjectScopes` 快照，Class 成员查找复用同一 Scope/Symbol 图，避免每次成员解析都重新构建项目 Scope，并保证重复查找返回同一 Symbol 指针。
- 新增 `TestResolveQualifiedClassMemberUsesReferencedProjectScopeAndVisibility`：两个引用项目均导出同名 Customer Class，但公开成员不同；验证别名分别命中各自项目的成员、ProjectIdentity/ModuleName/DeclarationScope 正确、重复查找保持 Symbol 指针稳定，并验证 Private/Friend 成员不可跨项目访问。
- 提交：`d0717eb`（成员解析 API）、`5f08dca`（修正导入）、`fa12d3e`（跨项目隔离和可见性测试）、`daf52ae`（导出快照保留 Scope）、`52adce9`（复用 Scope）、`e04ca5c`（稳定 Symbol 回归断言）。
- 当前能力是语义层显式 API，尚未宣称已经接入表达式接收者推断、对象实例运行时分派或完整 `New` 执行链。
- 未取得本地 Go 工具链执行结果；`gofmt`、`go test ./...`、`go vet ./...` 仍待可观测 CI Runner 验收。
- 下一步：把 Class Symbol/ResolvedType 与表达式接收者绑定衔接起来；优先检查现有 member-access AST、绑定结果及 evaluator/runtime 的对象表示，再确定最小完整接入点，避免另造一套平行解析接口。

---

# 2026-12-04 ResolvedType 驱动的 Class 接收者成员绑定

- 新增 `ProjectReferenceResolver.ResolveClassInstanceMemberForType(alias, receiver, memberName)`，将成员查找入口从“别名 + 类名”提升为“别名 + 已解析接收者类型 + 成员名”。
- 解析前验证接收者必须是 `ClassInstanceType`，且必须携带 Symbol、ProjectIdentity、ModuleName；进一步验证 Symbol 自身的名称、模块和项目身份与 ResolvedType 一致。
- 必须满足 alias 对应导出视图的 ProjectIdentity 与 receiver.ProjectIdentity 完全一致。两个引用项目存在同名 Class 时，错误别名不能借用另一个项目的同名类型或成员。
- 底层仍复用 `ResolveQualifiedClassMember` 与 export snapshot 中缓存的 ClassScope，成员访问继续限制为 Public。
- 新增 `TestResolveClassInstanceMemberForTypeRejectsSameNamedForeignReceiver`：分别解析两个引用项目的同名 Customer Class，验证正确别名成功、交叉别名失败、身份不完整的 receiver 被拒绝。
- 代码提交：`d6486a3`、`37f4ad7`；导入格式修复：`2f1a439`；nil resolver 防护：`0d7b296`。
- 当前完成的是可供绑定阶段消费的语义 API，尚未把它直接挂到 MemberExpression 的接收者类型推断或运行时调用分派；不宣称端到端 Class 调用闭环已完成。
- 本环境未执行本地 gofmt / go test / go vet；CI 仍需检查是否有可观测 Runner steps 和日志。
- 下一步：检查 `ProjectAnalysis` 的模块引用 Scope 构建和解释器 `MemberExpression`/调用分派的连接点；设计将 AST receiver 的静态 ResolvedType 绑定到表达式调用的最小数据结构，再增加真实 VBA 脚本的跨项目 `New`、字段读取和方法调用集成测试。

---

# 2026-12-04 ByVal 对象数组参数身份绑定

- 在 `invokeProcedureDeclaration` 的 ByVal 参数分支补齐数组参数路径：要求数组形态和声明数组 cell；检查已分配数组的 rank；对对象数组按参数声明的 Class 名称与 ProjectIdentity 校验实参 cell 的元素声明身份。
- ByVal 参数仍然进入独立 frame cell（值按现有 Variant/Array 复制语义传入），但现在会把 `arrayDeclared`、元素对象类型/身份、元素默认值、固定长度 String 元素长度、Enum 身份和 UDT 身份元数据一并初始化，避免被调过程内的 ReDim/元素赋值把对象数组降级成无类型数组。
- 新增 `TestByValObjectArrayParameterEnforcesProjectIdentity`：同名 Customer 分属 CRM/Billing，Billing 数组传给 CRM 的 ByVal Customer() 参数必须拒绝，CRM 自身数组允许。
- 代码提交：`2fc38a8`（ByVal 数组身份校验和元数据复制）、`dc67517`（默认值初始化修正）、`eab8736`（固定长度字符串元素元数据）、`becf455`（跨项目同名数组回归测试）。
- CI Run `47330781881`（Job `145033556298`，Go 1.23）结论 failure，但 Jobs API 未返回 steps 或 logs_url；目前仍无法确认 Runner 是否实际执行。没有本地 Go 工具链执行结果，不宣称 gofmt / go test / go vet 通过。
- 下一步：补齐 ByVal 数组参数在过程体内的元素写入身份约束和 ReDim Preserve/Erase 后元数据保留测试；随后检查函数/Property Get 返回数组时声明元数据是否完整，并继续覆盖 ByRef/ByVal 对象参数和返回值的同名跨项目隔离。

- 后续代码审阅补充：ByVal 对象数组已从标量对象校验分支中排除，避免把 ArrayKind 错误地按单个 Customer 对象验证；修正提交 `e7c0987`。
- 最新 Run `47331087393` / Job `145034583218` 仍在无 steps、无 logs_url 的情况下快速 failure，无法据此判断 Go 编译或测试结果。

- 进一步将 ByVal 数组参数的元素元数据与标量参数元数据分离：数组 cell 仅保存元素类型约束，不再错误设置标量 `declaredObjectType` / `declaredUDTType`；修正提交 `e1957ab`。
- 该轮仍未获得可观测 CI Runner 或本地 Go 测试结果；后续应优先验证 ByVal 参数体内 ReDim/元素赋值实际消费这些元数据，再扩展其他数组类型。

---

# 2026-12-04 ByVal 对象数组在过程体内的身份约束

- 新增 `TestByValObjectArrayParameterRetainsIdentityThroughReDimAndErase`，不再只断言参数入口的元数据，而是实际执行 ByVal 参数过程体：
  - `ReDim customers(...)` 后写入另一个项目的同名 Customer，必须返回 `ErrObjectTypeMismatch`。
  - `ReDim Preserve` 扩容后写入外部项目对象，仍必须拒绝。
  - `Erase` 后重新 `ReDim`，仍必须拒绝外部项目对象。
  - 同项目 Customer 在 ReDim 后仍可写入。
- 该测试覆盖的实际链路是：ByVal frame cell 元数据初始化 → `executeReDim` / `executeErase` → `arrayElementCellFromBase` → 元素 cell 的 `declaredObjectIdentity` → `assignValue` 的对象身份校验。数组声明身份保存在 cell 元数据中，ReDim/Erase 只改变数组值，不应改变声明身份。
- 测试提交：`ca98100`。
- CI Run `47331623475` / Job `145036435251`（Go 1.23）仍 failure，但 Jobs API 没有 steps 和 logs_url；未能确认 Runner 是否真正执行测试。未取得本地 Go 执行结果。
- 下一步：检查 ByVal 参数数组的值语义是否与 VBA 对数组参数的实际规则一致，重点覆盖过程体修改元素是否影响调用者、数组对象引用是否正确复制，以及函数/Property Get 返回的 typed array 是否携带元素身份。避免把身份修复误扩展成错误的数组复制语义。

- 补充同一回归测试的 ByVal 隔离断言：过程体执行 ReDim / ReDim Preserve / Erase / 元素赋值后，调用者数组仍保持未分配状态，确认参数 frame 修改的是深拷贝数组值；Variant.Clone 对数组递归复制，而其中对象引用仍保留对象身份。测试补充提交：`4a356d7`。
- 截至本次记录，提交 `4a356d7` 尚未返回关联 workflow run；前一测试提交的 Run `47331623475` 仍为无 steps/logs 的不可诊断 failure。
---

# 2026-12-04 Function / Property Get 对象返回身份回归

- 新增 `TestFunctionObjectReturnRejectsSameNamedForeignProject`：CRM 项目的 `Function MakeCustomer() As Customer` 尝试返回 Billing 项目的同名 Customer，预期在返回变量赋值阶段以 `ErrObjectTypeMismatch` 拒绝。
- 新增 `TestPropertyGetObjectReturnRejectsSameNamedForeignProject`：CRM 项目的 Class Property Get 返回 Billing 的同名 Customer，预期同样拒绝。
- 两项测试使用运行时对象身份 `VBATypeIdentity()`，验证过程返回变量的声明类型约束，而非仅比较对象显示名称。
- 测试提交：`c7f7842`。
- 对应 CI Run `47332367172` / Job `145038987291`（Go 1.23）结论 failure；尝试下载 Job 日志时 GitHub 返回 BlobNotFound，Jobs API 也未提供 steps。当前仍无法判断是否进入 Runner 或获得具体 Go 编译/测试错误；不宣称测试通过。
- 下一步：如果返回测试确认有效，再扩展正确项目对象的成功返回、Nothing 返回、Object/Variant 宽类型返回；随后检查函数/Property Get 的数组返回表达能力。目前 AST 的 `ProcedureDeclaration.ReturnType` 只有 `TypeReference`，没有数组返回标记，不能把普通 Variant 数组误称为带有 Class 元素声明身份的 typed array。
---

# 2026-12-04 对象返回值成功路径与 Nothing 语义

- 在 `class_runtime_test.go` 增加 `TestFunctionObjectReturnAcceptsMatchingIdentityAndNothing`：Function 返回同项目 Customer 时必须保留原对象实例；未显式赋值的对象返回变量必须得到 Nothing。
- 增加 `TestPropertyGetObjectReturnAcceptsMatchingIdentityAndNothing`：Property Get 同样覆盖同项目对象实例返回与默认 Nothing 返回。
- 与上一轮跨项目拒绝测试形成正反向矩阵：同名异项目拒绝、同项目对象接受、未赋值对象返回为 Nothing。
- 测试提交：`a9e0407`。提交后暂未发现关联 workflow run；没有本地 Go 工具链，故尚未执行 gofmt / go test / go vet。
- 当前 AST 的过程返回类型是单一 `TypeReference`，没有返回数组声明标记。下一步应继续核实 VBA 语言层的数组返回限制，并检查 Variant 返回数组的复制/对象身份传播，而不是未经语言规范确认就扩展 `As Customer()` 语法。

---

# 2026-12-04 Class Host ByRef alias positive Enum case

- Added `TestClassHostByRefAliasAcceptsSamePrivateEnumDeclaration` to complete the positive side of the class-private alias matrix for both UDT and Enum declarations.
- The test registers a Class Module with Private Enum `Mode` and a public method accepting two `ByRef Mode` parameters. Both Host arguments expose the same `ArgumentReferenceIdentity`.
- Expected behavior: preflight recognizes one declaration identity; the Host location is read once and written once; both returned argument values retain the same Enum name and identity.
- Commit: `cd2deb0`.
- No local Go toolchain result is available. GitHub Actions has historically failed before runner allocation (`runner_id=0`, no steps); the new run must be inspected for an actual runner and test logs before marking this test as passing.
- Next: verify cross-class/project identity separation at the actual Host call boundary where the API can express two declarations in one invocation; otherwise retain the existing class-scope key tests as the appropriate boundary and move to rollback/write-failure lifecycle coverage.

# 2026-12-04 Aliased Host ByRef commit failure rollback

- Added `TestHostByRefAliasedLocationWriteFailureRestoresSingleOriginalSnapshot` to cover the failure path for a *single physical location shared by multiple ByRef parameters*.
- The test injects a failure on the first Host write after both VBA aliases mutate the staged value. It verifies that only one snapshot read occurred, the grouped commit was attempted once, rollback wrote the original snapshot once, and the Host value remains unchanged.
- Commit: `33fadb7`.
- Latest Actions run should be inspected for runner allocation and Go output. No local Go toolchain result is available; do not mark the test as passing until it is actually executed.
- Next: extend rollback behavior to UDT and Enum typed aliases (including identity preservation after rollback), then move from Host member invocation into standard-module procedure Host invocation so both entry paths share the same contract.

# 2026-12-04 Host ByRef aliases through Implements interface views

- Added `TestImplementsInterfaceViewHostByRefAliasesShareOneCallerLocation` in `internal/interpreter/interface_view_test.go`.
- The test creates a class implementing an interface whose parameter names differ from the implementation's private method names. It obtains the public `HostObject` through `HostObjectFromVariant`, calls the interface member using named Host arguments, and supplies the same identified Host reference twice.
- It checks interface-name remapping, shared staged storage, one snapshot read, one commit write, and final values returned in the original supplied argument order.
- Commit: `3353af0`.
- This verifies that interface dispatch delegates to the same ByRef alias lifecycle as concrete class dispatch. CI status must be checked; no local Go test result is available.
- Next: add negative interface-view alias preflight coverage (mismatched parameter declarations must reject before Host reads), then investigate standard-module Host invocation support without weakening the existing `VariableReference`-based project bridge.

# 2026-12-04 Standard-module Host ByRef bridge

- Implemented `InvokePublicProcedureWithHostArguments` in `internal/interpreter/host_procedure.go`. It exposes the standard-module host entry path without changing the existing `ProjectProcedureArgument` API.
- The bridge resolves names/positions and validates required/Optional slots before reading caller references; rejects incompatible declaration aliases before reads; snapshots each identified ByRef Host location once; creates callee-typed staging cells; invokes the existing `InvokePublicProcedure`; and commits each Host location once with best-effort rollback on write failure.
- Added tests for same-location alias sharing, incompatible Long/Double alias preflight, and failed commit rollback.
- Explicit current limitations: Host ParamArray calls and Host ByRef array arguments are rejected with a clear unsupported error. These should be added only after a shared binder and array-storage contract is defined; do not silently flatten or copy them.
- Commits: `345ff92` implementation, `7402114` import correction, `9bb3255` tests, `d0a592c` test import correction, `88f90e4` Go import ordering.
- No local Go toolchain result is available. Verify Actions runner allocation and actual Go test logs before marking the new bridge as passing.
- Next: remove duplicated argument-shape binding by extracting a shared procedure argument plan used by both `InvokePublicProcedure` and `InvokePublicProcedureWithHostArguments`; then add typed Enum/UDT alias cases and complete ParamArray/array semantics.

# 2026-12-04 Host ParamArray support

- `InvokePublicProcedureWithHostArguments` now accepts a valid final `ParamArray ... As Variant` declaration and routes trailing positional Host arguments into the existing `InvokePublicProcedure` binder. This avoids duplicating ParamArray array construction and preserves existing runtime semantics.
- Added `TestStandardModuleHostParamArrayCollectsTrailingPositionalArguments` covering fixed leading argument plus two variadic values.
- Host ByRef array arguments remain unsupported. ParamArray is ByVal and its individual elements are copied as values (or read from a supplied Host reference when caller explicitly supplies one).
- Commit: `661fd02` implementation, `adbe9e9` binding correction, `7338a94` integration test.
- Tests have not yet run locally; check Actions for actual runner allocation before claiming success.

- ParamArray follow-up correction: `679ad93` fixes the variadic forwarding loop so Host-supplied ParamArray elements actually reach `InvokePublicProcedure` (the earlier branch was unreachable due to an early `continue`).

## 2026-12-04 — Host 参数规划统一

- Host 标准模块入口已改用 `planHostProcedureArgumentPositions`，该函数复用共享的命名参数查找、位置参数游标和必需参数预检；并对齐 Optional Variant Missing、ParamArray 槽位和 ByVal 声明数组拒绝规则。
- 新增共享规则测试，覆盖 mixed named/positional、case-insensitive names、ParamArray variadic tail、Missing、命名后位置参数及未知参数。
- 提交：`c7de635`、`c2e9bf5`、`4627ab2`、`94acfcd`。
- 下一步：将 ProjectProcedureArgument 绑定路径也迁移到共享规划器，避免三条调用路径分别维护参数映射；之后再统一参数值 materialization 与 ByRef staging。数组 Host ByRef 暂未实现，必须先建立数组引用读写与 bounds 元数据契约。
- 尚无本地 Go 测试结果；查询 Actions 实际 Runner/steps 后再判断是否执行。

- `InvokePublicProcedure`（ProjectProcedureArgument 外部桥接）也迁移到共享 Host argument planner（`c1ea699`）。目前 source AST planner 与两个 Host/project bridge planner 仍分别保留输入适配层，但位置槽位查找、命名参数规则、Missing/Optional 预检、ParamArray 尾部规则及 ByVal 声明数组限制已统一到同一函数。

- 共享参数规划器补齐 `HasReference`，保留原有 Missing + Reference 非法组合的预检行为；Project 与 Host bridge 均传入引用状态，并新增测试（`6239939`、`d340a86`、`c68ccbe`、`99b0e3a`）。

## 2026-12-04 — Host ByRef 数组预检完善

- 修复标准模块 Host ByRef 数组的副作用顺序：数组引用现在在 alias 预检阶段即被拒绝，不再先执行 `Read()` 再返回 unsupported。
- 新增测试验证此类失败时 Host `Read/Write` 均为 0；共享规划器增加 ParamArray 禁止命名传入测试。
- 提交：`7b3e214`、`8f445e7`、`41b8291`。
- 下一步：为 Host ByRef 数组设计明确的存储元数据接口（元素 Variant 默认类型/声明身份、数组 rank、fixed/dynamic 状态及 bounds），之后再接入标准过程执行器；不能把 Variant 数组值本身误当成宿主变量的声明信息。
- 尚未执行本地 Go 测试，CI 需确认 Runner 是否真正启动。

## 2026-12-04 — Host ByRef 数组元数据契约初版

- Runtime 新增 `ArrayArgumentMetadata` / `ArrayArgumentReference` 可选接口，声明 Host 数组的元素默认类型、固定/动态状态、bounds、元素类型身份及对象元素类型身份；`ArrayMetadata()` 必须无副作用，不得通过 `Read()` 取值。
- `Clone()` 对 bounds 做防御性复制；`Validate()` 检查数组默认值、fixed bounds、bounds 合法性和对象身份字段完整性。新增 `ArrayArgumentReferenceIdentity` 组合接口。
- 新增 runtime 测试覆盖合法固定数组、未分配动态数组、非法元数据和 bounds 拷贝隔离。
- 提交：`9c90c22`、`60e2456`。
- 该提交仅建立契约，不代表 Host ByRef 数组调用已支持；下一步把 metadata 与 Host procedure staging、array-aware variable cell、ReDim/Erase 和 alias/writeback 事务集成起来。旧入口仍在读取前拒绝数组引用。

- 元数据验证已改为调用 `arrayElementCount` 而非 `ArrayWithBounds`，因此只校验维度/元素总数，不会为了预检分配数组内存；新增超出 runtime 元素上限的 bounds 测试（`86e3133`、`5bf5ca9`）。

## 2026-12-04 — Host 数组参数声明预检

- 新增 `validateHostArrayArgumentMetadata`，将 Host 提供的数组声明元数据与 VBA 数组参数做无副作用预检：数组声明、metadata 合法性、显式 rank、Fixed/Dynamic 约束、typed element kind、Object element type/name identity。
- 新增测试覆盖 Variant 数组、非数组参数、维度不匹配、固定/动态声明冲突。
- 提交：`e4672cc`、`f8201a3`、`8a21e63`。
- 当前 helper 尚未接入 Host 调用流程，ByRef 数组依旧在读取前拒绝。后续应接入 preflight，再实现带 array declaration metadata 的 variable cell、数组操作与事务写回；不能将当前状态描述为已支持 Host ByRef 数组。


## 2026-12-05 — Automation ByRef 别名回滚错误链补充

- 新增 `TestAutomationEventByRefAliasedRollbackPreservesBothErrors`，覆盖两个 Automation ByRef 形参指向同一个 DispatchReference 的组合故障：第一次写入成功、第二次写入失败、随后对同一引用的回滚也失败。
- 测试验证返回错误通过 `errors.Is` 同时保留原始写入错误和回滚错误；并固定写入调用顺序为 3 次（首次提交、第二参数失败、回滚尝试）。
- 在回滚失败的预期情形下，共享引用保留最后一次成功写入的值 11；测试明确不把回滚失败误报为状态已恢复。
- 代码提交：`beb1993a16667ec92ffde59ff10669628eb22aa3`。
- 验收：提交后尚未观察到 push workflow run，combined status 为空；未执行本地 Go 工具链。不得宣称 gofmt、定向测试、`go test ./...` 或 `go vet ./...` 通过。
- 下一步：获得可诊断的 Go 1.23 Runner 后先执行该定向测试，再执行全量测试与 vet；随后继续补齐 Host ByRef alias 的数组元数据冲突预检（Bounds、Fixed、ElementTypeIdentity）以及 identity 每次调用只采样一次的端到端覆盖。


## 2026-12-05 — Automation ByRef 别名引用单次快照与回滚

- 生产修复：`writeBackAutomationEventArguments` 对同一个、动态类型可比较的 `runtime.DispatchReference` 句柄只读取一次初始快照。别名参数仍按声明顺序逐项写入，但共用同一份调用前快照。
- 生产修复：写回失败后逆序回滚时，同一个可比较引用句柄只尝试回滚一次，避免对别名存储重复写入同一旧值；不同引用仍按逆序独立回滚。
- 对动态类型不可比较的引用实现，不将其用作 map key；保留逐参数快照和回滚行为，避免运行时 panic。不同 wrapper 若未显式提供相同可比较句柄，当前协议无法推断其底层存储别名。
- 新增 `TestAutomationEventByRefAliasedArgumentsShareOneSnapshot`：同一引用被两个 ByRef 参数使用时，断言 Read 恰好一次、Write 两次、最终值按参数顺序为 22。
- 加强 `TestAutomationEventByRefAliasedArgumentsRollbackToOriginalValue`：第二次写入失败时，断言只进行一次回滚尝试（总 Write 次数为 3），共享引用恢复为初始值 10。
- 代码提交：`facbb73`（单次快照）、`1bcd4de`（单次回滚）、测试提交 `dc792a6`、`7d3b88f`。
- 验收：本轮尚未执行本地 Go 工具链；CI 需确认 gofmt、定向测试、`go test ./...` 与 `go vet ./...`。不可在 CI 无可诊断输出时标记通过。
- 下一步：为 Host ByRef 引用增加显式、稳定的存储身份协议，使不同 wrapper 可声明共享底层存储；随后才能可靠实施跨 wrapper 的数组元数据冲突预检（Bounds、Fixed、ElementTypeIdentity）。


- CI 追踪补充：代码提交 `facbb73`、`dc792a6`、`1bcd4de`、`7d3b88f` 及开发日志提交 `e3fdbe3` 均触发 Actions，但对应 Run #5495、#5496、#5497、#5498、#5500 为 failure。检查 Run #5498 / #5500 的 Go 1.23 Job，均返回 `steps=[]`、`logs_url=null`；日志下载返回 BlobNotFound。失败仍不可诊断，不能归因于源码，也不能标记测试通过。需要先修复或更换 CI Runner/作业初始化环境，再验收。


## 2026-12-05 — Host ByRef 数组别名元数据单次采样

- 修改 `InvokePublicProcedureWithHostArguments`：在读取 Host 数组值之前，先根据非空 `ArgumentReferenceIdentity` 缓存 `ArrayArgumentMetadata` 快照。同一稳定身份的多个参数只调用一次 `ArrayMetadata()`，随后分别针对各自 VBA 参数声明执行校验。
- 每个参数槽仍保存独立的 metadata 防御性副本；无稳定身份的引用不跨槽缓存，避免把未知别名错误合并。
- 此修改仅减少同一存储身份的重复元数据采样，不改变后续数组值 Read、VBA staging、写回顺序及 rollback 语义。
- 提交：`6bcb94a`。
- 验收：Actions Run #5503 failure；Go 1.23 Job 返回 `steps=[]`、`logs_url=null`，无可诊断日志。本轮未本地运行 Go 工具链，不能宣称测试通过。
- 后续：补充跨 wrapper 相同 identity 的 ArrayMetadata 单次调用集成测试；并覆盖同一 identity 绑定到不兼容 Bounds/Fixed/ElementTypeIdentity 声明时，在任何 Host Read 前拒绝。


## 2026-12-05 — Host 数组元数据缓存的身份协议收紧

- 代码审阅发现：元数据缓存原先仅检查通用 `ArgumentReferenceIdentity`。但 Runtime 已单独定义 `ArrayArgumentReferenceIdentity`，明确表达数组引用参与别名身份分组的可选契约。
- 修正 `InvokePublicProcedureWithHostArguments`：只有实现 `runtime.ArrayArgumentReferenceIdentity` 且返回非空身份的引用，才允许跨 wrapper 复用 `ArrayArgumentMetadata` 快照。仅提供通用标量引用身份的数组 wrapper 不再触发元数据缓存。
- 这避免将“标量存储身份稳定”过度解释为“数组声明元数据也稳定”，同时保留后续通用 ByRef alias 分组规则。
- 提交：`03c8e94`（协议收紧）、`d8824cb`（注释格式）。
- 验收：本轮未获得本地 Go 工具链执行结果；CI 必须检查实际 Runner 和测试步骤。不可据此宣称 gofmt / go test / go vet 通过。
- 后续：增加一个只实现通用身份的 ArrayArgumentReference wrapper，断言每个参数分别读取 metadata；再增加实现 ArrayArgumentReferenceIdentity 的 wrapper，断言相同身份只读取一次。随后覆盖 rank / fixed-dynamic / Enum-UDT ElementTypeIdentity 冲突在 Host Read 前拒绝。


## 2026-12-05 — Host 数组身份协议真正分离与集成测试

- 复核上一轮的接口后发现，原 `ArrayArgumentReferenceIdentity` 只是组合 `ArrayArgumentReference` 与通用 `ArgumentReferenceIdentity`，并没有提供独立的数组元数据稳定性承诺。因此，单独对它做类型断言并不能构成真正的 opt-in；上一轮“身份协议已收紧”的描述不准确。
- 修正 Runtime 契约：`ArrayArgumentReferenceIdentity` 现在要求同时实现通用 `ArgumentReferenceIdentity`，并额外提供 `ArrayStorageIdentity() string`。两种身份必须指向同一底层存储，但数组身份额外明确承诺 wrapper 间声明元数据可共享。
- 修正 Host procedure metadata cache：只使用 `ArrayStorageIdentity()` 作为元数据快照缓存键；通用 ByRef alias staging 仍使用 `ArgumentReferenceIdentity()`。这样 scalar alias identity 不会自动变成数组元数据缓存许可。
- 新增集成覆盖：两个不同 wrapper 只有通用 ByRef identity、但元数据不同，必须分别读取元数据并在 Host Read/Write 前拒绝；显式提供相同 ArrayStorageIdentity 的 wrapper 只读取一次元数据，并对同一 Host 数组只进行一次 Read/Write。
- 代码提交：`053ea2c`（增加显式数组身份方法）、`363ff1e`（缓存使用新身份）、`a87b209`（集成测试）、`7166b55`（确保显式数组身份同时具备通用 ByRef 身份）。
- CI：Run #5513 failure；Go 1.23 Job 的 `steps=null`、`logs_url=null`，仍无执行日志。当前不能确认格式检查、编译、测试或 vet 结果；不得宣称通过。
- 下一步：修复/诊断 Actions Job 初始化可观测性；随后为显式数组身份加入空身份、身份不一致和不同 ArrayStorageIdentity 的回归覆盖，并进一步检查数组 ReDim/Erase 的声明元数据是否与 Host staging 保持一致。


## 2026-12-05 — Host 数组身份与 ByRef 存储身份一致性

- 调用链复核发现：如果 wrapper 的 `ArrayStorageIdentity()` 与 `ArgumentReferenceIdentity()` 指向不同身份，元数据缓存可能把不同存储位置合并，或使元数据分组与 ByRef staging 分组不一致。
- 在 Host procedure 预检阶段新增约束：非空 `ArrayStorageIdentity()` 必须与同一引用的 `ArgumentReferenceIdentity()` 完全相同；不满足时在调用 `ArrayMetadata()` 和 Host `Read/Write` 之前拒绝。
- 对数组引用的通用 ByRef identity 在元数据预检时采样一次并保留，后续别名分组复用该采样值，避免适配器身份方法被重复调用、也避免同一次调用中返回值不稳定造成分组漂移。
- 对不实现数组身份 opt-in 的引用，仍按原有通用 ByRef identity 分组，但不跨 wrapper 共享数组元数据快照。
- 新增 `TestStandardModuleHostArrayStorageIdentityMustMatchByRefIdentity`：身份不一致时断言返回明确错误，且元数据读取、Host Read、Host Write 均为零；通用身份方法恰好调用一次。
- 代码提交：`38ccde9`（身份一致性预检）、`8bef36e`（缓存身份采样并复用）、`74ed84b`（回归测试）、`ba60ba5`（格式整理）、`8987c8a`（明确 Runtime 身份契约）。
- CI：Run #5520 failure；Go 1.23 Job 仍返回 `steps=null`、`logs_url=null`，无可诊断步骤和日志。当前无法确认源码是否通过格式检查、编译、测试或 vet；本轮尝试克隆仓库进行本地验证，但执行环境无法解析 github.com，未能完成本地验证。
- 下一步：继续覆盖同一通用 ByRef identity 但不同 ArrayStorageIdentity 的情形、空数组身份 opt-out，以及动态数组生命周期（ReDim / ReDim Preserve / Erase）与 Host 元数据更新契约；CI 诊断恢复前，不将未执行的检查标记为通过。


## 2026-12-05 — 混合数组身份 opt-in 的别名预检覆盖

- 复核已有测试后，补足一个真实的协议边界：两个 Host 数组 wrapper 指向同一通用 ByRef identity，其中一个显式实现 `ArrayArgumentReferenceIdentity`，另一个只实现通用身份接口。
- 新增 `TestStandardModuleHostArrayMetadataOptInCannotHideByRefAliasMismatch`：opt-in wrapper 和普通 wrapper 分别提供不兼容 Bounds；解释器必须分别读取两份元数据，并依据通用 ByRef identity 将它们识别为同一别名位置，随后在 Host Read/Write 前拒绝。
- 测试同时断言两侧通用 identity 都只采样一次、两侧元数据各读取一次，Host Read/Write 均为零。这证明 opt-in 缓存不会遮蔽未 opt-in wrapper 的元数据差异。
- 代码提交：`e21e9e3`。
- 验收：提交后暂未返回 push workflow run；本轮未获得本地 Go 工具链执行结果。不得宣称定向测试、全量测试、gofmt 或 vet 已通过。
- 下一步：继续检查 Host 数组参数写回和解释器内部 ReDim/Erase 对 Host 引用的实际支持边界；当前 ReDim/Erase 实现以 interpreter variable cell 为中心，不能在没有明确 Host lifecycle contract 的情况下假设外部 Host 数组元数据会自动同步。


## 2026-12-05 — Host 动态数组未分配状态与 ReDim 写回

- 新增混合身份 opt-in 集成测试 `TestStandardModuleHostArrayMetadataOptInCannotHideByRefAliasMismatch`：同一通用 ByRef identity 下，一个 wrapper 提供数组身份 opt-in、另一个不提供；两份 Bounds 元数据不一致时必须分别采样并在 Host Read/Write 前拒绝。验证 opt-in 缓存不会隐藏普通 wrapper 的声明差异。提交：`e21e9e3`。
- 生命周期审查发现：Runtime 元数据明确允许动态数组处于未分配状态（`Bounds == nil`），但 Host 参数验证此前仍无条件按参数维度数量比较 rank，导致合法的未分配动态数组无法传给 `ByRef values() As Long` 并在过程内部首次 `ReDim`。
- 修正 rank 预检：仅当 Host 动态数组当前已分配（Bounds 非空）时才比较实际 rank；未分配动态数组的 rank 暂由参数声明约束，首次 ReDim 后再由写回值和适配器元数据建立实际 bounds。
- 新增单元测试 `TestValidateHostArrayArgumentMetadataAcceptsUnallocatedDynamicArray`，并新增端到端集成测试 `TestStandardModuleHostByRefUnallocatedDynamicArrayCanReDim`：从未分配 Host 数组开始，VBA 过程内 ReDim 为 0 To 1、写入两个元素，验证 Host 只 Read/Write 各一次，数组值和后续 metadata Bounds 同步更新。
- Runtime 接口文档补充生命周期要求：`ArrayMetadata()` 返回当前分配状态；成功 `Write` 一个重分配数组后，后续 `ArrayMetadata()` 必须反映新 bounds。该要求明确适配器责任，不假设解释器能自动修改外部 Host 元数据。
- 代码提交：`964c195`（允许未分配动态数组预检）、`3b588b0`（单元测试）、`3304fb9`（Runtime 生命周期契约）、`4407a2e`（ReDim 端到端集成测试）。
- 验收：截至文档更新时，最新提交未返回 push workflow run；本轮未获得本地 Go 工具链执行结果。不得宣称 gofmt、定向测试、全量测试或 vet 已通过。
- 下一步：增加 `ReDim Preserve` 在 Host ByRef 参数上的端到端覆盖，并验证 Preserve 失败不会触发 Host 写回；随后覆盖动态数组 `Erase` 写回后 Bounds 清空，以及后续再次 ReDim 的连续生命周期。


## 2026-12-05 — Host 动态数组连续生命周期回归

- 检查当前分支后确认，Host ByRef 数组已有独立的 ReDim Preserve、Erase、Preserve 写回失败回滚及多数组提交回滚测试。本轮避免重复实现，补足状态转换组合。
- 新增 `TestStandardModuleHostByRefArrayEraseThenReDimInSameCall`：同一次 Host ByRef 调用中先写入并 Erase 已分配动态数组，再 ReDim 为非零下界 5 To 6 并写入数据；断言最终 Host 数组和元数据 Bounds 一致，Host 仅执行一次 Read 和一次 Write。
- 新增 `TestStandardModuleHostByRefFailedReDimPreserveDoesNotWriteBack`：对未分配动态 Host 数组执行非法的 `ReDim Preserve`，断言解释器返回错误且没有 Host Write，原始未分配状态和元数据保持不变。
- 代码提交：`b8312b9`、`9f16dad`。
- 验收：截至本记录时 GitHub 尚未返回这两个提交的 push workflow run；当前环境未执行本地 Go 测试。以上新增用例尚未获得 CI 验证，不宣称通过。
- 下一步：持续检查 Host 数组 staging 对象类型/UDT/Enum 元数据在 Erase→ReDim 后的保留规则，并审查多参数共享数组时一个别名执行 Erase、另一个别名随后 ReDim 的一致性。


## 2026-12-05 — 跨 ByRef 参数别名的数组生命周期

- 新增 `TestStandardModuleHostByRefArrayAliasesEraseThenReDimAcrossParameters`，覆盖同一 Host 数组通过两个不同 wrapper、相同稳定 ByRef identity 传入同一个过程的情况。
- 过程先通过第一个别名写入并执行 `Erase first`，随后通过第二个别名执行 `ReDim second(5 To 6)` 并写入两个元素。验证两个参数共享同一个 staging 数组，最终 Host storage 和 Bounds 元数据一致。
- 同时断言底层 Host storage 只 Read 一次、只 Write 一次；两个返回的 updated 参数均反映最终 bounds。此用例覆盖别名共享不只适用于普通元素写入，也适用于动态数组生命周期操作。
- 代码提交：`7a93322`。
- CI：GitHub Actions Run #5536（ID `47394182128`）已创建，当前状态 queued，尚无测试结论。
- 下一步：检查 ByRef alias 中数组与 Variant 参数混合、对象/UDT/Enum 数组重分配后的元素声明身份，以及 Host wrapper 对同一 storage 的身份承诺边界。


## 2026-12-05 — 动态 Enum 数组 Erase / ReDim 声明身份

- 新增 `TestStandardModuleHostByRefDynamicEnumArrayEraseThenReDimPreservesDeclarationIdentity`。
- 使用模块级 Enum 声明 `Mode`，将带有声明 identity 的 Enum default 与已分配动态数组交给 Host ByRef 参数。
- VBA 过程在同一次调用中执行 `Erase values: ReDim values(3 To 4)`。
- 测试检查重新分配后的数组 Bounds、ArrayElementDefault、每个元素的 Enum 类型名与声明 identity，以及 Host ArrayArgumentMetadata 中的 identity 和 Bounds。
- 该测试覆盖动态数组重新分配后是否保留强类型声明身份；它与已有 fixed Enum-array Erase 测试互补。
- 代码提交：`89ea2f8`。
- 本地 Go 测试尚未运行；提交后暂未观察到对应 CI run，不能将该测试标记为通过。

## 2026-12-05 — Host ByRef 动态 UDT 数组身份生命周期

- 新增 `TestStandardModuleHostByRefDynamicUDTArrayEraseThenReDimPreservesDeclarationIdentity`，使用模块级 `Type Record` 声明验证动态 UDT 数组从已分配状态经 `Erase` 再 `ReDim` 后仍保留 declaration identity。
- 端到端断言覆盖 Host Read/Write 各一次、数组 Bounds、ArrayElementDefault、每个元素的 UDT 类型名与 identity，以及 Host ArrayArgumentMetadata 的同步。
- 代码提交：`a296f7882dc3923461a68a0d723b00028073d2a2`；开发日志提交：`9cc0eb49da5b86b22c272edfed55fc90d7e27c3a`；状态文档提交：`4170cdcfcaf300c20a3f2e641d370885a43cb37b`。
- 验收：当前未观察到对应 push workflow run；本地未执行 Go 工具链。不得声称 gofmt、定向测试、`go test ./...` 或 `go vet ./...` 通过。
- 下一步：继续检查 ByRef 数组与 Variant 参数的同存储别名冲突，以及 UDT/Enum 数组跨参数别名的 `Erase` / `ReDim Preserve` 生命周期。

## 2026-12-05 — 数组与 Variant ByRef 别名冲突预检

- 新增 `TestStandardModuleHostByRefArrayAndVariantAliasRejectsIncompatibleDeclarationsBeforeRead`，同一 Host 引用分别绑定动态 Long 数组 ByRef 参数与 Variant ByRef 参数；验证不兼容声明在 Host Read/Write 前拒绝。
- 代码提交：`f3c1db3d9555916ab6f0ce69d0cb45d995af72a6`；开发日志提交：`561ecdbcdda6a0366d6244bb75b812aebc19879f`。
- 对 UDT 动态数组测试对应的失败 Job 重跑后仍失败，且 Job 的 `steps` 与日志地址均为空；当前无法判断是否由源码导致。当前新增测试尚无 push workflow run，也未执行本地 Go 工具链。
- 下一步：先恢复 CI 可观测性或取得本地测试结果，再扩展 Variant 与 UDT/Enum 数组别名和事务回滚覆盖。

## 2026-12-05 — 跨参数别名 UDT 数组生命周期

- 新增 `TestStandardModuleHostByRefUDTAliasesEraseThenReDimPreservesDeclarationIdentity`，使用两个独立 Host adapter wrapper 的相同 ByRef storage identity，验证 `Erase` 经第一个别名、`ReDim` 经第二个别名后仍为同一 staged array。
- 验证 Host 读写各一次、Bounds/Host 元数据/ElementDefault/新元素/两个更新快照均保留 UDT declaration identity。
- 代码提交：`787cfbb9b39944de8d4f9dd7bec5a4eb1193a3df`；开发日志提交：`9e7d3b7a22c5757f936c6839a0fa162a34eef202`。
- 验收：当前尚无该提交的 CI 结果；本地未执行 Go 工具链。之前多个 CI Job 返回 failure 且没有 steps/logs，仍是独立验收障碍。
- 下一步：覆盖 Enum 数组别名生命周期及 `ReDim Preserve` / 写回失败回滚时的类型元数据恢复。

## 2026-12-05 — 跨参数别名 Enum 数组生命周期

- 新增 `TestStandardModuleHostByRefEnumAliasesEraseThenReDimPreservesDeclarationIdentity`，通过两个独立 Host wrapper 的共享 ByRef identity 验证 Enum 动态数组跨参数 `Erase` → `ReDim`。
- 检查 Host Read/Write 各一次、Bounds/元数据/Enum 默认值/元素/返回快照的 declaration identity 保留。
- 代码提交：`12031fecbb01bdf3b982ea106dc4feb0ef2cc4ab`；开发日志提交：`2001fccd64272e3803a8fc6ecd2cb49c3a81a675`。
- 验收：本地 Go 工具链未运行；CI 尚未确认通过。此前 GitHub Actions Jobs 失败但无 steps/logs，仍需单独诊断。
- 下一步：验证 Enum/UDT 别名数组 `ReDim Preserve` 与 Host Write 失败后的值和元数据回滚。

## 2026-12-05 — UDT 数组 Host 部分写回失败后的元数据恢复

- 新增 `TestStandardModuleHostByRefUDTArrayReDimPreservePartialWriteFailureRestoresDeclarationMetadata`，针对 Host Write 已修改存储及 Bounds 后返回错误的情况，验证补偿写回恢复原始 UDT 数组值、Bounds、ElementDefault、ElementTypeIdentity 和各元素的 declaration identity。
- 代码提交：`316b7deb719320ec2fb417c52af760ec5fa44e5b`；Variant 字段访问 API 修正：`b14030a5c3623c3d72a65abc7364197f20896f00`；开发日志：`a0e6e57785723f055cde0a2d2cc5925ff634e65d`。
- 验收：本地 Go 工具链未运行；CI 尚无成功结果。不要宣称测试通过。
- 下一步：增加 Enum 数组相同回滚场景，再检查共享 identity 别名的单次提交与恢复。

## 2026-12-05 — Enum 数组 Host 部分写回失败后的元数据恢复

- 新增 `TestStandardModuleHostByRefEnumArrayReDimPreservePartialWriteFailureRestoresDeclarationMetadata`，注入 Host 已修改数组与 Bounds 后返回错误，检查补偿写回恢复原始 Enum 数组 Bounds、元素值/声明 identity 和 Host ArrayArgumentMetadata 的 ElementDefault、ElementTypeIdentity、Bounds。
- 代码提交：`17cb2260ffab603682a89d37a5fb94a6bf16c9a7`；开发日志提交：`e147e081f6db6134c366022695913121397ef664`。
- 验收：本地 Go 工具链未运行；CI 未确认成功，不得宣称通过。
- 下一步：覆盖共享 ByRef identity 的 UDT/Enum 多别名 Preserve 失败回滚，确保同一 Host 位置只写入一次、补偿一次。

## 2026-12-05 — 共享 ByRef identity 的 UDT / Enum Preserve 回滚

- 新增 `TestStandardModuleHostByRefUDTAliasesReDimPreservePartialWriteFailureRestoresSharedStorage` 与 Enum 对应测试。两个独立 wrapper 共用稳定 ByRef identity，连续通过不同别名执行 `ReDim Preserve`，并模拟 Host 已修改存储后返回错误。
- 断言共享存储只 Read 一次，提交失败后仅补偿一次；原始数组 Bounds、元素值、声明 identity 和 Host 数组元数据全部恢复。
- 代码提交：`6fed3158b618b0de71419ca2dc785ee8586c1417`；开发日志：`8b6d50d94fdb55ba082250a894eb386c3b6be9d0`。
- 验收：本地 Go 工具链未运行；CI 结果尚未确认，不得声称通过。
- 下一步：继续核对 Host wrapper 的 identity / metadata 一致性契约，并诊断无 steps/logs 的 CI failure。

### CI 诊断补充（Run #5567）

- Run #5567 / ID `47396781058` 的 `Test (Go 1.23)` Job 为 completed/failure，但 GitHub 返回空 steps、空 artifacts、无 logs URL；独立日志下载返回 BlobNotFound。
- 仍未获得实际 Go 编译/测试输出。后续需排查 workflow 配置、Actions 权限与 runner 初始化状态；不要把该结果误报为测试通过或源码断言失败。

## 2026-12-05 — 不同 Host 存储位置的 UDT / Enum 数组逆序回滚

- 新增 `TestStandardModuleHostByRefTypedArrayMultiStorageRollbackRestoresInReverseOrder`，同时修改两个独立 Host 数组存储（UDT 与 Enum），在第二个 Host 写回已修改存储后注入失败。
- 验证第二个位置先恢复、第一个已提交位置随后恢复；两者原始 Bounds、元素值、声明 identity 和 Host metadata 恢复，且结构化错误保留第 2 个输入的失败原因。
- 代码提交：`4b40b58839c30ebf2b9ad2da8c48f6f47ed3e3da`；开发日志：`42b1f6cc693193b545f5592d161771a64f21dac9`。
- CI Jobs API 显示此前 Job 约 1 秒内结束，`runner_id=0`、无 runner name/steps；日志和 artifacts 均缺失。疑似 runner 分配或启动前失败，但尚无 annotations 确认。
- 本地 Go 工具链未运行；新增测试未得到有效执行结果。
- 下一步：继续诊断 CI runner 分配问题，并覆盖多存储位置中补偿写回本身失败时的错误聚合与不一致状态。

### CI runner 诊断更新（Run #5574）

- 已读取 `.github/workflows/ci.yml`：workflow active，标准 ubuntu-latest job，包含 checkout、setup-go、gofmt、`go test ./...`、`go vet ./...`。
- Run #5574 首次执行和官方 rerun Attempt 2 均在约 1–2 秒内失败；Jobs API 均返回 `runner_id=0`、空 runner name、空 steps。尚未进入 Go 工具链步骤。
- 下一会话应优先检查仓库 Settings → Actions → Runners / Actions permissions、runner group 可用性和队列策略；当前连接无法读取该私有仓库的管理设置及 annotations。
- 不要把当前 CI failure 归因于 Go 源码，也不要将其视为测试通过。新增的 typed array multi-storage rollback 测试仍待真正执行。

## 2026-12-05 — 多个 Host 数组回滚失败聚合

- 新增 `TestStandardModuleHostByRefArrayMultipleRollbackFailuresAreAggregatedInReverseOrder`，覆盖三个独立 Host 数组存储：第三个提交发生部分写入失败，第二和第一存储的补偿写回也失败。
- 验证回滚不会因首个补偿错误而中止，错误按逆序聚合 [2, 1]；主错误 InputIndex=3；`StorageMayBeInconsistent()` 为 true；`errors.As` 能取得首个结构化回滚错误。
- 代码提交：`8a148fe31375b7e8dbff9a253111b0e978010a5e`；开发日志：`2d1ac29820635c7be142f694ce9ef37d73559511`。
- 本地 Go 工具链未运行；新增测试没有有效 CI 执行记录。CI 的 runner_id=0 / 空 steps 问题仍未解决，后续需先检查仓库 Actions runner 与权限设置。

## 2026-12-05 — 多数组回滚错误聚合（最新）

- 新增 `TestStandardModuleHostByRefArrayMultipleRollbackFailuresAreAggregatedInReverseOrder`：三个独立 Host ByRef Long 动态数组，第三个提交部分失败，第二与第一存储的补偿写回也分别失败。
- 断言主错误 InputIndex=3、RollbackErrors 顺序 [2,1]、errors.As 首个回滚错误为输入 2、StorageMayBeInconsistent=true；三个存储各 Read 一次、Write 两次。
- 代码提交：`8a148fe31375b7e8dbff9a253111b0e978010a5e`；开发日志：`2d1ac29820635c7be142f694ce9ef37d73559511`，CI 诊断追加：`f6777e60c3fb95233039a878b65419a398a05d5a`。
- 最新 Run #5581（ID `47398153533`）失败，但 Job 约 2 秒内结束，`runner_id=0`、空 runner name、`steps=[]`；没有证据显示 Go 编译/测试步骤启动。本地 Go 工具链未运行。
- 下一步：优先恢复 GitHub Actions runner 可用性；runner 恢复后先执行定向测试 `TestStandardModuleHostByRefArrayMultipleRollbackFailuresAreAggregatedInReverseOrder`、多存储 UDT/Enum rollback 测试，再跑 `go test ./...` 与 `go vet ./...`。代码侧继续审查 rollback 错误聚合语义与 Host reference contract。

## 2026-12-05 — 多数组回滚失败断言加固

- 审查 Host 引用契约：`ArrayArgumentReference.ArrayMetadata` 必须在不调用 `Read` 的情况下描述当前声明与分配状态；成功写回 Resize 后，后续 metadata 必须与新数组一致。显式 `ArrayStorageIdentity` 是跨 wrapper 共享 metadata snapshot 的单独 opt-in，且必须与通用 ByRef identity 指向同一 Host 位置。
- 现有实现已缓存每个 ByRef wrapper 的 identity，并在首次 Host Read 前比较 alias metadata；相同 identity 共用一个 stage，最终只通过首个 wrapper 执行一次提交/补偿。
- 加固 `TestStandardModuleHostByRefArrayMultipleRollbackFailuresAreAggregatedInReverseOrder`：现在额外验证三个 Host 数组的每个元素确实恢复到原始值，并验证 metadata Bounds 恢复。注意测试 adapter 是“先恢复值再返回错误”，所以虽然数据内容可能已恢复，接口错误仍必须令 `StorageMayBeInconsistent()` 为 true。
- 测试加固提交：`a9da7fdb5d1027935aa804dfcc55d00e5487579e`；开发日志：`98b21cbf86eab4251df120df2b27e0c77c016c19`。
- 本地 Go 工具链未运行；CI Job 仍在 runner 分配前失败，新增测试尚未执行。
- 下一步：审查共享 identity 下“首个 wrapper 是写回代理”的约束是否需要显式 API 文档；继续检查错误恢复和返回快照的一致性。 

## 2026-12-05 — Host ByRef alias wrapper contract

- 审查 `host_procedure.go` 后确认，同一 identity 的参数只创建一个 stage，首次出现的引用对象保存为 `stage.reference`；后续别名只共享解释器内存 cell，不会轮流调用各自 wrapper 的 Write。
- 因此把该隐含要求正式写入 `internal/runtime/array_reference.go`：共享 ByRef identity 的 wrapper 必须对同一位置提供可互换的 Read/Write 语义；identity 必须在调用期间稳定、不可跨位置碰撞。ArrayStorageIdentity 还要求 metadata 声明一致，且只调用首个 wrapper 的 ArrayMetadata。
- 这属于 Host Adapter 的行为契约，运行时不能通过 wrapper pointer 相等来证明其正确。
- API 注释提交：`dfef4610536b52531b9e94f979adff3da199ac7c`；开发日志提交：`9bd276ea353d15f1804d7280a07e726087c53ee8`。
- 当前仍未运行 Go 测试；CI Runner 启动前失败问题未解决。
- 下一步：继续检查 Host ByRef 引用的并发/重入约束，以及同一 identity 在一次调用中被多个参数引用时，Host adapter 是否需要提供显式事务或锁定边界。



## 2026-12-05 — Host Adapter 并发与事务协议（最新）

- 已审查 Host ByRef 数组调用的 metadata 预检、identity 归并、首 wrapper 读写代理、staging、顺序提交与逆序补偿流程。
- 新增 `docs/HOST_ADAPTER_CONCURRENCY.md`：明确当前实现不提供跨 metadata/Read/执行/Write 的并发隔离；定义 Adapter 最低线程安全要求、identity 约束、版本一致性、部分写入语义、推荐锁/版本策略和验证矩阵。
- 新增 P10-HOST-REFERENCE-CONCURRENCY 任务组。下一阶段先查明 ArgumentReference 的定义与所有调用入口，再设计可选 invocation lease / version token；不得引入解释器全局锁，也不得破坏旧 Adapter。
- 文档提交：`25f7500`（并发协议）、`536091d`（计划）、后续 status/handoff 更新。
- 本轮没有运行时代码改动；本地 Go 工具链未执行，CI 尚无可诊断成功记录，不标记任何测试通过。
- 当前计划复选框统计：588 / 999 = 58.86%（按 DEVELOPMENT_PLAN.md 当前所有 Markdown 任务复选框机械统计；仅表示登记任务完成率）。


## 2026-12-05 — Public Session 并发契约补充（最新）

- 在 `govba.go` 的 `Session` API 注释中明确：同一 Session 的所有操作都必须由调用方串行化，包括注册、引用获取、对象激活和过程调用；独立 Session 可用于独立并发执行。
- 明确 Session 串行化不等于 Host storage 隔离。HostObject/Host 存储若跨 Session 或与外部代码共享，仍由 Adapter 自行同步并协调外部修改。
- 提交：源码注释 `0625dac`；计划 `ec31cc8`；状态 `5afe58f`。
- 本轮未改变运行时同步实现；未运行 Go 工具链，不标记测试通过。
- 下一步：补充 public API 并发使用示例；继续查明内部 ArgumentReference 定义位置，设计兼容的可选 lease/version extension；任何事务接口落地前必须补充多 storage、重入、异常释放和 race 测试。


## 最新交接 — 2026-12-05 Host ByRef lease 首轮实现

- 已引入可选 `runtime.ArgumentReferenceLease`；无需 lease 的旧 Adapter 保持兼容。
- Host ByRef 过程入口在数组 metadata/Read 前按 identity 去重并排序获取，覆盖执行、提交、补偿；逆序释放。获取失败时不触碰 Host 值，释放错误与过程错误合并。
- 新增 `internal/interpreter/host_argument_lease.go` 负责 lease 生命周期与 panic 清理；新增 `host_argument_lease_test.go` 覆盖稳定顺序、持有范围、获取失败、identity 去重、释放失败。
- 关键提交：`31f33db` runtime interface；`3085768` helper；`19377a9` invoke integration；`4b88736` tests；`ffb63f5` test fix；`a9756ec` alias/release tests；`4b066f3` panic cleanup。
- Actions Run #5789 对较早的测试提交失败且无 job logs/steps；最新提交尚未见新的 push run。当前没有可信 Go build/test 结果。
- 下一步必须先验证代码编译（Go 1.23），修正潜在问题，再增加真正并发竞争测试。之后覆盖 panic/re-entry、释放失败和多 storage 部分提交；不要宣称 lease 是跨 storage 原子事务。


## 最新交接 — 2026-12-05 Host lease 并发测试补强

- 新增共享 mutex Host reference 并发测试：4 个独立 EvaluationContext 并发调用，每个调用 50 次递增同一 Host location，期望最终值 200。
- lease provider 选择逻辑改进：同 identity 首个 wrapper 仍负责 Read/Write；若它不实现 lease，则选择同 identity 后续 wrapper 中首个 lease-capable wrapper 保护同一 location。
- 新增 alias lease provider 和 release panic 测试。
- 相关提交：`7fac1d9` 并发测试；`d7c81c3` mutex release 签名修正；`6fbc975` alias provider 修复；`ccacf3a` alias/release panic 测试；协议说明和任务登记随后更新。
- 最新 push commit 尚无 workflow run，未获得可诊断 Go 1.23 测试结果。下一步应优先通过可运行环境编译与执行测试，再覆盖不同 Host location 并行、数组 metadata 版本一致性、panic/re-entry 与多 storage 部分提交。


## 最新交接 — 2026-12-05 Host lease 异常清理与并行验证

- 新增 Acquire panic 清理测试：后续 location 的 AcquireArgumentLease panic 时，之前已成功获取的 lease 应释放，panic 仍传播。
- 新增不同 Host location 并行测试：两个独立引用必须能同时进入 Acquire 阶段，防止解释器引入全局串行锁。
- 代码提交：`54e351f29cca9343fbda56f138491a589ae3920b`；计划与状态文档已更新。
- 下一步优先检查新增并发测试稳定性和 Go 1.23 编译，继续覆盖多 release failure 聚合与 procedure panic 时 lease defer 清理；然后进入数组 metadata/version token 协议设计。


## 最新交接 — 2026-12-05 lease release 聚合与 panic 清理

- 新增多租约 release 同时失败的测试，确认逆序释放继续执行并通过 errors.Is 保留多个错误。
- 新增 Host Read panic 测试，确认调用入口 defer 释放已取得租约，panic 仍传播。
- 代码提交：`7b69d58dacd105d2d2da405459d24992e0c19fef`；计划与状态文档已更新。
- 下一步应优先引入可选的 Host version token/CAS 协议：读取时捕获版本，提交时 compare-and-write，冲突时避免覆盖外部修改；需要兼容 lease adapter、数组 metadata 版本和 rollback 语义。然后补 VBA 执行阶段 panic、重入测试。


## 最新交接 — Host scalar ByRef version tokens（2026-12-05）

- 新增 runtime 可选接口 `VersionedArgumentReference`：`ReadWithVersion` + `CompareAndWrite`。
- `InvokePublicProcedureWithHostArguments` 对标量 ByRef 捕获版本 token，提交时 compare-and-write；token 冲突时返回 `runtime.ErrHostArgumentVersionConflict`，不覆盖外部更新。
- 多 location 提交失败时，已提交的 versioned location 用最新 token 做补偿 CAS；若外部再次修改，rollback 会报告错误并保留外部值。
- 新增 versioned commit 成功和快照后外部修改冲突测试。
- 数组尚未纳入 version token：metadata 与 value 需同版本快照，当前继续依赖 lease/Adapter 同步。
- 实现最后提交：`05d151e5b4ce9365b90dfdb528502abdd94c9e51`。
- 下一步：补充多 location 部分提交 + rollback CAS 冲突测试，增加空 token/错误 token adapter contract tests；随后处理数组版本快照 API。


### 后续修正

- 修正 versioned snapshot 的标量/数组分支：当前只对标量 ByRef 使用 `ReadWithVersion`；数组仍通过普通 Read，并依赖 lease/Adapter 同步保护 metadata 与值的一致性。
- 修正 runtime/interpreter 的版本冲突 sentinel 声明及测试 import。
- 最后源码修正提交：`010a82a27df8f4b2876c30fc10017d777d5a98f1`。
- Go 1.23 workflow #5828 仍显示 failure，但 Jobs API 没有 steps，日志接口返回 BlobNotFound；不能据此判断源码编译或测试失败原因。


## 最新交接 — 多 location versioned rollback conflict

- 新增多 Host 标量 ByRef location 部分提交测试：第二个 location CAS 冲突，触发对第一个 location 的补偿 CAS。
- 补偿时模拟第一个 location 再次被外部修改，验证外部值保留，不被回滚覆盖；HostArgumentWriteError 记录 rollback error。
- 新增测试提交：e3c4e5902b825c72f752a126ebf10267c05221d9。
- 注意：尚未获得本地测试或 CI 成功结果。
- 下一步：验证 alias wrapper 对版本令牌能力的协商，之后设计数组 metadata + value 的统一版本快照接口。


## 最新交接 — Versioned alias negotiation

- 新增同 identity alias wrapper 版本能力协商：若首个 Host reference 仅实现旧接口，但后续 alias 实现 VersionedArgumentReference，解释器会使用该 alias 取得一致快照并执行 CAS；VBA 参数仍共享同一个 stage。
- 新增覆盖测试，确认共享值递增两次而 Host 只发生一次 CAS 写回。
- 最新测试提交：e976b02d42cc6cf95234f96bb0124740b634d40f。
- 最近 Go 1.23 Actions #5844 为 failure，但 job steps/logs 不可用；尚未获得可确认的编译/测试结果。
- 后续重点：对空 token、CAS 返回空新 token、CAS 普通错误、数组 versioned metadata snapshot 分别增加契约测试与接口设计；同时解决 CI 日志不可用问题。


## 最新交接 — Version token contract errors

- 新增 runtime.ErrHostArgumentVersionTokenInvalid，初始空 token 会阻止过程执行。
- 若 Adapter 的 CompareAndWrite 实际写入却返回空 token，解释器无法安全 CAS 回滚，因此将该位置作为潜在不一致项记录在 HostArgumentWriteError.RollbackErrors 中。
- 普通 CAS error 按接口契约应不修改存储；测试覆盖该语义。
- 最新测试提交：40c6476cac4efd1e8705c3610761ba290bde1b1a。
- CI #5851 failure 但无 job steps/logs（BlobNotFound），尚无可确认的 Go 测试结果。
- 下一步：覆盖多个位置中前序回滚 CAS 返回空 token 的部分不一致报告；继续设计数组 metadata/value 版本化快照。


### 追加：补偿 CAS 返回空令牌

- 新增多位置测试，覆盖先提交、后续冲突、补偿实际恢复原值但未返回新 token 的情况。
- 错误同时保留原始版本冲突与 ErrHostArgumentVersionTokenInvalid；RollbackErrors 标记对应 Host location 的补偿状态不确定。
- 测试提交：2f344213fd33d8fd9bbdf409bbb14a77371fe0c2。


## 2026-12-05 — VersionedArray 原子快照 metadata 漂移回归

- 新增 `changingSnapshotMetadataArrayReference`，让 Host 的 `ArrayMetadata()` 预检结果与 `ReadArrayWithMetadataAndVersion()` 原子快照返回的 metadata 不同。
- 新增 `TestHostProcedureVersionedArrayRejectsMetadataChangedAfterPreflight`：验证解释器在 VBA 执行前拒绝 metadata 漂移，不进行 CAS，不写入后续 Host 标量参数，并保留原始数组 bounds。
- 测试提交：`eb91f608ca14e04447adfe28eee6d55be4c0b398`。
- 本轮未执行本地 gofmt、定向测试、全量测试、race 或 vet；不得将测试代码已提交视为通过。
- 最近 push workflow #5981（Run `47431726441`）显示 failure；Jobs API 的 `steps` 与 `logs_url` 均为空，无法定位失败阶段。
- 下一步：补充 snapshot metadata 中 Fixed、ElementTypeIdentity、ObjectTypeName/ObjectTypeIdentity 的漂移矩阵，确认声明预检与原子快照对每个字段均做对称比较；之后继续验证 lease/versioned wrapper 的共同事务句柄契约。恢复可诊断 CI 或取得本地 Go 执行环境后，优先执行 gofmt、定向测试、全量测试、race 与 vet。


## 2026-12-05 — VersionedArray snapshot value integrity

- 新增 malformedVersionedArraySnapshotReference，可在 metadata/version 保持稳定时返回不同的数组 Value。
- 新增 TestHostProcedureVersionedArrayRejectsMalformedSnapshotValueBeforeExecution，覆盖三种不一致：返回值不是 Array、Variant Array bounds 与 metadata bounds 不一致、Variant Array element default 与 metadata 不一致。
- 验证拒绝发生在 VBA 执行前：metadata 与原子 snapshot 各一次，CAS / legacy Read / legacy Write 均为零；后续 ByRef 标量参数不写回，Host 版本 token 不变化。
- 测试提交：5b45cb45165e5d5c244e632b6f61aa1bd1bc718c。
- 尚未取得该提交对应的 workflow run；本轮未运行本地 gofmt、编译、定向测试、全量测试、race 或 vet。当前只能确认测试代码已提交，不能声称通过。
- 下一步：增加 snapshot value rank / bounds / element declaration 的边界矩阵，并将 alias transaction handle 的共享存储契约做成可执行测试；CI 仍需先恢复真实 steps/logs。


## 2026-12-05 — Snapshot integrity verification follow-up

- 将 malformed VersionedArray snapshot 用例扩展到 rank mismatch，现覆盖非数组 Variant、rank mismatch、bounds mismatch、element-default mismatch。
- 5b45cb4 对应 Run #6049 failure；Go 1.23 job 的 steps/logs 均不可用，logs 下载返回 BlobNotFound。52fc46b 测试提交查询时尚无 push run。
- 本地 clone 因运行环境无法解析 github.com 而失败；没有本地 gofmt/compile/test/race/vet 证据。
- 不要将新增测试记为通过。下一步优先恢复 CI runner 日志或在可联网 Go 1.23 环境执行定向与全量验证；随后继续补齐跨 wrapper 共同 transaction handle 的可执行契约。


## 2026-12-05 — Cross-wrapper shared transaction handle contract

- 新增跨 wrapper 集成测试：lease capability 位于第一个 alias wrapper，VersionedArray snapshot/CAS capability 位于第二个 wrapper；两者通过同一具体 sync.Mutex handle 协作。
- Snapshot 与 CAS 回调使用 Mutex.TryLock 确认租约仍覆盖两个阶段；同时验证同 identity 数组别名只执行一次 snapshot/CAS，更新值正确，lease 在调用结束后释放。
- 测试提交：7a21930ea17fcae2b423832bd66473223669ea0b。
- 尚无该提交对应的可诊断 workflow run；本地网络无法解析 github.com，未执行 gofmt/compile/test/race/vet。测试尚未验收通过。
- 下一步：恢复 Go 1.23 CI 真实 steps/logs；随后增加“相同 transaction identity 字符串但实际 handle 不同”的 adapter conformance 负向示例，明确该错误属于 Adapter 契约违反，解释器无法仅凭 opaque identity 自动检测。


## 2026-12-05 — Progress accounting refresh

- 当前任务登记完成率：705/1155 = 61.0%。该比例只表示 DEVELOPMENT_PLAN.md 显式复选框完成数，不表示 VBA/Office 兼容率。
- 当前最近测试代码提交：7a21930ea17fcae2b423832bd66473223669ea0b；测试提交之后尚无可诊断 Go 1.23 workflow 结果。


## 2026-12-05 — VersionedArray rollback CAS panic after compensation

- 新增 `TestHostProcedureVersionedArrayRollbackPanicReportsUncertainStorage`。
- 场景：VersionedArray 初次 CAS 提交成功；后续标量 Host Write 失败；数组补偿 CAS 使用提交后的新 token 执行，fake 先恢复原始 Value + 完整 metadata，再 panic。
- 断言主错误与 panic payload 的 errors.Is 链、结构化 `HostArgumentAdapterPanicError` 操作名、RollbackErrors 输入位置、`StorageMayBeInconsistent()`，并检查 bounds、element default、数组元素值及标量参数未改变。
- 最新测试提交：`c2f77afb729e85bc7899e1178d09aba83b6ed949`；尚无 push workflow run，且本轮未执行本地 Go 工具链，不能声称测试通过。
- 下一步：继续覆盖初始 VersionedArray CAS panic 后的未知提交状态及多 location 后续补偿继续性；同时恢复可诊断 Go 1.23 CI。


## 2026-12-05 — Initial VersionedArray CAS panic / unknown commit outcome

- 新增 `TestHostProcedureVersionedArrayInitialCASPanicReportsUnknownCommitOutcome`，注入 CAS 底层已完成 Value + metadata + version 更新后 Adapter panic，模拟写入结果未知且 next token 丢失。
- 断言主错误保留 `HostArgumentAdapterPanicError` 和原始 panic；`RollbackErrors` 记录当前数组 location 不可安全补偿；`StorageMayBeInconsistent()` 为 true。
- 断言不使用旧 token 进行第二次 CAS（总 CAS 次数 1），Host 已发生的数组更新保持，后续 scalar location 不写回。
- 测试提交：`8abbecf12dcc121ef79f6ec52595a088229d9889`；尚无对应 push workflow run；本轮没有本地 gofmt/compile/test/race/vet 证据。
- 下一步：补齐多 location 提交序列中第二个 VersionedArray CAS panic、前序已提交数组的逆序补偿与 panic/冲突组合；随后推进 Err/On Error/Resume 语义链。


## 2026-12-05 — Multi-VersionedArray commit panic and earlier rollback

- 新增 `TestHostProcedureSecondVersionedArrayCASPanicRollsBackEarlierArray`：首个 VersionedArray 提交成功，第二个 VersionedArray CAS 实际应用修改后 Adapter panic，导致第二位置 token 丢失。
- 断言第二位置不使用旧 token 再次 CAS，并记录为不确定状态；第一位置仍用自身新 token 逆序补偿成功并恢复原值；后续标量 Host location 不写回。
- 检查两个数组各自 CAS 次数、版本链、数组值、错误链及 `StorageMayBeInconsistent()`。
- 测试提交：`6a1ab3c45bfd4b12d823cfc5fc41cf6b36cfcb21`。本轮未运行 gofmt/compile/test/race/vet；必须等待 CI 或本地执行证据。
- 下一步：继续覆盖三个及以上 Host location 混合提交中多项补偿连续失败/成功的错误聚合；随后处理 `On Error`、`Err` 与 `Resume` 的语义和执行帧恢复。


## 2026-12-05 — Three-array rollback conflict aggregation

- 新增 `TestHostProcedureThreeVersionedArraysAggregateReverseRollbackConflicts`：三个数组依次提交，第三个初始 CAS 冲突，前两个已提交数组的补偿 CAS 连续发生外部版本冲突。
- 断言主错误定位第三个参数；`RollbackErrors` 同时保留参数 2、参数 1 的冲突并按逆序提交顺序排列；`StorageMayBeInconsistent()` 为 true；外部写入和值 bounds 保留。
- 测试提交：`b5b3a8ebcc3f7dc717ef1ad63b8b08e4359aa2a6`。Run #6078 failure，GitHub Jobs API 未提供 steps/logs；没有本地 gofmt/compile/test/race/vet 证据。
- 下一步：检查 `On Error`、`Resume`、`Err` 在 lexer/parser/AST/interpreter 中的实际实现与缺口，优先补齐一个可执行语义闭环，而非继续只扩展 Host 故障测试。


## 2026-12-05 — Err.Clear history lifecycle regression

- 新增 `TestErrClearResetsPublicPropertiesButPreservesLastRaisedError`，覆盖 Err.Raise → Err.Clear → 读取公开 Err 属性 → `Error()` 无参调用的完整 VBA 执行链。
- 公开 Number/Description/Source/HelpFile/HelpContext 应清空；最近一次引发错误记录应保留，供 Error() 返回描述。
- 测试提交：`b5c657a3f61731595640554bbde64fafda6d79d3`。未执行本地 gofmt/compile/test/race/vet。
- 下一步：在现有 On Error/Resume 语义覆盖基础上，检查 `Resume` 目标和标签边界、handler-active 错误传播；优先补齐能发现状态机偏差的集成用例。


## 2026-12-05 — Resume Label error-state lifecycle

- 新增 `TestOnErrorResumeLabelClearsErrAndResolvesCaseInsensitively`，覆盖 Handler 读取 Err.Number、Resume Label 大小写不敏感跳转、Resume 后 Err.Number 清空、Error() 无参保留最近一次引发错误描述，以及 handlerActive 复位。
- 测试提交：`07f21c70ea7b71b5c38893a58f60f254bc5712e4`。未执行本地 gofmt/compile/test/race/vet。
- 下一步：扩展 Resume 当前语句与 Resume Next 的错误历史状态测试，并调查 Go 1.23 CI failure 的实际 runner 日志；当前 GitHub Jobs API 对多个失败 run 均未返回 steps/logs。


## 2026-12-05 — Nested Err.Raise metadata under caller Resume Next

- 新增 `TestCallerResumeNextPreservesNestedErrRaiseMetadata`：嵌套子过程引发显式错误 782，调用方 Resume Next 处理。
- 断言 Err.Number/Source/Description 和 Error() 最近错误描述正确传播；调用方跳过失败的调用语句并继续执行；调用栈无泄漏，Resume Next 模式仍属调用方。
- 测试提交：`9cbea4564abe2904d7a98287d1867b21b4c70367`。未运行本地 gofmt/compile/test/race/vet。
- 之前 CI job logs endpoint 返回 BlobNotFound，steps endpoint 返回空数组；尚未取得真实 runner 输出。下一步应继续检查可复现的 CI 环境/工作流配置，并扩展错误处理器嵌套调用状态覆盖。

- CI 最新记录：Run #6090（Go 1.23）失败；Jobs API `steps=null`，job steps 接口为空，logs 下载接口返回 BlobNotFound。当前工作容器有 Go 1.23.2，但没有仓库 checkout，且无法解析 github.com，不能据此运行项目测试；不要将该环境误报为本地验证。


## 2026-12-05 — Explicit Err.Raise inside nested procedure handler

- 新增 `TestExplicitErrRaiseInsideCalleeHandlerPreservesMetadataForCallerHandler`：子过程进入本地错误处理器后显式 Err.Raise 783，验证错误向调用方 handler 传播时不丢失错误元数据。
- 断言 Number/Source/Description、Error() 最近错误历史、调用方 Resume Next 跳过失败调用、handlerActive 复位及调用栈清空。
- 测试提交：`8098405ce307f734870ea4f56348516b3a833864`。本轮未运行本地 gofmt/compile/test/race/vet。
- 下一步：继续覆盖嵌套错误处理器退出方式（Resume、Resume Next、GoTo 0）与调用方 handler 状态隔离；取得 CI 实际日志后再判断格式/编译/断言失败。

- 最新 CI：Run #6096（Go 1.23）失败；Jobs API `steps=null` 且 `logs_url=null`。继续排查仍未获得 runner 输出；本轮新增测试没有本地执行证据。


## 2026-12-05 — Callee On Error GoTo 0 isolation

- 新增 `TestCalleeOnErrorGoToZeroDisablesOnlyCalleeHandlerAndPropagatesNextError`：子过程进入本地错误处理器后执行 `On Error GoTo 0`，再显式 Err.Raise 784。
- 验证本地处理器已禁用，错误转交调用方处理器；调用方读取到 784 与完整 Source/Description，Resume Next 跳过失败调用，调用栈和 handler 状态恢复。
- 测试提交：`d20090f476f35f0d3a5caeefccefe67e685a744b`。本轮未执行本地 gofmt/compile/test/race/vet。
- 最近 CI Run #6096 的 job logs 下载返回 BlobNotFound，steps 为空；仍无 runner 日志证据。


## 2026-12-05 — CI pre-runner failure confirmed; next public adapter milestone

- 复查 Go 1.23 Run #6285（47453491677）：唯一 Job 的 `runner_id=0`、`runner_name` 为空、`steps=[]`，创建/启动/结束发生在同一秒；后续文档提交 Run #6290（47453689369）也呈现相同状态。
- 因此当前 Actions failure 没有证据指向 gofmt、编译、测试或 vet；这些步骤事实上没有执行。不得将其归因于源码，也不得标记测试通过。CI workflow 本身仍是 checkout → setup-go 1.23 → gofmt → `go test ./...` → `go vet ./...`，本轮不盲目修改 workflow。
- 记录见 `docs/DEVLOG_2026-12-05_CI_PRE_RUNNER_FAILURE_AND_PUBLIC_ADAPTER_NEXT.md`。
- 下一阶段从内部 Host ByRef 能力契约转向顶层 `govba` 包的稳定公开适配边界：梳理 legacy Reference、Identity、Lease、Versioned Scalar/Array、事务身份和结构化错误的完整映射；保证不把 Office 对象模型搬进 VBA Runtime；补 public-package integration tests。该阶段先完成接口设计与兼容性评估，再实施，不重复现有内部能力。
- 本轮只完成远端仓库/Actions 诊断和交接文档；未运行本地 Go 工具链，也没有可执行的 CI job，因此没有测试通过结论。

- 交接文档更新提交 `d392e471a2a54703fe100b4b9b6d646fddeeff29` 触发的 Run #6292（ID `47454149374`）再次复现同一状态：Job `145463220343` 在约 2 秒内结束，`runner_id=0`、无 runner name、无 steps。说明本轮新增文档也没有真正进入 Go 1.23 检查阶段；该结论仍只说明 runner 分配前失败，不说明源码是否通过。


## 2026-12-05 — Public scalar Host ByRef API committed

- 新增根包 `host_argument.go`：公开 `HostArgumentReference`、`HostArgumentReferenceIdentity`、`HostArgumentLease`、`HostArgumentTransactionIdentity`、`VersionedHostArgumentReference`、`HostProcedureArgument`，以及 `Session.InvokePublicProcedureWithHostArguments`。
- 内部桥接器按原始 public adapter 实际实现的可选接口进行装饰，不让基础引用意外获得 Identity/Lease/Versioned 能力；`Value` 在边界处进行 Clone。当前仅公开 scalar ByRef，Array metadata / Versioned Array 尚未提升为公开 API。
- 新增 `TestPublicSessionInvokesProcedureWithHostOwnedByRefAndLease`：验证 host-owned scalar 值由 VBA ByRef 修改、Lease 覆盖 Read/Write 并在返回前释放、更新参数快照返回给调用方。
- 更新 `docs/HOST_ADAPTER.md` 并新增 `docs/DEVLOG_2026-12-05_PUBLIC_SCALAR_HOST_BYREF_API.md`。
- 代码提交：`35a3e834bf4421daccc538e2f8e5d0babb413bef`；测试提交：`2b11e51e17729d792076d847d761d9925ce54e3d`、`9b3dea3f6435db04b77e93e661dfcde9efd63cf0`；文档提交：`1024e7ede415b8ad84b12f5fefb390cec3e1c059`、`81387fd8d834507471d3d4aff396f60a5932a600`。
- 新代码提交对应 Go 1.23 Run #6296（ID `47454615441`）仍在 runner 分配前失败：Job `145464803140` 的 `runner_id=0`、`steps=[]`，约 2 秒结束。没有执行 gofmt/编译/测试步骤；不能据此判断新代码正确或错误，也不能宣称测试通过。本地 Go 工具链不可用，当前仍缺真实测试执行结果。
- 下一步：先补齐 public Array metadata / Versioned Array adapter（包含深拷贝转换和声明身份字段），再加入独立外部调用者视角测试；之后扩展 public failure/rollback/alias concurrency 矩阵。


## 2026-12-05 — Public Host Array metadata added

- 新增根包 `host_array_argument.go`：公开 `HostArrayArgumentMetadata`（元素默认值、Fixed、闭区间 Bounds、Enum/UDT 元素声明身份、对象元素类型身份）与 `HostArrayArgumentReference`；转换时复制 Value/bounds 并通过 runtime metadata validation。
- `host_argument.go` 增加对纯数组引用的 metadata bridge；新增 `TestPublicSessionInvokesProcedureWithHostOwnedArrayByRef`，覆盖 VBA `ByRef values() As Long` 写入宿主数组、Read/Write 计数及返回参数快照。
- 更新 `docs/HOST_ADAPTER.md`，新增 `docs/DEVLOG_2026-12-05_PUBLIC_HOST_ARRAY_METADATA.md`。
- 当前明确限制：本轮 Array bridge 暂不与 scalar Identity、Lease、TransactionIdentity、Versioned Scalar 组合透传；公开 ArrayStorageIdentity / VersionedArray 也未完成。下一轮必须重构 capability method-set composition，避免嵌入接口时静默丢失能力，再公开数组 CAS。
- 代码提交：`95ad40470e2d948f6ecceb0bc76073c6803ae7f9`、`603671c9c619c85aaa55199ac6996ab45a99aa0f`、`3f77d9e8a23de945e64d5ec424f03654c2203549`；文档提交：`9619f89e6172b98c01eb6071140f98a1cddcf751`、`de81be9dc0706593e62044b943c09e298def10ef`。
- 新测试提交对应 Go 1.23 Run #6302（ID `47455000591`）仍在 Runner 分配前失败：Job `145466091085` 的 `runner_id=0`、`steps=[]`，约 2 秒结束。未运行 gofmt/编译/测试；本地无 Go 工具链，不能宣称通过。
- 下一步：重构 public capability adapter composition，随后公开 `ArrayStorageIdentity` 和 `VersionedArrayArgumentReference`，并补 ReDim/Preserve、rollback、CAS conflict 与多 wrapper alias 集成测试。


## 2026-12-05 — Public Versioned Host Array capability

- 新增 `HostArrayArgumentReferenceIdentity`：公开数组 `ArrayStorageIdentity()`；要求与 `ArgumentReferenceIdentity()` 返回相同非空稳定身份。
- 新增 `VersionedHostArrayArgumentReference`：公开原子 `ReadArrayWithMetadataAndVersion` 与失败原子 `CompareAndWriteArray`。跨 public/internal 边界对 Value 和元数据做 Clone/转换，读取元数据先执行 runtime Validate。
- 新增数组专用组合适配器，支持 Array metadata + ArrayStorageIdentity + Versioned Array CAS 同时存在，并保持内部接口 method set；不再通过只嵌入基础 `runtime.ArgumentReference` 的外层 decorator 抹掉已添加的能力。
- 新增 `TestPublicSessionInvokesProcedureWithVersionedHostArrayByRef`：覆盖 `ReDim Preserve`、bounds 更新、元素写入、原子快照一次及 CAS 一次。
- 当前仍未实现 Array 与 scalar Lease、TransactionIdentity、Versioned Scalar 的跨类型组合；下一轮应继续做组合层，并增加版本冲突/空 token/别名 wrapper/回滚测试。
- 代码提交：`e9d38a8a2c47678746163c06033a071d8e2f6273`、`096c81c38166dfea4178958128f8712d7b030dc5`、`ff548c83d41eb0d1f170c7ef3ac74ac6de9e84fd`、`be53eef9aa572f30fe14580f6e996691884eafbc`；文档提交：`3160d409d9c07aef82db49a07a6739cc74feef5a`。
- 新增 `docs/DEVLOG_2026-12-05_PUBLIC_VERSIONED_HOST_ARRAY.md`；继续保持测试验证状态准确，未实际执行 Go 测试时不得宣称通过。


## 2026-12-05 — Versioned Array adapter composition and explicit rejection

- `HostArrayArgumentReferenceIdentity`、`VersionedHostArrayArgumentReference` 已公开；数组专用 adapter 能同时暴露 ArrayMetadata、ArrayStorageIdentity 和 Versioned Array CAS 的完整 method set。
- `adaptPublicHostArgumentReference` 改为返回 `(runtime.ArgumentReference, error)`。当数组引用同时声明当前尚未组合的 scalar Lease、TransactionIdentity、Versioned Scalar，或只声明 scalar identity 而没有 ArrayStorageIdentity 时，公开调用现在返回明确错误，不再静默丢失 Array metadata/身份能力。
- 更新 `docs/HOST_ADAPTER.md`，说明混合能力拒绝规则和版本化数组原子性要求；开发记录见 `docs/DEVLOG_2026-12-05_PUBLIC_VERSIONED_HOST_ARRAY.md`。
- 测试新增提交 `ff548c83d41eb0d1f170c7ef3ac74ac6de9e84fd` 对应 Run #6308（`47455200801`），唯一 Job `145466776283` 的 `runner_id=0`、`steps=[]`；代码适配修正提交 `cd5ebdb591d28013d321e6a1fdebb2d3863c0486` 对应 Run #6313（`47455299932`），Job `145467122811` 同样未分配 Runner。两次失败均未执行测试步骤，不代表源码测试结果。
- 本地未运行 gofmt/compile/test/race/vet。下一轮继续组合 Array + scalar Identity/Lease/TransactionIdentity/Versioned Scalar，并补冲突、空 token、metadata drift、别名 wrapper 与回滚的 public-package 测试。


## 2026-12-05 — Public Host Array Lease/transaction composition

- 重构 `adaptPublicHostArrayArgumentReference`，通过显式组合适配器保留每种能力的 method set。当前支持 Array metadata、ArrayStorageIdentity、Versioned Array CAS、Lease、Host transaction identity 的组合；版本化数组必须同时提供 `HostArrayArgumentReferenceIdentity`。
- 同一 ByRef 位置的 Lease 与 Versioned Array 能力可由不同 alias wrapper 提供；解释器要求两者都实现 `HostArgumentTransactionIdentity` 且返回相同非空事务身份。公开 adapter 现在将这些能力完整暴露给内部协商。
- 根包新增 `ErrHostArrayVersionConflict`、`ErrHostArrayVersionTokenInvalid` 错误别名，外部调用者可使用 `errors.Is`。
- 扩展 `TestPublicSessionInvokesProcedureWithVersionedHostArrayByRef`：测试对象同时提供 Array CAS、Lease 和 transaction identity，并验证调用结束后 Lease 已释放。
- 更新 `docs/HOST_ADAPTER.md`；新增 `docs/DEVLOG_2026-12-05_PUBLIC_HOST_ARRAY_LEASE_COMPOSITION.md`。
- 本轮提交：`87a7b2f9b9baae9783c8ca21992d998855a3cab1`、`aab54b90404c20d9406f7aab8e75f895e26527b8`、`9c327eec70b2e64ba6c6e31faa9408fdbfa47292`、`f166759fab54797b4e46939666494b86b8bb19c7`、`1171a75ccd7269d2228c03b2c077c3e83cbd142f`、`9856196d2167fdb2ad90a0c30f7c8aadaf927903`。
- 本地无 Go 工具链，未执行 gofmt/compile/test/race/vet；不得宣称通过。下一轮增加 Lease 与 Versioned Array 分属两个别名 Wrapper 的正向集成测试，以及事务身份不匹配、空 token、metadata drift、CAS conflict 和补偿回滚负向测试。


### Additional public Host array alias-wrapper tests

- 新增 `TestPublicSessionComposesLeaseAndVersionedArrayAcrossAliasWrappers`：同一 Host 数组由两个 wrapper 暴露；第一个提供 Array metadata、ByRef/ArrayStorage identity 和 Lease，第二个提供相同身份与原子 Versioned Array CAS。验证元数据/版本快照一次、CAS 一次、ReDim Preserve 后两个别名写入共享同一值、bounds 正确及 Lease 释放。
- 新增 `TestPublicSessionRejectsMismatchedHostArrayAliasTransactions`：ByRef/ArrayStorage identity 相同但 transaction identity 不同的两个 wrapper，在版本化快照之前被拒绝；已获取 Lease 仍正确释放，snapshot/CAS 均为 0。
- 新测试提交 `23dcdca4bbdbaa1b097377551aa95cd2af6b329a` 对应 Run #6326（`47455886513`），Job 仍为 `runner_id=0`、`steps=[]`，未执行源码测试。
- 下一轮继续补空/无效版本 token、CAS conflict sentinel、metadata drift 和后续写失败触发的跨 scalar/array compensation 测试。当前没有 Go 工具链，仍不能给出 gofmt/compile/test/race/vet 通过结论。


### Public Host array version-token and CAS-conflict tests

- 新增 `TestPublicSessionRejectsEmptyVersionedHostArrayToken`：通过 Session 调用验证空 token 返回可用 `errors.Is` 识别的 `ErrHostArrayVersionTokenInvalid`，且不会进入 CAS。
- 新增 `TestPublicSessionPreservesHostArrayVersionConflictSentinel`：Host adapter 返回 `ErrHostArrayVersionConflict`，公开 Session 错误链保留 sentinel，数组值保持原样。
- Run #6329（ID `47455993022`）对应 Job `145469478336` 仍在 Runner 分配前失败：`runner_id=0`、`steps=[]`，没有执行 Go 测试。
- 当前 public Host Array 正向覆盖：单 wrapper 的 Lease + Versioned CAS + transaction identity；跨两个 alias wrapper 分别提供 Lease 与 Versioned CAS；transaction identity 不匹配时在版本快照前拒绝；空 token 与 CAS conflict sentinel。后续重点是 metadata drift、版本化快照与 metadata 不一致、CAS 后续写入失败的跨位置补偿，以及静态格式/编译检查。


### Metadata drift and cross-type compensation regression coverage

- 新增 `TestPublicSessionRejectsHostArrayMetadataDriftBeforeExecution`：预检 metadata bounds 为 `[0,1]`，版本化原子快照 metadata bounds 为 `[0,2]`；要求在进入 VBA 和 CAS 之前拒绝，Host 原值不变。
- 新增 `TestPublicSessionCompensatesVersionedHostArrayWhenLaterScalarWriteFails`：数组先成功执行 Versioned CAS，后续 scalar Host `Write` 失败；解释器尝试恢复失败的 legacy scalar 引用，并对已提交数组执行反向 Versioned CAS。验证数组值与 metadata 回到原状态、版本 token 经 forward + compensation 两次 CAS 前进、Lease 释放。
- Legacy scalar `Write` 不具备 failure-atomic 契约，失败位置会被 best-effort 再写一次原值；测试按两次调用计数，不把它误称为强原子回滚。
- 代码提交：`8f1b0d7ce4d685d7ae8e5a13ec08c537eb4e93ed`（metadata drift）和 `4c7d86637797ea5efa910cb81bc385017d6e75d4`（mixed scalar/array compensation），修正测试断言提交 `4151fdd671b13cfe94259eb4f5ab5f6998587d05`。
- 尚未在本地执行 gofmt/compile/test/race/vet；需在 CI 能分配 Runner 后验证。下一步关注 rollback errors 暴露、CAS compensation 冲突和多数组 stage 的部分提交行为。


### Verification environment clarification (2026-12-05)

- 当前容器实际上有 Go `1.23.2`（`go version` 已确认），但 `git clone https://github.com/jilieryuyi/go-vba.git` 因 DNS 无法解析 `github.com` 失败，因此没有本地 checkout，仍无法针对当前提交执行 gofmt/compile/test/race/vet。后续不能再笼统表述为“没有 Go 工具链”，准确说法是“有工具链，但无法取得仓库源码”。
- 最新代码测试提交 `4151fdd671b13cfe94259eb4f5ab5f6998587d05` 对应 Actions Run #6334（ID `47456261499`），Job `runner_id=0`、`steps=[]`，依旧是 runner 分配前失败。


## 2026-12-05 — Public Host write/rollback error surface

- 根包 `host_argument.go` 新增公开类型别名 `HostArgumentWriteError`、`HostArgumentRollbackError`，分别映射 `internal/interpreter` 的结构化错误类型；外部 Host Adapter 可以使用 `errors.As` 读取主失败参数、主错误、补偿失败列表，且不需要依赖 internal package。
- 新增 `TestPublicSessionReportsVersionedArrayCompensationConflict`：先成功提交数组 CAS，再让后续 scalar 写回失败，并让数组补偿 CAS 冲突。验证 `errors.As`、`errors.Is`、主失败 InputIndex=2、补偿失败 InputIndex=1，以及 `StorageMayBeInconsistent()==true`。
- 更新 `docs/HOST_ADAPTER.md`：修正仍声称 Array ByRef 未公开的过期段落，解释多位置 best-effort compensation 不等于跨位置原子事务；说明 `StorageMayBeInconsistent` 的调用方处理语义。
- 新增 `docs/DEVLOG_2026-12-05_HOST_WRITE_ERROR_SURFACE.md`。
- 代码提交：`4e45571b7dc17e16c4e16bfb54dbe6f049d4a32d`（公开错误别名）、`edcc7811b6164f9e189022af450f450b5cae1c38`（补偿冲突测试）；文档提交见 devlog。
- 本轮仍未能运行源码测试：容器有 Go 1.23.2 但无法解析 GitHub DNS 获取 checkout；必须检查最新 Actions 是否实际分配 runner。下一轮增加多数组部分提交后的逆序补偿、多重补偿错误顺序测试，并评估可选的真正 Host transaction 接口。


## 2026-12-05 — Multi-array partial commit and compensation

- 新增 `TestPublicSessionCompensatesEarlierArrayWhenLaterArrayCASConflicts`：两个独立版本化数组依次写回，第二个 CAS 冲突；验证第一个数组通过反向 CAS 恢复，两个数组的值与 metadata 不变、版本与 CAS 计数正确、Lease 均释放。
- 新增 `TestPublicSessionPreservesReverseOrderForMultipleArrayRollbackFailures`：前两个数组写回成功，第三个数组提交冲突；前两个数组的补偿也分别冲突。验证 `HostArgumentWriteError.RollbackErrors` 按逆序提交顺序记录参数位置 `[2,1]`，一致性标记为 true，所有 Lease 仍释放。
- 测试 fixture 增加可配置的独立 storage identity / transaction identity，避免将不同数组误判为别名。
- 新增 `docs/DEVLOG_2026-12-05_MULTI_ARRAY_COMPENSATION.md`。当前语义仍是逐位置条件提交 + 逆序 best-effort compensation，不提供多个独立 Host 位置的原子可见性；真正的 Host transaction capability 需要单独设计，不可把顺序 CAS 包装成原子事务。
- 本轮代码提交：`3e9e975edc4eb61940ca02a0485c6138554c4b5a`、`8f3869208e76510884c4928ae1b19dcc4fa46edc`。后续需检查 Actions 是否分配 runner；当前环境有 Go 1.23.2 但无法解析 GitHub DNS 取得 checkout，未运行本地 gofmt/compile/test/race/vet。


## 2026-12-05 — Public Host lease lifecycle error API

- 根包 `host_argument.go` 新增公开错误别名：`HostArgumentLeaseReleaseError`、`HostArgumentInvocationPanicError`、`HostArgumentAdapterPanicError`、`HostArgumentLeaseAcquireError`、`HostArgumentLeaseAcquirePanicError`。外部调用方可以通过 `errors.As` 识别 lease 生命周期、panic 和 cleanup 错误，不需要导入 internal package。
- 新增 `TestPublicSessionExposesHostLeaseReleaseError`：VBA 写回成功后 Lease release 失败，验证错误类型、`WritesCommitted=true`、恰好一次 release，以及 Host 值仍为已提交结果。这明确区分“写回失败”与“写回成功但释放失败”，防止调用方盲目重试。
- 更新 `docs/HOST_ADAPTER.md`，新增 Lease 生命周期错误说明；新增 `docs/DEVLOG_2026-12-05_HOST_LEASE_ERROR_API.md`。
- 本轮提交：`d277738d9ededcff22387d2dcbf0972aa7542a76`（公开错误类型）、`eb277ee2631b309251f8c93505e28fe443f19f5e`（公开 API 测试）、`afc37c1828c3ef82e9ab99efbded721308e52d71`（文档）。本地未运行 gofmt/compile/test/race/vet；需检查 CI runner 是否真正分配。


## 2026-12-05 — Lease acquisition partial-cleanup regression

- `govba_test.go` 新增 `TestPublicSessionCleansUpEarlierLeasesWhenLaterAcquisitionFails`：第一个 Host lease 获取成功，第二个获取在部分获取后返回错误及 cleanup closure；cleanup closure 自身也失败。验证公开 `HostArgumentLeaseAcquireError` 可由 `errors.As` 识别，原始 acquisition error 与 cleanup error 均由 `errors.Is` 保留。
- 验证清理顺序严格 LIFO：`acquire:a:first`、`acquire:b:second`、`partial-cleanup:b:second`、`release:a:first`；同时断言获取失败后没有 Host Read/Write，VBA 不会开始执行。
- 提交：`573764f`（测试）、`eaa46a1`（devlog）、`21c8444`（补齐 reflect 测试依赖）、`ec54a73`（Adapter 文档）。
- 未运行本地编译/测试；仍需确认 GitHub Actions 是否实际分配 runner。


## 2026-12-05 — Mixed scalar/array callback ordering

- Added `TestExternalSessionMixedScalarArrayCallbacksFollowArgumentOrderAndCleanup` in `host_argument_transaction_callback_order_test.go`.
- A recording external adapter verifies the full observable sequence for scalar-then-array arguments: Begin, scalar Read, array ReadArray, scalar Stage, array StageArray, Rollback, Close. Commit must not run after the array stage failure.
- The test also verifies the scalar and array values plus both version tokens remain unchanged; lifecycle is Begin=1, Commit=0, Rollback=1, Close=1.
- Commit: `d153d407d511904093f352b45ad56d302a89ad12`.
- This is committed conformance coverage only. No Go 1.23 test result is claimed because the available Actions runs have repeatedly failed without usable job steps/logs.
- Next: add the reverse argument-order case (array then scalar), successful mixed commit callback ordering, and then diagnose the runner startup issue or obtain an independent Go 1.23 runner.


## 2026-12-05 — Reverse-order and successful mixed transaction callbacks

- Extended `host_argument_transaction_callback_order_test.go` with array-first/scalar-second coverage.
- Failure case asserts callback order follows declaration/input order: Begin, ReadArray, Read, StageArray, Stage, Rollback, Close. Scalar Stage failure must not publish the previously staged array or change either version.
- Success case asserts Begin, ReadArray, Read, StageArray, Stage, Commit, Close, with scalar and array values published together and each location version incremented once.
- Commit: `19f764e476ec8defa4e9b4dae042d90792af70b5`.
- Both tests are committed but not yet verified by an executing Go 1.23 job; check Actions for actual steps/logs before claiming a pass.
- Next: cover aliasing across mixed scalar/array locations and ensure duplicate aliases do not cause duplicate Stage callbacks or version increments; then inspect CI runner diagnostics.


## 2026-12-05 — CI retry for mixed callback-order tests

- The push workflow for test commit `19f764e476ec8defa4e9b4dae042d90792af70b5` failed before creating a runner: job payload had no steps, runner_id=0, and the job-log endpoint returned BlobNotFound.
- Requested a rerun of the failed Go 1.23 job. This is an infrastructure retry, not a test result.
- Latest documentation commits are `f45c3ea57376ddf238e2801184470b3465a6a751` and `e0ce9f129f75d80b9bf2ebe2af7ef3bd510d2aff`.


## 2026-12-05 — Array ByRef alias transaction deduplication

- Added `TestExternalSessionDeduplicatesAliasedArrayByRefLocation` to the external public-package conformance suite.
- The same identity-bearing Host array reference is passed to two VBA ByRef array parameters. Sequential element increments must observe shared alias state and publish once.
- A recording adapter asserts exactly one Begin, ReadArray, StageArray, Commit, and Close callback; the element changes from 10 to 12 and its location version increments once.
- Commit: `a3800806b37d85f4eac2534dd289ff4f662f1ccc`.
- Test is committed but not yet verified by a functioning Go 1.23 runner. Continue to distinguish committed coverage from executed test results.
- Next: exercise distinct Go wrapper objects that advertise the same stable array identity, then add alias-mismatch rejection cases for inconsistent identity/descriptor capabilities.


## 2026-12-05 — Distinct array wrappers with one stable identity

- Added `TestExternalSessionDeduplicatesDistinctArrayWrappersWithSameIdentity`.
- Unlike the previous alias regression, this test creates two independent Go wrapper objects over one Host array location. Both advertise the same non-empty `ArgumentReferenceIdentity` and `ArrayStorageIdentity`.
- The VBA procedure updates the same element through both parameters. Expected result is 27 from initial 20; adapter callbacks remain one Begin, one ReadArray, one StageArray, one Commit, and one Close; version 4 advances to 5 exactly once.
- Commit: `6e0ead2c3a92c821b5341919b09d27c68b73683f`.
- Test committed; Go execution remains unverified while Actions jobs fail before runner steps.
- Next: add negative preflight cases for empty/mismatched array storage identity and verify no Begin/Read/Write occurs before rejection.


## 2026-12-05 — Invalid array identity rejected before transaction Begin

- Added `TestExternalSessionRejectsInvalidArrayStorageIdentityBeforeTransaction` with empty and mismatched `ArrayStorageIdentity` cases.
- Both cases must fail during preflight, before any coordinator callback; the test asserts no Begin/Commit/Rollback/Close, no callback events, and unchanged Host array value/version.
- Commit: `452fceca1321c842d986f9f7ed6ae7418b04dea8`.
- Also added distinct-wrapper alias coverage in commit `6e0ead2c3a92c821b5341919b09d27c68b73683f`.
- Tests remain committed but unverified: GitHub Actions jobs continue to fail with missing runner steps/logs, and no local Go toolchain execution is available.
- Next: verify array identity callbacks are sampled once and panic-safe; then cover metadata consistency across aliased declarations with different VBA element types/bounds.


## 2026-12-05 — Array identity panic containment and declaration compatibility

- Hardened `snapshotHostArrayArgumentMetadata`: calls to the optional `ArrayStorageIdentity` adapter capability now go through a panic boundary and surface as `HostArgumentCapabilityPanicError`, rather than escaping the public invocation.
- Added `TestExternalSessionContainsArrayStorageIdentityPanicBeforeTransaction`: asserts exactly one identity callback, invocation error, no transaction callbacks, and unchanged Host value/version.
- Added `TestExternalSessionRejectsAliasedArrayMetadataIncompatibleWithSecondDeclaration`: one Long-backed array location passed as both `Long()` and `String()` ByRef declarations must be rejected during declaration preflight before Begin; Host value/version remain unchanged.
- Implementation commit: `b0bd2a4e670bc0be7e93a31247333f7814429f61`; panic test: `8c18755961713a4632ce5f99576ebed8d3687ecf`; declaration test: `5cbee897795651388e2f7158d324ddd117058fb3`.
- These commits are not test-verified yet. CI has been failing before runner steps, and no local Go test execution is claimed.
- Next: extend metadata conflict coverage to bounds/rank and UDT identity, then inspect transaction descriptor callback sampling and cross-wrapper descriptor equivalence.


## 2026-12-05 — Array rank alias validation and fallback identity panic safety

- Added `TestExternalSessionRejectsAliasedArrayRankMismatchBeforeTransaction`: one rank-1 Host array cannot be bound simultaneously to a rank-1 and rank-2 VBA ByRef array declaration. The shared metadata snapshot is checked against both declarations; rejection occurs before Begin and leaves Host value/version unchanged.
- Hardened the compatibility fallback in `snapshotHostArrayArgumentMetadata`: when no invocation-wide ByRef identity snapshot is supplied, it now calls the existing panic-safe `sampleHostArgumentIdentity` helper instead of invoking `ArgumentReferenceIdentity` directly.
- Commits: rank regression `be6475a6db1fb3ad6cf5f53935d2a0602bdc9473`; fallback safety `d7c456740b80049ea19a6d93b2077e926a9b79f8`.
- Tests are committed but not verified by a functioning runner. Latest Actions jobs continue to fail before executable steps; no local Go execution is claimed.
- Next: add focused coverage for UDT/Enum element declaration identity aliasing and inspect descriptor equivalence for distinct wrappers sharing a location.


## 2026-12-05 — Host transaction descriptor sampling regression

- Added `TestExternalSessionSamplesTransactionDescriptorOnceAndContainsPanic`, covering both successful invocation and a panicking adapter descriptor callback.
- Confirms descriptor callback is sampled exactly once. On panic, invocation returns an error before Begin/Read/Stage/Commit/Rollback/Close and Host value/version remain unchanged. On success, the transaction commits exactly once and the Host version advances once.
- Test commit: `78f745f15836f3d4fa3ab3b9bc0a835c51b0c31b`.
- Verification remains pending: GitHub Actions runner failures have no executable steps/logs; no local Go test run is claimed.
- Next: cover distinct wrapper descriptors for one logical location, including deterministic canonical opaque-handle selection, then continue Enum/UDT metadata identity tests.


## 2026-12-05 — Aliased descriptor opaque-handle canonicalization

- Added `TestExternalHostAdapterAliasedDescriptorsUseFirstArgumentOpaqueHandle` with both argument orders. Two distinct wrappers describe the same logical Host location but carry different opaque handles.
- Verifies Begin receives exactly one deduplicated location and uses the first ByRef argument's handle deterministically; subsequent alias reads/stages resolve through the canonical location. Host value changes 30 -> 35 and version advances once.
- Test commits: initial regression `b954ea94d7c01a0e6d2c27470af9d4e085a4107e`; coordinator capture correction `00f683cb3aa5a3aebc7c6ce072c7221467aa90a9`.
- Verification remains pending: no local Go test execution; recent Actions failures occur before executable runner steps.
- Next: extend declaration-identity tests for Enum/UDT array elements, then resume broader VBA runtime error-handling work.


## 2026-12-05 — UDT array element-default structural validation

- Tightened `validateHostArrayArgumentMetadata`: after UDT name and declaration identity checks, the Host-provided `ElementDefault` must also match the declared UDT field set and field Variant kinds. Field names remain case-insensitive. Nested UDT fields are checked recursively.
- Added `TestValidateHostArrayArgumentMetadataChecksUDTElementFieldStructure` covering valid defaults, missing fields, wrong field subtype, unexpected fields, and case-insensitive field names.
- Commits: implementation `2c11e1955ebbf17d8a262e16e7d4ee6bbe68a44f`; regression `43804de49779a272cfa40e0b4c1115134fc7821c`.
- Verification is pending; no local Go test run is claimed and recent GitHub Actions runs have failed before runner steps.
- Next: extend the same structural checks through nested UDT/array field defaults and then return to broader VBA error-handling and procedure semantics.


## 2026-12-05 — Nested UDT array field shape validation

- Extended the UDT shape comparator through array-valued fields by comparing their declared element defaults recursively. Nested UDT declaration identities and enum annotations on scalar fields are retained as part of the shape check.
- Added `TestEqualHostUDTDeclarationShapeRecursesThroughArrayFields`, covering a matching nested UDT array, a foreign nested declaration identity, and an incompatible nested element kind.
- Commits: recursive implementation `3778c275cb20a97d224e09e80dfc23dd641d70fa`; regression `5b7dc28bb9fe301ffd9188ebfc293fe750734661`.
- Test execution remains unverified; no local Go run is claimed. Continue with allocated-array/nested-array edge cases after obtaining a functioning CI runner.


## 2026-12-05 — Property accessor index metadata alignment

- Tightened semantic comparison of Property Get/Let/Set index parameters. Accessor families must now agree on case-insensitive parameter names, declared type/object/fixed-length metadata, ByRef/ByVal mode, Optional/ParamArray flags, array shape/rank, optional default presence/value, and explicit dimension bounds.
- Added table-driven regressions for parameter-name drift, scalar/array drift, rank mismatch, missing or differing optional defaults, and fixed-length String metadata mismatch.
- Preserved the existing equivalence between an omitted type and explicit Variant while comparing the additional declaration metadata.
- Commits: implementation `2855549f7fa31317f5065d804ada73e109021a56`, tests `4872971543a3fa51cd712b2b383126e0c219537f`, Variant-equivalence correction `63cd99c8a101f6c4a86aa64d5d137297bbcf6fe0`.
- Verification: source changes are committed; no local Go toolchain was available and CI execution must be checked for an allocated runner. Do not claim gofmt, compilation, tests, race checks, or vet passed.


## 2026-12-05 — Automation TypeLib property accessor family validation

- Added structural validation for Property Get/Put/PutRef descriptor families within each imported TypeLib type.
- Accessor families now reject inconsistent DISPIDs (including Put/PutRef-only families), mismatched visible index-parameter count/type/direction/ByRef/Optional/default/ParamArray contracts, and malformed Put/PutRef descriptors without a final value parameter.
- Property invocation kinds are rejected when attached to non-property members. Metadata-only LCID and retval slots are excluded from visible index argument comparison.
- Put and PutRef final value types intentionally remain distinct-capable; the existing conformance fixture uses Variant/Long/Object assignment descriptors, so validation does not collapse reference assignment into scalar assignment.
- Added regression cases for valid three-accessor families, DISPID mismatch, index count/type/direction/Optional mismatch, Put-vs-PutRef value-type distinction, missing setter value, invalid member kind, and Put/PutRef DISPID mismatch without a getter.
- Commits: implementation `2f9430601342400eeae2fd9341454e148df990d1`, initial regression `2ec590a4c3481b8c210b77cabaee1e7f468705e5`, malformed descriptor hardening `760a0ea54027158d55b3eabd9dc3e6dbd4dd6ce2`, regression `3b7d0f153c339487416b56e1c98968125f48bf3f`, all-accessor DISPID correction `9250d72a41b6a9344ff9b4dcda93cf9a0cc5b452`, regression `6a70f6959e504bb1c7b78f220a75cdcbe3699c54`.
- Verification: commits are on the default branch. Do not claim formatting, compilation, unit tests, race, or vet passed until a runner executes the workflow; prior Actions jobs have failed before exposing executable steps.

- Latest workflow observation after this batch: run `47501674994` for commit `7ab5619cf8bcd52b86bc71843aa3f54981aec3ce` ended in failure; the job exposed no steps or log URL, and the log endpoint returned BlobNotFound. This is not evidence of a source compilation/test failure, but it also provides no passing verification. The formatting follow-up is commit `d6a9f6a7280bd4cf1f2630b7e3a3acbb24ec4ce5`.


## 2026-12-05 — Chained Automation receiver assignment

- Extended `tryAssignRegisteredExternalExpression` to evaluate the full receiver expression rather than requiring a root identifier variable. Indexed external property assignment can now target a property reached through another Automation property, e.g. `application.Document.Item(3) = 99`.
- Receiver evaluation occurs once in this setter-dispatch path, preserving side-effect ordering and avoiding a second evaluation of chained getter expressions. Non-object receivers continue to fall through without claiming an external Automation assignment.
- Added an integration regression fixture with an `IChainedRoot.Document` getter returning an `IChainedDocument` host object, then verified chained indexed Property Get and Property Put dispatch, index/value argument order, and one receiver getter evaluation per operation.
- Commits: interpreter change `c43978833f4bc0741a22a25a9678f08dfaddb30b`; integration test `4e5178710d4e6bfe6f485100fc52772d0bd21a4a`.
- Verification remains pending until GitHub Actions provides usable job steps/logs; do not infer a pass from commit creation.


## 2026-12-05 — Chained Automation Property PutRef

- Added an integration regression for `Set application.Document.Item(3) = child`, where the receiver object is returned by an intermediate Automation Property Get.
- The test asserts the intermediate getter is invoked once, the terminal member dispatch uses `DispatchInvokePropertyPutRef` (not Property Put), the index is preserved as the first argument, and the assigned object identity is preserved by the host.
- Implementation reuses the chained receiver evaluation added in the preceding batch; no separate setter path or duplicate Office object model was introduced.
- Test commit: `25da4332bbee60c72d8f1b90de3401d48c84f9d5`.
- Verification: awaiting usable CI execution evidence; prior jobs have reported failure without steps/logs, so no test-pass claim is made.

- Extended the chained PutRef regression to verify `Set ... = Nothing` also dispatches through Property PutRef and preserves the `Nothing` Variant rather than attempting scalar conversion. Follow-up test commit: `c73f3acb6f13b531c5240c1b2fda57b7b925bbb1`.


## 2026-12-05 — Chained Automation property ByRef write-back

- Added an end-to-end regression for passing application.Document.Item(indexValue) to an external Automation method whose TypeLib parameter is ByRef [in,out].
- The fake host reads the caller reference, writes a new Long through DispatchReference.Write, and the test asserts that the indexed property is updated through its Property Put accessor.
- The test also checks the dispatch sequence: one intermediate Document Property Get, one target Item Property Get, one UpdateValue method call, and one Item Property Put; both index slots retain the original index.
- Test commit: e8adadb499722f232baaed5f026c1270a5cb95f1.
- Verification remains pending a CI runner that actually executes Go test steps; no test-pass claim is made.


## 2026-12-05 — Chained Automation property ByRef alias identity

- Added a stable reference-identity token to interpreter l-value cells and made external property proxies expose a shared identity when they refer to the same comparable host receiver, case-insensitive member name, and evaluated index-argument shape.
- Non-comparable host receiver values intentionally retain per-cell identity; the implementation does not risk merging unrelated host objects.
- Added an end-to-end test that passes the same chained indexed property twice to two ByRef parameters. The fake host verifies the two references expose the same identity, writes through the first, reads the updated value through the second, then writes again. The final indexed host property must reflect the second write.
- Commits: l-value identity field `77985723c608184db5485ed6a80691a6dcecfc1c`; property identity implementation `8118dc799304d20bf7fb5db3630ebf6d2686e020`; regression `91fc09b80e83bdaa55b4f5ce26e6b9f80777f7bc`.
- Verification remains pending an Actions runner with usable Go test logs; do not claim tests passed based only on workflow status.

- Follow-up hardening: alias keys now use normalized argument names, cloned argument values, and Missing state only; transient ByRef wrapper pointers are excluded so independently-created proxies do not accidentally lose alias identity. Fix commit: `9865abfde85c11c462e3358849d42674aa3e76db`.


## 2026-12-05 — Chained Automation mixed ByRef/ByVal arguments

- Added an end-to-end regression passing the same chained indexed property expression to a ByRef parameter and a ByVal parameter in one external Automation call.
- The fake host verifies the first slot carries a writable DispatchReference while the second carries only a value snapshot. It writes through ByRef and confirms the ByVal value remains unchanged during the same dispatch. The final Property Put updates the original indexed host property.
- The current argument binder already evaluates ByRef l-values and ByVal values through separate paths; this batch locks the behavior with an integration test rather than introducing a second argument-binding mechanism.
- Test commit: `58eb1cf939fc487120112042d9ecc8abc4cee82d`.
- Verification remains pending a GitHub Actions runner that exposes usable Go test steps/logs; no test-pass claim is made.

- Alias-identity hardening: the key now also includes the resolved TypeLib type name and the member's DISPID-presence/value pair. This prevents same-named members on distinct imported interfaces of one host object from being merged accidentally. Fix commit: `cebd314f47ef9f95c5ffd7ada716107618a20041`.

- Further alias-key hardening scopes identity to the resolved TypeLib type name and the member's DISPID presence/value, preventing same-named members on distinct interfaces from being merged. The key builder treats `ExternalArgument.Value` as the semantic layer's opaque `any`, cloning it only when it is a `runtime.Variant`. Added focused tests for equivalent descriptors, case-insensitive member names, different TypeLib types, and different DISPIDs. Commits: scope `cebd314f47ef9f95c5ffd7ada716107618a20041`; value-type correction `4ef53f72ca27b69c51af049d5d32f01f22fd352f`, `21f3773c9bea05f0bbcef3584d199b92d9ee3481`; regression `01bea3ab640e8790c2cc2009dd2e4121a57746d1`.


## 2026-12-05 — Automation property alias identity boundary matrix

- Added `TestExternalPropertyReferenceIdentitySeparatesDISPIDPresenceAndArgumentShape` to protect the final TypeLib-scoped property alias key.
- The regression distinguishes absent DISPID from explicitly-present DISPID zero, and verifies that case-insensitive equivalent names share identity while different index names, values, or Missing state do not.
- This complements the existing TypeLib type/DISPID-value and cloned-Variant coverage; it does not broaden identity to transient ByRef wrapper addresses.
- Test commit: `d8c80b78647b217b2de17420e63fb1f6088796c9`.
- Verification: latest push workflow for the preceding head (`71fbb597`) completed as failure before usable test evidence was available; this new test is committed but not claimed as executed or passing. Re-run on a functioning Go 1.23 runner.

Next implementation batch: exercise the same identity contract through the end-to-end chained indexed-property ByRef path, including absent-vs-present DISPID metadata and two independently-created proxies over one logical location. Then return to the outstanding Host array declaration identity matrix (UDT/Enum nested element identity and bounds/rank conflicts), while keeping Go test/race/vet status explicitly unverified until Actions executes real steps.


## 2026-12-05 — Automation property alias receiver and ordering matrix

- Added `TestExternalPropertyReferenceIdentitySeparatesReceiversAndArgumentOrder`.
- Confirms that two distinct comparable Host receiver objects never alias, that indexed argument order is identity-bearing, and that case-insensitive member/parameter spelling still resolves to the same logical property location.
- Together with the preceding metadata/shape matrix, this closes the unit-level identity-key dimensions before relying on alias coalescing in ByRef dispatch.
- Test commit: `a3a87b45f9d28e6cb880d50fbfdc8fa26753af99`.
- Verification: the latest Go 1.23 workflow still fails before exposing job steps (`steps=null`, no log URL); this is an infrastructure/runner observation, not a test assertion result. No pass is claimed.

Next: inspect and implement Host array declaration compatibility/identity at the registration boundary. Cover rank, per-dimension bounds, element type identity (including nested UDT/Enum references), and atomic rejection of conflicting redeclarations. Keep the Office kernel out of scope; these are VBA runtime declaration semantics.


## 2026-12-05 — Stable semantic type identity

- Added `ResolvedType.IdentityKey()` as a pointer-independent, case-insensitive identity for resolved VBA type metadata.
- Intrinsic/Variant/Object identities are canonicalized by type category and name. Declared Enum/UDT/class identities include declaration kind, project identity, module provenance, and normalized name. External type identities include TypeLib identity, library/module provenance, and normalized external type name.
- Added regressions for case-insensitive equivalence and separation across modules, projects, declaration kinds, and external libraries.
- Commits: implementation `a54eec65847df854b10cc7f31f78493e4a7a2eec`; tests `b3aaeeadadc3136c883242817ff987972d425b38`.
- Verification: CI runner allocation remains unavailable in the latest observed jobs; code is committed but not claimed as test-passing.

Next implementation batch: thread `ResolvedType.IdentityKey()` into array element declaration metadata and compare rank/bounds independently from element type identity. Validate nested UDT field type references recursively and reject incompatible redeclarations before mutating declaration state. Add atomicity tests for failed declaration registration.


## 2026-12-05 — Semantic array declaration contracts

- Added `ArrayTypeDescriptor` and inclusive `ArrayDimension` metadata in the semantic layer. This models declaration contracts without allocating runtime storage or evaluating AST expressions.
- Validation rejects missing element types, negative ranks, fixed arrays without a rank, mismatched bound counts, and inverted bounds.
- Compatibility compares stable element-type identity, known rank, and every fixed lower/upper bound. An unranked dynamic array may acquire a rank later; two conflicting known ranks remain incompatible.
- Added regression coverage for malformed descriptors, UDT project identity separation, intrinsic-name normalization, rank/bounds mismatches, and dynamic-rank completion.
- Commits: implementation `a14dc291fd77498f9d95f06d94a5f695379cc168`; tests `150adac85ca6e88b38b2cb87a08e027c4336313d`.
- Verification: CI has not yet provided test execution evidence for this batch; no pass is claimed.

Next: connect `ArrayTypeDescriptor` to declaration registration and ReDim preflight. Resolve element types through `ProjectScopes`, retain project/module identity, derive static bounds only from validated constant expressions, and keep runtime array storage separate from semantic declaration metadata. Add rollback tests for conflicting redeclarations and nested UDT array element types.


## 2026-12-05 — Fixed/dynamic array contract tightening

- Tightened descriptor validation so fixed arrays must provide one inclusive bound pair per dimension; malformed fixed declarations cannot enter compatibility checks as partially-described shapes.
- Fixed and dynamic array declarations are no longer considered interchangeable merely because their element type and rank match.
- Added regressions for fixed arrays missing bounds and fixed/dynamic declaration mismatch.
- Commits: implementation `d80c881779504d625ea78a9cc30ee3f3f7d6d063`; tests `0e7445b89cbcdf0bc2e21ae77721554c242b60c3`.
- CI remains unverified: the Go 1.23 job has returned no executable steps; a rerun was requested.

Next: integrate array descriptors into semantic declaration indexing. Fixed arrays should derive rank and inclusive bounds from validated constant expressions; dynamic declarations should retain dynamic storage semantics and defer shape to ReDim. Do not collapse fixed and dynamic array contracts.


## 2026-12-05 — AST array declaration resolution

- `ProjectScopes` now retains each module's validated `ModuleOptions`, including `Option Base`.
- Added `ResolveArrayTypeDescriptor(moduleName, declarator)` to resolve the element type through the existing project/type-reference resolver and derive rank, fixed/dynamic status, and inclusive bounds from the AST.
- Omitted lower bounds use the declaring module's `Option Base`; explicit integer literals, parentheses, and unary +/- are supported. Non-constant bounds and unknown element types fail closed rather than guessing.
- Added tests for Option Base 0/1 isolation, multi-dimensional bounds, Enum element types, dynamic arrays, and invalid/non-constant bounds.
- Commits: scope options `62e3699557e78987df491eafa31f85a1bc7e7730`; resolver `1de498aa517ee01e5053fc2ae58b6d69674b1666`; tests `582d7df1ee82c558294616112144253a440323ea`.
- CI status: not yet verified; no test pass is claimed.

Next: consume `ResolveArrayTypeDescriptor` in semantic declaration diagnostics and runtime registration preflight. Extend constant evaluation to named Const references and arithmetic expressions only through the existing safe constant-expression evaluator; do not execute arbitrary expressions during declaration analysis. Then validate `ReDim` rank and element identity before runtime mutation.


## 2026-12-05 — Module option index field correction

- Follow-up source inspection caught that the module-options map initializer and population had been added without the corresponding `ProjectScopes` struct field. Added the missing field before considering the change complete.
- Commit: `dd92049a302cb9cf30facb24c1fce995c93e1aa2`.
- CI for the prior commit returned no test steps; rerun requested. The corrected commit still requires CI execution evidence.


## 2026-12-05 — Array declarations enter project semantic validation

- `DiagnoseDeclarationTypes` now checks array declarators in module variables, UDT fields, procedure/event/external parameters, and nested local declarations through `ProjectScopes.ResolveArrayTypeDescriptor`.
- Invalid array declarations emit `SEM018`; `ValidateProjectSemantics` therefore rejects them before `NewEvaluationContextFromProject` proceeds to runtime registration.
- Loaded referenced-project element types are not falsely rejected by the local descriptor resolver; their type identity remains handled by reference-aware type diagnostics pending a unified imported-type projection.
- Added project-analysis tests proving non-constant bounds fail validation and dynamic arrays remain valid.
- Corrected malformed escaped import separators in `internal/semantic/types.go` and its tests, then re-read the imports.
- Commits: `fa93bad9aed7c6a0b5c2dbf7d2c574affaeb5ea5` (semantic diagnostics), `e3f2ab9b75341423fc2226f5c212fbf454a39170` (test import fix), `72b280adc472085d1eb0187d3e6dfff58f3d24da` (project validation tests), `f3d04b65f5eff7b383974d65642c69bf5d9dac13` (source import correction).
- CI status: not verified; latest workflow lookup has not yet returned a run for the final source commit. Do not infer test success.

Next: integrate the same descriptor into runtime registration metadata and `ReDim` preflight. Preserve semantic declaration contracts separately from allocated runtime storage; test rank/element identity checks and ensure failed `ReDim` leaves the prior array unchanged.


## 2026-12-05 — Runtime dynamic-array Rank locking

- Added arrayRank declaration metadata to interpreter variable cells. Module array declarations initialize it from the declared dimensions; fixed arrays therefore retain their declared Rank, while unallocated dynamic arrays begin with Rank 0 (unknown).
- executeReDim now checks a declared array's established Rank before allocating/resizing. The first successful ReDim establishes Rank for a dynamic array; later ReDim statements with a different number of dimensions are rejected before storage mutation.
- Rank metadata is committed only after every target in a multi-target ReDim has accepted its new value. A failure during staged allocation or backing-cell commit cannot leave a partially updated Rank contract.
- Added regression coverage for Rank locking, rejection without data/bounds mutation, and ensuring a failed first ReDim does not lock Rank.
- Commits: variable metadata 6e35465c7b05c382e852fee0d54ad165bb99b8d4; declaration initialization fc24dd20f09975eefd0d54cdeafac2452112d97d; ReDim guard f7dd6dec0e7e8a2bc43ff52a52535fbea859a566; atomic metadata commit 2824fb81cf282a3b36e9212ba45a0b11db845736; tests 9d74a94d4a849122d5f44d8e25789fbfb74e2638.
- CI Run #7422 failed before exposing any job steps or logs (steps=null, logs_url=null). This is not evidence of a Go test failure or success; tests remain unverified.

Next: carry semantic element identity and rank metadata through procedure parameter binding and host array argument leases; enforce rank consistency for declared array parameters without breaking untyped host array references. Then add ReDim Preserve shape checks and regression tests for rank/element identity failures.


## 2026-12-05 — Dynamic array Erase/ReDim lifecycle

- Reviewed existing Host array parameter preflight: it already checks declared Rank when the parameter supplies explicit dimensions and validates Enum/UDT declaration identities via Host array metadata. Avoided duplicating that contract.
- Confirmed ReDim rejects fixed arrays before reading or staging replacement storage.
- Updated Erase so a successfully erased declared dynamic array resets its runtime Rank lock to unknown (0), while fixed arrays retain their declared Rank. Metadata reset occurs only after every Erase target commits successfully.
- Added a regression test proving a dynamic array can be allocated as one dimension, erased, and then allocated with a different Rank.
- Commits: Erase lifecycle implementation bd45550b3970669442a473426e6d787fc6dfb236; regression test 8922d49bd57a1df5af41a9dab1c018ec28c6be04.
- CI lookup for the test commit currently returned no push workflow run; do not treat this as a passing test result.

Next: trace array parameter binding for local ByRef aliases and Host argument leases; make parameter-declared Rank and element declaration identity survive binding and ReDim without changing the semantics of unconstrained arr() parameters. Then verify ReDim Preserve non-final-dimension bounds and failure atomicity.


## 2026-12-05 — ReDim Preserve interpreter-level atomicity

- Reviewed local procedure ByRef binding: array parameters already require declared array arguments, validate allocated Rank when the parameter declares dimensions, and check object/Enum/UDT element declaration identity before binding the caller's variable cell by reference. Host array metadata preflight separately validates rank and Enum/UDT identity. No duplicate parameter contract was added in this pass.
- Reviewed runtime `Variant.ReDim`: Preserve already preflights allocation state, dimension count, every lower bound, and all non-final upper bounds before allocating; it then copies overlapping coordinates into a new value, leaving the source unchanged on failure.
- Added an interpreter integration regression proving `ReDim Preserve` rejects a non-final-dimension upper-bound change while preserving the original array bounds, element value, and locked Rank metadata.
- Commit: interpreter test `13112efabb4d902edc570695856d112648a07568`.
- CI Run #7429 completed with failure, but the job returned `steps=null` and `logs_url=null`; this does not identify a test failure and does not establish test success. Verification remains unresolved.

Next: investigate the failing CI runner/job without assuming a code failure; then strengthen local ByRef array parameter tests for unallocated dynamic arrays and declared Rank behavior. Continue auditing whether parameter contracts need a scoped Rank constraint distinct from the caller variable's own allocation Rank.


## 2026-12-05 — ByRef allocation of unallocated dynamic arrays

- Fixed the local ByRef array binding preflight: an unallocated dynamic array has no runtime bounds and therefore no rank to compare yet. It can now bind to a declared ByRef array parameter, allowing the callee to establish its allocation through `ReDim`.
- Once the caller array is allocated, the existing declared-parameter rank check remains active. The new interpreter integration test verifies lower/upper bounds and element write-back, then confirms a later rank-changing `ReDim` is rejected without mutating the allocated caller array.
- Source change: `internal/interpreter/context.go`; regression: `internal/interpreter/standard_procedure_byref_byval_test.go`.
- CI runner diagnosis: push workflow run #7431 failed, but GitHub returned a job with `steps=null` and no job log URL; direct log retrieval returned 404 (`BlobNotFound`). This is insufficient to classify the failure as a source/test failure and does not establish a passing test run.
- Verification remains pending a runner that exposes executable steps and logs.

Next: continue the array parameter contract matrix with unallocated arrays across nested ByRef forwarding and host argument leases; then cover typed element identity and array rank transitions through `Erase` and `ReDim` without duplicating existing checks.


## 2026-12-05 — Nested and aliased ByRef allocation coverage

- Extended the unallocated dynamic-array ByRef regression matrix with nested forwarding (Forward → AllocateInner) and two ByRef parameters that alias the same initially unallocated caller array.
- The tests assert that allocation bounds and element writes survive nested frames, that both parameter names observe the same allocated storage, and that procedure frames are restored after successful calls.
- These are regression additions only; no further runtime behavior was changed in this batch.
- CI remains unresolved: the latest Go 1.23 workflow (#7435) reports a failed job but returns neither step details nor logs. Do not interpret this as a passing or source-failing test run.

Next: inspect Host array argument leases for the same unallocated-array semantics and verify that Host preflight, binding, and commit preserve a single caller location across nested and aliased references.


## 2026-12-05 — Automation property accessor index-name compatibility

- Tightened Type Library property-family validation: corresponding source-visible index parameter names must match case-insensitively across Property Get, Put, and PutRef, in addition to type, direction, ByRef, Optional/default, and ParamArray metadata.
- This prevents a getter/setter family from passing validation when named-argument callers would see different index names depending on the accessor selected.
- Added regressions for a mismatched index name (rejected) and case-only name differences (accepted).
- Implementation: `6725e359381769e127b3c02d28fbc298a9d84875`.
- Tests: `46f3f3582524231b43a22e704c441f23f120f486`.
- CI remains unverified until a runner is allocated and executes Go test steps; no pass is claimed.

Next: extend the accessor-family matrix to validate Get return type against Property Put/PutRef value types where the Automation metadata provides enough type identity, while preserving legal scalar-vs-object Let/Set pairs.


## 2026-12-05 — Property Get / Let value-type compatibility

- Type Library validation now checks Property Get's declared return type against the final source-visible Property Let value parameter when both sides provide non-empty type metadata.
- The comparison is case-insensitive. Missing type metadata remains non-fatal rather than inventing a type. Property Set is intentionally not forced to match the getter's spelling/type string because reference assignment may be represented by a distinct COM interface descriptor; Put vs PutRef value types also remain independently modeled.
- Added regressions for mismatched Let/Get types, case-only differences, incomplete getter type metadata, and a distinct Property Set interface type.
- Implementation: `18a008090197b2fd5ce41edf07bea1e376a6a490`.
- Tests: `d91e5e89987e8718812281ca2c43bd584c7f45a0`.
- CI status must be checked separately; no local test execution is available in this workflow.


## 2026-12-05 — Project-graph Type Library lookup memoization

- Added a graph-scoped memoizing provider to `ResolveTypeLibrariesGraph`. Multiple projects that depend on the same transitive Type Library now share one provider lookup during a graph-resolution pass.
- Successful results are cached as structural snapshots and cloned for each project, preserving independent mutable project state. Provider errors and nil results are also memoized for the duration of the call; the cache is not persisted across calls.
- Added an integration regression with two projects, distinct direct libraries, and one shared transitive dependency. It asserts one provider call per identity, complete per-project closures, and independent snapshots.
- Added a failure-atomicity regression proving that a missing transitive dependency leaves every project's prior Type Library slice unchanged.
- Commits: implementation `d6673fc7756b0422f311efd4b8c90af53ed39aec`; test `35e650b147ed0d054dabdc6cf2255b50ba890622`; formatting `831161827a2ca4ac756f51dcdb16aa5748359730`; devlog `a3da67b19855874e1af959168282b4cf3c4fe935`.
- CI run #47508724760 for the current implementation/docs head completed as failure, but the Go 1.23 job exposes `steps=[]` and the log endpoint returned empty content. The workflow's formatting, `go test ./...`, and `go vet ./...` commands therefore have no execution evidence. No test-pass or source-failure claim is made.

Next: audit conflicting duplicate Type Library identities and cancellation behavior in graph resolution, then continue the host-neutral Type Library import pipeline. Preserve the boundary between the portable VBA runtime and any platform-specific COM/Office adapter.


## 2026-12-05 — Conflicting Type Library identity rejection

- Single-project resolution now rejects structurally different snapshots with the same normalized identity instead of silently keeping the first.
- Project-graph staging applies the same check across projects, and transitive dependency closure rejects conflicting duplicate roots/dependency snapshots. Identical snapshots remain deduplicated.
- Added tests for duplicate identities within one project and across two projects; both verify the original project state is preserved on failure.
- Commits: closure/graph `375e5e80e5887ce221703bd9744a7d3b3d16513b`; single-project handling `36e393bc336342b736d2afa5bf46c7b668aab2bc`; seen-index correction `2493a744103de38b63a6ea16fb7f074829c1a4eb`; tests `0684a7152d2a2f480ac1ae5db8bd4e21592f0f96`, `9156e0164bb87ee5b129608e0522b43a7da6ed67`; formatting `7436dab130f270e40aa36fa91bb5cf6983a35d41`.
- CI run `47508987383` failed without job steps or logs (`steps=null`, `logs_url=null`). No test pass or source failure is claimed.

Next: test cancellation and duplicate identities returned by transitive providers, then implement the host-neutral TYPEATTR/FUNCDESC/IMPLTYPEFLAGS import builder.


## 2026-12-05 — Host-neutral Type Library import builder

- Added `ImportLibrary(LibraryDescriptor)` to map host-supplied TYPEATTR/FUNCDESC/PARAMDESC/IMPLTYPEFLAGS projections into a validated, cloned Type Library snapshot. This package performs no COM, Windows registry, or Office calls.
- The normalized model now preserves full implemented-interface relationships and Default/Source/Restricted/DefaultVTable flags, including interface inheritance. CoClass-only flags are rejected on other type kinds; unknown IMPLTYPEFLAGS bits are rejected.
- Importer preserves member DISPIDs/invocation kinds, parameter direction/ByRef/optional/default/retval/LCID/ParamArray, explicit external type-library qualifiers, help strings, hidden/restricted metadata, and constants.
- Provider-aware validation resolves imported implemented-interface targets to Interface/Dispatch types. Clone isolation covers external identity pointers.
- Tests cover method/parameter/constant mapping, default/source flags, interface inheritance, wrong target kind, conflicting defaults, undeclared libraries, unknown flag bits, and clone isolation. Follow-up test commits: `c37e9c03`, `73650bdf`.
- Main commits: model `9b0e0410`; validation `c4d0140f`; resolver `8722b8c5`; importer `8a3bb246`; tests `24f2fe60`; inheritance `aae3cbe7`; regressions `7384133a`, `945e6605`; unknown flags `1f40894c`, `6d9b9a93`.
- Latest Actions run `47509448488` failed without step or log details (`steps=null`, `logs_url=null`). No test pass or source failure is claimed.

Next: model VARDESC variables/constants explicitly, add alias import fixtures, and expand FUNCDESC parameter/retval round-trip coverage. Keep actual COM acquisition in a separate Windows adapter.


## 2026-12-05 — VARDESC variable import

- Added a first-class `Variable` model and `VariableDescriptor` import path for module-level and type-level VARDESC entries, retaining VARKIND, raw VARFLAGS, value presence/value, help text, and explicit external type-library qualification.
- Added portable VARKIND and VARFLAGS constants, case-insensitive module/type variable lookup, structural validation (including duplicate names, invalid VARKIND, missing types and constant values), provider-aware external type resolution, and deep clone isolation.
- Kept legacy `Library.Constants []Member` / `LibraryDescriptor.Constants []FunctionDescriptor` for compatibility; new VARDESC constants use `Variables` with `VariableConstant`.
- Added tests for module/type variables, constant values, flags, lookup, invalid kinds, external type resolution, and clone isolation. Also added qualified alias import/clone coverage and fixed Type.Clone to copy BaseTypeLibrary.
- Main commits: model `933a9cdb`; cloning `20f8ccb2`, `8bda08e8`, `d6046e60`; importer `7aa58a98`, `0818f73a`; resolver `d099a14b`; tests `82588b61`, `7244a897`, `7c5b160f`; validation/lookups `30627908`, `2ab259df`, `870ede09`, `e82cbf5c`, `d96f39d9`.
- Actions run `47510065416` was queued for the latest code head at the time of inspection. Earlier runs still fail without step/log data; test and formatting execution remain unverified.

Next: expand VARDESC typed constant/enum semantics and metadata round-trip fixtures, then extend FUNCDESC edge-case coverage. Windows COM acquisition remains a separate adapter.


## 2026-12-05 — FUNCDESC calling metadata

- Extended `Member` and `FunctionDescriptor` with semantic CALLCONV, raw CALLCONV code/presence, raw FUNCFLAGS, cParamsOpt, and signed oVft/presence. FUNCFLAGS hidden/restricted bits feed convenience visibility fields while raw flags remain intact.
- cParamsOpt=-1 is retained; values below -1 or larger than parameter count are rejected. oVft uses signed int16. CALLCONV raw enum uses int32 to preserve adapter values, including unknown future codes.
- Added regression tests for raw/semantic calling convention, flags, optional count, vtable offset, visibility, clone preservation, and invalid optional counts.
- Corrected an intermediate TYPEATTR/FUNCFLAGS mix-up and restored the Member struct declaration during source review.
- Main commits: `1fbe820d`, `c1563cbc`, `87bcb061`, `856246d4`, `d11e0755`, `a69de5f0`, `49af2ad0`, `be8e889f`, `b9f84cfe`, `d8c2e260`, `63667ec2`, `4f955e93`, `7a738777`, `a99c5dfa`, `c5f8f3b8`, `4a978592`, `23599873`.
- Actions run `47510665229` failed without job steps/logs. The execution status of gofmt/tests/vet is unknown; no passing test claim is made.

Next: add remaining ELEMDESC/PARAMDESC flags/default encoding and robust Property Get/Let/Set grouping.


## 2026-12-05 — PARAMDESC flags and property accessor families

- Added raw PARAMFLAG bits and a presence bit to Parameter/ParameterDescriptor. Standard FIN/FOUT/FLCID/FRETVAL/FOPT/FHASDEFAULT/FHASCUSTDATA constants are exposed; importer maps them to direction, optional, default-presence, LCID, and retval convenience fields.
- Unknown PARAMFLAG bits are retained. Existing ByReference, default payload, and ParamArray remain separately represented because PARAMFLAG alone does not encode them.
- Added tests covering IN|OUT, optional/default metadata, LCID/retval/custom-data, unknown bits, and clone preservation.
- Strengthened property-family validation to reject duplicate Get/Let/Set descriptors of the same kind. Added tests for valid Get/Let grouping, mismatched DISPIDs, and duplicate Get.
- Commits: `3c11c4ea`, `3094fa5e`, `6f3c5eb1`, `e48c6560`, `e46ecff6`, `d3d9cad2`.
- Verification remains unconfirmed: recent Actions jobs have no step/log data; no local gofmt/test/vet run was available. Do not claim tests pass.

Next: tighten property accessor parameter/type identity parity and add fixture-based import round trips.


## 2026-12-05 — PARAMDESC flags and property accessor families

- Added raw PARAMFLAG bits and a presence bit to Parameter/ParameterDescriptor. Standard FIN/FOUT/FLCID/FRETVAL/FOPT/FHASDEFAULT/FHASCUSTDATA constants are exposed; importer maps them to direction, optional, default-presence, LCID, and retval convenience fields.
- Unknown PARAMFLAG bits are retained. ByReference, default payload, and ParamArray remain separate because PARAMFLAG does not fully encode them.
- Added tests for IN|OUT, optional/default, LCID/retval/custom-data, unknown raw bits, and clone preservation.
- Strengthened property-family validation to reject duplicate Get/Let/Set descriptors. Type parity now checks explicit external Type Library identities as well as local alias-resolved types; same short type names from different external libraries no longer compare equal.
- Added tests for valid Get/Let grouping, mismatched DISPIDs, duplicate Get, and mismatched external Property Get/Let value type identities.
- Commits: `3c11c4ea`, `3094fa5e`, `6f3c5eb1`, `e48c6560`, `e46ecff6`, `d3d9cad2`, `b931c3f6`, `fa7e7365`, `3a44c29b`.
- Verification remains unconfirmed: recent Actions jobs have no step/log data; local gofmt/tests/vet were not run. Do not claim tests pass.

Next: compare index-parameter external identities across accessor families and add fixture-based importer round trips.


## 2026-12-05 — Property index alias resolution handoff

Implemented provider-aware validation for index parameter types shared by Property Get/Let/Set accessors. Structural validation already rejects direct explicit-library mismatches; the new pass handles cross-library aliases by resolving each index type to its canonical TypeIdentity and comparing those identities.

Regression coverage:
- Same external interface reached through different local aliases is accepted.
- Different external interface identities are rejected.

Commits:
- `06ab1319f4ce5d794f4a0d189b8c7fa6ec585e86` — implementation.
- `2e2db58bd58c60d30f20834a7560e847dfe631bf` — tests.

Verification remains pending. Actions run #7584 is queued; previous runner-allocation failures mean source changes must not be described as test-passing until actual Go steps complete.

Next complete feature chain: build fixture-based Type Library import round trips covering TYPEATTR, FUNCDESC, ELEMDESC/PARAMDESC, VARDESC, constants, and clone isolation. Keep platform-specific COM acquisition outside the portable package.


## 2026-12-05 — Importer parameter and visibility edge cases

Added tests covering explicit ByRef/ParamArray/Optional/default semantics when raw PARAMFLAGS are absent, including a nil default whose presence is significant. Added a zero-valued but present PARAMFLAGS case to ensure presence is not inferred from nonzero bits. Added library version/LCID, type GUID and visibility, and member default/visibility import plus clone checks.

Test commit: `3c21cda47c85df717aaf66e7edec1cdad62758ae`.

CI is still unverified: workflow jobs fail before starting a runner (`runner_id=0`, no steps). Do not report tests as passing.

Next: introduce a stable fixture corpus and round-trip assertions across import, clone, and normalized model serialization. Then execute gofmt, `go test ./...`, and `go vet ./...` on a working runner.


## 2026-12-05 — Snapshot codec handoff

Implemented a versioned, portable JSON snapshot codec for normalized TypeLib models:
- `MarshalLibrary` validates, clones, and serializes without mutating caller-owned state.
- `UnmarshalLibrary` checks schema version, rejects trailing JSON and malformed/unknown tagged values, restores typed scalar payloads, validates the model, and returns an isolated clone.
- Typed scalar payloads currently supported: string, bool, all built-in signed/unsigned integer widths, float32/float64, and `time.Time`. Unsupported opaque payload types return an explicit error. This is deliberate; do not silently serialize arbitrary COM/VARIANT objects as lossy JSON.
- Tests cover complete representative metadata round-trip, exact Go scalar types, nil default presence, unsupported values, malformed payloads, unknown schema/tags, and trailing data.
- Commits: `6dad2d8` (codec), `1830e43` (decoder hardening), `fed4853` and `32c55aa` (tests).
- CI still fails before runner allocation (`runner_id=0`, no steps); tests are unverified.

Next:
1. Add a checked-in fixture corpus representing real Office TypeLib patterns (interfaces, dispinterfaces, coclasses, aliases, enums, records, modules, default/source interfaces, property accessor families).
2. Run every fixture through descriptor import → snapshot encode → snapshot decode → provider-aware validation and compare canonical model content.
3. Add explicit Automation VARIANT tags for values not covered by scalar JSON types (e.g. Empty/Null/Error/Currency/Decimal/SAFEARRAY) without adding platform dependencies.
4. Execute gofmt, focused tests, full tests, race, and vet on a functioning CI runner.


## 2026-12-05 — Automation VARIANT continuation

Added a portable Automation value model in `internal/typelib/automation_value.go`:
- VARIANT categories represented: Empty, Null, Missing, Bool, I1/I2/I4/I8, UI1/UI2/UI4/UI8, R4/R8, Currency, Decimal, Date, BSTR, Error, and Array.
- Currency/Decimal are represented as decimal text to avoid precision loss. Date is the OLE DATE floating-point value. Error retains the signed 32-bit error code.
- SAFEARRAY stores per-dimension lower bounds and lengths, and recursively typed flattened elements. This preserves non-zero and negative lower bounds without binding the core package to Windows SAFEARRAY APIs.
- Codec integration uses the existing tagged snapshot envelope. Validation rejects kind/payload mismatches, out-of-range integer values, non-exact R4 values, malformed array bounds/counts, and invalid nested elements.
- Commits: `a408fb5`, `b7203d5`, `8c14d4f`, `a7cf875`, `749e3ce`.
- CI remains unverified because GitHub Actions jobs have no allocated runner and no executed steps.

Next:
1. Define strict decimal syntax/range validation for Currency and Decimal (including scale constraints) rather than accepting arbitrary text.
2. Add explicit VT_BYREF/VT_VARIANT and nested array/variant interoperability semantics where they belong in the runtime boundary.
3. Build real-world Office-style TypeLib fixtures and test the full import/snapshot/provider-validation pipeline.
4. Run formatting, focused/full tests, race, and vet when a runner is available.


- Final hardening commit: `cae7a05` removes reliance on an integer-limit symbol for SAFEARRAY upper-bound validation. Latest GitHub Actions job still has `runner_id=0` and no steps, so compilation/tests remain unverified.


## 2026-12-05 — Currency/Decimal validation completed

The portable VARIANT model now validates Currency and Decimal values rather than accepting arbitrary non-empty text:
- Currency: plain decimal grammar, up to four fractional digits, scaled signed-64-bit bounds, including the asymmetric negative endpoint.
- Decimal: plain decimal grammar, scale up to 28, coefficient no greater than 2^96−1.
- Decimal strings remain strings in the portable model so their exact digits and scale survive serialization.
- Invalid exponent notation, leading plus/zero forms, malformed decimal points, excess scale, and out-of-range values are rejected.
- Commits: `62d75c8`, `ce4ba19`.
- CI has still not allocated a runner; do not infer test success from commit creation.

Next:
1. Add Automation VT_BYREF/VT_VARIANT wrapper semantics and explicit nested-variant representation.
2. Decide whether SAFEARRAY needs a separate element type descriptor for homogeneous arrays versus VARIANT arrays.
3. Add real Office-style TypeLib fixtures and full import → snapshot → provider validation tests.


## 2026-12-05 — VT_BYREF / nested VARIANT / SAFEARRAY metadata handoff

Current portable Automation model additions:
- AutomationValue.ByRef represents the VT_BYREF modifier separately from the base Kind. A by-reference value must carry a non-empty invocation-scoped ReferenceID plus a referent of the same base kind. The wrapper cannot also carry an inline scalar/array payload. This records identity for a future invocation argument binder; it is not yet a live mutable runtime cell implementation.
- VariantVariant represents VT_VARIANT nesting and requires an explicit Inner payload. Recursive validation is capped at 128 levels.
- AutomationValue.ElementKind records SAFEARRAY's element VARTYPE. Typed SAFEARRAYs enforce homogeneous element kinds; SAFEARRAY(VARIANT) allows mixed values. The element type is serialized with the snapshot.
- OLE DATE now rejects non-finite numbers and values outside the supported calendar interval (-657434 through 2958466).
- Tests cover byref scalar and array wrappers, nested variants, serialization round trip, typed/mixed arrays, wrong element kinds, and OLE DATE endpoints.
- Commits: fada66b, 8b29d94, 7ad455a, fcdc2ca, 62d31fa, 7d07710, f9fad76, 7c16e02.
- CI remains unverified because the latest job did not allocate a runner (runner_id=0); no steps ran.

Next:
1. Implement runtime reference-cell storage and argument copy-in/copy-out rules using ReferenceID; avoid claiming full ByRef semantics from the metadata wrapper alone.
2. Add VT_ARRAY | VT_VARIANT interoperability cases, including nested arrays and empty/null elements.
3. Build Office-style TypeLib fixtures and full import → snapshot → provider validation tests.
4. Run gofmt, focused/full tests, race, and vet on a functioning runner.


Clarification on ByRef layering: the interpreter/runtime already contains substantial ByRef argument binding, alias grouping, Host argument leases/transactions, and array-reference handling (for example internal/interpreter/argument_binding_plan.go, internal/runtime/host_argument_lease.go, and internal/runtime/array_reference.go). The new TypeLib AutomationValue.ReferenceID is a portable metadata/snapshot identity field; it does not replace or reimplement those runtime reference and transaction mechanisms. The next integration step should connect imported COM parameter metadata to the existing runtime argument-binding contracts rather than build a second reference-cell subsystem.


## 2026-12-05 — Parameter metadata and clone handoff

Current changes:
- Library.Validate now checks raw PARAMFLAGS against normalized parameter fields when HasParamFlags is true. The F_IN/F_OUT combination must agree with Direction; F_OPT, F_HASDEFAULT, F_RETVAL, and F_LCID must agree with Optional, HasDefault, IsRetval, and IsLCID. A default without Optional and Optional ParamArray are rejected.
- Import tests cover [in,out], Optional+default, [out,retval], LCID, and conflicting raw/normalized metadata.
- Library.Clone now deep-copies AutomationValue payloads in member values, variable values, and parameter defaults, including nested Variant pointers and SAFEARRAY storage. Other opaque payloads retain the provider-owned copy policy.
- Regression test proves clone mutation does not leak into the original TypeLib snapshot.
- Commits: cd5b856, d7e7300, 7528299, 8a23fc0, f930e10.
- Latest Actions jobs fail at runner allocation (runner_id=0, steps=0); no Go command has run, so do not mark tests passed.

Next:
1. Map imported Automation parameter metadata into the existing host procedure binding path without duplicating the runtime ByRef alias/lease/transaction model.
2. Add compatibility fixtures for common Office dispatch signatures, including LCID and retval projection.
3. Obtain a functioning runner and run gofmt, focused tests, full tests, race, and vet.


## 2026-12-05 — Dispatch metadata handoff

The existing external dispatch bridge already maps VBA argument slots to the host-neutral runtime.DispatchRequest. This increment extends that bridge rather than introducing a parallel path:
- DispatchRequest now carries ReturnTypeLibraryIdentity, raw FunctionFlags, calling convention name/code, and OptionalParameterCount.
- DispatchArgument now carries ParameterTypeLibraryIdentity, raw ParamFlags, and HasParamFlags.
- The interpreter maps qualified TypeLib identities through Identity.Key() and preserves raw metadata without importing typelib into the runtime package.
- Dispatch request construction independently validates raw PARAMFLAGS against normalized direction, Optional, HasDefault, Retval, and LCID fields. This protects adapters when bindings are assembled without first passing through Library.Validate.
- Tests cover cross-library return/parameter types, function metadata, raw flag preservation, and mismatch rejection.
- Commits: c3665e9, 1c98d03, 883a12c, 3bcb02f, 5577e81.
- Actions has not run any steps because the runner was not allocated (runner_id=0); do not treat this as a test result.

Next: build a reusable Office dispatch signature fixture set and verify actual adapter-side argument ordering, LCID insertion, retval projection, and property put/putref behavior.
