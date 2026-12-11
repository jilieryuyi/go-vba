# Cleanup diagnostic test ownership follow-up — 2026-12-11

## Change

- Audited `internal/interpreter/environment_cleanup_diagnostics_test.go` after the deterministic Static diagnostic-order regressions.
- Added explicit `EvaluationContext.Close()` assertions to the tracked shared-Static alias inventory test, the completed-token diagnostic test, and the lexical-parent-chain inventory test.
- These tests now verify both their diagnostic observations and successful release of the Environment resources they registered or attached. A failed close is reported as a test failure rather than silently leaving test-owned cleanup state behind.
- The foreign-registry identity test was left unchanged because its purpose is to inspect a token owned by a separate context; teardown ownership must remain with that foreign context.

## Validation boundary

- Code commit: `3a2016a660288e8f6ef1a5b0a6af5f79f24208e0`.
- The latest known workflow for the preceding HEAD was run `48753119677` (#23273); both Linux and Windows jobs failed before runner assignment and returned `steps: null`. This is not a Go compilation or test result.
- The new code commit requires its own runner-backed validation. No test pass is claimed.

## Follow-up

- Continue the Static alias and cleanup-token audit, with particular attention to partial progress, reentrant callbacks, and whether every test-created tracked Environment has a deterministic owner and close assertion.
- Keep the full Linux format/test/race/vet and Windows native/cross-compile matrix as acceptance gates.
