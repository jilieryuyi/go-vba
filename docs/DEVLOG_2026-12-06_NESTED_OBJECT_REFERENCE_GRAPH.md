# Development Log: Nested Object Reference Graph Cleanup

Date: 2026-12-06

## Scope

Extend Automation-reference lifecycle coverage from scalar object variables to nested value graphs containing arrays and UDT fields.

## Change

Added `TestEnvironmentReplacesNestedObjectReferenceGraphAndRetriesFailedRelease` in `internal/interpreter/object_reference_graph_cleanup_test.go`.

The test creates an owned object array, replaces it with a UDT containing another object array, and injects a one-time COM Release failure during replacement. It verifies:

- cloning traverses every object reference nested in the original array;
- replacement acquires the complete new UDT/array object graph before releasing the old value;
- one failed Release does not prevent other elements in the old graph from being released;
- the failed old graph remains pending and can be retried;
- the replacement UDT and its nested array remain readable after the old graph is cleaned;
- closing the Environment releases every replacement reference exactly once;
- repeated Environment.Close does not double-release nested references.

Expected accounting: four cloned object references and four successful releases, including the retry of the deliberately failed old reference.

## Validation

Committed regression test; execution has not been confirmed in this environment. Do not interpret the commit itself as a passing test.

Run:

```sh
gofmt -w internal/interpreter/object_reference_graph_cleanup_test.go
go test ./internal/interpreter -run 'TestEnvironmentReplacesNestedObjectReferenceGraphAndRetriesFailedRelease' -count=1
go test ./...
go test -race ./...
go vet ./...
```

## Next work

Continue with ReDim Preserve and Erase of arrays containing COM objects, including failure during element release. Then verify Property Get returns whose UDT/array payload contains object references. Keep Office object-model integration behind the future Host Adapter.
