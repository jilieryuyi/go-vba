# 2026-12-08 — Complete Err metadata reset assertions

## Change

Extended `TestOnErrorStatementsAutomaticallyClearErrProperties` in `internal/interpreter/err_object_test.go`.

The test now seeds all exposed error metadata fields:

- `Number`
- `Description`
- `Source`
- `HelpFile`
- `HelpContext`
- `Erl`

It verifies that each of the three On Error configuration statements clears those fields:

- `On Error GoTo Handler`
- `On Error Resume Next`
- `On Error GoTo 0`

This closes an assertion gap in the existing regression: HelpFile and HelpContext were not previously checked even though they are part of the public Err metadata surface.

## Verification

The change is committed but has not been executed. Run gofmt, the focused test, `go test ./...`, `go test -race ./...`, `go vet ./...`, and Windows/amd64 validation on a runner that publishes actionable logs. No test pass is claimed.

## Commit

- Test: `b380c482fbd055b3081f21675cd63e99b5ff1c3e`
