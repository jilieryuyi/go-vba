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

## Follow-up — numeric recovery targets and GoSub/Return

- Added interpreter coverage for `On Error GoTo 900` and `Resume 200`, proving numeric labels are accepted as handler and recovery targets.
- Implemented lexer/parser support for the VBA `GoSub label` and `Return` statements. The AST already defined these statement types; this change completes their dispatch and execution path.
- Added a procedure-local LIFO GoSub return stack to the execution loop. GoSub resolves symbolic or numeric labels, pushes the statement after the call, and Return restores that continuation. Return without an active GoSub reports a clear control-flow error.
- Tests cover parsing, numeric GoSub target, caller continuation, nested GoSub calls, and invalid Return.
- Commits: `28c8120fd2e3cdf729edbad81bf5caa93e8b84ce`, `348c0feb0c7d65769ecc82009196ebf0b06b6660`, `f90f4f5cfc6eb72cbfb9528e28d66de5af71782f`, `483897073e4daa54a422a8cbd48c57e0650e5694`, `4dcce40f1a37569cb17e0697ee0f9d664579dd1d`, `cf570c6187f8aa6debe07014e299cfb45de97907`, `a0efdf1f5733104c34b3fa0dc0c096c15f97f455`, `4e62494d157e0e87c8ad4f7db85ff2d49d0af44f`.
- CI status: the latest Actions run still fails before runner allocation (`runner_id=0`, `steps=[]`); no Go test execution or pass is claimed.

## Follow-up — GoSub and error-handler interaction

- Added integration tests for an error raised inside a GoSub target, handled by the procedure's `On Error GoTo` handler with `Resume Next`; execution must continue inside the GoSub and then return to its caller.
- Added nested GoSub recovery coverage to ensure both inner and outer return addresses survive the handler transfer and resume.
- These tests specifically exercise the interaction between the procedure-local GoSub LIFO stack and the existing resume state machine; no interpreter behavior was changed in this pass because the stack remains owned by the enclosing execution loop.
- Test commit: `ff494bde8351f92316dd125aaf118e5593ef7d36`.
- CI remains unverified until an Actions runner actually executes the Go test steps.

## Compatibility correction — On Error GoTo -1

- Rechecked the behavior against the normative Microsoft VBA language specification, MS-VBAL §5.4.4.1. Its grammar permits `On Error Resume Next` or `On Error GoTo statement-label`; numeric label 0 disables the policy. It does not define `On Error GoTo -1`.
- The earlier parser comment and follow-up implementation incorrectly borrowed the VB.NET `On Error GoTo -1` extension. Removed that mode from the AST/interpreter and restored a parser diagnostic for this syntax. The VBA-specific documented forms remain `On Error GoTo line`, `On Error Resume Next`, and `On Error GoTo 0`.
- Added a parser regression test rejecting `On Error GoTo -1` under the VBA grammar.
- Correction commits: `2c4a58379f274ecc3cf5c40b4e69e1b90a28ab6f`, `255977035312786265aa9c2985ed3bc05668fc08`, `4d12cdfc559d520c1c858a9de7b2966a4256b19c`, `90ceb1b26efc418c5161bdaf3adfe107394b4559`, `e84f061e1a146a3f4b1de6f101f426ad12d60350`.
- Normative reference: Microsoft [MS-VBAL §5.4.4.1](https://learn.microsoft.com/en-us/openspecs/microsoft_general_purpose_programming_languages/ms-vbal/e2561165-c99a-444b-8bc0-be60a196867a).

## Compatibility correction — normative On Error GoTo -1 support

- Correction to the immediately preceding compatibility note: the Microsoft VBA language specification MS-VBAL §5.4.4.1 explicitly includes `("GoTo" (statement-label / -1))` in the grammar. The earlier removal of `On Error GoTo -1` was incorrect; it confused the VBA normative grammar with the VB.NET documentation and must not be retained.
- Restored a distinct AST mode `OnErrorReset`, parser recognition for the exact `-1` form, and interpreter behavior that clears the current Err/active-handler state while retaining the configured procedure error policy. `On Error GoTo 0` remains a separate operation that disables the policy.
- Added parser coverage distinguishing -1 from 0 and interpreter coverage proving the configured handler can handle a subsequent error after the reset.
- Also mapped the standard trappable error 3, `Return without GoSub`, to the runtime catalog and made the interpreter return the canonical runtime sentinel.
- Commits: `12cba11e85d790def9d7cd4dff1b376df5a3e9d5`, `49009f6caa2805aaca45f682b5023e37068077fc`, `4383ef0892b38424c1cc7320f5a64645eba87d35`, `765f94d4240d9b6cc142d5c5920a64e5d30a6b6e`, `84fb7887c065bb390e97ed02aed5f2d7f8de76ba`, `08f255f48ed395eb977be1d16980d3cf33aaf565`, `737a4d37d4c3fc3c306da96201517cc8c5879af4`, `3d869e16bab5e4e99893efd30637a4985f01a3ac`, `fe7277e7c75dab3fcd89bee81c2a98e5b8e408a0`, `55f239d5e1dd5e1f3489b06718c74c47eae83843`.
- Normative source: https://learn.microsoft.com/en-us/openspecs/microsoft_general_purpose_programming_languages/ms-vbal/e2561165-c99a-444b-8bc0-be60a196867a
