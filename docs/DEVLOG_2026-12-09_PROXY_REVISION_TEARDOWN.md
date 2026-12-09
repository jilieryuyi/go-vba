# Proxy revision registry teardown — 2026-12-09

## Finding

EvaluationContext.proxyRevisions is keyed by external property identity. Pointer-backed receiver identity keys retain the Host runtime.Object. The registry therefore can keep Host receivers reachable after their property proxies and other context resources have been released.

## Fix

On successful EvaluationContext.Close, clear and nil the proxy revision registry under proxyRevisionMu. The cleanup is deliberately placed at the final successful teardown boundary:

- Failed Close attempts retain the registry so retrying teardown does not lose revision counters while resources are still alive.
- Successful Close releases identity keys and their retained Host receivers.
- The context remains closed after the registry is released.

## Regression tests

- TestEvaluationContextCloseReleasesProxyRevisionRegistry
- TestEvaluationContextFailedCloseRetainsProxyRevisionRegistryForRetry

## Commits

- 1efa43cc0d3142383dd57f51d1a78044180f4733 — release proxy revision identities after successful context teardown.
- da6c44a2a40c307a7ab1c0b232ef38f9bf7f3fc6 — verify success cleanup and failed-close retry retention.

## Verification

GitHub Actions returned no push workflow runs for the test commit. The changes are committed but test compilation and execution remain unverified.

## Next

Continue auditing proxy validity after context teardown and reset boundaries. Ensure stale l-value references cannot dispatch through a closed context, and confirm cleanup behavior for persistent index snapshots and Host object references.
