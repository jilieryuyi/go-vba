# Development status addendum — cleanup callback handoff barriers

Date: 2026-12-09

## P10-17 — implementation

A lifecycle gap was found in the context teardown pipeline: an Environment-owned object's Release/Close callback can transfer a fresh Host lease, enumerator, transaction, clone, Variant, procedure-frame, or l-value cleanup obligation back to EvaluationContext. The previous final-state check detected newly queued work, but only after later Static/module/root environments could already have been released.

Implemented:

- Added a shared hasPendingCleanupObligations predicate covering every context-owned retry queue.
- ResetAllModuleStaticLocals now refuses to start while prior cleanup obligations remain pending.
- While resetting module Static scopes, it stops after a Release callback hands new work back to the context. The just-closed Static entry is removed; unvisited Static entries remain registered for the next pass.
- EvaluationContext.Close skips Static reset when earlier cleanup phases hand off fresh work.
- Module environment teardown stops at the first newly handed-off obligation and preserves all not-yet-closed module/root parent scopes.
- Context-level Static teardown likewise stops and retains the parent chain when a callback hands off new work.
- Independent cleanup is allowed to proceed only while no newly handed-off obligation has appeared; the implementation deliberately uses a conservative barrier because callbacks do not yet carry explicit dependency tokens.

Added internal/interpreter/context_cleanup_handoff_dependency_test.go:

- The first Static environment's Release callback registers a new Host lease cleanup obligation.
- A later Static environment must remain registered and unclosed during that pass.
- Module and root owned references must remain alive.
- The next Close drains the transferred callback, then closes the remaining Static, module, and root environments exactly once.

## Validation status

The changes and regression test are committed. No local Go compiler/test runner was available through the connected GitHub operations, and the queried GitHub Actions commit-run endpoint returned no workflow runs. Therefore no gofmt, go test, race, vet, or platform test pass is claimed. CI validation remains outstanding.

## Remaining

- Add equivalent coverage for callbacks that enqueue procedure-frame, Variant, enumerator, and transaction cleanup.
- Add context-level Static callback handoff and module-variable callback handoff tests.
- Review ResetModuleStaticLocals for the same handoff barrier; the current change covers ResetAllModuleStaticLocals, which is used by context teardown.
- Replace conservative phase barriers with explicit dependency tokens only if the ownership graph can be represented without losing retryability.
- Run focused/full/race/vet/gofmt and Windows Automation validation.
