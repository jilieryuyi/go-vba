# UDT fixed String wire-width audit — 2026-12-19

- [x] Cross-checked fixed String declared character count and UDT wire-byte sizing against MS-VBAL.
- [x] Confirmed `Len(UDT)` describes serialized file size and `LenB(UDT)` may differ for DBCS/in-memory padding.
- [x] Recorded why the current codec API cannot safely delimit multibyte fixed-width fields: Decode returns a string but not the number of bytes consumed.
- [ ] Design and validate a consumed-byte-aware decoding contract before adding DBCS fixed UDT support.
- [ ] Verify wire layout using an actual VBA-compatible runtime; normative documentation alone does not settle all byte-level cases.
- CI run #25656 (`50505422144`): [{"name":"Test (Go 1.23)","status":"queued","conclusion":null},{"name":"Windows native Automation (Go 1.23)","status":"queued","conclusion":null}]; still queued with no steps/logs.
- Latest plan commit: `a801ffa1`.
- Checklist count: 3307 checked, 1873 unchecked, 5180 total (63.84% checklist completion, not protocol coverage).
