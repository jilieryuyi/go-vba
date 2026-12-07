# Variant cleanup panic isolation — 2026-12-07

Added `TestVariantCleanupDrainRetainsOnlyPanickingLeafForRetry` to `internal/runtime/variant_cleanup_drain_concurrency_test.go`.

The test queues two independently owned Host references. The later-acquired reference releases successfully; the earlier reference panics during Release. It verifies that:

- the panic is converted into a cleanup error at the rollback boundary;
- the successfully released sibling is removed from pending cleanup;
- only the failed leaf remains pending;
- retrying after the Host callback becomes healthy releases that leaf;
- the successful sibling is never released a second time;
- pending/draining state returns to empty/idle.

This covers a multi-leaf failure boundary that is distinct from a panic in a single close-state test: the cleanup queue must preserve successful progress while retaining only the failed ownership leaf.

Code changes: `f49898ddb2f9df2c6606d10926e15154addd638e`, followed by import formatting commit `046bc7f630939b974da5a41f1bad7422f7c2b781`.

CI investigation: workflow `.github/workflows/ci.yml` explicitly runs formatting, `go test`, race tests (Linux), and `go vet`. The recent failed run's Jobs API returns zero steps and the job-log endpoint reports BlobNotFound. Therefore the available run metadata does not identify a source-level failure; it appears the jobs did not expose execution logs. No local Go test execution was available in this GitHub-only session.
