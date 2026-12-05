# Cross-library external member registration identity

## Problem

External member registration was keyed by VBA-visible type name, member name, and InvokeKind. Two Type Libraries can legally expose the same interface name and member names, so the registry either rejected the second library or could not choose the correct signature safely.

## Implementation

- Registration keys now include the canonical declaring `TypeIdentity` (with a library-qualified fallback for legacy descriptors).
- Batch Type Library registration uses the same identity-qualified key, so its collision detection and commit path agree with incremental registration.
- Added the optional `ExternalTypeIdentityProvider` host capability. A host implementing `VBATypeIdentity() string` can select the exact canonical type identity.
- Name-only hosts remain compatible when a single declaration matches. If multiple distinct declarations match, lookup returns no binding rather than arbitrarily selecting one.
- Existing base-type traversal remains in place.

## Regression coverage

- Two libraries can register the same VBA-visible interface and member name.
- An identity-aware host resolves each library's exact member descriptor.
- A name-only host is rejected for ambiguous cross-library matches.

## Commits

- Registry identity selection: `eb4ea188`
- Legacy key normalization: `7f25eed5`
- Cross-library regression tests: `56f3a439`
- Batch registration key alignment: `69331a38`
- Name-only ambiguity test correction: `37c2e0f7`

## Verification

No local Go test/gofmt/vet run or completed CI result is available for this change. The CI workflow is configured for Linux and Windows; successful execution is not claimed.
