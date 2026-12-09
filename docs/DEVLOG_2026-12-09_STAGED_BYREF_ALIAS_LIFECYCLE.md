# Staged ByRef alias publication lifecycle — 2026-12-09

## Finding

The continued ByRef alias audit found that `variable.publishStagedAliasSnapshot` directly mutated a retained parameter cell and advanced its dispatch revision without checking the owning EvaluationContext.

Unlike ordinary `currentValue`, `assignValue`, and dispatch snapshot reads, this publication path could therefore update a Context-bound alias cell after Context.Close. It did not itself invoke Host code, but it bypassed the lifecycle boundary and could publish stale transaction state into a retained ByRef cell.

## Fix

- Changed `publishStagedAliasSnapshot` to return an error.
- Before mutating the stored snapshot or advancing its revision, it now calls the owning proxy Context's `ensureOpen` guard.
- A stale publication returns `ErrEvaluationContextClosed` without changing either the value or revision.
- The nil receiver remains a no-op for compatibility with the existing helper semantics.

## Regression test

Added `TestStagedAliasSnapshotRejectsPublicationAfterContextClose`:
- creates a Context-bound alias cell;
- closes its Context;
- attempts staged snapshot publication;
- verifies the lifecycle error;
- verifies the alias revision and original value remain unchanged.

Existing staged-alias revision behavior remains covered by `TestVariablePublishStagedAliasSnapshotAdvancesOnlyChangedAliasRevision`.

## Commits

- cb09e68503fc19c50a25d34689e2b55f9c1ac9c2 — guard staged alias snapshot publication.
- 8e527b573fcc46132a36c5cbc0673a6a521c0312 — add stale publication regression test.
- be89dca734b8d6e62eaa477df8adb843bf127061 — assert the original stored value is preserved.

## Verification

The test has not been run locally. GitHub Actions jobs continue to terminate before runner assignment in recent runs (`runner_id=0`, no steps); this is not a code-test result. Verify with a functioning Go runner before treating the change as validated.

## Next

Audit all call sites of staged alias publication and the surrounding Host transaction commit/rollback ordering. Confirm that publication errors are propagated rather than discarded, and continue checking snapshot/revision consistency when several ByRef parameters alias the same Host location.


## Latest workflow observation

Run `48195756484`, triggered by the audit record, completed with both jobs reporting `runner_id=0`, zero steps, and failure conclusions. The jobs did not reach a runner, so this run provides no Go test result.
