# Public Host parameterized Property Get bridge

Date: 2026-12-08

## Change

The interpreter Host contract already supports `ReadMemberWithNamedArguments` for indexed or parameterized Property Get calls. The public `HostObject` API exposed only `ReadMember`, so the public adapter could not faithfully bridge that part of the interpreter contract.

Added an optional extension:

`HostMemberReaderWithNamedArguments.ReadMemberWithNamedArguments(name, []CallArgument)`

It is deliberately separate from the required `HostObject` interface so existing HostObject implementations remain source-compatible. The adapter translates interpreter `runtime.NamedArgument` slots to public `CallArgument` values, forwards returned updates, and carries corresponding reference slots through the boundary. Existing zero-argument reads fall back to `ReadMember`. Argument-bearing reads fail explicitly with `ErrHostMemberNamedArgumentsUnsupported` when the capability is absent; the adapter does not silently discard getter arguments.

## Tests

- Named indexed getter (`Item(Index:=2)`) reaches the optional capability and returns the expected value.
- Existing zero-argument `ReadMember` implementations remain usable.
- Legacy implementations that do not expose the optional capability reject non-empty getter arguments with the typed sentinel.

## Commits

`1d289691`, `5caa1f25`, `43f455b4`, `c192901c`, `f32aa23b`.

## Validation

Not executed in this workflow. The repository's recent GitHub Actions jobs failed before runner allocation, with no steps or logs. Formatting, compilation, focused tests, full tests, race detector, vet, and Windows Automation remain pending.

## Next

Use this optional getter contract in a concrete Office Host adapter backed by the user's existing Go Office kernel, then exercise real VBA source that reads indexed properties, writes properties, and invokes methods. Keep Office document semantics outside the GoVBA language runtime.
