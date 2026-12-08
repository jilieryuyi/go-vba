# Development status addendum — nested Host ByRef error propagation

Date: 2026-12-09

- Added a parsed end-to-end test for `ForwardToHost first, second`, where the intermediate VBA procedure passes both arguments ByRef to a Host default member.
- The Host publishes the first reference update and then raises a mapped Automation error.
- The outer procedure's `On Error GoTo` handler captures all five exposed Err metadata fields and executes `Resume Next`.
- Assertions cover partial write visibility, untouched second argument before continuation, subsequent caller execution, handler-state cleanup, and object-reference cleanup.
- Test commit: `54c84245433014c2cd3306228999c087b37e0322`.
- Verification: pending actual Go 1.23 Linux/Windows execution. This addendum records test coverage, not a passing test result.

Next: extend the same propagation matrix to Host Property Let and Property Set setter-side ByRef callbacks, then exercise nested handler ownership (intermediate handler versus outer handler) without changing established Resume semantics.
