# Projected interface TypeIdentity for external dispatch

## Problem

An external interface view already exposed the interface name while preserving the underlying host object's VBA object identity. Its TypeIdentity, however, was always forwarded from the concrete host object. For a host object implementing multiple interfaces, that conflated the coclass/concrete identity with the currently projected interface's declaring identity.

## Change

- Added the optional `ExternalInterfaceTypeIdentityProvider` host capability:
  `VBAInterfaceTypeIdentity(interfaceName string) string`.
- `externalInterfaceView.VBATypeIdentity()` now asks the host for the projected interface's canonical identity first.
- If the host does not implement the new capability, the previous `VBATypeIdentity()` forwarding behavior remains as a compatibility fallback.
- Object identity forwarding remains unchanged: interface views of the same host object continue to compare equal with VBA's `Is` semantics.

## Regression coverage

A host implementing both IAlpha and IBeta reports different TypeIdentity keys for those interfaces. The regression registers same-named members on both interfaces, queries IAlpha, and verifies registry lookup selects IAlpha's member binding from the projected interface identity.

## Commits

- Interface-specific identity capability and forwarding: `b3f161b8`
- Projected interface dispatch lookup regression: `ddc8a547`

## Verification

No local Go test/gofmt/vet result is available for this change. CI status must be checked separately; successful execution is not claimed.
