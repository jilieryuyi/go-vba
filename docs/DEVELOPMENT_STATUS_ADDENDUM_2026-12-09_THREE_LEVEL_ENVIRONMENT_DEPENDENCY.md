# Development addendum — three-level Environment dependency chain

Date: 2026-12-09

## Change

Added a three-level lifecycle regression to `internal/interpreter/context_close_multiple_child_blocker_diagnostics_test.go`.

The test models the project/root Environment, a module Environment, and a procedure/activation Environment. It deliberately invokes Close from the root downward before retrying the leaf, and verifies:

- Parent-first Close does not bypass descendant ownership.
- Each ancestor remains open while its direct child is incomplete.
- A failed leaf release remains retryable without releasing either ancestor.
- Retrying the root while descendants are still pending remains blocked.
- Once the leaf succeeds, the module and root scopes can close in dependency order.
- The leaf cleanup is attempted exactly twice and the root-owned resource is released exactly once.

This complements the sibling aggregation tests: sibling coverage checks breadth; this test checks transitive depth and out-of-order Close calls.

## Validation

Committed to `main`. No local test execution was available in this session. GitHub Actions must be checked for this exact commit; do not infer passing status from source submission.

## Next

Audit whether all Environment construction paths register parent-child edges consistently, especially procedure frames, Static storage, class-instance scopes, and project/module scopes. Add constructor-path tests before changing the teardown implementation.
