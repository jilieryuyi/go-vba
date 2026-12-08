# Shared source and Host argument-order validation

- Extracted a syntax-only argument ordering validator used by both the source procedure slot planner and Host member-call preflight.
- The shared gate checks missing argument values, forbids positional arguments after named arguments, and detects duplicate named arguments case-insensitively after trimming whitespace.
- Source binding still performs declaration-aware parameter lookup, Optional/Missing validation, and ParamArray slot assignment. Host preflight uses the same ordering contract before its adapter/member dispatch path.
- Added parity tests covering accepted positional-then-named calls, whitespace-normalized named lookup, and rejection of positional-after-named and case-insensitive duplicate names.
- Commits: planner refactor `e0cc5c336d57c481b88eb31720a07c58e8e44fb3`; shared validator `fdbe03167e03f20bf09b3f4ddcab51257dc78a9d`; Host integration `a1019ca2fe494aaa7d8f1b97c7909eab3e1004d4`; parity tests `906bcce08dc59ea8c5ef1baf1241e71e3129d8a0`.
- Tests have not been executed in this environment. Recent Actions attempts fail before runner allocation; no passing CI result is claimed.
