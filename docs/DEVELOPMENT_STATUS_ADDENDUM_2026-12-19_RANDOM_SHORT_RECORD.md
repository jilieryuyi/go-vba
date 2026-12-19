# Random Put short-record remainder semantics — 2026-12-19

- [x] Compared normative MS-VBAL wording with Microsoft VBA language reference.
- [x] Corrected comments that incorrectly attributed existing-buffer preservation to MS-VBAL.
- [x] Retained existing behavior: preserve existing tail bytes, provider-defined extension bytes, and advance to next record boundary.
- [x] Existing tests already cover short payloads, record boundaries, extension, and overrun errors; no redundant tests added.
- [ ] Capture actual VBA runtime behavior for pre-populated records and extension beyond EOF.
- CI: latest prior code run #25656 (`50505422144`) remains queued for both Go 1.23 and Windows native Automation jobs; no logs/steps, so no pass/fail result. The comment-only code change is commit `b530c30e`; plan commit `3830b016c535a3cbde614a349eb9e488e34fbfaa`.
- This is a semantics/documentation correction, not a claim of full Random Put protocol coverage.
