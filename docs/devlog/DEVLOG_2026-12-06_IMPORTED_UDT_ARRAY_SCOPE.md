# Imported UDT fixed-array field scope

Imported UDT field resolution already retained the source field's module and declaration-scope provenance. However, when a field was an array, `ResolveUDTFieldPath` called the module-name-only array descriptor API. That API looked up the module in the consuming project's module table, which does not necessarily contain the imported source module.

The resolver now calls `ResolveArrayTypeDescriptorInScope` with the field's `DeclarationScope` whenever that provenance is available. Array element types are also resolved against that source scope before falling back to consumer-project resolution, allowing an imported UDT field to use another UDT declared in the same source module.

A regression test creates a referenced library with a public UDT. Its fields cover a module-level constant plus arithmetic, an element type that is another UDT in the same source module, and an Enum member plus arithmetic. The consumer resolves the field paths and verifies the expected zero-based fixed bounds, imported type identity, and source module/scope provenance.

No local Go test, gofmt, or vet execution was performed. GitHub Actions runs `47579545112` and `47579685068` failed before job steps were exposed; both jobs report no steps/logs, so test execution remains unverified.
