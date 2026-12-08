# Host GoTo recovery preserves complete Err metadata

Date: 2026-12-09

## Change

Added `TestHostDefaultMemberPartialByRefGoToHandlerPreservesCompleteErrMetadata` in `internal/interpreter/host_member_goto_err_metadata_test.go`.

The test exercises a parsed VBA call to a Host default member with two ByRef arguments. The Host writes the first argument and then returns a mapped Automation error. A caller-side `On Error GoTo` handler captures every public Err field before executing `Resume Next`.

Assertions cover:

- Partial ByRef publication remains visible: the first argument changes, while the second remains unchanged.
- `Err.Number`, `Err.Description`, and `Err.Source` survive transfer to the VBA handler.
- `Err.HelpFile` and `Err.HelpContext` are also preserved, rather than being lost at the Host-to-VBA or handler boundary.
- `Resume Next` exits the active handler state.
- Evaluation-context and Host-owned object cleanup complete.

## Scope

This is a regression test, not a claim of full Host ByRef compatibility. It adds coverage for the complete Err metadata surface on the existing partial-write failure path. It does not establish Microsoft Office differential compatibility.

## Validation

The test commit is `6ae057f1aba4279bb1f1845b11bce9b1448a5215`. GitHub Actions execution must be checked independently. No test pass is claimed until a runner executes the Go test suite and returns usable logs.
