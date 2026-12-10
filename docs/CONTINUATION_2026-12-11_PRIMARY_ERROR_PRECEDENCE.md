# GoVBA continuation — 2026-12-11

## Preserve primary VBA failures across joined cleanup errors

Fixed error mapping when an operation failure is combined with later cleanup failures through `errors.Join`.

- `runtime.MapError` now recognizes the first branch of a joined error as the primary operation outcome, including when a generic `fmt.Errorf` wrapper surrounds the join.
- Mapping the primary branch happens before searching later branches for typed `HostError` metadata. This prevents a secondary Rollback/Close HostError from replacing the VBA error raised by the operation.
- Explicit outer `RuntimeError` and `HostError` wrappers remain authoritative; their own metadata is still applied by the existing mapping path.
- The resulting `RuntimeError.Cause` retains the complete original joined tree, so `errors.Is` and `errors.As` can still inspect both the primary cause and secondary cleanup diagnostics.

Regression coverage in `internal/interpreter/runtime_errors_test.go` verifies:
- primary VBA error 35 wins over a later cleanup HostError 440;
- the secondary HostError and its underlying cleanup cause remain discoverable;
- a generic wrapper around the join preserves the same priority;
- error 3 (`Return without GoSub`) is not displaced by cleanup metadata.

## Validation

The source and regression test were committed directly to `main`. No local Go test execution is available in this GitHub-only editing pass. The latest queried Actions state for the test commit had not yet produced a workflow run; no compilation or test pass is claimed. Run focused runtime error tests and the full suite on a functioning Go 1.23 runner before treating the change as validated.

## Next

Continue auditing error aggregation boundaries so that primary operation errors, rollback failures, object-release failures, and close failures retain deterministic precedence without discarding any diagnostic cause.
