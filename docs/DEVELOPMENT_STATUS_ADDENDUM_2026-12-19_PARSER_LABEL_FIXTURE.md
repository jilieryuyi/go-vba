# Parser numeric statement-label fixture correction — 2026-12-19

## Change
- Fixed `internal/parser/parser_test.go` so `TestProcedureNumericStatementLabelRange` constructs a real three-line VBA procedure source using newline characters.
- The prior fixture used literal backslash-n sequences, so the table did not reliably exercise numeric labels inside a procedure.
- Kept all boundary cases in the existing consolidated parser test file; no new test file was created.

## Progress
- [x] Inspect the table-driven boundary test and identify the malformed source fixture.
- [x] Correct the fixture and preserve all boundary inputs and PAR252 assertions.
- [x] Record the change in `docs/DEVELOPMENT_PLAN.md`.
- [ ] Obtain executable focused/full Linux and Windows CI results; do not treat queued or missing runs as passes.

Implementation commit: `bf290d0d5bf41fa6b74e8c4de3744543f2ade88b`.
Plan commit: `cbfde00c5c7292059ece68bf38bec7bf671a9f64`.

## CI evidence at inspection
- Previous main-head push run #25631 (`50504315520`) was queued for both Go 1.23 and Windows native Automation jobs; neither job had steps or logs.
- Follow-up push run #25632 (`50504636615`) was created for the implementation commit; both Go 1.23 and Windows native Automation jobs remain queued with `steps: null` and no logs at the latest check.
- No test, race, vet, formatting, or Windows Automation pass is claimed.

