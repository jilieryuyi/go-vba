# Development batch — 2026-12-05

## Forwarded fixed-string ByRef UDT array field

### Change

Added `TestStandardProcedureForwardedByRefFixedStringUDTArrayFieldPreservesWidth` to the interpreter regression suite.

- The caller passes `records(1).Name`, a fixed-width String field nested in a UDT array element.
- A `Forward(ByRef target As String * 5)` procedure forwards the same reference to `Assign`.
- The callee performs `RSet target = source`; the test verifies the caller's UDT array field becomes `  abc`.
- This closes a positive-path gap between the existing direct UDT-field test and the existing forwarded array-element test: the reference now crosses both a UDT-array l-value and an additional procedure frame.

### Scope

This is regression coverage only; no production semantics were changed. It does not claim differential compatibility with Microsoft Office.

### Verification

- No local Go test execution was performed.
- Push CI run must be inspected; previous Actions runs have failed before allocating runners, with no test steps or logs.
- Do not describe the test as passed until a usable Go runner executes it.
