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
// preflight and conformance checks. Session invocation also negotiates this
// capability automatically for eligible Host ByRef calls; this helper exposes
// the same validation contract to adapters.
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
	normalizedLocation, locationErr := NewHostArgumentLocation(location.Identity(), location.Handle())
	if locationErr != nil {
		return descriptor, fmt.Errorf("%w: invalid location: %w", ErrInvalidHostArgumentTransaction, locationErr)
	}
	descriptor = HostArgumentTransactionDescriptor{
		Coordinator: coordinator, CoordinatorID: coordinatorID,
		DomainIdentity: domain, Location: normalizedLocation,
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


// DescribeHostArgumentTransactionSet validates a complete set of Host
// references before a caller begins a multi-location transaction. Every
// reference must advertise the transaction capability and resolve to the same
// coordinator identity and transaction domain. Repeated domain-local location
// identities are deduplicated, preserving the first descriptor in argument
// order. The returned slice is therefore suitable for one Coordinator.Begin.
func DescribeHostArgumentTransactionSet(references []HostArgumentReference) ([]HostArgumentTransactionDescriptor, error) {
	if len(references) == 0 {
		return nil, fmt.Errorf("%w: transaction set must contain at least one Host reference", ErrInvalidHostArgumentTransaction)
	}
	descriptors := make([]HostArgumentTransactionDescriptor, 0, len(references))
	seenLocations := make(map[string]struct{}, len(references))
	coordinatorID := ""
	domainIdentity := ""

	for index, reference := range references {
		descriptor, err := DescribeHostArgumentTransactionReference(reference)
		if err != nil {
			return nil, fmt.Errorf("%w: argument %d: %w", ErrInvalidHostArgumentTransaction, index+1, err)
		}
		if index == 0 {
			coordinatorID = descriptor.CoordinatorID
			domainIdentity = descriptor.DomainIdentity
		} else {
			if descriptor.CoordinatorID != coordinatorID {
				return nil, fmt.Errorf("%w: argument %d uses coordinator %q; expected %q", ErrInvalidHostArgumentTransaction, index+1, descriptor.CoordinatorID, coordinatorID)
			}
			if descriptor.DomainIdentity != domainIdentity {
				return nil, fmt.Errorf("%w: argument %d uses transaction domain %q; expected %q", ErrInvalidHostArgumentTransaction, index+1, descriptor.DomainIdentity, domainIdentity)
			}
		}

		locationIdentity := descriptor.Location.Identity()
		if _, exists := seenLocations[locationIdentity]; exists {
			continue
		}
		seenLocations[locationIdentity] = struct{}{}
		descriptors = append(descriptors, descriptor)
	}
	return descriptors, nil
}
