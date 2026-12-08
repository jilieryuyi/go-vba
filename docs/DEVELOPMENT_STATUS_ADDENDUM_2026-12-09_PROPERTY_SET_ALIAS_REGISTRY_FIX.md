# Development status — Property Set alias registry lookup

Date: 2026-12-09

## Correction

The first alias-resolution implementation searched only `externalTypeDefinitionsByIdentity`. That index contains runtime object definitions, while the complete imported Type Library declaration set—including `KindAlias` records—is stored in `externalTypeReferencesByIdentity`.

The resolver now combines both identity indexes before resolving a declared setter type. Canonical keys are retained, and ambiguous same-name declarations remain rejected.

## Coverage

- Registered local alias resolving to a registered interface (uses the real Type Library registration path).
- Alias cycle rejection.
- Qualified alias target in a different Type Library resolves to that library's canonical interface identity.
- Unregistered/provider-specific alias target remains unresolved for the host adapter rather than being guessed.

## Commits

- `34f9f8b336e1a894746861d592f5642282ac1c5f` — resolve aliases from the complete Type Library reference index.
- `afd24697e1f0dc5f73339dfaf40d1ed54fb9f919` — add cross-library and unresolved-alias regression coverage.

## Validation

No local Go toolchain execution was available. GitHub Actions run `48161542794` reported both jobs as failed with zero steps, so it contains no build or test output. The latest run for this commit is queued at the time of this note.
