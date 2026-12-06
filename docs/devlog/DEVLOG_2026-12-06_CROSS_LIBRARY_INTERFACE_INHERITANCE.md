# Qualified cross-Type-Library interface inheritance

## Scope

Extended implemented-interface graph registration so a Type Library can inherit an interface declared by another Type Library already included in the same atomic registration batch (including project reference graphs collected by RegisterProjectTypeLibraries).

## Resolution and validation

- Local TypeReference values (Library == nil) resolve in the declaring library snapshot.
- Qualified references must appear in the declaring library's References list.
- The referenced Type Library must be present in the registration batch.
- The target interface is resolved within that exact referenced library, not by a global name-only lookup.
- The target must be an interface or dispatch type.
- Runtime graph edges continue to use normalized interface names because the current EvaluationContext external-object registry is name-keyed and rejects duplicate external object type names across the registered graph.

## Regression coverage

- A derived dispatch interface in one library implements an interface in a referenced library; inherited member lookup returns the base library's binding and identity.
- An otherwise resolvable external interface reference that is absent from the declaring library's References list is rejected.

## Commits

- Runtime registration: `7f967e23`
- Cross-library regression coverage: `4e37e923`

## Remaining limitation

This does not yet permit two registered external object interfaces with the same VBA-visible name in different libraries in one EvaluationContext. The registry's name-keyed object/interface graph must be migrated to TypeIdentity-keyed nodes before that scenario can be supported safely.

## Verification

No local Go test/gofmt/vet result or completed CI run is confirmed for this change.
