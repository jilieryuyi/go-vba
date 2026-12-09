# Development addendum — Class Instance Static concurrency coverage

Date: 2026-12-09

## Additional regression coverage

Extended `class_instance_static_cleanup_cascade_test.go` with:

- `TestClassInstanceProcedureStaticEnvironmentPublishesDistinctConcurrentScopes`: 48 concurrent first-touch calls for distinct procedure keys must publish 48 distinct Environments and 48 corresponding parent ownership edges.
- `TestClassInstanceProcedureStaticEnvironmentDoesNotPublishWhenFieldsAreClosed`: a closed fields Environment must return `ErrEnvironmentParentClosed`, return no scope, and leave the Static registry empty.

Together with the same-key 64-caller test, coverage now exercises concurrent same-key de-duplication, distinct-key publication, parent ownership accounting, and rejected creation.

## CI diagnosis

Workflow run `48251999731` (run 18609), for test commit `00cf3b6279050d6b80857002b806841f9bca22be`, reports both jobs as failed. The raw Jobs API shows:

- Both jobs started at `2026-12-09T07:26:20Z` and completed at `2026-12-09T07:26:22Z`.
- Both have an empty `steps` array and empty `runner_name`.
- The run has no uploaded artifacts.
- Downloading job logs returns `BlobNotFound`.

This is strong evidence that the jobs failed before any workflow step ran (likely runner/job provisioning), rather than evidence of a Go test failure. The exact infrastructure cause is still unknown. Therefore the code remains unverified by CI; do not interpret these runs as either a passing or failing Go test suite.

## Validation limitation

No local repository checkout was possible in this environment, so neither `gofmt`, `go test ./...`, nor `go test -race ./...` was executed locally.

## Next work

Continue with Class Instance Static lifecycle invariants and add race-focused validation once a runner is available. Keep Module Static reset operations serialized according to the documented EvaluationContext lifecycle contract; do not add a redundant mutex to a context that is explicitly single-owner/serialized without first changing that contract.
