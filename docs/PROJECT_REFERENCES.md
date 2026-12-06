# Project references and cross-project resolution

## Scope

This document defines the boundary between reference metadata, loaded project objects, and declarations that may be imported into another VBA project. A reference is not equivalent to an unrestricted import of the target project's complete symbol table.

## Project model

- `Reference.Name` is the case-insensitive alias used by the importing project.
- `Path`, `GUID`, and `IsBuiltIn` preserve external reference metadata.
- A non-nil `Reference.Target` identifies an already loaded in-memory VBA project.
- Metadata-only references remain valid through `AddReference`; they are not treated as empty loaded projects.
- Project-reference cycles are permitted. Semantic traversal must use project identity and avoid recursive expansion.

## Export view

`BuildProjectExportView` creates a read-only view from a loaded project's semantic scopes. The current implementation exports Public/Global declarations from standard modules, applies effective default access, excludes class-instance members, and filters modules marked `Option Private Module`. This is an initial declaration-category policy; every category still requires compatibility fixtures before a broad VBA compatibility claim is made.

## Resolution contract

The current resolver implements these rules:

1. The current module's declarations are searched before imported names.
2. Loaded project references are considered in the order stored in `Project.References`.
3. The first referenced project that exports an unqualified name has precedence over later references.
4. Multiple same-name exports within that first matching project are reported as `ErrAmbiguousReferencedName`; resolution does not silently fall through to a lower-priority reference.
5. Qualified lookup uses the reference alias and then filters the target export view by module and member.
6. Private declarations, class-instance members, and `Option Private Module` declarations are not available through the project export view.
7. Unloaded references remain metadata and do not contribute guessed symbols.

`AnalyzeProjectSemantics` now inserts a per-module import scope into the lookup chain. Thus Option Explicit recognizes uniquely imported public names. Reference aliases are also registered so a known alias is not reported as an undeclared identifier merely because it is used as the root of a dotted expression.

## Current limitations

- `ResolveQualified(alias, module, member)` is an explicit semantic API; dotted AST member-chain binding is not yet connected to it.
- Ambiguous imported names currently surface as resolver errors. A source-span-aware project diagnostic is still required when such a name is used in source.
- Type Library loading, GUID/version resolution, built-in reference catalogs, and platform-specific reference behavior are not implemented.
- The exact export rules for every declaration category require additional reference-behavior tests.

## Test coverage

The current tests cover export filtering, local/imported lookup integration under Option Explicit, reference-order precedence, ambiguity within one referenced project, qualified alias/module/member lookup, unloaded metadata, and cyclic project graphs.


## Project identity for declared types

- A loaded `Project` exposes `Identity()`: a normalized project GUID is preferred; normalized project name is the deterministic fallback when no GUID is available. A loader must supply a GUID if two same-named projects can coexist in one runtime.
- `BuildProjectScopes` stamps the owning project identity onto declared type symbols. `ProjectExportView` and `ResolvedType` retain that identity and the declaring module name, including when a Public UDT is resolved through a reference alias.
- `EvaluationContext.SetProjectIdentity` must be called before registering modules. The runtime UDT identity is then scoped as project identity + declaring module + type name; the project identity cannot be changed after module registration.
- This is identity metadata plumbing only. The resolver does not yet instantiate foreign-project UDT values inside another project's Interpreter context, nor bind their ByVal/ByRef arguments or Function returns. Those paths remain P3-19 work.

## Runtime invocation through transitive references

The interpreter runtime exposes `EvaluationContext.InvokeReferencedPublicProcedurePath` for explicit invocation through a multi-hop chain of already loaded project-reference aliases. The terminal procedure is invoked by the terminal project's own context; module state and execution ownership are not merged into the consumer.

The existing `InvokeReferencedPublicProcedure` API remains as a one-hop compatibility wrapper. The path API rejects empty paths, missing aliases, closed contexts, and repeated project contexts (reference cycles). This is a runtime/host API contract, not proof that dotted source expressions such as `BridgeAlias.OwnerAlias.Api.Answer()` are fully bound by the parser and evaluator.

## Qualified project type syntax

The parser now preserves project-qualified type references in the AST instead of collapsing dotted names into an unqualified identifier:

- `Library.Widget` represents the exposed Class shorthand.
- `Library.Types.Customer` represents a type exported from a named module.
- `BridgeAlias.OwnerAlias.Types.Customer` preserves a multi-hop alias path.

`ProjectReferenceResolver.ResolveQualifiedTypeReference` resolves these AST references through the existing export graph and returns the declaring project's original type identity. Project semantic analysis now diagnoses unresolved or inaccessible qualified type references at the source span.

This slice covers parsing and project-level semantic validation. It does not yet make qualified types executable in local variable allocation, assignment conversion, object construction, or cross-project ByRef/ByVal/return marshalling. Those interpreter paths must consume the resolved declaration identity before this can be considered end-to-end source support.

