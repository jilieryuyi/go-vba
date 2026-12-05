# 2026-12-05 — Implemented Type Library interface import regression coverage

## Change

- Added an end-to-end regression for `ImportLibrary` with a CoClass implementing a local default interface and an external source/event interface.
- Asserted that the importer preserves the complete `IMPLTYPEFLAGS` relationship as well as the compatibility projections:
  - `DefaultInterface` and qualified `DefaultInterfaceRef`
  - `SourceInterfaces` and qualified `SourceInterfaceRefs`
  - `ImplementedInterfaces` flags for Default, Source, Restricted, and DefaultVTable
- Covered the type-level `SourceInterface` flag.
- Added a negative regression proving conflicting default-interface metadata is rejected rather than resolved by iteration order.

## Rationale

The importer is the boundary where platform-specific TYPEATTR / FUNCDESC / IMPLTYPEFLAGS data becomes a portable Type Library snapshot. The model and validators already carry qualified references, but the importer needs explicit regression coverage to prevent the legacy and qualified representations from drifting apart.

## Validation

- Commit: `47dacf741e04b4bc3ef8dee5ad21a3f972c6cb0d`.
- CI has not yet been verified. The test additions are not evidence of a passing test run.
