package interpreter

import (
	"errors"
	"fmt"

	"github.com/jilieryuyi/go-vba/internal/runtime"
)

// closeTemporaryVariants releases temporary object-reference graphs in reverse
// argument order. Failed releases remain attached to the EvaluationContext so
// Close can retry them even when the caller is unwinding a Go panic.
func (c *EvaluationContext) closeTemporaryVariants(values []runtime.Variant) error {
	var result error
	for i := len(values) - 1; i >= 0; i-- {
		if err := runtime.CloseOwnedObjectReferences(values[i]); err != nil {
			c.pendingVariantCleanup = append(c.pendingVariantCleanup, values[i])
			result = errors.Join(result, fmt.Errorf("close temporary Host argument/result %d: %w", i+1, err))
		}
	}
	return result
}

// invokeHostMemberCall defines a strict borrow/return boundary for opaque Host
// member adapters. Arguments are borrowed for the duration of invoke; adapters
// that retain them must clone their owned object references. A returned Variant
// is snapshotted before argument cleanup, and the adapter's returned temporary
// is then released. This also handles a result that aliases one of the inputs.
func (c *EvaluationContext) invokeHostMemberCall(
	arguments []runtime.Variant,
	invoke func() (runtime.Variant, error),
) (result runtime.Variant, resultErr error) {
	defer func() {
		resultErr = errors.Join(resultErr, c.closeTemporaryVariants(arguments))
	}()

	raw, invokeErr := invoke()
	if invokeErr != nil {
		return runtime.Variant{}, errors.Join(invokeErr, c.closeTemporaryVariants([]runtime.Variant{raw}))
	}
	retained, cloneErr := runtime.CloneOwnedObjectReferences(raw)
	rawCloseErr := c.closeTemporaryVariants([]runtime.Variant{raw})
	if cloneErr != nil {
		return runtime.Variant{}, errors.Join(
			fmt.Errorf("retain Host member result: %w", cloneErr),
			rawCloseErr,
		)
	}
	if rawCloseErr != nil {
		return runtime.Variant{}, errors.Join(rawCloseErr, c.closeTemporaryVariants([]runtime.Variant{retained}))
	}
	return retained, nil
}
