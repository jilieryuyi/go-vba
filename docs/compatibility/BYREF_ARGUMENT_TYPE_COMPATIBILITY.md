# VBA ByRef Argument Type Compatibility

## Purpose

This note defines the compatibility contract for typed ByRef arguments before changing the interpreter's binding implementation. It is deliberately separate from the general assignment-conversion rules: a ByRef call may preserve a caller storage location, so accepting a conversion that cannot safely alias that location is incorrect.

## Normative behavior

Microsoft's VBA documentation states that a ByRef argument must have the precise data type expected by the procedure. Passing an Integer variable to a Long parameter is a documented example of a ByRef argument type mismatch. When the caller explicitly encloses the argument in its own parentheses, VBA evaluates it as an expression, converts the result as needed, and passes a temporary; the original variable is not modified.

Reference: [ByRef argument type mismatch — Microsoft Learn](https://learn.microsoft.com/en-us/office/vba/Language/Reference/user-interface-help/byref-argument-type-mismatch).

## Required interpreter invariants

1. A normal ByRef argument must be type-compatible with the declared parameter before the procedure body begins.
2. A type mismatch must fail before any callee statement executes and must not mutate caller storage.
3. An explicitly parenthesized ByRef argument is an evaluated temporary. It may use the normal expression-to-parameter conversion path, but writes must not escape to the caller's original variable.
4. A compatible ByRef argument must retain its live storage identity. Duplicate arguments that refer to the same location must continue to alias one another.
5. Type compatibility must account for more than the broad Variant kind where applicable: fixed-length String width, object/interface identity, enum identity, UDT identity/layout, and array-ness/rank are distinct contracts.
6. Optional omitted arguments and ParamArray elements do not have caller l-values and must remain on their existing dedicated binding paths.
7. Host Automation ByRef references require their own adapter contract. Do not assume a host Variant's runtime kind proves the native storage type behind the reference.

## Regression matrix

| Caller expression | Parameter | Expected behavior |
|---|---|---|
| Long variable | ByRef Long | Alias caller storage |
| Integer variable | ByRef Long | Reject as ByRef type mismatch |
| Variant variable | ByRef Integer | Reject as a ByRef type mismatch; parenthesized Variant uses a converted temporary |
| Parenthesized Integer expression | ByRef Long | Evaluate/convert into a temporary; caller remains unchanged |
| String * 4 | ByRef String * 5 | Reject |
| String * 5 | ByRef String * 5 | Preserve fixed width and alias |
| Array / scalar or incompatible array declaration | typed ByRef parameter | Reject before execution |
| Compatible interface/object reference | ByRef matching object type | Preserve reference replacement and identity constraints |

A Variant is not interchangeable with a typed scalar l-value for a direct ByRef call. The documented Variant-to-Integer example requires parenthesization to force evaluation and conversion into a temporary.

## Implementation sequence

1. Identify the canonical declared-type metadata exposed by interpreter l-value cells and the existing parameter type resolver.
2. Add a side-effect-free ByRef compatibility predicate; keep conversion out of the live-cell path.
3. Invoke it after resolving a ByRef l-value and before returning the procedure argument.
4. Keep the parenthesized temporary path separate and apply the established VBA coercion/rounding semantics there.
5. Add scalar mismatch, parenthesized conversion, no-mutation-on-rejection, and nested-forwarding tests; retain the existing fixed-string, object/interface, enum, UDT, and array regression suites.
6. Apply the same semantic contract to Property Get/Let/Set and Host adapters only after their storage metadata is understood.

## Scope boundary

This is a VBA language-runtime concern. It must not introduce Office object-model behavior or duplicate the user's existing Go Office kernel. Office-specific values will be handled later by an adapter boundary.
