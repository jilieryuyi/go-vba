# GoVBA — migrate event subscription acquisition to identity-safe leases

Date: 2026-12-11

## Internal migration

Updated both Windows entry points:
- `(*NativeAutomationSTA).AdviseEventSink`
- `(*NativeAutomationMTA).AdviseEventSink`

They now acquire a `NativeAutomationEventSinkLease`, pass its borrowed interface
pointer to Advise, and release that exact lease afterward. Error composition
continues to preserve both Advise and Release failures with `errors.Join`.
This removes the two production call sites that used the legacy pointer-only
AddRefPointer/ReleasePointer pair for event subscription setup.

## Additional regression

Added `TestNativeAutomationEventSinkLeaseConcurrentReleaseInvokesNativeReleaseOnce`.
It blocks the native Release callback, races a second Release on the same lease,
and verifies the duplicate is rejected, Close cannot proceed during the active
native release, and the native Release callback runs exactly once.

## Commits

- `ccf0ee0df04d87d86afe59d3d5cd65ddd2627500` — migrate STA AdviseEventSink.
- `fab4e4f04f0778f435c1cdb5ab12e2867b077ab5` — migrate MTA AdviseEventSink (follow-up found during read-back).
- `7957ff6b80f370bad28d8ed766bcfc7dd84c70aa` — concurrent lease Release regression.

## Validation

Not executed. No formatting, compile, Go test, race, vet, or native Windows
result is claimed. The latest observed Actions jobs have not received a runner
(`runner_id=0`, empty runner name, no steps). Re-check runner provisioning and
run the full validation matrix when a real runner is assigned.
