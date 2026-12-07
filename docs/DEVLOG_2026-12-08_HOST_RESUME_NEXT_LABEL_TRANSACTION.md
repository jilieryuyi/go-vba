# 2026-12-08 — Resume Next and Resume label with Host ByRef transactions

## Resume Next

Added `TestHostTransactionCommitsAfterResumeNextSkipsOnlyFailingStatement`.

The Host-backed ByRef value is incremented before a division-by-zero statement. The error handler uses Resume Next. Assertions verify the failed statement remains unexecuted, the following assignment runs, the earlier increment is not replayed, and the transaction commits exactly once.

## Resume label

Added `TestHostTransactionCommitsAfterResumeLabelTransfer`.

The handler uses `Resume Recovery`; assertions verify execution reaches the named label, the recovery assignment executes, the earlier ByRef mutation remains exactly once, and the transaction commits exactly once.

## Commit and verification

- Test commit: `40ccdaaaf284e548f3091ff16ac31a723ddb7f37`.
- Tests have not been executed; no pass is claimed.
- Required validation: gofmt, focused tests, `go test ./...`, `go test -race ./...`, `go vet ./...`, and Windows/amd64.
