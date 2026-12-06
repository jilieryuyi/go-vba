# Concurrent overlapping Host transaction commits

## Regression coverage

Added `TestHostTransactionConcurrentOverlappingCommitsHaveSingleWinner` against the race-safe coordinator conformance fixture.

Two transactions begin from the same value/version of one Host location and stage different replacements. Their Commit calls are released concurrently from a shared start barrier.

The test requires:
- exactly one Commit succeeds;
- exactly one Commit returns an error matching `runtime.ErrHostArgumentTransactionConflict`;
- the final value is one complete winner, never a merged or overwritten intermediate result;
- the location version advances exactly once;
- both transaction handles are closed exactly once.

This complements the existing independent-lifecycle stress test and the lower-level atomic coordinator's disjoint, overlapping, and partially overlapping commit tests. It specifically exercises the typed conflict contract under actual concurrent Commit calls using a coordinator whose shared state is mutex-protected.

## Scope

Test-only change. It does not claim that every future Office adapter automatically provides this guarantee; the adapter must serialize validation and publication (or provide an equivalent native atomic commit primitive) over the relevant version domain.

## Verification

Not executed locally. GitHub Actions runs in this repository have continued to fail before job steps are exposed (`steps=null`); this is not evidence of a Go test failure or success. Required checks remain gofmt, `go test ./...`, `go test -race ./...`, `go vet ./...`, and Windows native Automation.

## Commit

- `f64e0949d62aa5ccf2db1c571396ba2bf9b48710`
