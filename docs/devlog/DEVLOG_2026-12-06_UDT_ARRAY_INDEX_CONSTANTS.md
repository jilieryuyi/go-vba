# UDT array index constant evaluation

UDT array index validation previously recognized only integer literals through `constantIntegerExpression`. That left expressions such as `Limits.Max - 1` unchecked even when the Enum and the UDT declaration came from an imported project.

The resolver now evaluates supported constant index expressions using `evaluateReDimInteger` in the UDT field's declaration scope. This preserves imported-project constant visibility and applies the same integer-only constant semantics used by array bounds. Indices that are not compile-time constants are left for runtime validation. Other evaluator failures, including overflow and division by zero, are reported rather than silently deferred.

The field's declared type is also resolved through `resolveTypeReferenceInScope` when declaration provenance is available. This keeps the direct `UDTFieldResolution.Type` consistent with the element type stored in its array descriptor.

Regression coverage now verifies imported UDT element type identity, an in-range Enum arithmetic index, an out-of-range Enum arithmetic index, and a runtime-dependent index that must remain deferred.

No local Go test, gofmt, or vet execution was performed. Actions run `47579931934` failed before runner steps/logs were exposed, so execution remains unverified.
