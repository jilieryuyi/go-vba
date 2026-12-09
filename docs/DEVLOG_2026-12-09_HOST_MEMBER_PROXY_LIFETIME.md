# Host member proxy lifecycle audit — 2026-12-09

## Additional unbound proxy constructors found

A source audit of internal/interpreter/lvalue.go found two proxy constructors that did not pass through EvaluationContext.attachProxyRevision:

1. hostMemberCell created a Host member proxy and requested shared revision state directly. It did not set variable.proxyContext, so currentValue, assignValue, and currentDispatchSnapshot could still invoke Host callbacks after Context.Close.
2. classIndexedPropertyCell returned a live VBA class indexed-property cell directly. Its closures call class-instance property accessors, so it also needed the Context lifetime guard.

Both constructors now pass their cells through attachProxyRevision. hostMemberCell no longer requests the shared revision counter independently; attachProxyRevision owns both context binding and identity revision attachment.

## Regression coverage

TestHostMemberCellRejectsCallbacksAfterContextClose checks all three callback paths:
- ordinary Host member read;
- Host member Let write;
- atomic Host member snapshot.

After Context.Close, each operation returns ErrEvaluationContextClosed and the callback counters remain unchanged.

## Related Static reset finding

The previous audit also confirmed that module Static reset has a narrower lifetime boundary than EvaluationContext.Close. Static storage is an Environment, and its dispatch references are bound to that exact Environment. The separate regression test added in the prior change confirms that references from a reset Environment remain invalid even after replacement Static storage is created. A context-wide generation counter is therefore not appropriate for module-only Static reset.

## Commits

- 6cebc3634b3a9d776350b1e956dfbf66ae7e66ea — bind Host member and class indexed-property proxies to Context lifetime.
- 982c5f2cc9131bbd55e5a03282e6780df7772752 — cover Host member read/write/snapshot callbacks after Close.
- 7a09fdba3d5aed02bf498e4520da8182df06885d — cover stale dispatch references after Static reset.
- d8e551941f6725cdaa32d08629f379097c2d40ed — comment formatting cleanup.

## Verification

Tests are committed but have not been executed locally. GitHub Actions has repeatedly produced jobs with runner_id=0 and empty step arrays, finishing within seconds. Logs are unavailable. No successful test run is claimed.

## Next

Audit all remaining external and class property l-value constructors and ensure no direct callback path bypasses attachProxyRevision. Then investigate whether failed Context.Close retries leave any proxy usable during the cleanup-pending interval, preserving the documented teardown callback semantics.
