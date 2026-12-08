# Development status — cross-domain batch lease close failures

Date: 2026-12-09

## Changes

- Updated `AutomationDispatchReferenceSet.writeBackBatchDomains` so a batch lease Close error or contained Close panic after successful publication cannot leave the set reporting `WrittenBack` while returning an error.
- All acquired domain leases are still closed in reverse acquisition order.
- If release reports an error after publication, every published destination is retained in `compensationPending` in reverse publication order; the implementation deliberately does not attempt a cross-domain rollback while the lock set may already be partially released.
- `RetryCompensation` can restore the captured initial values after release has completed.
- Added deterministic tests for a Close error and a Close panic, asserting failed outcome, all pending obligations, reverse close order (error case), and successful compensation retry.

## Commits

- Runtime handling: `6caa11774197027b63d3a7b12a7c26e9c57f4f49`
- Tests: `c1d5ed554ffae58b51e57f73c3c50ae1f5d662ab`
- Reverse-order deferred compensation fix: `c2227b8bcc0e67f0767031d7d2be2985875ea25e`
- Reverse-order assertion: `50af956b2ae40c7a903990d0d2792e9f4b5d510e`
- Plan update: `d781f1d1ea904053d0e2342b2e8fed7fdd29fbf4`

## Validation boundary

The GitHub Actions runner allocation failure observed on the preceding change did not execute test steps. This change still requires focused package tests, full Go 1.23 Linux/Windows suites, race, vet, and Windows native Automation validation on functioning runners.

## Next

- Test batch write callback panic and compensation callback panic across domains.
- Define the limits of retry when a provider's Close reports failure but may or may not have released its underlying lock.
- Review identity/order callbacks for changes between discovery, acquisition, commit, and compensation.
