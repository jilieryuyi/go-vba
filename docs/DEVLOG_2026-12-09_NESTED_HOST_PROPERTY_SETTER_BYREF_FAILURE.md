# Nested Host Property Let/Set ByRef failure regressions

Date: 2026-12-09

## Change

Added `internal/interpreter/host_member_nested_setter_byref_error_test.go` with two parsed VBA regressions.

### Property Let

An intermediate VBA procedure receives an indexed-property argument ByRef and performs an external indexed Property Let. The Host Automation callback mutates the forwarded index reference and then returns a mapped Host error. The outer caller's `On Error GoTo` handler captures the mapped error metadata and resumes.

Assertions cover the visible ByRef mutation, caller continuation after `Resume Next`, PropertyPut dispatch kind, and complete error metadata (Number, Description, Source, HelpFile, HelpContext).

### Property Set

An intermediate VBA procedure receives an Object ByRef parameter and performs an external Property Set. The Host callback changes the forwarded object reference to Nothing and then returns a mapped Host error. The outer handler captures error metadata and resumes.

Assertions cover the visible object-reference mutation, PropertyPutRef dispatch kind, error metadata, and handler-state cleanup.

## Compatibility boundary

These tests model a Host callback that performs an externally visible ByRef mutation before returning an error. They intentionally assert that completed ByRef writes remain visible; they do not imply automatic rollback of external side effects.

## Validation

Test commit: `341db08c48ba897bb9c64db36a9507e67348d610`.

Actual Go 1.23 Linux and Windows runner execution remains required. A commit is not evidence of a passing test.
