# 2026-12-10 — Environment cleanup dependency follow-up

## Scope

The latest sibling Clone Rollback regression covers two child Environments sharing one managed parent, including asymmetric retry success and failure. It verifies that the parent remains pending until every child retry token is discharged.

The next implementation batch is deliberately focused on the remaining lifecycle boundary rather than adding another broad abstraction.

## Next work

1. Exercise concurrent retry attempts for distinct child cleanup tokens while the shared parent remains managed by the same EvaluationContext.
2. Verify that a child retry which panics or returns a joined cleanup error retains only its own token and does not release a sibling's dependency.
3. Verify parent teardown is admitted only after the dependency ledger reaches zero, including repeated Close calls after partial progress.
4. Audit token transfer and dependency removal for idempotency when cleanup callbacks re-enter Context.Close.
5. Run the focused interpreter tests, full Go 1.23 suite, race detector, vet, and Windows Automation on runners that actually initialize.

## Validation status

This document records the next test boundary only. It does not claim that the listed tests have been implemented or executed. Current repository history contains lifecycle regression commits, but the available CI runs have repeatedly terminated before runner initialization; no successful Go test or race result is inferred from those runs.

## Architectural constraint

Environment and EvaluationContext own interpreter/runtime state and cleanup obligations. The Office kernel remains external. Any future Office/COM integration must enter through the Host adapter boundary and must not move Office document-model responsibilities into the VBA runtime.
