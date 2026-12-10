# Public Session versioned ReDim Preserve write-back

Date: 2026-12-10

## Regression added

Extended `host_array_argument_value_test.go` with a versioned public Host array reference and `TestExternalSessionByRefReDimPreserveWritesBackExpandedBoundsAndValues`.

The test enters through `Session.InvokePublicProcedureWithHostArguments`. The Host begins with a Long array bounded `-2 To 0`; VBA receives it ByRef, executes `ReDim Preserve values(-2 To 2)`, and writes a new value into the appended element.

The reference implements `VersionedHostArrayArgumentReference` plus the required stable array-storage identity. Its compare-and-write validates the new metadata against the new array value and atomically publishes both with a new version token.

Assertions cover:
- one atomic Host value/metadata snapshot and one compare-and-write;
- version advances from `v1` to `v2`;
- the new bounds are present in both the written value and Host metadata;
- original elements survive Preserve;
- newly introduced elements receive the declared Long default;
- the VBA-written appended element is published.

This specifically tests the versioned Host contract; a basic `HostArrayArgumentReference` exposes metadata for reading but does not itself define a metadata write operation.

## Commits

- `c0a9f36334a4b948f052a98c1d9ea70c98765423` — initial public Session Preserve regression.
- `c7e7f44b3e1d89d49f6796afef474f1e1484431f` — use versioned atomic array reference.
- `2706d212bfa5fe5d9cedf6782fe8674a22e2ff04` — assert versioned commit outcome.

## Validation

The regression is committed but has not been executed locally. CI runner allocation failures remain unresolved; no passing test result is claimed.
