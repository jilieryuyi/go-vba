# Resource dependency ownership invariant checks

Date: 2026-12-07

## Change

Added `internal/runtime/automation_resources_ownership_invariant_test.go`.

The reusable `assertAutomationResourceOwnershipInvariant` helper checks a quiescent multi-scope snapshot and verifies:

- no scope registry contains nil or duplicate resource pointers;
- every registered resource points back to exactly that owning scope;
- a registry does not retain completed resources or resources without cleanup callbacks;
- every unfinished prerequisite edge stays within the dependent's owning scope and the prerequisite remains registered there;
- completed prerequisites may be detached, because successful cleanup discharges the dependency obligation.

The lifecycle regression exercises the invariant before transfer, after a rejected partial transfer, after a successful complete-group transfer, while a failed root cleanup leaves the dependency chain pending, and after retry succeeds.

## Verification

Committed but not executed in this environment. Do not treat this as a passing test until a Go runner executes it. Recent Actions jobs have failed at runner allocation (`runner_id=0`, no steps).

## Next

Extend the invariant to stress operations after randomized ownership transitions, and audit whether native Automation synchronous invocation should acquire a scope lease internally rather than relying on caller discipline.
