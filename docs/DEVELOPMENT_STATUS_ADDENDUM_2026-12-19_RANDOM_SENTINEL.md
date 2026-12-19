# Random String reserved-marker clarification — 2026-12-19

- [x] Corrected the decoder error to identify `0xFFFF` as the reserved over-64-KiB Random String marker.
- [x] Corrected test comments; they no longer suggest an undocumented extended-length payload follows the marker.
- [ ] Implement the marker only after reference-runtime evidence establishes the complete layout and length unit.
- [ ] Verify whether the 64-KiB threshold is based on ANSI bytes or VBA String characters, including DBCS behavior.
- CI run #25648 (`50505132329`) was triggered by the implementation commit. Go 1.23 and Windows native Automation jobs are both queued; no executable steps or logs are available yet.
- Earlier run #25644 (`50505033633`) also remains queued.
- Implementation: `a746fd81`; test: `2b9a1817`; plan: `ca017e49`.

Plan checklist counts at update time: 3300 checked, 1864 unchecked, 5164 total (63.90% checklist completion; not protocol coverage).
