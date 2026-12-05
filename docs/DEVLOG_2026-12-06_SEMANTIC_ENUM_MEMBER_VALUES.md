# Semantic Enum member value resolution

Added `ProjectScopes.ResolveEnumMemberValue(moduleName, enumName, memberName)` to connect visible Enum member resolution to the existing compile-time constant evaluator. It returns the semantic `ConstantValue`, supports explicit expressions and implicit ordinal progression, and evaluates imported project declarations in their original declaration scope so private constants used by a public Enum remain correctly visible to that Enum's definition without leaking into the consumer scope.

Regression coverage includes case-insensitive local lookup, explicit values affecting subsequent implicit values, and imported Enum values that depend on a Private constant in the declaring module.

Go tests were not executed locally in this workflow; CI runner diagnostics remain unavailable.
