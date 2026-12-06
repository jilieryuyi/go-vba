# Host transaction Begin panic cleanup ownership

Date: 2026-12-07

## Contract gap

The coordinator contract already specified how GoVBA handles `Begin` returning both a non-nil transaction and an error: close the partial handle exactly once and do not call Rollback. It did not state who owns cleanup when `Begin` panics after acquiring resources. In that case no transaction handle reaches GoVBA, so the runtime cannot safely call `Close` or `Rollback`.

## Change

The public API and internal runtime contract now explicitly require the adapter to clean up all resources it acquired before panicking from `Begin`. GoVBA continues converting the panic into an invocation error. This distinguishes recoverable partial initialization (returned handle plus error) from a panic that cannot transfer ownership.

## Regression

`TestBeginHostArgumentTransactionPanicRequiresAdapterOwnedCleanup` simulates resource allocation followed by a panic. It verifies that GoVBA reports the panic as an error and does not call Rollback or Close on an inaccessible handle. The test's orphan counter represents resources that only the adapter can release.

## Commits

- Test: `ead58297f7221b7498a69b3d0b2912e8935900af`
- Public contract: `c14b29f80169abd098269610f689612f6af0bc01`
- Internal contract: `f2eea0108f1b1cf1f76c40020193d83428fdc6c3`

## Validation

No local `gofmt`, unit test, race, or vet result is claimed. CI must allocate a runner and execute the Go test job before this regression can be marked verified.

CI follow-up: Actions run `47687950206` for main head `772a8ed8` completed with the Go 1.23 test job and Windows native Automation job both unassigned (`runner_id=0`, empty steps). No test process ran; this is runner allocation infrastructure failure, not a passing or failing code test result.
