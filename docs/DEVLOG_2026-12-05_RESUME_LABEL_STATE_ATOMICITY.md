# Resume Label recovery-state atomicity

Date: 2026-12-05

## Change

A named `Resume label` previously consumed the saved nested-statement, retry, and loop continuations before checking whether the label existed in the current procedure-level statement list. If the target was missing, execution returned a label-resolution error after irreversibly discarding the saved recovery state.

The execution loop now resolves the target first. Only a valid target proceeds to consume the saved continuations and transfer the program counter. An invalid target leaves all pending recovery state untouched and does not invoke the loop continuation.

## Regression coverage

`TestInvalidResumeLabelPreservesPendingRecoveryState` seeds all three recovery slots, executes a `Resume` to a missing label, and verifies:

- the missing-label error is returned;
- nested Resume Next and plain Resume retry statements remain available;
- the loop continuation remains installed;
- the loop callback is not invoked.

## Commits

- Runtime fix: `292259bf15581e8ef5695f1fe1ae5c2a1966beb2`
- Regression test: `886f3affc511513c1521f192408cb45af1308816`
- Handoff: `2d646ebe60c70321bb08eacd868c5508bcfd1be9`

## Verification

The commits are present on `main`. No Go test execution has been confirmed for this change. Do not treat the regression test as passed until a workflow job actually starts on a runner and reports its steps/results.
