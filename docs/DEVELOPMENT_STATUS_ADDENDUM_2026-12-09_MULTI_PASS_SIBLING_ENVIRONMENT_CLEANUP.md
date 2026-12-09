# Development addendum — multi-pass sibling Environment cleanup

Date: 2026-12-09

## Change

Extended `context_close_multiple_child_blocker_diagnostics_test.go` with a three-sibling regression. Alpha, Beta, and Gamma share one root Environment but have different cleanup retry budgets (two, one, and three failures respectively).

The test verifies:

- Every failed child is named in each aggregate `Close` error.
- A later successful child does not hide siblings that remain blocked.
- Each failed child remains open and registered while its cleanup is pending.
- The shared root is not released during either partial-progress pass.
- Completed child cleanup is not replayed while other children continue retrying.
- The root is released exactly once after all children complete.

## Validation

The regression was committed to `main`. It has not been executed locally in this session. Check the commit's Go 1.23 CI run and obtain actual job logs before claiming it passes. The repository's recent workflow failures have frequently exposed no executed steps or downloadable logs; a red status without runner diagnostics is not a source-level diagnosis.

## Next

1. Verify the focused Environment teardown tests and the full suite on Go 1.23.
2. Run `go test -race ./...` and `go vet ./...`.
3. If runner diagnostics remain unavailable, repair workflow observability before adding further speculative lifecycle behavior.
4. Continue the ownership audit at the next untested boundary: shared parent Environment dependencies across module and procedure-Static scopes, including mixed success/failure during repeated Context.Close.
