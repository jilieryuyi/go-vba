# Development addendum — Environment ancestor diagnostics and retry entry

Date: 2026-12-09

## Implementation

Extended `EvaluationContext.Close` environment teardown diagnostics to retain the labels of child Environments whose cleanup failed or remained pending. When a parent scope is deliberately retained, the Close error now identifies the child dependency responsible for keeping the ancestor alive. Environment pointers are not exposed.

Corrected the Environment phase boundary so retained Environment/Environment-retry tokens do not prevent a later Close call from entering the Environment phase. Those obligations are work performed by that phase; treating them as prerequisites created a retry deadlock. Earlier phases (through PersistentLValue) still gate entry into Environment teardown. The broad pending-obligation predicate likewise excludes Environment-internal retry tokens while earlier-phase callbacks remain fully gated.

## Tests

Added a context-level regression test with a module Environment whose first owned-reference release fails. It verifies:
- Close reports the failing child module Environment.
- The error explains that parent Environment scopes were retained because of that child.
- Neither child nor parent nor context is marked closed after the failed attempt.
- A subsequent Close retries the child, then closes the parent and context.
- The child-owned reference is released exactly once.

## Validation

Changes were pushed to main. The test is committed but has not been run locally; CI status must be checked independently.

## Follow-up

Continue reviewing Static Environment and nested procedure-frame ancestry, especially when multiple failed children share a parent. Ensure diagnostics preserve deterministic ordering and do not overstate a parent as blocked when the only remaining work is owned by that parent itself.
