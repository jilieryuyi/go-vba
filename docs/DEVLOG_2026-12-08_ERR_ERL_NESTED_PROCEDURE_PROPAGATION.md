# 2026-12-08 — Err.Erl across nested procedure error propagation

## Regression coverage

Added `TestErrErlPreservesFailingCalleeLineAtCallerHandler` in `internal/interpreter/err_object_test.go`.

The callee raises error 741 on numbered line 100. The caller invokes it from numbered line 200, catches the unhandled callee error in its own `On Error GoTo` handler, and reads `Err.Erl`.

The required result is 100, not 200: Err.Erl identifies the original failing statement, even when the error is transferred across a procedure boundary. The test also verifies Err.Number remains 741 and the procedure activation stack is restored.

No production behavior was changed; this is a focused compatibility regression for the existing continuation/error-line propagation path.

## Verification

Commit: `74d71ddc`. Committed but not executed. No gofmt, focused/full tests, race, vet, or Windows/amd64 pass is claimed.
