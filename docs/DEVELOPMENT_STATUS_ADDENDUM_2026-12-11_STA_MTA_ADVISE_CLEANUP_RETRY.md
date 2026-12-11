# Apartment-bound failed Advise cleanup retry and CI runner evidence — 2026-12-11

## Implementation recorded

- Added `RetryAdviseCleanup(*NativeAutomationAdviseError)` on both `NativeAutomationSTA` and `NativeAutomationMTA`.
- The retry API routes the retained cookie/subscription through the originating apartment's `UnadviseEventSubscription`; callers no longer need to invoke the low-level subscription cleanup on an arbitrary thread.
- Windows/amd64 STA and MTA regression paths now use the apartment-bound retry helper after a failed Advise that returned a nonzero cookie.
- The error remains discoverable through `errors.As` despite the public wrapper's `errors.Join`; the cleanup subscription retains its active-subscription reservation until Unadvise succeeds.
- Implementation: `1eaeda3fc78de87b4fe92d35ddfdf4cc64a4616a`; test integration: `7a542258d73c8d22a86acafcc8f4f62d482249c6`; documentation index: `ecb71167cfc9e6bffacd6b562c08747096700557`.

## Validation evidence

- Push workflow run `48723849059` (run #22977) completed with failure for both `Test (Go 1.23)` and `Windows native Automation (Go 1.23)`.
- Jobs API returned `steps: null` and `logs_url: null` for both jobs. There is no evidence that a runner executed formatting, compilation, tests, race checks, vet, or Windows native tests.
- No local Go toolchain execution is available in this work session. Therefore no test or formatting pass is claimed. This is a runner/startup observability failure, not a source-level test failure diagnosis.

## Next acceptance boundary

1. Recover actionable runner allocation/logs and run the complete CI matrix on the exact source commit.
2. Add an end-to-end regression through `SubscribeAutomationEvent` for failed Advise with a returned cookie, retry failure followed by retry success, and STA shutdown racing cleanup.
3. Verify that ConnectionPoint and Event Sink owners remain retained until the failed-Advise cookie is successfully removed; assert all COM calls execute on the source STA.
4. Continue auditing partial event-source setup rollback and teardown for single-STA transaction boundaries.

No Office server interoperability is established by fake COM vtable seams; Office/VBA differential validation remains separate.
