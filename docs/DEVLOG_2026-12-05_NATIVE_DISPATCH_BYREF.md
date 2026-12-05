# 2026-12-05 — Native IDispatch pointer ByRef

## Implemented

- Added Windows/amd64 `VT_DISPATCH | VT_BYREF` pointer-cell support.
- A non-null input is currently accepted only when represented by an owned `*NativeAutomationDispatchReference`. The ByRef cell acquires a separate IDispatch reference with AddRef; it never borrows the caller wrapper's owned reference directly.
- A null object reference is represented by a null IDispatch pointer and round-trips as VBA `Nothing`.
- After Invoke, a non-null returned pointer is adopted as a new `NativeAutomationDispatchReference`; ownership is transferred out of the temporary pointer cell and into the returned Automation object value.
- If publishing the adopted object into the caller's reference fails, the newly adopted reference is closed and the temporary cell is reset to Nothing to avoid leaking an uncommitted COM reference.
- Scope cleanup releases the still-owned pointer in the cell and then frees the pointer cell. Release failures leave the pointer cell intact for retry.
- Added AddRef/Release helper routines shared by native pointer-cell operations.
- Added direct tests for null round-trip, foreign-object rejection, and DISPPARAMS null-object writeback.

## Ownership and limitations

- This implementation distinguishes the caller's existing owned reference from the extra reference passed through `IDispatch**`. A conforming [in,out] callee is expected to release the incoming pointer when replacing it and return an owned pointer.
- The adapter can only marshal object values backed by `*NativeAutomationDispatchReference`; arbitrary host objects do not expose a native IDispatch pointer and are rejected.
- Non-null replacement ownership has not yet been exercised against a real in-process COM server. The current tests cover null and type guards; AddRef/Release behavior still requires a native COM fixture.
- COM apartment initialization, thread affinity, and cross-apartment marshaling remain caller responsibilities.
- SAFEARRAY pointer replacement and typed SAFEARRAY ByRef remain unimplemented.

## Commits

- `ec68de97` — native IDispatch ByRef pointer cell
- `92d7f450` — AddRef/Release helpers
- `a63ad1b4` — direct null and type-guard tests
- `2fa535c3` — preserve unsupported decimal guard
- `ecc9e4df` — cleanup uncommitted object results
- `2199cc78` — preserve pointer on Release failure
- `cba8ee5a` — DISPPARAMS null-object writeback test

## Validation

Windows-only tests were added but not executed locally. Recent GitHub Actions runs have failed before runner allocation (`runner_id=0`, no runner name, no steps); no test-pass claim is made.

## Next

1. Add a real in-process IDispatch fixture to validate non-null AddRef/Release and pointer replacement.
2. Implement `VT_ARRAY | VT_BYREF` with SAFEARRAY ownership transfer and VariantClear rules.
3. Revisit native ByRef writeback across multiple independent caller references and partial Invoke failures.


## Concurrency hardening

- Added `NativeAutomationDispatchReference.AddRefPointer`, which checks the closed state and performs AddRef while holding the same mutex used by Close.
- Updated ByRef marshalling to use this atomic acquire operation, closing the race where a pointer could be released between Pointer() and AddRef.
- Commits: `5ee24708` (atomic AddRef API), `71f168f8` (use it in ByRef marshalling).


## Identity and repeat-sync safeguards

- Added atomic `AddRefPointer` so AddRef cannot race with `Close` on the source wrapper.
- If COM leaves the original IDispatch pointer in the [in,out] cell, the adapter releases only the temporary AddRef and reuses the original wrapper. This preserves VBA object identity and avoids creating a second wrapper for the same unchanged reference.
- Dispatch ByRef synchronization is one-shot because successful decoding transfers pointer ownership out of the native cell. Repeated Sync calls no longer reinterpret the cleared cell as Nothing.
- Failed writeback cleanup does not close the caller's original wrapper when COM returned the same pointer.
- Commits: `5ee24708`, `71f168f8`, `1d9ef427`, `753bb820`.


## Final review corrections

- Fixed a missing local error declaration in the AddRef call path and ensured all cleanup paths pass the original wrapper as a preserved reference.
- When COM returns the unchanged original pointer, the adapter now releases the temporary AddRef before clearing the native pointer cell. If Release fails, the pointer remains in the cell for cleanup retry.
- Commits: `d2b978bc`, `dd29a927`, `44660102`.
