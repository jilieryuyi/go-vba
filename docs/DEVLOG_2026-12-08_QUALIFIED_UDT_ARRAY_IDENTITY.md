# Qualified UDT array element identity regression

Date: 2026-12-08

## Change

Strengthened `TestQualifiedUDTFieldsRetainReferencedTypeIdentity` so the qualified dynamic-array field is checked as a complete semantic contract, not merely by the imported project's identity:

- the field is resolved and classified as a dynamic array;
- the array descriptor is dynamic;
- both the field's resolved type and the array element type retain the canonical imported `Library.API.Point` identity, including project identity, module, name, and UDT kind.

This closes an assertion gap around the recent qualified UDT-array resolution work. The existing negative regression continues to cover an unknown project alias and ensures valid array shape does not imply successful element-type resolution.

## Validation

The regression is committed but has not been executed in this environment. Do not claim formatting, compilation, focused tests, full tests, race, or vet passed. The current Actions runner failures have returned no usable step summaries or logs; validation remains pending.

## Next work

1. Obtain a functioning Go 1.23 Linux runner with readable logs and run the focused semantic package first.
2. Run the full Linux suite and Windows native Automation suite once focused validation succeeds.
3. Continue P10-3 default-member ByRef capture through member, array-element, and nested assignable expressions; preserve single evaluation and stable storage identity.
4. Continue P10 recovery restart coverage by reconstructing WAL, manifest, and receipt state together.

Office integration remains behind the Host Adapter; this change does not introduce Office-specific behavior into the language core.
