# Host transaction terminal and closed-state conformance

## Changes

Extended the race-safe coordinator test double with an explicit closed state. Its Read, Stage, Commit, and Rollback operations now reject use after a terminal transition or after Close; Close itself rejects a second invocation.

Added `TestHostTransactionRejectsOperationsAfterTerminalStateAndClose`, covering:
- successful Commit followed by rejected Read/Stage/Commit/Rollback;
- successful Rollback followed by rejected operations;
- a typed version conflict followed by rejected operations;
- Close after each terminal outcome, followed by rejected operations;
- duplicate Close rejection.

The test checks the transaction object contract at the adapter boundary. It does not modify production transaction scope state-machine behavior.

## Verification

Not executed locally. The latest Actions jobs have been failing before exposing any runner steps (`steps=null`), so there is no verified Go test result. Required validation: gofmt, `go test ./...`, `go test -race ./...`, `go vet ./...`, and Windows native Automation.

## Commits

- Test implementation: `94f2bf05e7eefe13bfc0ce6de33b01957f77d92e`
- Initial lifecycle fixture and test: `1f43707253b3951217fa95b94ce7ef616973cdb8`
