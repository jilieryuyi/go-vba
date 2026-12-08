# 2026-12-08 — WithEvents source ownership through detachment

## Change

Added `TestWithEventsBindingOwnsSourceUntilDetachment` in `internal/interpreter/with_events_ownership_test.go`.

The regression distinguishes an event subscription from the object reference held by a VBA `WithEvents` field:

1. A caller creates a source object and assigns it to a sink's typed `WithEvents` field.
2. The caller clears its own source variable with `Set source = Nothing`.
3. The sink invokes the source through its private event field and receives the event callback.
4. The source's `Class_Terminate` counter remains zero while the WithEvents field is still bound.
5. Detaching the field releases the remaining source reference and runs `Class_Terminate` exactly once.
6. Closing the evaluation context does not run termination a second time.

This establishes the intended ownership rule at the language boundary: a live WithEvents field retains its source object; detaching the field releases that reference. The subscription itself must not be mistaken for an independent, invisible owner.

## Verification

The regression is committed. GitHub Actions run `47962952281` completed as failed for both Go 1.23 jobs, but the jobs endpoint returned `steps: null` and `logs_url: null`. This provides no actionable compiler or test output.

No gofmt, focused test, full test, race, vet, or Windows Automation pass is claimed. Validation remains pending until a runner exposes real job steps and logs.

## Commit

- Regression and initial test: `85ab60fe78c98f2fdbc0dad32761b5ddf8a72082`
- Behavioral assertion cleanup: `849e24abda38ae98b9bf356ec70e08c742966d08`
