# P10 — Independent nested grandchild cleanup retries

Date: 2026-12-09

## Change

Added `TestParentDisposalRetriesIndependentGrandchildFailuresAcrossBranches` in `internal/interpreter/class_runtime_test.go`.

The regression builds three independent ownership branches under one parent:

```
Parent
├── Child A ── Grandchild A ── cleanup fails once
├── Child B ── Grandchild B ── cleanup fails twice
└── Child C ── Grandchild C ── cleanup succeeds immediately
```

It drives three explicit parent-release attempts and asserts:

- The first pass attempts all descendant branches rather than stopping at the first failed branch.
- Successful branch C is disposed once and is not revisited on later retries.
- Branch A completes on the second pass while branch B remains retained.
- Branch B completes on the third pass; ancestors are not marked disposed while any descendant cleanup remains pending.
- Cleanup callback counts are exactly A=2, B=3, C=1.

This combines the existing three-level nested cleanup regression with the existing sibling-failure isolation contract. It is a test-only change; production lifecycle behavior was not modified.

## Commits

- Regression: `c44fe53092e8e501e379a58d815d952b664aaa18`
- Import correction: `35095eb6d640e72a43d875cf6d49627c8700b6b2`

## Verification

Actions run `48323838036` completed with both Go 1.23 jobs marked failed. The job API returned empty step arrays and no test output. This does not identify a source-level failure and is not a passing validation.

The current environment cannot resolve github.com, so the repository could not be cloned for local execution. `gofmt`, focused tests, full tests, race, vet, and Windows Automation remain unverified.

## Next

Obtain an actionable Go 1.23 runner. Then execute this regression together with:
- `TestParentDisposalRetriesThreeLevelGrandchildCleanup`
- `TestParentDisposalRetriesFailedSiblingChildrenWithoutRepeatingSuccessfulSibling`

If they pass, extend the same mixed-branch matrix to include a Host ByRef compensation lease retained by one grandchild while another branch completes disposal.
