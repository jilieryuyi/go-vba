# 2026-12-04 — Named Property Get and ByRef references

## Runtime API

Added `runtime.NamedMemberReader`:

```go
ReadMemberWithNamedArguments(name string, arguments []NamedArgument) (Variant, []NamedArgument, error)
```

The result includes updated argument snapshots. An optional `ArgumentReference` on a supplied ByRef argument is bound directly to caller storage.

## Interpreter changes

- Added `classInstance.ReadMemberWithNamedArguments`, backed by the established named member invocation and argument preflight path.
- Extended internal `HostCallArgument` with an optional `runtime.ArgumentReference`.
- During named procedure binding, references are attached only to explicitly supplied ByRef parameters. ByVal, omitted Optional parameters, and ParamArray values remain value-based.
- Corrected reference-backed argument initialization so the current value returned by `Reference.Read()` is the source for subsequent normalization and declared-type checks, rather than a potentially stale input snapshot.

## Regression coverage

`TestHostPropertyGetSupportsNamedByRefIndexArguments` checks out-of-order named index arguments, the getter result, caller-storage writeback, and the returned updated argument snapshot. A compile-time assertion verifies that the class runtime implements `runtime.NamedMemberReader`.

The named read API explicitly resolves only a Property Get accessor, so it cannot accidentally invoke a same-named Sub or Function.

## Commits

- Named Property Get API: `df768a2a00c2a11f4df933d6173d3787a0fd6569`
- Runtime contract and reference-value correction: `0c000a1565330eef11ba369973f8536f20fcf1e5`, `e5056c327b1557a439846fc91e8632a8e85b7086`
- Regression test: `125dd46afd54c3f59e51c1c6d4323a22e3de1e3c`

## Validation

GitHub Actions run `47351393393` completed with failure, but its job returned no step details and the log download endpoint returned BlobNotFound. The Go test suite has not been independently executed in this environment; no passing result is claimed.
