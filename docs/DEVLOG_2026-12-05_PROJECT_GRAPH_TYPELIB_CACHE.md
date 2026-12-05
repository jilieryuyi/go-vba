# 2026-12-05 — Project-graph Type Library lookup memoization

## Change

- Added a graph-scoped memoizing Type Library provider used by `ResolveTypeLibrariesGraph`.
- Successful provider results are stored as structural snapshots. Every subsequent consumer receives a fresh clone, so two projects can share one resolved dependency without sharing mutable pointers.
- Provider errors and nil results are memoized for the duration of the graph resolution. A shared missing dependency is therefore not requested repeatedly while each project's closure is validated.
- The cache is scoped to one graph-resolution call; it does not persist stale provider results across later calls.
- Added `TestProjectGraphMemoizesTransitiveTypeLibraryLookups`: two projects with distinct direct libraries and one shared transitive dependency must perform one provider lookup for each identity, receive independent dependency snapshots, and retain only their own direct-plus-transitive closure.
- Added `TestProjectGraphTransitiveDependencyFailureIsAtomic`: a missing transitive dependency leaves both projects' pre-existing Type Library slices untouched.

## Commits

- Implementation: `d6673fc7756b0422f311efd4b8c90af53ed39aec`
- Regression test: `35e650b147ed0d054dabdc6cf2255b50ba890622`
- Formatting follow-up: `831161827a2ca4ac756f51dcdb16aa5748359730`

## Verification

- GitHub Actions combined status currently has no reported status entries for the formatting head.
- The repository workflow is configured to run `gofmt -l .`, `go test ./...`, and `go vet ./...` on Go 1.23.
- Workflow run #47508724760 completed as failure, but the job returned `steps=[]` and the log endpoint returned empty content. There is no evidence the test commands executed. Do not report the new tests or full suite as passing, and do not classify the runner failure as a source failure.

## Next

Audit Type Library graph validation for conflicting duplicate identities and context cancellation; then continue the host-neutral Type Library import pipeline. Keep Windows COM acquisition in a separate adapter and keep the VBA runtime independent of the Office kernel.
