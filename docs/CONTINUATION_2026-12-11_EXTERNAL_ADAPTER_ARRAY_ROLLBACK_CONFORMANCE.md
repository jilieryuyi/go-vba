# GoVBA continuation — external Adapter array transaction conformance

## Scope

Audited the external Host Adapter conformance fixture in `host_argument_transaction_external_conformance_test.go` against the public `HostArgumentTransaction` and `HostArgumentArrayTransaction` contracts.

## Findings and changes

### 1. Scalar/array staging shape was not exclusive

The external conformance transaction allowed scalar `Stage` and array `StageArray` to both stage the same identity. Added a per-location shape ledger:

- shape 1: scalar staged;
- shape 2: array value and metadata staged.

Both directions now reject a conflicting second shape with `ErrInvalidHostArgumentTransaction`. Rejection happens before the configured adapter callback fault/cancellation hooks, so a known-invalid shape cannot trigger an external stage callback. A failed callback does not reserve a shape.

### 2. Rollback left array staging behind

The fixture's successful `Rollback` cleared only scalar values. It now also clears staged array values, array declaration metadata, and the shape ledger. This models the contract that successful rollback discards all staged storage forms and metadata.

## Regression coverage

Added:

- `TestExternalConformanceTransactionRejectsMixedScalarArrayStages`: both orderings are rejected.
- `TestExternalConformanceRollbackDiscardsScalarArrayAndMetadataStages`: successful rollback clears scalar, array, metadata, and shape staging without publishing any of them.

## Validation status

Committed to `main`; no local Go execution was available in this editing pass. These tests must be run by a functioning Go runner before being marked passing:

```sh
gofmt -w host_argument_transaction_external_conformance_test.go
go test ./... -run 'TestExternalConformance(TransactionRejectsMixedScalarArrayStages|RollbackDiscardsScalarArrayAndMetadataStages)'
go test ./...
go test -race ./...
go vet ./...
```

The conformance fixture is a contract test implementation, not a replacement for auditing each real downstream Host Adapter. The public GoVBA bridge separately enforces shape exclusivity at its boundary.

## Next

Continue auditing failure-atomic staging and rollback behavior in real transaction implementations, especially whether errors/panics during array metadata validation, value cloning, and adapter staging can leave retained leases or partially updated metadata.
