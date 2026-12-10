# Development status addendum — Select Case nested control flow

Date: 2026-12-11

## Changes

Added `internal/interpreter/select_case_nested_control_flow_test.go` with two interpreter integration tests.

### Exit Do through Select Case and For

A selected Case body executes `Exit Do` while nested inside a For loop. The test checks that:

- Exit Do crosses the Select Case block and the inner For loop.
- The enclosing Do loop terminates without running its remaining body tail.
- The outer For loop remains active and completes its next iteration.
- The selected Case and loop side effects have the expected counts.

### If / Select Case nesting

The second test covers both directions of nesting:

- Select Case inside If, with If inside the selected Case body.
- If inside the Case Else body of another Select Case.

It verifies that only the selected branch bodies execute.

## Commit

- `dae45fbc6e042da761b94a936d47cb601f47467f` — Select Case nested control-flow regressions.

## Validation

The test is committed but not locally executed. The latest Go and Windows Actions jobs continue to fail before runner initialization with `steps=null` and `logs_url=null`. This is not evidence of a source-level test failure, but it also does not validate the new test. No passing result is claimed.

## Next

- Inspect and test Select Case execution inside GoSub/Return continuations.
- Add a Select Case body error-handler label case and verify Resume Next resumes after End Select.
- Restore a usable CI runner, then execute the full interpreter test package and race tests before claiming conformance.
