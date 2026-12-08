# Environment-backed Automation ByRef scope boundary

Date: 2026-12-09

## Regression coverage added

1. A dispatch reference is bound to an Automation cell and receives a staged result. Closing the variable's declaring Environment before WriteBack causes WriteBack to reject with `ErrEnvironmentClosed`. The test verifies that no compensation obligation is created.
2. A reference is resolved through a child Environment but points to a parent-owned variable. Closing the child does not invalidate the reference; successful Automation WriteBack updates the parent variable. Closing the parent remains the actual invalidation boundary.

## Contract clarified

A dispatch reference is owned by the Environment that declares the resolved variable. The lexical lookup Environment is not necessarily the storage owner. This preserves valid parent captures while preventing a closed declaring scope from being accessed by delayed Host ByRef write-back.

## Verification

- Test commit: `d085a1b`.
- Go formatting, compilation, focused tests, race tests, and Windows native Automation are not verified in this environment. The latest GitHub Actions jobs have returned failures without step details; do not infer a source failure or a pass from that metadata alone.
