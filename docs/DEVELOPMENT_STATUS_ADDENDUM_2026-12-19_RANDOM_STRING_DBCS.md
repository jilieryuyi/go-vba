# Random String DBCS serialization — 2026-12-19

## Implementation
- Random variable-length String serialization now accepts multibyte host-codec output.
- The two-byte descriptor is populated from encoded payload byte length; decode consumes that exact number of bytes and validates the resulting UTF-8.
- Binary String behavior remains unchanged because its wire format has no length descriptor and requires a separate width audit.
- Added a deterministic DBCS codec regression to the existing `internal/interpreter/vba_binary_codec_test.go`.
- Updated codec interface documentation to allow custom single-byte and multibyte encodings.

## Progress
- [x] Random String encoder supports multibyte payloads and byte-length descriptors.
- [x] Random String decoder consumes descriptor byte count without equating bytes to Unicode characters.
- [x] Binary-mode single-byte fixed-width behavior remains unchanged.
- [x] Same-module tests consolidated; no test file added.
- [ ] Validate descriptor interpretation against a VBA-compatible reference runtime.
- [ ] Obtain focused and full Linux/Windows CI execution evidence; no pass claimed.

## Normative mapping
- MS-VBAL §5.4.5 File Statements: external character encoding is host-defined.
- MS-VBAL §5.4.5.11 Put Statement: Random String has a two-byte length prefix and ANSI payload.
- Microsoft reference: https://learn.microsoft.com/en-us/openspecs/microsoft_general_purpose_programming_languages/ms-vbal/46eeacb8-7a06-4ec8-9736-eea42de4eeca

Implementation commits: `63236e19`, `5c39ef7a`, `3363176b`, `8e61d73e`, `2b5718af`.
Plan commit: `1a5124245d055f2ea642aca3a77078eb9c27896b`.

## CI
- The last observed run #25632 (`50504636615`) remained queued for both Go 1.23 and Windows native Automation, with no steps/logs.
- Follow-up push run #25636 (`50504851473`) was created for the DBCS implementation commit; both Go 1.23 and Windows native Automation jobs remain queued with `steps: null` and no logs at the latest check.
- No test/race/vet/formatting/Windows pass is claimed.
