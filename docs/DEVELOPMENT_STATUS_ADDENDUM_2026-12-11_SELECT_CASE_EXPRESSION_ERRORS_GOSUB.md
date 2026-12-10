# Development status addendum — Select Case expression errors inside GoSub

Date: 2026-12-11

## Changes

Added two interpreter integration tests:

- `internal/interpreter/select_case_gosub_case_test_error_test.go`
- `internal/interpreter/select_case_gosub_case_range_error_test.go`

Both execute a Select Case statement from a GoSub target while the procedure has `On Error Resume Next` enabled.

### Case test expression failure

The first test makes a Case comparison expression divide by zero. It verifies that Resume Next skips the failed Select Case statement as a whole: neither the matching Case body nor Case Else executes. The GoSub target continues with its next statement, Return consumes the suspended frame, and the caller continues after GoSub.

### Case range upper-bound failure

The second test raises the same kind of error while evaluating the upper bound of a `Case ... To ...` range. It checks the same statement-level recovery and GoSub return invariants.

Both tests assert that procedure frames, GoSub frames, continuation slices, retry continuation, loop continuation, and handler state are clean after execution.

## Commits

- `42512061acec02efc43e917a30857aafbb84b811` — Case test expression error.
- `2f054c06f5ce61be3c24534279d25564d40126a8` — Case range-bound error.

## Validation

Committed but not locally executed. Recent GitHub Actions runs have failed with no job steps or log URLs, so they do not establish whether compilation or tests succeeded.

## Next

- Cover selector-expression failure inside a GoSub target.
- Compare Resume Next with a procedure-level `On Error GoTo` handler for the same Select Case failures.
- Once CI runner provisioning is healthy, run the full interpreter suite and resolve any failures before expanding coverage further.
