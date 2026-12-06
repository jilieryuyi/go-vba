# External Automation interface inheritance dispatch

## Problem

The external-member registry previously followed one `externalObjectBases` edge. A Type Library interface may implement multiple inherited interfaces, so a host typed as a derived interface could not resolve members declared by those base interfaces.

## Implementation

- Added `externalObjectInterfaces` to EvaluationContext and staged implemented-interface edges from Type Library metadata during atomic registration.
- External member lookup now traverses the direct interface, its legacy base edge, and implemented interfaces breadth-first. Direct declarations win; implemented-interface order is preserved; visited identities prevent cycles.
- When a host exposes per-interface TypeIdentity, inherited member resolution asks for the identity of the candidate's declaring interface instead of comparing every base declaration against only the derived interface identity.
- Projected external interface views forward per-interface identity queries to the underlying host.
- Registration currently accepts implemented-interface edges declared in the same Type Library snapshot. Explicit cross-library implemented-interface references are rejected with a diagnostic rather than being resolved by ambiguous type names.

## Regression coverage

A derived dispatch interface implements two base interfaces. A host reporting distinct identities for the derived and base interfaces successfully resolves one member from each base interface.

## Commits

- Context inheritance graph: `acfb3b88`
- Registry graph staging and breadth-first lookup: `c221c328`
- Projected view identity forwarding: `1349cb01`
- Declaring-interface identity matching: `eca695b5`
- Multi-interface inheritance regression: `8a41421a`

## Verification

No local Go test/gofmt/vet run or completed CI result is available for this change. Successful execution is not claimed.
