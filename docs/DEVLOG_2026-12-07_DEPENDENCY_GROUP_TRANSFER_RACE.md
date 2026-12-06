# Complete dependency-group transfer versus OwnAfter

Date: 2026-12-07

## Change

Added `TestAutomationResourceOwnAfterRacingCompleteDependencyGroupTransfer` with 256 synchronized races between registering a new dependent on an existing prerequisite and moving the prerequisite plus its existing dependent as one complete group to another scope.

The test checks the two legal serial outcomes:

1. `OwnAfter` wins. The new dependency edge makes the proposed transfer set incomplete, so `TransferResourcesTo` must reject the transfer. The source scope later releases all three resources exactly once.
2. Group transfer wins. Both existing resources move together. `OwnAfter` against the old source scope must reject the prerequisite because it is now owned by the target. The target scope releases both resources exactly once.

In both outcomes, the original dependency edge remains intact, all cleanup obligations are discharged exactly once, rejected dependent callbacks never run, and both scopes end with empty registries.

## Verification

The test is committed but has not been executed in this environment. Existing Actions failures are runner-allocation failures with `runner_id=0` and no executed steps; no Go test pass is claimed. Run `gofmt`, `go test ./...`, and `go test -race ./...` when a runner is available.

## Next

- Add a reusable dependency-graph ownership invariant assertion for test suites.
- Exercise group transfer and Close/BeginUse boundary interleavings.
- Review native Automation Adapter entry points for lease enforcement around synchronous calls.
