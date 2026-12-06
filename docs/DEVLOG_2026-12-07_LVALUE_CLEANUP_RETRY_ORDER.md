# Environment LValue Snapshot Cleanup Retry Ordering

Date: 2026-12-07

## Defect

`Environment.Close` reused `e.lvalueCleanup[:0]` as the pending-failure buffer while iterating the same slice in reverse order. An early append could overwrite an entry that had not yet been visited. With two snapshots, if the later snapshot's Release failed, appending it at index zero overwrote the earlier snapshot; the loop then retried the failed reference immediately and skipped the earlier one.

This could lose an owned COM reference and violate the intended contract: continue attempting every snapshot, retain only failed releases, and retry them on a later Close.

## Change

- Allocate a fresh pending slice before walking the original snapshot list.
- Keep reverse release order unchanged.
- Preserve only snapshots whose Release fails; do not retry a failed item again in the same Close call.

## Regression

`TestEnvironmentCloseDoesNotOverwriteUnvisitedLValueSnapshots` creates two independently cloned object snapshots and injects one transient Release failure into the later snapshot. It asserts:
- the earlier snapshot is released during the first Close;
- the failed later snapshot remains pending and is not retried in that same Close;
- the second Close releases only the retained snapshot;
- the earlier successful Release is not repeated.

## Verification

- Runtime fix: `878345b3dbef922fd7bfd526bea7782788c43ce1`.
- Regression test: `15ea1b3b716c626d486f10a0d82bcdb3571dbf55`, import correction: `495f433eb0b1145b682f56ba7aecb4a0783d7857`.
- GitHub Actions run `47678125801` failed for both Windows native Automation and Go 1.23 jobs; the Jobs API returned `steps: null` and no log URLs. This does not establish a code failure or a test pass, and no gofmt / go test / race / vet execution is verified.
- Next: run this focused regression with Environment cleanup / indexed Property ByRef / panic-unwind tests on a real Go runner, then run `go test ./...`, `go test -race ./...`, and `go vet ./...`.
