package govba

import (
	"context"
	"errors"
	"fmt"
)

var ErrHostArgumentTransactionMutationDependencyNotApplied = errors.New("govba: mutation dependency has not been applied")

// ReconcileHostArgumentTransactionMutations executes a declarative mutation
// batch in ascending Sequence order. Each mutation is reconciled through the
// durable single-mutation executor; a failure stops the batch immediately.
// Dependencies are checked against receipts completed earlier in this batch.
func ReconcileHostArgumentTransactionMutations(
	ctx context.Context,
	store HostArgumentTransactionMutationReceiptStore,
	request HostArgumentTransactionOperationRequest,
	mutations []HostArgumentTransactionMutation,
	adapter HostArgumentTransactionMutationAdapter,
) ([]HostArgumentTransactionMutationReceipt, error) {
	if err := validateHostArgumentTransactionMutationBatch(mutations); err != nil {
		return nil, err
	}

	receipts := make([]HostArgumentTransactionMutationReceipt, 0, len(mutations))
	completed := make(map[uint64]HostArgumentTransactionMutationReceipt, len(mutations))
	for _, mutation := range mutations {
		for _, dependency := range mutation.DependsOn {
			dependencyReceipt, exists := completed[dependency]
			if !exists || dependencyReceipt.State != HostArgumentTransactionMutationReceiptApplied {
				return receipts, fmt.Errorf("%w: mutation %d requires mutation %d", ErrHostArgumentTransactionMutationDependencyNotApplied, mutation.Sequence, dependency)
			}
		}
		receipt, err := ReconcileHostArgumentTransactionMutation(ctx, store, request, mutation, adapter)
		if receipt.Sequence != 0 {
			receipts = append(receipts, receipt)
			completed[mutation.Sequence] = receipt
		}
		if err != nil {
			return receipts, fmt.Errorf("mutation %d: %w", mutation.Sequence, err)
		}
		if receipt.State != HostArgumentTransactionMutationReceiptApplied {
			return receipts, fmt.Errorf("%w: mutation %d did not reach Applied", ErrHostArgumentTransactionMutationDependencyNotApplied, mutation.Sequence)
		}
	}
	return receipts, nil
}

func validateHostArgumentTransactionMutationBatch(mutations []HostArgumentTransactionMutation) error {
	if len(mutations) == 0 {
		return fmt.Errorf("%w: mutation batch must not be empty", ErrHostArgumentTransactionPayloadInvalid)
	}
	known := make(map[uint64]struct{}, len(mutations))
	for i, mutation := range mutations {
		if err := validateReconciliationMutation(mutation); err != nil {
			return fmt.Errorf("mutation %d: %w", i, err)
		}
		if i > 0 && mutation.Sequence <= mutations[i-1].Sequence {
			return fmt.Errorf("%w: mutation sequence must be strictly increasing", ErrHostArgumentTransactionPayloadInvalid)
		}
		dependencies := make(map[uint64]struct{}, len(mutation.DependsOn))
		for _, dependency := range mutation.DependsOn {
			if dependency >= mutation.Sequence {
				return fmt.Errorf("%w: dependency %d must precede mutation %d", ErrHostArgumentTransactionPayloadInvalid, dependency, mutation.Sequence)
			}
			if _, duplicate := dependencies[dependency]; duplicate {
				return fmt.Errorf("%w: duplicate dependency %d", ErrHostArgumentTransactionPayloadInvalid, dependency)
			}
			dependencies[dependency] = struct{}{}
			if _, exists := known[dependency]; !exists {
				return fmt.Errorf("%w: dependency %d is absent from the preceding batch", ErrHostArgumentTransactionPayloadInvalid, dependency)
			}
		}
		known[mutation.Sequence] = struct{}{}
	}
	return nil
}
