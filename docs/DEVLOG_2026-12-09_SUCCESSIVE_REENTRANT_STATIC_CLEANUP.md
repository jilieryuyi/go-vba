# Devlog — successive reentrant Class Static cleanup

Date: 2026-12-09

## Change

Added a multi-generation lifecycle regression for classInstance disposal. The first Static Environment's Release callback registers a new Static scope; the next disposal retry closes that scope, whose own Release callback registers another scope.

The test verifies that:

- each cleanup pass retains work registered after its Static-key snapshot;
- the instance and its field Environment remain alive while any child Static scope is pending;
- the retry handle remains open until the final pass succeeds;
- each Release callback runs exactly once; and
- the instance is marked disposed only after all successive Static scopes and the field Environment have closed.

This extends the existing single-generation reentrant cleanup regression. It does not change runtime behavior.

## Verification

The test is committed, but local execution was unavailable in this environment. The latest GitHub Actions runs fail before runner allocation: both jobs complete with an empty runner_name and no steps. Compilation, focused tests, full tests, and race validation are therefore unverified.

## Next

When Actions runner allocation is restored, run the focused interpreter lifecycle tests, go test ./..., go vet ./..., and race validation. Then continue the Static teardown matrix with multiple independent late scopes and mixed cleanup failures.
