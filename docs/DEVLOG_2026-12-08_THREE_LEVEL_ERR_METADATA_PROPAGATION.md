# Three-level Err metadata propagation through Host-backed calls

## Scope

Extend the existing three-level Root → Middle → Leaf Host transaction regressions to verify that VBA's public `Err.Source` and `Err.Description` values survive procedure unwinding and are observed by the handler that actually receives the error.

## Coverage

- Middle handles the Leaf error: Middle captures `leaf.origin` and `leaf failure`.
- Root subsequently handles a distinct error: Root captures `root.after.middle` and `root handler remains enabled`, proving the second error does not inherit stale Leaf metadata.
- Root handles the propagated Leaf error: Root captures the original Leaf Source and Description after the error crosses Middle.
- Existing assertions continue to cover Err.Number, continuation position, ByRef exact-once mutation, transaction Commit, and handler-state cleanup.

## Validation

The test source is committed, but no GitHub Actions run or status check is associated with the commit at handoff time. No gofmt, focused test, full test, race, vet, or Windows Automation pass is claimed. The regression commit is `f8ffd73033a7a9cbd47dc765a3f4abf82ce3fc24`. Validate on an allocated runner before treating this regression as executable evidence.
