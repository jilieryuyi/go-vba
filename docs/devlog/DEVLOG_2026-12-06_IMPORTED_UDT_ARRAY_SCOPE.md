# Imported UDT fixed-array field scope

Imported UDT field resolution already retained the source field's module and declaration-scope provenance. However, when a field was an array, `ResolveUDTFieldPath` called the module-name-only array descriptor API. That API looked up the module in the consuming project's module table, which does not necessarily contain the imported source module.

The resolver now calls `ResolveArrayTypeDescriptorInScope` with the field's `DeclarationScope` whenever that provenance is available. The fallback to module-name lookup remains for symbols without declaration-scope metadata.

A regression test creates a referenced library with a public UDT. One fixed array field uses a module-level constant plus arithmetic for its upper bound. The consumer resolves the field path and verifies the expected zero-based fixed bound as well as the source module/scope provenance.

No local Go test, gofmt, or vet execution was performed. GitHub Actions run `47579545112` failed before job steps were exposed; both jobs report no steps/logs, so test execution remains unverified.
