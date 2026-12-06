# Qualified external interface return projection

## Scope

Resolve an Automation member's declared object return type through its canonical Type Library identity. This closes the previous gap where a return type carrying `ReturnTypeLibrary` was retained in metadata but deliberately not projected into a typed VBA interface view.

## Changes

- When return metadata names a Type Library explicitly, resolve the interface from the identity-keyed external type definition index, constrained to that exact library.
- When return metadata is unqualified, prefer the declaring member's Type Library identity before using the legacy name index.
- For cross-library return projection, require the returned host object to implement `ExternalInterfaceTypeIdentityProvider` and report the exact canonical `TypeIdentity.Key()` for the declared interface.
- Reject mismatched or unverifiable cross-library interface identities rather than projecting a same-named interface from another library.
- Preserve existing `QueryExternalInterface` capability validation and identity-aware dispatch after projection.

## Regression coverage

- Register a root Type Library that references a second Type Library containing `IChild`.
- Invoke a root-library member whose declared return type is explicitly qualified to the child library.
- Verify that the returned object is projected and that `IChild.Ping` dispatch resolves through the exact child-library identity.
- Change the host-reported interface identity to a same-named but different-library identity and verify that assignment fails with `ErrInvalidInterfaceImplementation`.

## Commits

- Implementation: `c93fcc66`
- Regression test: `4fe1cf60`

## Verification

No local Go test, gofmt, or vet run is available in this session. The commit workflow lookup returned no run yet. Treat the implementation and regression as committed but not test-verified until a runner executes the focused test and full suite.
