# Fixed array declaration constant expressions

Fixed-array declaration bounds previously used a literal-only helper, while ReDim bounds already used the shared semantic constant evaluator. That split meant declarations could not consistently use module constants or supported constant arithmetic.

`ProjectScopes.ResolveArrayTypeDescriptor` now delegates to `ResolveArrayTypeDescriptorInScope`, which evaluates each explicit lower and upper bound with `evaluateReDimInteger` in the declaration's lexical scope. The scope-aware entry point allows procedure-local constants to participate in local fixed-array declarations. The evaluator is side-effect-free and requires an integer result. An omitted lower bound continues to use the module's `Option Base`. Incomplete dimensions, unresolved names, unsupported expressions, and non-integer results are rejected.

Regression coverage constructs a two-dimensional fixed array whose first dimension uses named constants and arithmetic, and whose second dimension verifies `Option Base`. It also checks an `Enum.Member` expression combined with arithmetic and a procedure-local constant. A negative case confirms that a floating-point constant is not silently truncated to an integer bound.

This change aligns the supported constant-expression behavior for fixed-array declarations and ReDim. It does not add runtime-dependent bounds, change VBA runtime coercion, or claim complete compile-time constant semantics.

No local Go test, gofmt, or vet execution was performed. CI verification remains pending an Actions runner that actually starts job steps.
