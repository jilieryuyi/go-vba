# Cross-library Type Library alias resolution

## Implementation

`Library.ResolveTypeReferenceWithProvider` resolves a named type while following aliases that explicitly identify another Type Library. The operation uses a caller-provided `typelib.Provider`, so the core package remains independent of Windows COM and can work with an Office-kernel adapter or embedded metadata source.

The resolver:
- follows local aliases and qualified external aliases;
- checks context cancellation between resolution steps;
- verifies the loaded library identity against the requested identity;
- rejects a missing target in an explicitly referenced library;
- detects cycles using library-qualified type identities;
- returns the canonical identity of the terminal declared type.

Unqualified names that are not declared in the current library preserve the existing intrinsic/unresolved-name behavior of `ResolveTypeReference`.

## Regression coverage

- A two-hop alias chain crossing three libraries resolves to the terminal interface identity.
- A cycle spanning two referenced libraries is rejected.
- A provider returning a library with the wrong identity is rejected.

## Commits

- Implementation: `1fe3371a`
- Tests: `0c42f9d9`
- Development status: updated separately.

## Verification

Pending CI execution. No local Go test execution is claimed.
