# Development status — pinned cross-domain ByRef domain resolution

Date: 2026-12-09

## Runtime change

- Cross-domain batch coordination now records the resolved `automationDispatchWriteBatchDomain` for each binding during the initial planning pass.
- Revision validation, forward publication, and in-lease compensation use that pinned domain object rather than calling `DispatchReferenceWriteBatchIdentity` again.
- This prevents a mutable or stateful provider identity callback from redirecting a binding to another domain, making a valid domain appear missing, or changing the target lease between planning and commit.
- The pinned association is also used for compensation, so the rollback path follows the exact lease selected for the forward write.

## Regression coverage

- Added a test provider whose batch identity changes after its first callback.
- The test verifies that each provider's identity callback is invoked exactly once and that both cross-domain writes still reach their intended storage locations.
- The existing close-failure, panic, reverse-order compensation, and retry tests remain in place.

## Commits

- Runtime: `aff3d593568d77a3151696eecc33ef4723ff085b`
- Regression test: `bc55c6577bcd547e32fc7cd9b8c88c2ca03d68bc`
- Plan: `35bc5ed4bb83a26181e47b384daee42f1dd39dbb`

## Validation boundary

No successful test execution is claimed. The recent GitHub Actions runs failed before job steps began because hosted runners were not allocated. Focused runtime tests, complete Go 1.23 Linux/Windows suites, race, vet, and Windows native Automation validation remain required.

## Next

- Verify lock-order callbacks are also snapshotted and not re-entered.
- Reject providers that advertise inconsistent domain identity/order relationships.
- Add fault injection for batch write Panic and compensation Panic.
- Define and test compensation behavior when a provider's Close returns an error but its actual lock-release state is unknown.
