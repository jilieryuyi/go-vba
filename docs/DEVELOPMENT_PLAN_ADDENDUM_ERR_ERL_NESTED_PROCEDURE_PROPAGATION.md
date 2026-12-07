# Development plan addendum — Err.Erl nested procedure propagation

## P10-ER-07: Preserve original Err.Erl across procedure boundaries

**Status:** regression committed; execution pending.

- [x] Numbered failing statement in nested callee.
- [x] Error propagates to caller's enabled handler.
- [x] Caller observes original callee line through Err.Erl.
- [x] Preserve Err.Number and restore procedure activation state.
- [ ] Focused Go 1.23 test passes.
- [ ] Full tests, race detector, and vet pass.
- [ ] Windows/amd64 integration matrix passes.

Test: `internal/interpreter/err_object_test.go`

Devlog: `docs/DEVLOG_2026-12-08_ERR_ERL_NESTED_PROCEDURE_PROPAGATION.md`

Commit: `74d71ddc`.
