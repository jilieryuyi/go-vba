# Intermediate Host setter handler ownership

Date: 2026-12-09

Added `internal/interpreter/host_member_intermediate_setter_handler_test.go`.

The test forwards a caller's Long variable ByRef through an intermediate VBA procedure into an external indexed Property Let. The Host callback mutates the live reference and then returns a mapped Automation error.

Unlike the earlier outer-handler cases, the intermediate procedure installs its own `On Error GoTo` handler. It captures Err.Number, Description and Source, executes `Resume Next`, continues the procedure, returns to the caller, and allows the caller to continue as well.

Assertions cover:
- Intermediate procedure owns and consumes the callback failure.
- The completed ByRef mutation remains visible to the original caller.
- Resume Next continues at the statement following the failing Property Let.
- The caller continues after the intermediate procedure returns.
- PropertyPut dispatch is issued once and handler state does not leak.

Commit: `a400e551f35e15ba5249947f05f7fd1e17f2c44e`.

CI verification must be checked separately; this commit does not imply a passing test.
