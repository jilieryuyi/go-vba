# Project references and cross-project resolution

## Scope

This document defines the staged implementation contract for VBA project references. It distinguishes a reference's metadata from a loaded in-memory project and from the semantic symbols that may be imported through that reference.

## Project model

- `Reference.Name` is the alias visible to the referencing project.
- `Reference.Path`, `GUID`, and `IsBuiltIn` preserve external reference metadata.
- `Reference.Target` is optional. A non-nil target means the referenced VBA project is already loaded.
- Reference aliases are unique within one project under case-insensitive comparison.
- A nil target is rejected by `AddProjectReference`; metadata-only references remain valid through `AddReference`.
- Cycles are allowed in the project graph. Semantic traversal must use identity-based cycle detection.

## Semantic export contract (planned)

A loaded project must not expose every declaration in its module scopes. The export view is built from declarations that are externally visible under VBA rules:

1. Exclude class-instance members from project-level unqualified exports.
2. Exclude declarations whose effective access is not Public/Global as appropriate to their declaration category.
3. If the declaring module has `Option Private Module`, exclude its members from other projects while retaining normal visibility inside the declaring project.
4. Do not treat a missing/unloaded reference target as an empty project. Preserve it as unresolved external metadata for a later loader or Type Library provider.

The exact treatment of each declaration category must be verified against reference behavior before the compatibility claim is broadened.

## Resolution order (planned)

The semantic resolver will separate:
- local module declarations;
- other modules in the current project;
- explicitly qualified project references;
- unqualified imported names from referenced projects;
- built-in symbols.

The precedence among multiple referenced projects must be encoded as an explicit ordered reference list, not map iteration order. If multiple references export the same unqualified name at the same precedence level, emit a stable ambiguity diagnostic rather than selecting an arbitrary project. Qualified lookup must resolve the project alias first, then the target module/member, and must enforce the target project's export view.

## Current implementation

The project container supports loaded project edges through `Reference.Target`, `AddProjectReference`, and case-insensitive `FindReference`. It rejects nil targets and duplicate aliases while permitting cycles. The semantic layer now has an initial `BuildProjectExportView`: it exports Public/Global declarations from standard modules and excludes modules marked `Option Private Module` and class-instance members. This view is not yet connected to importing-project resolution; qualified project names, reference precedence, and ambiguity diagnostics remain pending.

## Acceptance criteria for the next stages

- [x] Unit tests for export visibility, including Public, Private, default access and Option Private Module (initial declaration categories).
- Tests proving local declarations take precedence over imported names.
- Tests for deterministic reference priority and ambiguity diagnostics.
- Tests for qualified alias/module/member lookup and inaccessible target members.
- Cycle-safe traversal tests.
- Project-level analysis integration tests proving that SEM007 sees imported symbols and does not report them as undeclared.
