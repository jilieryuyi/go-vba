# Indexed Property Let/Set parenthesized ByRef index error unwind

Date: 2026-12-06

## Change

Added `indexed_property_setter_parenthesized_byref_error_unwind_test.go` in commit `b260c0c7`.

The regression matrix covers both indexed setter kinds:

- `Property Let` with a ByRef index and a ByVal scalar value.
- `Property Set` with a ByRef index and a ByVal object value.

Each caller passes its index as a parenthesized actual. The accessor forwards the formal through three recursive helper activations; each activation mutates the ByRef formal and the deepest activation raises an explicit VBA error. The caller catches the error with `On Error Resume Next`.

The assertions require the original caller index to remain 50, the caller continuation to execute, Err metadata to remain visible, and procedure/error-handler state to unwind cleanly.

## Compatibility boundary

The test checks the language-level argument-temporary rule at the indexed Property Let/Set boundary. It does not claim that all setter argument coercions, optional/named index forms, or host Automation writeback paths are covered.

## Verification

No local Go test execution was available when the test was committed. The test must be treated as unverified until a Go 1.23 runner executes it and exposes actionable step results. A failed workflow with missing job steps is not evidence of a source-level test failure or success.

## Next

Add named-plus-positional index coverage and contrast parenthesized temporary semantics with an unparenthesized true ByRef alias for both setter kinds. Then execute the focused interpreter tests and full suite on an actionable runner.

## CI follow-up

The test commit triggered workflow run `47626188143` (run 10229). Both Go 1.23 jobs concluded `failure`, but the Jobs API returned `steps=null` and `logs_url=null`; the job-steps endpoint returned empty step lists. No compiler or test output is available. The regression remains unverified, and this workflow result cannot be classified as a source failure.
