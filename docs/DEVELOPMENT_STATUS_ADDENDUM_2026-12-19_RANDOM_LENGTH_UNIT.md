# Random String length-unit conformance audit — 2026-12-19

- [x] Clarified in the codec implementation comments that byte-count framing is the current behavior, while the MS-VBAL multibyte unit remains unverified.
- [x] Added a protocol audit section separating the String character-count limit from the Random descriptor and external ANSI payload length.
- [ ] Capture SBCS/DBCS behavior from a VBA-compatible reference runtime before changing the descriptor interpretation.
- [ ] Verify the `FF FF` marker and payload representation for DBCS values beyond the ordinary descriptor range.
- CI run #25652 (`50505279243`) was triggered; job state: [{"name":"Windows native Automation (Go 1.23)","status":"queued","conclusion":null},{"name":"Test (Go 1.23)","status":"queued","conclusion":null}]. No passing result is claimed.
- Implementation comment commit: `2df54319`; plan commit: `13e40e9a`.
- Checklist count: 3301 checked, 1867 unchecked, 5168 total (63.87% checklist completion; not protocol coverage).
