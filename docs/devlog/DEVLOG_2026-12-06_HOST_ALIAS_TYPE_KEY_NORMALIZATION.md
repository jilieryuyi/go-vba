# Host alias semantic type-key normalization

Date: 2026-12-06

## Problem

The Host ByRef alias compatibility key used syntax-node addresses for fixed-length String widths and array bounds. Independently parsed but semantically equivalent declarations therefore appeared incompatible because their AST nodes had different addresses.

## Implementation

In `internal/interpreter/class_runtime.go`:

- Fixed-length String declarations now contribute their evaluated fixed width (for example, `fixed-length:5`) to the type key.
- Array declarations contribute rank to the alias shape key. Concrete bounds and element/storage metadata remain checked by the existing Host array metadata preflight.

This preserves rejection of genuinely incompatible fixed String widths while allowing equivalent declarations to share one Host location.

## Regression coverage

- Existing mismatch regression: `TestHostProcedureFixedStringAliasesRequireMatchingWidthBeforeRead`.
- New positive regression: `TestHostProcedureEquivalentFixedStringAliasesAcceptMatchingWidth`, which asserts that matching declarations are accepted and only the canonical first Host wrapper is read.

## Commits

- Runtime fix: `867aa1aa6b9a1573653c77001903c4740c54a022`
- Positive regression: `bf9d67e6d7096bd4d797454bfbd0a82beecb2d3f`

## Verification

No successful Go test execution is confirmed. CI results must be checked separately; prior runs returned failed jobs without usable step logs.

## UDT identity follow-up

Added `TestHostProcedureUDTAliasesRequireMatchingDeclarationIdentity` (`5ffee33e`). Two distinct UDT declarations with the same field layout are bound to wrappers exposing one Host storage identity; the call must reject before either wrapper is read or written.

- Added `TestHostProcedureEquivalentArrayAliasesUseSemanticRank` (`73ef0135`): two independently parsed one-dimensional array parameter declarations with separate bound AST nodes but matching Host metadata must be accepted, with only the canonical first Host snapshot read.

- Added `TestHostProcedureUDTAliasesAcceptSameDeclarationIdentity` (`7d452e0c`): two ByRef parameters referring to the same module-local UDT declaration may share one Host storage identity, with the canonical wrapper sampled once. This complements the distinct-UDT rejection regression.

- Added `TestHostProcedureEnumAliasesAcceptMatchingDeclarationIdentity` (`c55df7e3`): two ByRef parameters resolving to the same module-local Enum declaration may alias one Host storage location; the canonical wrapper is read once. The distinct-Enum rejection test remains the negative counterpart.

- Added `TestHostProcedureClassAliasesRequireMatchingDeclarationIdentity` (`35640c53`): ByRef Host aliases declared with the same registered Class identity are accepted; aliases declared with different Class identities are rejected before Host reads or writes.

- Added `TestHostProcedureObjectAndConcreteClassAliasesAreRejectedBeforeRead` (`dd8db793`): an `As Object` view and a concrete Class declaration cannot alias one Host ByRef storage slot; the mismatch is rejected before either Host wrapper is read or written.

- Fixed Host ByRef type-key normalization for interface declarations: `declaredObjectIdentity` now resolves class-module identities even when the `TypeReference` is marked `IsObject`, and the Host type-key path performs that resolution for object declarations. Added `TestHostProcedureInterfaceAliasesRequireMatchingDeclarationIdentity` (`1c650b2b`): aliases of one interface declaration are accepted; two distinct interfaces implemented by the same object are rejected before Host reads/writes.

- Added `TestHostByRefInterfaceTypeKeyIsProjectQualified` (`bbe0f005`): identical interface names in separate VBA projects produce distinct Host ByRef declaration keys, while repeated declarations within the same project produce equal keys. This locks down project-boundary isolation for interface aliases.
