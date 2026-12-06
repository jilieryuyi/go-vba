# ByRef unwind review and three-layer array alias coverage

Date: 2026-12-06

## Unwind review

Reviewed `Environment.Close`, procedure activation deferred cleanup, and
`EvaluationContext.Close` retry ordering.

- An activation releases only cells whose `ownerEnvironment` is that frame;
  ByRef aliases remain borrowed.
- A failed activation cleanup is retained in `pendingFrameCleanup`. Context
  teardown retries retained frames before context-level l-value snapshots and
  before closing parent/module environments.
- `Environment.Close` keeps failed owned-reference releases and failed
  l-value snapshot releases attached to their original owner, allowing another
  Close attempt without discarding the retry handle.
- The existing panic regression
  `TestProcedureFrameCleanupFailureDuringPanicIsRetriedByContextClose`
  verifies that the original panic propagates, activation cleanup is retained,
  and Context.Close retries it.

No runtime ownership change was justified by this review. In particular, a
ByRef alias must not be converted into a callee-owned reference merely to make
unwind cleanup appear local.

## Changes

Extended `TestDuplicateArrayElementByRefAliasesSurviveNestedForwarding` with
an additional outer procedure layer. The same array element is now passed
through outer forwarding, inner forwarding, and the mutator as two ByRef
parameters. The test continues to assert that writes through either alias are
visible through the other and persist in the caller's array.

The UDT multidimensional nested-field duplicate-alias regression already
covers three procedure layers (outer forwarder, inner forwarder, mutator), so
this increment avoids duplicating that test with a cosmetic variant.

## Verification

Not execution-verified. GitHub Actions jobs are failing before runner
allocation (`runner_id: 0`, `steps: 0`). No Go test, race, vet, or Windows
Automation success is claimed.

Run when infrastructure is available:
- `gofmt -w internal/interpreter/array_element_duplicate_byref_alias_test.go`
- `go test ./internal/interpreter -run 'DuplicateArrayElementByRefAliasesSurviveNestedForwarding|DuplicateNestedUDTMultidimensionalArrayFieldByRefAliasesSurviveForwarding|ProcedureFrameCleanupFailureDuringPanicIsRetriedByContextClose' -count=1`
- `go test ./...`
- `go test -race -count=1 ./...`
- `go vet ./...`
- Windows native Automation workflow

## Next

Add an unwind-focused test where a nested procedure mutates a caller-owned
array/UDT l-value and then panics, verifying both the committed ByRef write and
the absence of activation-owned cleanup of the caller's proxy. Also inspect
the behavior when the cleanup retry itself fails more than once.
