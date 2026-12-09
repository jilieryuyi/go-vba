# Development addendum — activation frame parent ownership edge

Date: 2026-12-09

## Finding

A lifecycle audit found that procedure activation creation initially registered each frame as a child of the caller/module Environment, then later assigned `frame.parent = staticEnvironment` directly after resolving procedure Static storage. Name lookup therefore followed the Static Environment, but the teardown ownership graph still registered the frame under the original parent. The two graphs could disagree, allowing an ancestor Close to reason about the wrong child relationship.

## Fix

- Added `Environment.attachToParent`, which atomically installs the lexical parent pointer and the parent's child-ownership entry.
- Procedure frames are now created detached after argument count/signature checks and are attached to their actual procedure Static Environment only after Static storage resolution.
- The direct parent-pointer mutation was removed.
- If attachment fails because the Static parent is closing or expired, procedure execution returns a contextual error and the activation's deferred cleanup still runs.

## Regression

Added `TestEnvironmentAttachToParentKeepsLexicalAndTeardownGraphsConsistent`. It verifies that the frame is absent from its former parent, present in the Static parent's child registry, blocks Static-parent teardown while active, and allows parent teardown after the frame closes.

## Validation

Changes are committed to `main`. CI status must be checked for the exact test commit. No local Go execution was available in this session; do not treat the regression as passing until the Go 1.23 job provides an actual successful result.

## Next

Audit every direct assignment to `Environment.parent` and every child registry mutation. Then exercise procedure Static ownership for standard modules, class instances, and context-level procedures, including failed Static reset and repeated EvaluationContext.Close.

## Follow-up regression coverage

A second test, `TestEnvironmentAttachToParentRejectsReparentingAndExpiredParents`, now verifies two failure contracts:

- A frame already owned by one parent cannot be silently reparented; the original ownership edge remains intact and no second edge is created.
- Attaching to a fully closed parent returns `ErrEnvironmentParentClosed` without mutating the detached frame, which remains independently closable.

These checks cover both successful attachment and the two important rejected-attachment paths.

## CI observation for follow-up test commit

The follow-up test commit `f96a9dad8d67a4619565b19a56388f3959de63a0` produced workflow run `48251196097` (Go, run 18595). Both `Test (Go 1.23)` and `Windows native Automation (Go 1.23)` reported failure. The Jobs API exposed neither step details nor log URLs, so the cause is not diagnosable from the available run metadata. The implementation and tests remain unverified until actionable CI logs or a local Go 1.23 run are available.
