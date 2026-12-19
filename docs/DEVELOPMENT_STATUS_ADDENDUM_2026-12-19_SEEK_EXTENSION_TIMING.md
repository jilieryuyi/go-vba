# Seek beyond EOF extension timing audit — 2026-12-19

- [x] Audited Binary and Random seek paths.
- [x] Compared implementation with Microsoft VBA Seek documentation.
- [x] Identified current behavior: seek itself extends writable files to target byte/record boundary.
- [x] Identified existing tests that codify immediate extension.
- [ ] Verify current MS-VBAL revision wording and reference VBA runtime behavior before changing production semantics.
- [ ] If confirmed, defer resize until the subsequent write and update existing consolidated file-I/O tests.
- Observable effects to validate: LOF, EOF, stream cursor, implicit Put/Get, writable/read-only modes and provider resize errors.
- This remains a suspected conformance gap, not a confirmed defect. No production code changed.
- Latest code CI Run #25663 (`50505792699`) was queued at last check; no result was available.
- Audit plan commit: `2d1cbf5aaa7f00289287e54d8d234e7e9a8e3048`.
