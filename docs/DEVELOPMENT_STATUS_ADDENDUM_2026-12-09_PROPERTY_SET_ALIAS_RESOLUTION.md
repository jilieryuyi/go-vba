# Development status — Property Set interface alias resolution

Date: 2026-12-09

## Implementation

Extended typed external `Property PutRef` validation to follow Type Library aliases.

The interpreter now:

- Resolves the declared setter value type in its explicit Type Library, or in the declaring member's Type Library when no parameter library is specified.
- Follows `KindAlias` declarations through `BaseType`.
- Switches to `BaseTypeLibrary` when an alias explicitly targets another library.
- Stops only when it reaches a registered `KindInterface` or `KindDispatch` declaration.
- Detects cyclic alias chains and reports `ErrInvalidInterfaceImplementation`.
- Rejects ambiguous same-named declarations within the selected library rather than selecting an arbitrary type.
- Leaves intrinsic, provider-specific, and non-interface declarations to the host adapter.

The existing Property Set rules remain unchanged: an assigned value must be an object or `Nothing`; `Nothing` is valid; generic Object/IDispatch/IUnknown/Variant declarations do not require a specific interface identity; Property Let is not constrained by object-reference rules.

## Regression coverage

- Direct registered interface implementation checks.
- Interface declared through a Type Library alias.
- Cyclic alias chain rejection.
- Existing Property Let and Property Set value-kind tests.

## Commits

- `84799a24ee9edd791f98dc8aed9dbc12de7d4d0f` — resolve aliases in Property Set interface types.
- `091bcd9f3fde1d6bb4f5491ff6ea6117ed4f9e78` — add alias and cycle regression tests.

## Validation

No local Go test execution was available in this work unit. GitHub Actions runs observed immediately before this change failed with zero job steps, so they provide no compiler or test result. The commits must not be described as test-verified.
