## 2026-12-20 — Reference-aware Implements type resolution hardening

- [x] Construct per-project Implements semantic contexts with the project's imported exports and reference aliases, rather than bare declaration scopes.
- [x] Resolve explicitly qualified parameter/return/property types through each declaring project's own reference resolver.
- [x] Compare canonical `TypeIdentity` values; unresolved names do not pass conformance merely because their spelling matches.
- [x] Keep implementation and interface Optional-default evaluation in their respective project scopes.
- [ ] Await CI and address compile/test failures; GitHub Actions is still heavily queued.
- [ ] Add explicit regression coverage for multi-hop `Implements` targets and qualified parameter types; audit spec-defined Let/Set value parameter passing rules.

## 2026-12-20 — Complete reference-aware Implements conformance pass

- [x] Remove the qualified-name early exit so referenced interfaces proceed through member and property checks.
- [x] Resolve `Alias.Class` shorthand with the alias included in the reference path; resolve explicit `Alias.Module.Type` and multi-hop forms.
- [x] Build declaration scopes in both implementing and declaring projects and compare resolved `TypeIdentity` values for parameters, returns, and property accessor value types.
- [x] Treat unresolved type identities as non-conforming instead of accepting same-spelled declarations.
- [x] Reject Optional, ParamArray, and array-shaped Property Let/Set value parameters for scalar interface variables.
- [x] Add consolidated tests for cross-project same-name/different-identity parameter types and malformed property value parameters in `internal/semantic/project_test.go`.
- [ ] Run and fix CI; latest run is pending due Actions queue saturation.
- [ ] Continue checking full MS-VBAL parameter-list equivalence and reference-chain ambiguity/cycle edge cases.

## 2026-12-20 — Resolve qualified Implements interface classes

- [x] Resolve `ReferenceAlias.ClassModule` Implements targets through the loaded project-reference graph.
- [x] Resolve longer alias paths and explicit `Alias.Module.Type` forms through `ResolveQualifiedTypePath`.
- [x] Require the resolved target to be an exported class-module type; non-class/unexported/unloaded targets are not silently treated as local classes.
- [x] Preserve unqualified-name uniqueness/prefix checks across qualified targets and distinguish target identity by owning project plus class name.
- [x] Add consolidated regressions for a loaded exposed referenced class interface and an unloaded reference target.
- [ ] Extend signature type comparisons to canonical cross-project type identities, and resolve interface member scopes/default constants in their declaring project.
- [ ] CI run #26509 is queued; no execution result yet.

## Implements property-accessor signature follow-up

- [x] Property Get implementations must have no index parameters and their return type must match the public interface variable type.
- [x] Property Let/Set implementations must expose exactly the required value parameter and match its declared type to the interface variable type.
- [x] Emit SEM048 for present-but-incompatible accessors; retain SEM047 for absent required accessor kinds.
- [x] Add a consolidated regression for mismatched Get/Let value types.
- [ ] Continue with referenced-project type identity and deeper property value parameter constraints.
## 2026-12-20 — Implements method signature conformance increment

- [x] Require equal parameter count for each implemented public interface method.
- [x] Compare parameter declared types, ByRef/ByVal mechanism, Optional and ParamArray modifiers, array shape and bounds; parameter names may differ as permitted by MS-VBAL.
- [x] Compare Optional default constant values using each module's semantic scope, with structural fallback for host ASTs whose defaults cannot be evaluated.
- [x] Compare Function and Property Get declared return types.
- [x] Emit SEM048 for a matching implemented name with an incompatible signature; retain SEM047 for a missing name/kind.
- [x] Add consolidated regressions in internal/semantic/project_test.go for compatible names/default constants and parameter-count, passing-mode, default, and return-type mismatches.
- [ ] Compare implemented Property Let/Set value parameter types against interface variable type and resolve type identity across project references.
- [ ] Verify CI execution; GitHub Actions queue remains delayed.

## Implements interface-variable type classification correction

- [x] Restrict the Get/Set accessor rule to a named class type; a UDT/value type requires Get/Let.
- [x] Keep the UDT test fixture in a standard module, not inside the interface class module.
- [ ] Signature-level equivalence and referenced-project target resolution remain open.


## Implements directive follow-up corrections

- [x] Qualified interface references contribute their unqualified names to the distinct-name and prefix-overlap checks without being mis-resolved as local classes.
- [x] Interface variable accessor selection distinguishes a named local class type (Get/Set) from UDT/value types (Get/Let).
- [x] Added regressions for qualified-name uniqueness and class-versus-value accessor requirements.
- [ ] Qualified interface target resolution and exact parameter/default/return/property-value signature equivalence remain incomplete.
## 2026-12-20 — MS-VBAL §5.2.4.2 Implements directive (project-local static semantics)

- [x] Reject Implements directives in standard/document/form modules; only class modules may contain them.
- [x] Diagnose unresolved/non-class local targets and self-implementation.
- [x] Diagnose duplicate interface names and overlapping implemented-name prefixes.
- [x] Reject public interface method/variable names containing underscores.
- [x] Require corresponding implemented procedure names and matching procedure kinds for public interface methods.
- [x] Require Get/Let/Set accessor combinations for public interface variables according to Variant/Object/named-class/value type categories.
- [x] Integrate diagnostics into AnalyzeProjectSemantics; tests consolidated in internal/semantic/project_test.go.
- [ ] Complete qualified referenced-project interface resolution and exact parameter/default/return/property-value signature equivalence.
- [ ] Execute focused/full tests, vet, race checks, and CI; latest Actions jobs are queued.
- Status: initial local static-semantics slice implemented; full §5.2.4.2 / §5.3.1.9 conformance remains in progress.
- Commits: 2721537e, 51ed8062, 67b23aaf.

## 2026-12-20 — MS-VBAL §5.2.4.1 class semantics

- [x] Derive Private, Public Not Creatable, and Public Creatable modes from effective `VB_Exposed` / `VB_Creatable` values.
- [x] Preserve implementation-defined combinations for library projects instead of rejecting combinations outside the standard table.
- [x] Derive default-instance existence from `VB_PredeclaredId OR VB_GlobalNameSpace`.
- [x] Expose the class-name default instance only when `VB_PredeclaredId=True`; mark global class modules when `VB_GlobalNameSpace=True`.
- [x] Model both flags together as one shared default instance.
- [x] Add consolidated table-driven regression tests in `internal/project/model_test.go`.
- [ ] Execute focused/full tests, vet, race checks, and CI; latest Actions runs are queued.
- Status: implementation and regression tests committed; runtime verification pending.
- Commits: 8cb713b2, 66ee5792.

## 2026-12-20 — §4.1 project-name identifier rule

- [x] Enforce the MUST rule that project names are valid identifiers at project construction.
- [x] Do not turn SHOULD NOT recommendations (reserved identifiers and `VBA`) into hard failures.
- [x] Regression coverage lives in the existing `internal/project/model_test.go`.
- [ ] Execute focused/full tests, vet, race checks, and CI; Actions jobs remain queued.

## 2026-12-20 — §4.1 project-name identifier rule

- [x] Enforce the MUST rule that project names are valid identifiers at project construction.
- [x] Do not turn SHOULD NOT recommendations (reserved identifiers and `VBA`) into hard failures.
- [x] Regression coverage lives in the existing `internal/project/model_test.go`.
- [ ] Execute focused/full tests, vet, race checks, and CI; Actions jobs remain queued.

## 2026-12-20 — §4.2 module/project name collision rules

- [x] Module names are checked case-insensitively against the containing project name and all known reference names/project target names.
- [x] Reference registration checks already registered module names and prevents the same loaded target project being added through multiple aliases.
- [x] Regression tests are consolidated in `internal/project/model_test.go`.
- [ ] Run focused/full tests, vet, race checks, and CI; Actions are still queued.

# MS-VBAL 3.0 §4.2 module-header conformance audit — 2026-12-20

## Normative baseline

Microsoft MS-VBAL revision 3.0, §4.2 defines distinct procedural-module and class-module headers.

- A procedural module header requires `Attribute VB_Name = "Identifier"`.
- A class module header consists of one or more permitted class attributes; `VB_Name` is one of the permitted attributes.
- Attribute statements are line-oriented header elements, not arbitrary declarations that can be accepted anywhere in a module.
- The last class attribute for a given attribute name determines its value.
- Omitted class attributes use the specification defaults: `VB_Creatable=False`, `VB_Customizable=False`, `VB_Exposed=False`, `VB_GlobalNameSpace=False`, and `VB_PredeclaredId=False`.
- The module name is the value of `VB_Name`, has a maximum length of 31 characters, and module names in one project must be distinct.
- `VB_GlobalNameSpace` and `VB_Creatable` must be False for modules in VBA source projects; library projects have a distinct allowance.

Reference: https://learn.microsoft.com/en-us/openspecs/microsoft_general_purpose_programming_languages/ms-vbal/4599fae2-3f41-4e70-968e-2398741f446b

## Current implementation evidence

- `internal/parser/module.go`: `parseModule` accepts `Attribute` in the general module loop, without enforcing the module-header grammar or the module-kind-specific header productions.
- `internal/parser/attribute_declarations.go`: parses a generic attribute name/value and qualified attribute names; it does not validate the §4.2 header attribute set or quoted-identifier/boolean literal constraints by module kind.
- `internal/project/loader.go`: passes the externally supplied `ModuleSource.Name` to `ParseModule`; module identity is not derived from the parsed `VB_Name` attribute.
- `internal/project/model.go`: enforces case-insensitive uniqueness for the supplied module names, but does not validate the 31-character limit or reserved-identifier recommendation.
- `internal/semantic/project_scopes.go`: indexes declarations and default-member metadata; no complete §4.2 module-attribute static-semantic validation is present in the inspected path.

These findings are an implementation audit, not a claim that every import/export host format must use the same file naming convention. Host-specific designer metadata remains outside the core language grammar.

## Work plan

- [x] Added an AST body-start boundary and project-loader header boundary that separates attributes before the first body item (including Implements) from member attributes after body start; preserves generic member attributes in the AST.
- [x] Added parser checks for module-header Attribute line-start and line-end boundaries, plus project validation for procedural VB_Name shape and class-module attribute allowlist/Boolean values. Added an opt-in strict loader that requires VB_Name; the compatibility loader continues to accept headerless host-provided source units.
- [x] When a header is present, derive the logical module name from VB_Name; class-module duplicate VB_Name uses last-attribute-wins. Host/file name remains a fallback only in the compatibility loader.
- [x] Enforced the 31-character module-name maximum in project registration and source loading; duplicate checks now run against resolved logical names case-insensitively.
- [x] Last-attribute-wins is implemented for VB_Name and Boolean class attributes; all five specified False defaults are materialized as typed `ClassModuleAttributes` on the project Class model. Consolidated tests cover each of the five independent Boolean attribute mappings, explicit overrides, duplicate-value precedence, and omitted defaults.
- [x] Model Unspecified, Source, Host, and Library project kinds explicitly. Source-project loading rejects effective VB_Creatable=True and VB_GlobalNameSpace=True; library/host kinds are not subjected to this source-only restriction. Legacy APIs remain Unspecified for compatibility.
- [x] Added project regressions to the existing `internal/project/model_test.go`; parser tests remain consolidated in `internal/parser/parser_test.go` and no per-rule test file was created.
- [ ] Map each assertion to §4.2 and execute focused tests, full Go tests, vet/race checks, and Linux/Windows CI.

## Acceptance and status

Partial implementation committed to `main`: see `internal/project/module_header.go`, `internal/project/loader.go`, `internal/project/model.go`, and `internal/project/model_test.go`. The compatibility loader remains permissive for headerless host-provided units; `LoadSourcesStrict` is the explicit conformance path. Full module header ordering/grammar enforcement and executable validation remain open. Project/module-name collision checks are implemented with consolidated regressions. Explicit source-project policy is implemented and has consolidated regressions, but CI remains queued. Typed class defaults are implemented but await test/CI execution. Overall MS-VBAL coverage remains unmeasured; the 100% target remains open.
