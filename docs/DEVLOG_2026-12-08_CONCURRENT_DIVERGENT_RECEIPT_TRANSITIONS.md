# Concurrent divergent mutation receipt transitions

Date: 2026-12-08

## Change

Added `TestFileMutationReceiptStoreConcurrentDivergentTerminalTransitions`.

The regression initializes one durable `Applying` receipt, then races independent file-store instances attempting to append two different terminal outcomes for the same mutation: `Applied` and `Conflict`.

The required invariant is exactly one successful terminal publication and one receipt conflict. Reopening the journal must yield exactly the terminal outcome that won publication; the losing transition must not overwrite or append after it.

## Why this matters

The journal uses an immutable version file and atomic no-replace hard-link publication as its cross-process compare-and-save boundary. Existing coverage exercised concurrent identical saves. This test covers the complementary case where concurrent writers disagree about the terminal result.

## Validation status

The regression is committed but has not been executed in this environment. It must not be reported as passing until a Go runner executes it. Required follow-up remains:

- Run the focused receipt-store tests and `go test ./...`.
- Run `go test -race ./...` and `go vet ./...`.
- Add a true multi-process test and crash injection around temp-file sync, link publication, and directory sync.
- Integrate durable receipts with the Host mutation recovery executor, including side-effecting Invoke idempotency.
