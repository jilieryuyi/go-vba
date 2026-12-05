# End-to-end Implements argument dispatch — 2026-12-06

## Goal

Move beyond registration-only interface tests and exercise the complete call path through an interface-typed object variable.

## Regression

Added `TestInterfaceDispatchPreservesByRefOptionalAndParamArrayArguments`:

- The interface declares a required ByRef Long, an Optional ByVal Long with default 5, and a final Variant ParamArray.
- The implementing class uses different parameter names and implements the member privately.
- Both class modules are registered in one batch with the implementation listed before the interface.
- VBA code declares the variable as the interface type, assigns a new implementation instance, and calls the method with the Optional slot omitted and two ParamArray values supplied.
- The implementation updates the ByRef argument by adding its value, the Optional default, and both ParamArray elements.
- Expected caller-side value: 22 (10 + 5 + 3 + 4).

This single fixture is intended to cover interface dispatch, implementation parameter-name remapping, omitted Optional default evaluation, ParamArray packing/indexing, and ByRef writeback.

## Verification

- Commit: `d06a2e69f726a54ded3b4001460797464540b84f`.
- No local Go execution was available.
- The preceding Actions run for commit `78fa2064` was retried; at the time of inspection its jobs were queued. This new commit's Actions result must be checked separately.
- Treat the regression as unverified until a Go 1.23 runner executes it and provides logs.

## Next

Add interface invocation using named arguments whose names belong to the interface contract (not the implementation member), including a named ByRef target and named Optional argument. Verify that argument mapping is performed against the interface view before forwarding to the implementation.
