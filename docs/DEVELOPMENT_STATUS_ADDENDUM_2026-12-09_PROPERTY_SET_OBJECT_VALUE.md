# Development status — Property Set object-value enforcement

Date: 2026-12-09

## Implementation

Added a shared validation step at the interpreter's external Dispatch boundary for `Property PutRef`.

The final assigned-value slot must contain a VBA `Object` or `Nothing` Variant. Scalar values, Empty, Null, omitted values, and missing value slots are rejected before the host's `InvokeDispatch` method is called.

`Nothing` remains valid, preserving the normal VBA form:

```vb
Set widget.Child = Nothing
```

The check runs inside the host-call ownership scope, so temporary Variant cleanup still follows the existing dispatch cleanup path on validation errors. It is deliberately limited to Property PutRef; Property Put value conversion remains the host/type-library adapter's responsibility.

## Regression coverage

- Object-valued Property Set is accepted.
- Property Set of Nothing is accepted.
- Scalar, Empty, Null, and Boolean values are rejected.
- Missing and absent assigned-object slots are rejected.
- Property Put is not constrained by the object-only rule.
- End-to-end interface dispatch verifies that `Set widget.Child = 42` fails before the host receives a request.
- Existing end-to-end `Set widget.Child = Nothing` coverage remains in place.

## Commits

- `a7a695c5cb3e91e6535a73523227f55234c516e9` — enforce object/Nothing values at external dispatch.
- `098eabff6b1adbc2ee1dfa75cea34cb05cf78701` — add assignment-value validation tests.
- `89ca13c3bbaa6e5974cb3287258aca71dd05a05f` — make test object fixtures standalone.
- `5312125b4a9d371e24dc765cecc9a146513cc3e6` — add end-to-end scalar rejection test.

## Validation

No successful Go test run is available in this work unit. The tests have been committed but not executed by a functioning runner. CI results with empty job step lists are not evidence of compilation or test success.
