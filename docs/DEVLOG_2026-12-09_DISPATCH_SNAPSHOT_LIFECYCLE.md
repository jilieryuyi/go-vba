# Dispatch snapshot lifecycle guard — 2026-12-09

## Additional bypass found

The previous context guard covered variable.currentValue, assignValue, and currentDispatchRevision. However, dispatch_reference.go had a fast path that invoked variable.readDispatchSnapshot directly. That callback can call the Host Adapter without passing through currentValue, so an old dispatch reference could still read a Host property after its EvaluationContext was closed.

## Runtime fix

- Added variable.currentDispatchSnapshot as the single guarded entry point for value/revision snapshots.
- The helper validates the owning EvaluationContext before invoking a Host snapshot callback.
- The fallback path uses currentValue and currentDispatchRevision, preserving their validation.
- environmentDispatchReference.ReadDispatchReferenceSnapshot now delegates to the guarded helper rather than invoking the callback directly.

## Regression test

TestExternalProxyRejectsDispatchSnapshotAfterContextClose verifies that:
- a live proxy can read its Host snapshot and revision;
- after Close, the same snapshot request returns ErrEvaluationContextClosed;
- the Host snapshot callback is not invoked again after Close.

## CI diagnosis

Workflow run 48192422330 was inspected through the GitHub Actions REST endpoints. Both jobs completed in approximately two seconds, with empty step arrays, runner_id=0, runner_name empty, and no uploaded diagnostics artifacts. The jobs therefore did not reach a runner or execute workflow steps. The run's failure is not evidence of a Go compilation/test failure; it is consistent with runner provisioning/dispatch failure. Re-run attempt 2 showed the same pattern. Job log downloads returned BlobNotFound.

## Commits

- 58eba85e48fface8e42ed7744480993a3684c966 — add guarded proxy dispatch snapshot method.
- 149519638df1f762c2a63edec3c2bbb68e1d1b47 — route dispatch reference reads through guarded method.
- db3db1fae6a9793eb93f316087a70c8d74e26be2 — add stale dispatch snapshot regression test.

## Verification

The workflow run above did not execute any steps. The new regression test is committed but remains unverified until a runner-backed workflow execution completes.

## Next

Audit direct proxy callback invocation sites and stale reference behavior during failed Close retries. Then add a focused workflow_dispatch retry after confirming runner availability.
