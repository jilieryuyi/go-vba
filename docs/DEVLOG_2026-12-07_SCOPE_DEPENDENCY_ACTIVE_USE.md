# Automation resource dependency ordering under active use

Date: 2026-12-07

## Review scope

The latest implementation adds `AutomationResourceScope.BeginUse`, `WaitForClose`, `AutomationResource.WaitForClose`, atomic `TransferTo`, and dependency-aware `OwnAfter`. The most recent follow-up also rejects dependency registration after the scope has closed or entered its final close phase, and rejects prerequisites that are no longer registered.

The remaining high-risk boundary is the interaction between a scope close pass waiting for active users and dependency-bearing resources registered by those users.

## Required invariants

1. A successful `BeginUse` lease keeps the scope in its registration phase until the final active lease is released.
2. While Close is waiting for active users, a lease holder may register a resource and declare prerequisites that are still registered in the same scope.
3. The close pass must snapshot the complete post-lease registry; it must not run a dependent cleanup before its prerequisite.
4. If a prerequisite fails cleanup, every transitive dependent remains pending. Independent resources must still be eligible for cleanup.
5. A retry must preserve the original dependency edges and must not run a dependent before all prerequisites have completed.
6. A dependency edge cannot silently become dangling because its prerequisite was closed, disowned, or transferred during the registration/close boundary.
7. `WaitForClose` observers must receive the result belonging to the exact close pass they joined, including dependency-pending errors.

## Deterministic regression scenarios

- Hold a use lease, start Close, then register a prerequisite and a dependent with `OwnAfter`; release the lease and assert prerequisite-first cleanup.
- While Close is waiting on a lease, attempt to add a dependency on a prerequisite that has already been independently closed or removed; assert a stable rejection and no partial registration.
- Build a three-level dependency chain A -> B -> C, make A fail once, and assert B/C remain pending while an independent D is cleaned. Retry and assert A/B/C complete in dependency order exactly once.
- Attach multiple `WaitForClose` callers to the failing pass, start a later successful retry, and assert each waiter observes the pass it originally joined.
- Race final lease release against `OwnAfter` registration repeatedly. The operation must either be fully included in the close snapshot or be rejected without retaining a cleanup callback or dependency edge.

Use barriers and channels rather than sleeps. Run the platform-neutral suite with `go test -race ./...`; run Windows/amd64 native Automation tests separately.

## Verification status

This is a review/backlog record, not a claim that the scenarios above have been implemented or executed. Recent Actions failures have occurred before runner assignment, so no compilation or test result is currently available.
