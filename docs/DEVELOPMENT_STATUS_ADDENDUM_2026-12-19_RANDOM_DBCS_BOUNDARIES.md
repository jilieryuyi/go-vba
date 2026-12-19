# Random String DBCS malformed-input coverage — 2026-12-19

- [x] Added tests for a truncated descriptor, truncated DBCS payload, and invalid DBCS byte sequence.
- [x] Kept tests in the existing consolidated `internal/interpreter/vba_binary_codec_test.go`.
- [ ] Await focused/full test, race, vet, formatting, and Windows Automation results. Push run #25644 (`50505033633`) exists; both Go 1.23 and Windows native Automation jobs are queued with no steps/logs.
- [ ] Investigate the `FF FF` marker for Random strings over 64 KiB. MS-VBAL §5.4.5.11 states that the marker is emitted but does not specify an additional length field in the table. No speculative extension format is implemented.

Reference: https://learn.microsoft.com/en-us/openspecs/microsoft_general_purpose_programming_languages/ms-vbal/46eeacb8-7a06-4ec8-9736-eea42de4eeca

Test commit: `43aad58a`.
Plan commit: `1c4100e8ce26e7ad4511b34d741df9395d626902`.
