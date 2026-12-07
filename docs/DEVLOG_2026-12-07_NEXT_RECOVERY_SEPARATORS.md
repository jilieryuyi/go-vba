# Malformed Next recovery: separators and mixed loop nesting

Date: 2026-12-07

## Change

Extended parser regression coverage for malformed multi-counter Next clauses.

- Added colon-separated continuation coverage: `Next j,,i: after = True`.
- Added trailing-comment coverage to ensure the recovered outer counter closes its loop without swallowing the next physical statement.
- Added mixed `For Each` / `For` nesting coverage for `Next index,,item`.
- Added a diagnostic assertion proving the mixed-nesting case emits exactly one valid `PAR123`.

Implementation remains the recovery behavior introduced in the preceding parser commits; this increment adds targeted regression coverage rather than changing accepted syntax.

## Commits

- Tests for separators and mixed nesting: `2cb18f33aaaca7ed7e07151ad1ee8154b5d969a6`
- Mixed-nesting diagnostic assertion: `819e205e8699f3481958394edeff3ab0f9d54efb`

## Verification

No local Go toolchain execution is available in this session. GitHub Actions returned no push workflow run for the test commit. Formatting, focused tests, full `go test ./...`, race, vet, and Windows Automation remain unverified.
