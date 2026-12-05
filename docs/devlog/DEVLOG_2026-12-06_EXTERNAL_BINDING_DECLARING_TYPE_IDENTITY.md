# External member binding retains declaring type identity

## Change

Extended `semantic.BoundExternalMember` with the canonical `typelib.TypeIdentity` of the interface or dispatch type that declares the member.

The descriptor already retained the Type Library identity, type name, DISPID, invocation kind, and copied member signature. The type name alone was not a globally unique binding key: identical interface names can exist in different libraries, and distinct declarations in one library can also share a name when metadata is malformed or provider-specific. The new field preserves the declaring type GUID when available and the library-qualified fallback identity otherwise.

## Regression coverage

Extended `TestBindExternalMemberCapturesDispatchSignature` to assert that:
- the descriptor's declaring type identity equals the source type's canonical identity;
- the declaring type's library identity matches the descriptor's library identity.

## Commits

- Implementation: `b01f5668`
- Regression test: `1463fd13`

## Verification

No local Go test, gofmt, vet, or race run was performed. GitHub Actions execution must be checked separately; this change is not claimed as verified until a runner reports completed test steps.
