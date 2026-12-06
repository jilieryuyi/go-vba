# 2026-12-06 Project Reference cycle identity

## Problem

The project-reference graph reported cycle paths using project display names and aliases only. VBA project names are not globally unique: two separately loaded projects may have the same display name while having different GUID-backed identities. A consumer of the graph therefore could not reliably distinguish those nodes. Cycle de-duplication also used display names, which could collapse distinct identity paths that happened to share names and aliases.

## Change

- Added `ProjectReferenceCycle.Identities`, parallel to `Projects`; the sequence repeats the first identity at the end just as the display-name path does.
- Kept `Projects` for readable diagnostics and `Aliases` for the edge labels.
- Changed cycle de-duplication to use the identity path plus aliases, rather than display names.
- Added regression coverage for a transitive cycle containing two distinct projects both named `Shared`.

## Validation status

The changes are committed to `main`. No local Go toolchain is available through the GitHub connector, and recent Actions runs have repeatedly failed before runner allocation with no steps or logs. Do not treat the tests as executed or passing until a real Go 1.23 runner runs:

```sh
gofmt -w internal/semantic/project_reference_graph.go internal/semantic/project_reference_graph_test.go
go test ./internal/semantic -run 'TestBuildProjectReferenceGraph'
go test ./...
go test -race ./...
go vet ./...
```

## Commits

- `0f80671` add identity path to cycle records.
- `3c93716` cover duplicate display names.
- `1801c62` deduplicate cycles by identity path.
