# Devlog — multi-cell Commit conflict cleanup order (2026-12-07)

## Change

Added `internal/runtime/automation_owned_reference_conflict_cleanup_order_test.go`.

The regression begins a transaction over two owned reference cells, stages replacements for both, then advances one source cell before Commit. Commit must reject the stale snapshot and clean up every transaction-private owner without publishing either staged replacement.

The expected release sequence is:

1. staged value for cell B
2. staged value for cell A
3. begin-time snapshot for cell B
4. begin-time snapshot for cell A

This is the reverse of acquisition order and must remain deterministic even when Begin receives the cells in reverse order. The test also checks that the conflicting external write remains visible, the other cell remains unchanged, and no failed cleanup obligation is left pending.

## Verification

The test is committed, but no workflow run was returned for the commit at the time this note was written. No Go formatting, compilation, unit-test, race-test, or vet result is claimed.

## Next

Continue with transaction lifecycle fault injection: partial Begin construction where snapshot acquisition/cleanup itself fails, then audit the interaction between concurrent RetryCleanup and Commit's post-publication cleanup. Preserve the rule that callbacks execute outside transaction and cell locks, and that a failed release remains owned by exactly one retry path.
