package runtime

import "context"

// HostArgumentTransactionLocation is an opaque Host storage location. Identity
// is stable within one coordinator/domain for the duration of an invocation;
// Handle is interpreted only by the coordinator that produced the descriptor.
type HostArgumentTransactionLocation struct {
	Identity string
	Handle   any
}

// HostArgumentTransactionDescriptor describes one Host-owned ByRef location
// without exposing public govba package types to the interpreter.
type HostArgumentTransactionDescriptor struct {
	Coordinator       HostArgumentTransactionCoordinator
	CoordinatorID     string
	DomainIdentity    string
	Location          HostArgumentTransactionLocation
}

// HostArgumentTransactionReference is an optional capability on an argument
// reference. It is sampled during invocation preflight, before Host reads.
type HostArgumentTransactionReference interface {
	HostArgumentTransactionDescriptor() (HostArgumentTransactionDescriptor, error)
}

// HostArgumentTransactionCoordinator begins one transaction over the complete
// location set. Begin must establish a consistent snapshot or fail atomically.
type HostArgumentTransactionCoordinator interface {
	Identity() string
	Begin(context.Context, string, []HostArgumentTransactionLocation) (HostArgumentTransaction, error)
}

// HostArgumentTransaction stages values for a predeclared set of locations.
// Commit must publish all staged changes or none; Rollback discards staging.
type HostArgumentTransaction interface {
	Read(context.Context, HostArgumentTransactionLocation) (Variant, error)
	Stage(context.Context, HostArgumentTransactionLocation, Variant) error
	Commit(context.Context) error
	Rollback(context.Context) error
	Close() error
}


// HostArgumentArrayTransaction extends a transaction with atomic array value
// and declaration-metadata operations. Implementations must read the value and
// metadata from one snapshot and stage them as one indivisible replacement.
// Scalar-only transactions need not implement this optional capability.
type HostArgumentArrayTransaction interface {
	ReadArray(context.Context, HostArgumentTransactionLocation) (Variant, ArrayArgumentMetadata, error)
	StageArray(context.Context, HostArgumentTransactionLocation, Variant, ArrayArgumentMetadata) error
}
