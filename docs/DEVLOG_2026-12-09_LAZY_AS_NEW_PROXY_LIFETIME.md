# Lazy As New proxy lifecycle audit — 2026-12-09

## Finding

A repository-wide continuation of the callback-cell audit found one remaining Context-owned callback cell outside the LValue and Class runtime constructors: `EvaluationContext.declareAsNew`.

The lazy `As New` cell installs `readValue` and `writeValue` callbacks. Reads can construct a class instance and writes can replace the owned object reference. The cell was previously stored directly in its Environment without a `proxyContext` lifecycle guard. A retained cell reference could therefore reach those callbacks after the owning EvaluationContext had been closed or while teardown was pending.

## Fix

The lazy cell is now created through `c.attachProxyRevision`. Its ordinary read/write entry points therefore reject stale access with `ErrEvaluationContextClosed`, consistent with other Context-owned callback proxies.

## Regression test

Added `TestLazyAsNewCellRejectsCallbacksAfterContextClose`. It retains the As New cell, closes its Context, then verifies that both a lazy read and a Set assignment are rejected by the Context lifecycle guard.

## Commit

- 9fc40436bfbbd9768d4ca188e4ec6a09eda80842 — bind lazy As New cells to Context lifetime.
- ff2bb4b39a676ade8b723be9a06de56b883a7c42 — add the retained lazy As New cell regression test.
- d9f2c17b77f82df89a9b379d226249d80fa74f06 — record this audit.

## Lifecycle boundary

This does not change the owner Environment's close semantics or introduce a global generation counter. The proxy remains tied to its owning EvaluationContext; Environment.Close and module Static reset continue to invalidate references through their existing narrower Environment ownership rules.

## Verification

The regression test is committed but has not been executed locally. GitHub Actions is still being monitored for runner provisioning; previous runs terminated with `runner_id=0` and no steps, so those failures do not establish a test result.

## Latest workflow observation

Run `48195171778`, triggered by the regression test commit, completed with both jobs reporting `runner_id=0`, zero steps, and failure conclusions. Neither job reached a runner, so no test execution result is available.
