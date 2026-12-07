# 2026-12-08 — Host Commit failure outside VBA error handler

- [x] Public invocation executes a procedure with `On Error Resume Next`.
- [x] The procedure handles its own runtime error and returns normally.
- [x] Adapter Commit then rejects publication.
- [x] Commit failure remains visible to the caller and is not confused with the handled VBA error.
- [x] Structured outcome reports definite `commit-failed`; no post-dispatch Rollback; Close once.
- [ ] Run gofmt and focused Go 1.23 test.
- [ ] Run full tests, race detector, and vet.
- [ ] Run Windows/amd64 integration matrix.

Commit: `b80fcb1c`. Verification pending.

- [x] Cover both `On Error Resume Next` and `On Error GoTo Handler` + `Resume Next`.

Additional test commit: `5ce379f6`.
