# Nested UDT and object-array StageArray coverage — 2026-12-10

- Extended `host_argument_stage_array_ownership_test.go` with a recursive object graph: Host array element -> OuterRecord UDT -> InnerRecord UDT -> native object field, plus a nested object array field.
- The metadata ElementDefault carries the same nested UDT/object-array graph independently.
- The regression asserts object identity at both the scalar object field and nested array element for both callback inputs.
- The fixture checks eight independent Retain calls across source array/default and callback snapshots, four callback-scoped releases on return, and all eight releases after caller-owned source values are closed.
- This remains a test-only change; no production code was altered.
- GitHub Actions Run 48461424655 failed before exposing job steps or logs for both Go 1.23 and Windows Automation. Failed jobs were re-run; the retry outcome must be checked separately. No local repository checkout was possible in this session, so compilation and tests are not claimed as passed.
