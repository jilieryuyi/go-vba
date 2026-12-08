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

The test source has been committed but has not been compiled or executed locally. Actions run #16107 (run ID `48017270358`) failed both Go 1.23 jobs without exposing steps or logs (`steps: null`, `logs_url: null`). Retrying the failed jobs was accepted by GitHub but produced the same terminal status and no logs. Fetching the job logs returned BlobNotFound. This is not evidence of a source-level failure or a pass.

## Remaining work

- Run the focused accessor test and the full suite on a functioning Go runner.
- Confirm the relevant behavior against Microsoft VBA rather than treating interpreter regression expectations as reference compatibility evidence.


## Follow-up — intermediate handler coverage

The same regression file now includes `TestOptionalByRefNestedMutationUsesIntermediateErrorHandler`. An intermediate procedure installs its own handler, receives a nested mutation/error, records Err.Number=722, and uses Resume Next to continue after the failed call. Omitted default storage remains local; explicitly supplied caller storage is updated. This source has not been compiled or executed.
