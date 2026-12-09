# Session handoff — nil lifecycle panic

Date: 2026-12-09

## Commits

- Runtime: `1c01bb89660bc92d2f19b5ebb0b01eaed6ab75af`
- Tests: `7b4422bbded56c0b027b4c39186baf0ecab193b5`

## Implementation

The Class_Initialize and Class_Terminate panic boundaries now use a completion flag instead of testing whether recover() returned a non-nil value. This is important for legacy `GODEBUG=panicnil=1` behavior. A callback that returns normally marks completion; every abnormal exit is converted to classLifecyclePanicError, even if the recovered panic payload is nil.

The existing classLifecyclePanicError still preserves error-valued panic causes via Unwrap. No change was made to one-shot Class_Terminate or retryable resource cleanup.

New coverage in `internal/interpreter/class_lifecycle_panic_cause_test.go`:
- nil panic for Class_Initialize
- nil panic for Class_Terminate
- normal-return controls for both boundaries

## Validation

Not run in this session. Run:
```sh
gofmt -w internal/interpreter/class_runtime.go internal/interpreter/class_lifecycle_panic_cause_test.go
go test ./internal/interpreter -run 'TestClass(LifecycleBoundaries|InitializePanic|TerminatePanic)' -count=25
GODEBUG=panicnil=1 go test ./internal/interpreter -run 'TestClassLifecycleBoundariesContainNilPanic' -count=10
go test -race ./internal/interpreter
go test ./...
go test -race ./...
go vet ./...
```

## Next

Continue lifecycle audit with focus on Host callbacks invoked during class construction rollback and explicit ReleaseObject. Keep panic containment separate from cleanup retry ownership; ensure panic(nil) cannot bypass any boundary that uses completion flags.
