# 2026-12-07 — Stop Host For Each on Exit For

## Defect

The Host-backed For Each execution path consumed an `Exit For` control-flow
signal inside `processElement`, cleared the GoSub cursor, and returned nil.
The surrounding pull loop interpreted nil as ordinary body completion and
requested another item. This could continue enumerating after VBA had exited
the loop.

## Fix

`processElement` now reports loop termination separately from its error
result. The pull loop stops immediately when the current loop consumes
`Exit For`. Resume retry of a control-variable assignment also respects the
termination result. Nested resumable-body continuations continue to consume
their own Exit For signal at the continuation boundary.

## Regression coverage

Added `TestForEachExitForStopsHostEnumeratorImmediately`, using a Host
ForEachProvider that counts calls to `Next`. The test exits on the first
element and asserts that the enumerator is not advanced again, statements
after the loop execute, and loop/GoSub continuation state is cleared.

Added `TestNestedHostForEachExitForStopsOnlyInnerEnumerator` to verify that
an inner Host-backed loop stops after its first item while the outer Host
enumerator continues through both outer items. The inner provider is invoked
once per outer iteration, preserving the per-loop enumerator boundary.

## Verification

GitHub Actions runs through commit `664f18f5` still fail before executing any
steps (`steps=[]`, no runner assigned). The production fix and regression
tests require a successful Go 1.23 CI run before they can be considered
verified. A local `go test` attempt was also blocked because this environment
cannot resolve `github.com`; no test pass is claimed.
