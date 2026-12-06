# P10 execution and verification backlog

Date: 2026-12-06

This document consolidates the next implementation batch after the 2026-12-06
Resume, recursive ByRef, nested Property accessor, and object-identity
regressions. It is an execution checklist, not a claim that the listed behavior
has passed conformance tests.

## Current evidence boundary

The latest source changes include end-to-end interpreter regressions for:

- caller Resume retry of indexed Property Let and Property Set;
- re-evaluation of nested indexed Property Get expressions on retry;
- recreation of object-valued Property Get results on retry, with both the
  first and successful objects retained and inspected independently;
- recursive ByRef aliases and completed writes surviving error propagation;
- independent recursive procedure error-handler frames and nested accessor
  handler propagation.

The latest recorded Actions attempts failed before runner allocation and
exposed no job steps or test logs. Consequently, none of the recent pending
regressions should be described as test-verified solely on the basis of those
workflow conclusions.

## Batch A — make the error-handling contract executable

1. Run focused tests for every newly added Resume / Property / recursive
   ByRef regression as one batch.
2. Run gofmt checks, `go test ./...`, and `go vet ./...`.
3. Preserve the first actionable failure with package, test name, and complete
   diagnostic output; do not paper over failures by weakening assertions.
4. Audit the VBA language baseline before changing semantics. In particular,
   keep VBA `On Error GoTo 0` distinct from VB.NET's `On Error GoTo -1`.
5. Verify the public Err state, active-handler state, Resume cursor, GoSub
   return frames, procedure frames, and execution depth independently.

Acceptance: an actual runner executes the commands and publishes usable logs;
all focused and full-suite checks pass. A queued workflow or a job that fails
before runner allocation is not evidence.

## Batch B — close Resume retry boundary cases

1. Cover retry after a nested callee's active handler raises a second error.
2. Cover nested Property Get evaluation followed by an outer Property Let/Set
   failure, including the distinction between retained ByRef side effects and
   expressions that must be re-evaluated.
3. Cover object-valued getter results retained by multiple references, without
   conflating interpreter object identity with native COM reference counting.
4. Cover repeated failures during a retry and confirm that the correct
   procedure-local handler receives each subsequent error.
5. Verify all recovery paths restore caller state exactly once, including
   nested GoSub return cursors.

Acceptance: each behavior has a focused regression, and the tests assert both
observable VBA values and internal frame/handler cleanup.

## Batch C — Host Adapter transactional boundary

1. Exercise scalar and array ByRef snapshots with version conflicts.
2. Verify aliases to the same host storage remain aliases throughout a call.
3. Verify failed writes leave the host value unchanged, while already
   committed writes follow the documented transaction policy.
4. Verify panic containment and cleanup-error aggregation do not hide the
   original invocation error.
5. Keep SAFEARRAY / VARIANT ownership tests distinct from portable value-model
   tests; add real Windows OLE Automation execution evidence before claiming
   native compatibility.

Acceptance: portable tests pass on the normal Go runner; Windows-specific
native behavior is backed by an actual Windows run with visible test steps.

## Batch D — release and handoff discipline

For each implementation batch:

- update the relevant development status and compatibility notes;
- add a focused devlog only when it records a distinct behavior or design
  decision;
- link the test to a stable task ID in the development plan;
- record exact runner IDs and command outcomes;
- state unresolved behavior explicitly instead of inflating compatibility
  percentages.

## Scope constraint

GoVBA remains a VBA language runtime. It must not reimplement the user's
existing Go Office document kernel. Office object-model integration belongs
behind a later adapter boundary.
