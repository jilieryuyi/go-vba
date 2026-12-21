
## Windows CI parser-diagnostic follow-up

The Windows native job logs from the in-progress older validation exposed repeated Go parser errors beginning at later test declarations in `internal/interpreter/get_put_file_test.go`. Inspection of the current `main` source traced the cascade to one earlier nested regression test: the malformed-element subtest and enclosing test were not closed after the Binary/Random subtest loop. The missing closures have now been restored, and the nearby comment marker was normalized. This consolidates the existing Binary/Random tests; no test file was added.

- `e0dc1a1c162d79f06c750df788d70eb9f2ce8be2` — restore nested test scopes.
- `290b57012017e3ca4bdd867cabaabe45fc44d5da` — normalize the following test comment.
- CI Run #27306 is queued for the repaired source; syntax/format validation is not yet confirmed.
# 2026-12-21 — Automation CI follow-up

## Plan

- [x] Recheck the latest main-branch Actions runs and distinguish queue state from test evidence.
- [x] Inspect the historical Linux Go 1.23 failure log and extract exact failure diagnostics plus the 10-minute timeout stack.
- [x] Fix the atomic write-lease test double: it embeds a revisioned reference, so its lease must expose the locked revision required by the runtime contract.
- [x] Align the property-put diagnostic assertion with the enriched formatter output, which now includes the parameter name as well as the property-value role.
- [x] Verify the per-commit Actions concurrency change: runs #27293 and #27294 both retain independently allocated jobs; #27293 progressed to Linux and Windows test execution.
- [ ] Revalidate the two test fixes and complete Linux/Windows jobs on the latest commits.
- [ ] Repair remaining AutomationOwnedReference and DispatchReference behavioral failures exposed by actual current-head logs; investigate the transaction cleanup timeout using the recorded stack before changing synchronization semantics.
- [ ] Continue Windows Vet/checkptr unsafe.Pointer audit and validate SAFEARRAY/VARIANT native ownership.

## Exact CI evidence and diagnosis

Historical Actions job #156450673489 reported:

1. The leased test adapter embedded a revisioned DispatchReference, but `leasedAutomationDispatchWriteLease` did not implement `DispatchReferenceWriteLeaseVersion`. Runtime correctly refused to publish through a versioned lease without a locked revision. The test lease now exposes the owner's revision while the lease is open.
2. The property-put formatter returned `raw rgvarg index 0 (parameter "Value", property value)`; the test expected the older shorter string and was stale. The assertion now checks the richer diagnostic.
3. Many AutomationOwnedReference/DispatchReference tests failed, including cleanup order, re-entrant retry, compensation retry, and concurrency cases. A 10-minute timeout occurred in `TestAutomationOwnedReferenceTransactionCommitTransfersAndReleases`. The stack showed Commit releasing an owner while re-entrant test callbacks waited on channels, with other goroutines blocked in transaction/cell operations. This is a real unresolved lifecycle/test synchronization investigation, not considered fixed by the two small test corrections.
4. Historical Windows Vet job #156450673206 reported many `possible misuse of unsafe.Pointer` diagnostics concentrated in Windows-only test helpers, including SAFEARRAY, Invoke, and marshaled-interface tests. Keep these separate from runtime production-pointer audit and repair by reviewing pointer provenance/lifetime rather than suppressing Vet wholesale.

## Progress

- Test-double contract correction: implemented.
- Property-put diagnostic assertion: implemented.
- CI queue isolation: implemented and observed across multiple independent run/job IDs.
- Full validation: pending; the earlier run is historical evidence and not a pass for current HEAD.
- Owned-reference lifecycle, dispatch compensation, Windows Vet: open.

## Commits

- `bd00247764a3bd2de9b42201f946afdf3094a03e` — `test: expose locked revision from dispatch write lease`.
- `f932a170599a64d86b7d8e8bba73bcea7118f9cb` — `test: assert enriched property-put argument diagnostic`.

## Follow-up — re-entrant cleanup retry tests

A further audit found two older test cases that contradicted the implementation's explicit non-blocking cleanup contract:

- The cell-level "SerializesRelease" test expected a concurrent retry to wait for the active Release, although `RetryCleanupStatus` uses `TryLock` and must return promptly.
- The transaction-level "ProcessesReentrantPendingWithoutLoss" test expected a concurrent retry to drain re-entrant work while another transaction cleanup pass was inside an external callback. The transaction cleanup lease intentionally prevents overlapping Release callbacks.

Both tests now assert prompt return during the active pass, verify no duplicate/overlapping Release, and confirm the failed detached owner plus re-entrant pending owner remain queued and are drained in reverse acquisition order by the next retry. The Commit re-entry regression was corrected to the same contract.

Commits:
- `02a7c93615efeb1fb1fd6510baa65250eac003a8` — Commit re-entry test synchronization.
- `3b5fec5ee67286d497d940f933094d52b9100716` — cell and transaction concurrent retry expectations.
- `a68e1544af43f3809929d9491f8cab9e53b2f0e1` — development plan update.

Current validation: Runs #27298–#27301 have independently allocated Linux/Windows jobs but remain queued. Run #27293 is still in progress on its earlier SHA; its Linux job log endpoint currently returns BlobNotFound, so no result is inferred from that missing log. No CI pass is claimed for the new tests yet.

## Additional test-harness correction

A final review of the cell-level concurrent retry test found that the first non-blocking assertion consumed the buffered `secondDone` result, while a later assertion attempted to receive from the same one-shot channel a second time. That would make the test wait until its timeout even though the implementation behaved correctly. The duplicate receive was removed, and the remaining assertions still verify the first retry completes, no overlapping callback occurs, pending cleanup is empty, and subsequent cleanup is idempotent.

- `ec17e33add2306007991f31b189e9c9423356d44` — remove duplicate result-channel receive.
- `411e04bdbbaf74b39fda9521616399cab42c23f7` — update the development plan.
- Validation: Run #27303 (the fixed test commit) is queued. Runs #27293 and #27294 remain in progress on earlier commits; their tests have not yet produced a completed conclusion. No pass is claimed.
