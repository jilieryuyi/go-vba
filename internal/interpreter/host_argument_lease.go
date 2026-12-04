package interpreter

import (
	"errors"
	"fmt"
	"sort"

	"github.com/jilieryuyi/go-vba/internal/runtime"
)

type hostArgumentLeaseRequest struct {
	key       string
	reference runtime.ArgumentReference
}

// acquireHostArgumentLeases acquires each unique Host location at most once.
// The first wrapper for an identity is the same wrapper used by staging and
// write-back, so it is also the lease authority for that location.
func acquireHostArgumentLeases(requests []hostArgumentLeaseRequest) (func() error, error) {
	// A location may be represented by several interchangeable wrappers.
	// Keep the first lease-capable wrapper, not merely the first wrapper: the
	// first staging proxy may implement legacy ArgumentReference only while a
	// later alias supplies the optional lease capability for the same identity.
	byKey := make(map[string]runtime.ArgumentReferenceLease, len(requests))
	for _, request := range requests {
		if request.reference == nil {
			continue
		}
		leased, ok := request.reference.(runtime.ArgumentReferenceLease)
		if !ok || leased == nil {
			continue
		}
		if _, exists := byKey[request.key]; !exists {
			byKey[request.key] = leased
		}
	}
	keys := make([]string, 0, len(byKey))
	for key := range byKey {
		keys = append(keys, key)
	}
	sort.Strings(keys)

	type acquiredLease struct {
		key     string
		release func() error
	}
	acquired := make([]acquiredLease, 0, len(keys))
	released := false
	releaseAll := func() error {
		if released {
			return nil
		}
		released = true
		var releaseErrors []error
		for i := len(acquired) - 1; i >= 0; i-- {
			if err := callHostLeaseRelease(acquired[i].release); err != nil {
				releaseErrors = append(releaseErrors, fmt.Errorf("release Host ByRef lease %q: %w", acquired[i].key, err))
			}
		}
		return errors.Join(releaseErrors...)
	}
	// A buggy adapter may panic while acquiring a later location. Do not leak
	// leases already acquired for earlier locations.
	defer func() {
		if recovered := recover(); recovered != nil {
			_ = releaseAll()
			panic(recovered)
		}
	}()

	for _, key := range keys {
		leased := byKey[key]
		release, err := leased.AcquireArgumentLease()
		if err != nil {
			return nil, errors.Join(fmt.Errorf("acquire Host ByRef lease %q: %w", key, err), releaseAll())
		}
		if release == nil {
			return nil, errors.Join(fmt.Errorf("acquire Host ByRef lease %q: nil release function", key), releaseAll())
		}
		acquired = append(acquired, acquiredLease{key: key, release: release})
	}
	return releaseAll, nil
}

func callHostLeaseRelease(release func() error) (err error) {
	defer func() {
		if recovered := recover(); recovered != nil {
			err = fmt.Errorf("Host lease release panicked: %v", recovered)
		}
	}()
	return release()
}
