# Nested Resume Next continuation tail

## Change

When a nested statement stream returns a `resumeContinuationError` to its owning procedure frame, the `On Error Resume Next` path now skips only the failing nested statement and reinserts the remaining nested tail as a block in the procedure's statement stream.

The transfer also restores the suspended GoSub return frames and the saved `With` receiver/cell context. Labels at or after the insertion point are shifted so existing GoTo and error-handler targets continue to identify the same statements.

## Regression coverage

- Verify insertion preserves the order of existing statements.
- Verify the nested tail is retained in order inside one block.
- Verify labels at and after the insertion point are adjusted.
- Verify empty and out-of-range insertions leave the stream and labels unchanged.

## Compatibility boundary

This change addresses the nested-tail loss in the procedure-level `Resume Next` dispatch path. It does not change bare `Resume` retry semantics, Host object AddRef/Release ownership, or the existing borrowed-reference contract of continuation snapshots.

## Verification

The implementation and regression tests are committed. A local Go toolchain is not available in this execution environment; do not treat the tests as passing until a supported Go 1.23 CI runner exposes actual executed steps. Existing CI failures with empty step records are not evidence of a source test failure or a pass.
