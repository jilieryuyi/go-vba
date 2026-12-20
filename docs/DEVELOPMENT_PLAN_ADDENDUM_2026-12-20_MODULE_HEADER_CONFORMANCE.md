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

- [ ] Define a module-header representation/validation boundary that preserves generic member attributes while distinguishing header attributes.
- [ ] Enforce procedural-module and class-module header grammar, including required attributes and line boundaries.
- [ ] Derive the logical module name from the final applicable `VB_Name` value; reconcile it with host-supplied file/module metadata without silently choosing the wrong identity.
- [ ] Validate the 31-character maximum and case-insensitive project-wide distinct names.
- [ ] Implement last-attribute-wins semantics and the five class-attribute defaults.
- [ ] Model source-project versus library-project policy explicitly; do not reject library-project values using source-project rules.
- [ ] Add parser regressions to `internal/parser/parser_test.go` and project/semantic regressions to existing project test files; do not create per-rule test files.
- [ ] Map each assertion to §4.2 and execute focused tests, full Go tests, vet/race checks, and Linux/Windows CI.

## Acceptance and status

No §4.2 requirement is marked complete by this audit. The next implementation increment must start with the module-header grammar and logical module-name boundary. Overall MS-VBAL coverage remains unmeasured; the 100% target remains open.
