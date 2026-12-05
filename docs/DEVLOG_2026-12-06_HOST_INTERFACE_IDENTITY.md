# Host interface view identity — 2026-12-06

## Coverage added

Added `internal/interpreter/external_interface_identity_test.go`.

The test host exposes two independent VBA interface contracts and a concrete host type identity. The tests verify:

- Querying one host object as `IAlpha`, then querying that view as `IBeta`, produces views that compare equal with VBA `Is`.
- The original concrete host object and the second interface view compare equal.
- The second view exposes its requested static interface name while forwarding the concrete host type identity.
- Manually nested external interface views continue to resolve to the original host object for identity comparison.

The test host deliberately does not implement `VBAObjectIdentity`: the external view itself is the transparent identity provider, and a provider that returns itself would correctly be detected as a cycle by the runtime identity resolver.

## Implementation review

Reviewed `QueryExternalInterface`, `externalInterfaceView.VBAObjectIdentity`, and `VBATypeIdentity`. The current implementation unwraps an existing external view before constructing a different interface projection, and forwards host identity metadata. No implementation change was needed for these scenarios; this commit adds focused regression coverage at the Host Adapter boundary.

## Verification

CI runner allocation remains unavailable in recent runs. The new tests have not been compiled or executed. No passing-test claim is made.
