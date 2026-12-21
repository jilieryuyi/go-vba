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
