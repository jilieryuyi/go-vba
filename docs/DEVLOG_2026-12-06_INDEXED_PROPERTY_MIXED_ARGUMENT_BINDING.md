# Mixed positional and named indexed Property Let/Set arguments

Date: 2026-12-06

## Change

Added `indexed_property_mixed_named_positional_byref_test.go` in commit `62310e2a`.

The tests exercise mixed binding at the indexed setter call site, with the first index supplied positionally and the second index supplied by name:

- Property Let: `item.Item(rowIndex, column:=3) = 7`
- Property Set: `Set item.Item(rowIndex, column:=4) = sourceObject`

Both accessors mutate the first index parameter declared ByRef. Assertions verify that the caller's original row variable receives the writeback. Property Let also verifies the scalar stored result; Property Set verifies both the stored index and object identity.

## Scope

This covers mixed positional-then-named binding for indexed setters and ByRef index writeback. It does not yet cover named-first order, omitted optional index slots between supplied parameters, duplicate aliases supplied through differently named slots, or error unwind during this exact mixed binding shape.

## Verification

No local Go test execution was available. Treat the new tests as unverified until a Go 1.23 runner executes them and exposes actionable step output. Workflow failures with empty job-step lists do not establish source failure or success.

## Next

Add named-first mixed binding with reordered parameter positions, optional index omission/placeholder cases, and duplicate ByRef aliases mapped through named and positional slots. Then execute focused and full interpreter tests.

## CI follow-up

The test commit triggered workflow run `47626401331` (run 10234). Both Go 1.23 jobs concluded `failure`, but the Jobs API returned `steps=null` and `logs_url=null`. There is no actionable compiler or test output; the new tests remain unverified.

## Duplicate ByRef alias coverage

A follow-up test batch was added in commit `eb275f5f` (newline-escaping normalization in `193dde8f`):

- `TestIndexedPropertyLetMixedArgumentsPreserveDuplicateByRefAlias`
- `TestIndexedPropertySetMixedArgumentsPreserveDuplicateByRefAlias`

Both calls bind the same caller variable to two distinct ByRef index formals, one positional and one named. The accessor mutates the first formal and then the second. Correct aliasing means the second mutation observes the first mutation and both formals continue to address the same caller storage. The Let case also checks the computed scalar value; the Set case checks stored index and object identity.

This is a stronger alias invariant than merely checking independent ByRef writeback. It does not imply that all VBA aliasing edge cases or COM marshaling rules are complete.

## Parenthesized temporary versus true ByRef alias

Commit `f8e1503e` adds:

- `TestIndexedPropertyLetParenthesizedAndTrueByRefSlotsRemainDistinct`
- `TestIndexedPropertySetParenthesizedAndTrueByRefSlotsRemainDistinct`

The same caller variable is passed twice, but the first actual argument is parenthesized and the second is a true ByRef actual. The first formal must receive an isolated temporary; the second must retain the caller alias. The accessor mutates both in sequence. Expected caller storage is 15 (not 16), while the stored Let result is 22 and the Set index is 21. Object identity remains checked for Property Set.

This distinguishes alias identity from equal initial values: both formals begin at 5, but they must not share storage when one actual is parenthesized.

## Latest CI status

The parenthesized-temporary test commit `f8e1503e` triggered run `47626672657` (run 10244). Both Go 1.23 jobs concluded failure, but the Jobs API again returned `steps=null` and `logs_url=null`. No compiler/test output is available. All regression tests in this batch remain unverified.

## Named-first reordered argument coverage

Commit `c0ac53e6` adds two indexed setter tests:

- `TestIndexedPropertyLetNamedFirstReorderedArgumentsPreserveByRefAlias`
- `TestIndexedPropertySetNamedFirstReorderedArgumentsPreserveByRefAlias`

The call supplies every index argument by name, with declaration order intentionally reversed:

- `item.Item(column:=3, row:=rowIndex) = 7`
- `Set item.Item(column:=4, row:=rowIndex) = sourceObject`

This is distinct from positional-after-named syntax (which the shared planner intentionally rejects). The tests verify parameter-name mapping, ByRef writeback to `rowIndex`, and scalar/object assignment results. They do not alter the planner implementation; they exercise its existing named-slot mapping through indexed Property Let/Set.

## CI status for named-first batch

The named-first test commit `c0ac53e6` triggered workflow run `47626856692` (run 10248). The workflow concluded failure. The Jobs API returned no step list or per-job log URL, and the run-log endpoint returned no content through the available GitHub integration. Consequently, this result does not identify a source compilation or test failure; the new tests remain unverified.

## Omitted trailing Optional index slots

Commits `6ba6b1c6` and `2b960c72` add coverage for an Optional index that follows a required index and precedes the implicit final Property value parameter:

- `TestIndexedPropertyLetOmittedTrailingOptionalIndexKeepsValueSlot`
- `TestIndexedPropertySetOmittedTrailingOptionalIndexKeepsObjectValueSlot`

The calls omit the optional second index while still supplying the final Let/Set value:
`item.Item(2) = 5` and `Set item.Child(3) = sourceObject`.

The assertions verify that the supplied value does not shift into the omitted index slot, the declaration default is applied, and Property Set preserves object identity. These tests add coverage only; no runtime binding implementation was changed.

## CI status for Optional index batch

The Optional-index test commit `6ba6b1c6` triggered workflow run `47627109769` (run 10253). Both Go 1.23 jobs concluded failure, but the Jobs API again returned `steps: null` and no per-job log URLs. The available integration therefore provides no actionable compiler or test output. The new cases remain unverified; no pass/fail conclusion about the source changes can be drawn from this metadata alone.

## Invalid named-index preflight must suppress all argument side effects

Commit `84777606` adds two integration regressions in `internal/interpreter/property_setter_binding_atomicity_test.go`:

- `TestPropertyLetUnknownNamedIndexDoesNotEvaluateAnyIndexExpression`
- `TestPropertySetUnknownNamedIndexDoesNotEvaluateIndexOrValueExpressions`

Both calls put a side-effecting function in the first positional index and then provide an unknown named index. Property Set additionally uses a side-effecting object-valued final assignment expression. The expected result is `ErrNamedArgumentNotFound` with the shared side-effect counter unchanged at zero. This verifies that structural argument planning rejects the call before evaluating any index or final value expression.

## CI status for invalid named-index preflight batch

The test commit `84777606` triggered workflow run `47627341662` (run 10259). Both Go 1.23 jobs concluded failure, but the Jobs API returned `steps: null` and no per-job log URLs. There is no actionable compiler or test output, so this batch remains unverified and the workflow conclusion alone is not evidence of a source-level failure.

## Duplicate names and positional-after-named setter calls

Commit `f1621722` adds `TestIndexedPropertySetterInvalidArgumentOrderingDoesNotEvaluateExpressions`. It exercises four invalid indexed setter shapes: duplicate named indices and positional-after-named indices for both Property Let and Property Set. Every supplied index expression increments a shared counter; Property Set's final object expression increments it too. The test expects the shared planner's wrong-number-of-arguments error and verifies that the counter remains zero for every case.

## CI status for indexed setter ordering batch

Test commit `f1621722` triggered workflow run `47627500176` (run 10264). Both Go 1.23 jobs concluded failure, but the Jobs API again returned `steps: null` and no per-job log URLs. The failure is therefore not diagnosable from available CI metadata; the new tests remain unverified.

## Property Let ByRef writes across a runtime error

Commit `73494061` adds `TestPropertyLetByRefChangesRemainVisibleWhenSetterReturnsError`. The indexed Property Let body mutates both a ByRef index and its ByRef value, then raises an unresolved-name runtime error. The test asserts both completed writes remain visible to the caller and that the procedure frame is restored. This complements the existing Property Set error-semantics test and distinguishes binding-time rejection (setter body never starts) from an error after callee execution has begun (completed ByRef writes are not rolled back).

## CI status for Property Let ByRef error-semantics batch

Test commit `73494061` triggered workflow run `47627663003` (run 10269). Both Go 1.23 jobs concluded failure; the Jobs API again exposed neither step details nor per-job log URLs (`steps: null`, `logs_url: null`). The test remains unverified because the available metadata does not identify a source-level failure.

## Indexed setter caller error-handler propagation

Commit `6f9863ff` adds `property_setter_error_handler_test.go` with matching Property Let and Property Set cases. Each setter mutates true ByRef caller storage and raises a distinct error via `Err.Raise`; the caller has `On Error Resume Next`, continues to the next statement, and then verifies the original error number/source/description, retained ByRef writes, and restored procedure frame. This specifically tests setter dispatch rather than relying only on ordinary Sub/Function error-handler coverage.

## CI status for indexed setter error-handler batch

Commit `6f9863ff` triggered workflow run `47627823487` (run 10274). Both Go 1.23 jobs concluded failure. The Jobs API returned `steps: null` and `logs_url: null`; direct job-log retrieval also returned GitHub `BlobNotFound` (404). There is therefore no usable diagnostic output, and the new tests remain unverified rather than being classified as code failures or passing tests.
