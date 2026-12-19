# UDT fixed-length String DBCS boundary — 2026-12-19

- [x] Audited fixed String UDT field and fixed String array element encoding.
- [x] Clarified the current single-byte ANSI constraint in codec comments.
- [x] Added a focused DBCS boundary regression in the existing `vba_udt_layout_test.go`; no extra test file.
- [ ] Validate actual VBA runtime wire bytes before expanding fixed-width DBCS support.
- CI run #25656 (`50505422144`): [{"name":"Test (Go 1.23)","status":"queued","conclusion":null},{"name":"Windows native Automation (Go 1.23)","status":"queued","conclusion":null}]. Jobs are queued; no test pass is claimed.
- Commits: `de9ad757` (comment), `a8c92b6d` (test), `5d0d8ffa` (plan).
- Checklist count: 3304 checked, 1869 unchecked, 5173 total (63.87% checklist completion; not protocol coverage).
