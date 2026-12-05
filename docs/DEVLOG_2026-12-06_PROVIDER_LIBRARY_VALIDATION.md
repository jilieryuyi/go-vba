# Provider validation before alias resolution

## Change

`loadResolvedTypeLibrary` now validates a provider-returned Type Library after checking its identity and before any alias lookup uses its type metadata. This closes the gap between dependency-graph loading (which already validates each dependency) and direct provider-backed alias resolution.

## Regression coverage

Added a malformed external library containing duplicate type names with conflicting kinds. Alias resolution must reject the provider snapshot as structurally invalid rather than treating it as a usable dependency.

## Verification

The regression and implementation were committed. Go tests were not run locally in this workflow; CI must provide the execution result.
