# Development status addendum — shared proxy revisions across l-value paths

Date: 2026-12-09

## Scope expanded

The context-scoped revision mechanism is now attached to additional reconstructed proxy cells:

- Host member properties.
- Indexed Host members.
- Named indexed Host members.
- Default members and named default members.
- Registered external properties and external default members.
- Array element paths.
- UDT field paths, including nested paths whose parent storage identity is stable.

The registry only accepts comparable identity keys. Cells without a safe stable identity retain their private revision counter rather than being merged speculatively.

## Regression coverage

`TestReconstructedArrayElementCellsShareRevisionByIndex` constructs two independent proxy cells for the same array index and a third for a different index. It verifies that writes advance both aliases while leaving the other index unchanged.

The Host member reconstruction test continues to verify the same behavior for case-insensitive Host property names.

## Remaining boundaries

- A Host-side mutation performed outside this EvaluationContext cannot advance this context's counter unless the Host exposes an explicit revision/version contract. This remains an integration boundary.
- Identity keys for indexed/default members depend on the existing Host identity and argument-identity contracts. Unsupported or unstable argument identities intentionally do not coalesce.
- CI and race-detector verification are still required; no passing test result is asserted in this change.
