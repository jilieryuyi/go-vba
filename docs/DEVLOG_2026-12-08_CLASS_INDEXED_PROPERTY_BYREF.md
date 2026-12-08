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
