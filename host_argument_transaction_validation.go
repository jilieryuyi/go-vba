package govba

import (
	"errors"
	"fmt"
	"reflect"
	"strings"
)

// ErrInvalidHostArgumentTransaction identifies a malformed optional
// transaction capability supplied by a Host adapter.
var ErrInvalidHostArgumentTransaction = errors.New("govba: invalid Host argument transaction capability")

// HostArgumentTransactionDescriptor is the validated, invocation-local
// description of one Host-owned ByRef location. The handle remains opaque to
// GoVBA and is meaningful only to Coordinator within DomainIdentity.
type HostArgumentTransactionDescriptor struct {
	Coordinator    HostArgumentTransactionCoordinator
	CoordinatorID  string
	DomainIdentity string
	Location       HostArgumentLocation
}

// DescribeHostArgumentTransactionReference samples and validates the
// transaction capability exactly once. It is intended for adapter-side
// preflight and conformance checks; Session invocation does not yet negotiate
// this capability automatically.
func DescribeHostArgumentTransactionReference(reference HostArgumentReference) (descriptor HostArgumentTransactionDescriptor, err error) {
	if isNilPublicHostArgumentReference(reference) {
		return descriptor, fmt.Errorf("%w: nil reference", ErrInvalidHostArgumentTransaction)
	}
	capability, ok := reference.(HostArgumentTransactionReference)
	if !ok || isNilInterface(capability) {
		return descriptor, fmt.Errorf("%w: reference does not implement transaction descriptor", ErrInvalidHostArgumentTransaction)
	}
	defer func() {
		if recovered := recover(); recovered != nil {
			descriptor = HostArgumentTransactionDescriptor{}
			err = fmt.Errorf("%w: adapter capability panicked: %v", ErrInvalidHostArgumentTransaction, recovered)
		}
	}()
	coordinator, domain, location, describeErr := capability.HostArgumentTransactionDescriptor()
	if describeErr != nil {
		return descriptor, fmt.Errorf("%w: describe location: %w", ErrInvalidHostArgumentTransaction, describeErr)
	}
	if isNilInterface(coordinator) {
		return descriptor, fmt.Errorf("%w: nil coordinator", ErrInvalidHostArgumentTransaction)
	}
	coordinatorID := strings.TrimSpace(coordinator.Identity())
	if coordinatorID == "" {
		return descriptor, fmt.Errorf("%w: empty coordinator identity", ErrInvalidHostArgumentTransaction)
	}
	domain = strings.TrimSpace(domain)
	if domain == "" {
		return descriptor, fmt.Errorf("%w: empty transaction domain identity", ErrInvalidHostArgumentTransaction)
	}
	if strings.TrimSpace(location.Identity()) == "" || isNilInterface(location.Handle()) {
		return descriptor, fmt.Errorf("%w: location identity and opaque handle are required", ErrInvalidHostArgumentTransaction)
	}
	descriptor = HostArgumentTransactionDescriptor{
		Coordinator: coordinator, CoordinatorID: coordinatorID,
		DomainIdentity: domain, Location: location,
	}
	return descriptor, nil
}

func isNilInterface(value any) bool {
	if value == nil {
		return true
	}
	reflected := reflect.ValueOf(value)
	switch reflected.Kind() {
	case reflect.Chan, reflect.Func, reflect.Interface, reflect.Map, reflect.Ptr, reflect.Slice:
		return reflected.IsNil()
	default:
		return false
	}
}
