# Random Put short-record remainder semantics — 2026-12-19

- [x] Compared normative MS-VBAL §5.4.5.11 with the Microsoft VBA Put language reference.
- [x] Resolved the semantic distinction: MS-VBAL says the remaining bytes in a short Random record are undefined; it does not mandate preserving the existing suffix or zero-filling it.
- [x] Classified the Microsoft VBA Put help's existing-file-buffer wording as compatibility guidance, not a normative MS-VBAL requirement.
- [x] Retained existing behavior: write the serialized prefix, preserve pre-existing suffix bytes, use provider-defined bytes for newly allocated extent, and advance to the next record boundary.
- [x] Confirmed the existing consolidated `internal/interpreter/get_put_file_test.go` covers short payloads, record boundaries, extension, overrun errors, provider partial writes, zero-progress writes, post-write seek failures, and resize failures. No redundant tests or new test files were added.
- [x] Audited the implementation comment in `internal/interpreter/binary_file_io.go`; it correctly labels suffix preservation as an implementation choice rather than a protocol guarantee.
- [ ] Capture actual VBA runtime behavior for pre-populated record suffixes and records extending beyond EOF before promoting this implementation choice to a runtime-compatibility requirement.
- CI: latest runs #25669 (`50506067985`) and #25668 (`50506057996`) remain queued for Go 1.23 and Windows native Automation jobs, with no executable steps/logs; no pass/fail result is claimed.
- Plan correction commit: `514f3c9074a57b173bcf8ac727ca2e80ed526d5e`.
- This is a protocol-classification/documentation correction, not a claim of full Random Put protocol coverage.
