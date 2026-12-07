# 2026-12-07 — GoSub/Return within nested For Each

## Changes

Extended `internal/interpreter/foreach_nested_control_test.go` with
`TestGoSubReturnInsideNestedForEachPreservesBothEnumerators`.

The regression executes a procedure containing two nested `For Each` loops.
Each inner iteration performs `GoSub Worker`, updates values from both active
loop variables in the label target, executes `Return`, and then continues at
the statement after GoSub.

Assertions cover four worker visits, the aggregate value (66), four returns
to the inner loop body, procedure completion, and cleanup of procedure and
GoSub frames.

Also corrected the aggregate expectation in
`TestNestedForEachExitForTargetsInnermostLoop` to 129: the values are
(10+1)+(10+2)+(20+1)+(20+2)+(30+1)+(30+2).

## Commits

- `616e88872b243e6ca7f91bfee08356af8554acba` — correct nested-loop aggregate
- `0be633f8da4649b6e4f18da3126600b1c6c62dab` — add GoSub/Return regression

## Verification

No local Go test execution was available in this session. The new tests are
committed but unverified until GitHub Actions actually allocates runners and
executes the test steps. Runner-allocation failures are not test results.

