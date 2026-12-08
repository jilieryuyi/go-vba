# Development log — class indexed Property Get ByRef l-values

Date: 2026-12-08

## Change

Added `classIndexedPropertyCell` in `internal/interpreter/lvalue.go`. It recognizes an indexed class member as a writable LValue only when the class declares a `Property Get` and at least one corresponding `Property Let` or `Property Set`. Ordinary class methods are not classified as indexed properties.

The cell snapshots evaluated index values once, uses the class instance's named-argument Property Get path for reads, and routes writes through `AssignPropertyWithNamedArguments`, preserving the normal class procedure binder and Let/Set selection. A class member call without a Property Get is rejected as a ByRef target instead of falling through and evaluating its indexes a second time.

Added `TestHostDefaultMemberInvocationForwardsClassIndexedPropertyByRefReference`: a class `Item(index)` Property Get/Let is passed to a Host Default Member ByRef argument. The Host mutates the reference; the class Property Let writes the new value back, and a subsequent Property Get verifies it.

## Scope and limitations

- This first slice handles positional and named index values through the class property binder.
- It checks the existence of a getter and a write accessor and performs basic index-count sanity checks; the normal procedure binder remains authoritative for required/Optional/named argument validation.
- The existing `resolveLValue` paths for external Host properties remain unchanged.
- Property Get/Let/Set declarations are class-level VBA procedures; no Office kernel functionality is introduced.

## Validation

The code and regression test are committed. CI must execute on an allocated runner before this change can be marked tested.

## Commits

- `5af215972e6d2d2e1c9a3a65fcf367ac9e25027c` — class indexed property LValue.
- `108822a9e0f50b8abc054428543053a174013673` — prevent repeated index evaluation for non-property class calls.
- `c694fa10dbc0ac5ef55d4b25e73388cb3e6bb5a6` — regression test.

## Follow-up correction — ordinary method and read-only property values

A review of the call-expression path found that resolving every class member call as an LValue would reject ordinary Function calls supplied to a Host Default Member, even though those expressions must remain ordinary values. The preflight in `evaluateDefaultMemberArguments` now inspects only a simple visible object variable, and only resolves the call as an LValue when the class declares both a Property Get and a writable Let/Set accessor. This avoids evaluating a potentially effectful receiver twice and leaves ordinary method calls and read-only Property Get expressions on the normal value-evaluation path.

Added `TestHostDefaultMemberInvocationKeepsClassMethodCallAsValue` to assert that `source.Calculate(2)` reaches the Host as a value with no `ArgumentReference`. The regression is committed; CI execution is still required.

Follow-up commits:
- `fe2eb650bcc76c18e0c0081c08495f71983302de` — distinguish indexed class properties from method values.
- `517e1f4273f3096d1ae58424a60ef034844ee4c8` — method-call value regression.
- `ac82b11751054ce8fd1483b5808a06ea61baaf42` — simplify test initialization.
- `bcf479e07be87d431614913027fcfc4e7775c840` — keep read-only Property Get values on the value path.

## Additional regression — read-only indexed Property Get remains a value

Added `TestHostDefaultMemberInvocationKeepsReadOnlyClassPropertyAsValue`. It defines an indexed Property Get without a Let/Set accessor, passes `source.Item(2)` to a Host Default Member, and asserts that the computed result is passed as a value with no `ArgumentReference`. This complements the writable indexed-property ByRef case and prevents a read-only getter from being accidentally promoted to caller storage.

Commit: `2768c0010e0d8b47bc4d636be5deba1f00c3063c`.

## Indexed Property accessor signature validation

The writable class indexed-property cell now validates the accessor family before exposing caller storage. Property Let/Property Set must declare exactly the getter's index parameter list plus one trailing value parameter. Index declarations are checked for case-insensitive name equality, type name, ByVal/ByRef mode, Optional/ParamArray/array flags, dimension count, and default-presence parity. The setter value parameter type must match the Property Get return type. This prevents a Get and setter with incompatible parameter layouts from being treated as one writable property.

Regression coverage includes matching signatures, mismatched parameter names/types/passing modes/Optional flags, missing setter value parameter, and mismatched setter value type.

Commits:
- 16a52df — accessor signature validation
- 145256c — signature mismatch regression cases
- a8e7125 — simplify test fixture
- a986071 — setter value type validation
- cebe937 — setter value type regression
