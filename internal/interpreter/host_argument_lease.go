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
	byKey := make(map[string]runtime.ArgumentReference, len(requests))
	for _, request := range requests {
		if request.reference == nil {
			continue
		}
		if _, exists := byKey[request.key]; !exists {
			byKey[request.key] = request.reference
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
	releaseAll := func() error {
		var releaseErrors []error
		for i := len(acquired) - 1; i >= 0; i-- {
			if err := acquired[i].release(); err != nil {
				releaseErrors = append(releaseErrors, fmt.Errorf("release Host ByRef lease %q: %w", acquired[i].key, err))
			}
		}
		return errors.Join(releaseErrors...)
	}

	for _, key := range keys {
		leased, ok := byKey[key].(runtime.ArgumentReferenceLease)
		if !ok {
			continue
		}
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
