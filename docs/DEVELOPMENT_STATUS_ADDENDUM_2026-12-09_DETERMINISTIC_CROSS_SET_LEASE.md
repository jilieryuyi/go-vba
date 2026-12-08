# Development status — deterministic cross-set lease exclusion

Date: 2026-12-09

## Change

Strengthened TestAutomationDispatchReferenceDifferentSetsShareAdapterBatchDomainLock in internal/runtime/automation_dispatch_reference_test.go.

The test adapter now signals both entry into the provider and successful acquisition of the shared storage-domain mutex. While set one holds the lease, the test starts set two, waits until it reaches the provider, and verifies set two cannot acquire the domain or finish before set one's lease is released. It then verifies set two acquires successfully and both writes complete serially.

This makes the cross-set lock regression deterministic rather than relying only on goroutine launch order and a final max-active count.

Commits: d9eb39c465aeb7f70e0cbce5ebd5dcd8ecbeee25 and 3f63f856cd0c4275ed2fc2510dceeb33bbc473e3.

## Validation

Not executed yet. No compile, test, or race-detector pass is claimed.
