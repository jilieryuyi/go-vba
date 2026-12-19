# Seek beyond EOF extension timing audit — 2026-12-19

- [x] Audited Binary byte-position and Random record-position Seek paths.
- [x] Verified the normative runtime rule in MS-VBAL §5.4.5.3: when the new position exceeds the current file size, the file is extended to that position; Read access is explicitly exempt. Random positions are measured in records; other modes use bytes.
- [x] Compared the rule with `SeekFileNumber`, `SeekFileRecord`, and `extendVBAFileForSeek`: the implementation extends immediately during Seek and skips extension for Read access, matching the normative rule.
- [x] Resolved the apparent conflict with the user-facing Microsoft VBA Seek help text. Its statement that a subsequent write extends the file does not establish that extension is deferred; the protocol runtime semantics explicitly place extension in Seek.
- [ ] Capture reference VBA observations for Binary and Random Seek beyond EOF, including `LOF`, `EOF`, and implicit Put/Get behavior.
- [ ] Obtain executable test/CI evidence for writable/read-only behavior, Random record-to-byte alignment, and provider resize failures.
- Conclusion: no production fix is indicated by the normative specification. Keep immediate extension; do not introduce deferred extension without contradictory reference-runtime evidence.
- References: [MS-VBAL File Statements](https://learn.microsoft.com/en-us/openspecs/microsoft_general_purpose_programming_languages/ms-vbal/2fd9c1be-0d9a-4b29-b5ac-c9d51ce483cf), [Microsoft VBA Seek Statement](https://learn.microsoft.com/en-us/office/vba/language/reference/user-interface-help/seek-statement).
- Plan update: `1e6567ec35c3fb6b46a58df69e72e5a8752df97a`.
- CI at audit time: Run #25667 for the pre-audit HEAD was queued with no executable steps; this is infrastructure/runner status, not a test pass or source failure.
