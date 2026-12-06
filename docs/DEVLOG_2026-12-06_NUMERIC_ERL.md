## 2026-12-06 continuation — numeric line labels and VBA Erl semantics

- Added an explicit `NumericLine` marker to AST label statements, keeping ordinary symbolic labels distinct.
- The parser now accepts numeric line labels in the common VBA forms `10 Print "value"`, `20: x = 1`, and a standalone numeric label line.
- Added `NodeBase.ErlLine` metadata and parser propagation so each statement retains its effective numeric VBA line number. Nested block bodies inherit an enclosing line number; nested numeric labels override it only within their parsed block. Inline If bodies receive the same metadata.
- Changed interpreter error recording to read the annotated numeric line from the failing statement, not the physical source line. Thus an unnumbered statement reports Erl=0 unless it is governed by a preceding numeric line label.
- Nested Resume continuation wrappers preserve the inner statement's numeric line when an error crosses a block boundary.
- Tests cover numeric labels with/without colons, standalone labels, symbolic labels, `GoTo` numeric targets, `On Error GoTo` numeric handlers, `Resume` numeric targets, nested inheritance, explicit inner labels, and unnumbered code returning zero.
- Added numeric recovery-target tests in `internal/interpreter/err_object_test.go`: commit `28c8120fd2e3cdf729edbad81bf5caa93e8b84ce`.
- Follow-up regression tests: `de057c6476234d248488f606e6e50e2a82fdc861` and `f4df1586551bfafa8c9661e3dc54fbe2a0e9c5b1`. The GoTo test also resumes past the handler after recovery (`83e2351bdcae325b54bfd06f6b5a27978ba2e9a9`).
- Implementation commits: `fd8fb861e6400b507e110e235cf924cb4a96cd10`, `0d862aca327185adcbc99e5b8b1dfe07ba98438a`, `4ff556183ef262d9c11713c8a6c782157a5f8d9d`, `fca7df2edf42f234832b2a5f751dc50746538063`, `613b569dbe19144d4ebb44b37004ee7632b8cfb1`, `981afb3ab2c2bf4425ac468cc65f98883570581f`, `5fcc71850db71782af48ed109af5080bd90d2f34`, `3a2dfab52aac0dfd891d75ceaeb0d977b53d135f`, `5624c3eb9c5108d612e6416c98d10063fb4969df`, `ec3e05fc163be896c7402033482520c6ec5e1494`, `fe6d6dcac3ea0473101214fa4e751b0d6f2fa230`.
- Verification: CI execution pending. Previous runs failed before runner allocation (`runner_id=0`, no steps); no test pass is claimed.
