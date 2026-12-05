package runtime

import (
	"errors"
	"fmt"
	"sync"
)

// AutomationResourceScope owns temporary resources created while preparing
// or executing one Automation call. Resources are released in reverse order.
// It is platform-neutral so native adapters can use it for BSTR, SAFEARRAY,
// VARIANT buffers, and COM interface references without leaking OS details
// into the language runtime.
type AutomationResourceScope struct {
	mu        sync.Mutex
	resources []*AutomationResource
	closed    bool
	closeDone chan struct{}
	closeErr  error
}

// AutomationResource represents one cleanup obligation. Close releases the
// resource once; Disown transfers responsibility to another owner without
// running the cleanup callback.
type AutomationResource struct {
	mu      sync.Mutex
	cleanup func() error
	done    bool
}

// Own registers a cleanup callback. A nil callback is rejected. If the scope
// has already closed, cleanup runs immediately and the call returns an error.
func (s *AutomationResourceScope) Own(cleanup func() error) (*AutomationResource, error) {
	if s == nil {
		return nil, errors.New("nil Automation resource scope")
	}
	if cleanup == nil {
		return nil, errors.New("nil Automation resource cleanup")
	}
	resource := &AutomationResource{cleanup: cleanup}
	s.mu.Lock()
	if !s.closed {
		s.resources = append(s.resources, resource)
		s.mu.Unlock()
		return resource, nil
	}
	s.mu.Unlock()
	err := resource.Close()
	if err != nil {
		return nil, fmt.Errorf("Automation scope is closed; late resource cleanup failed: %w", err)
	}
	return nil, errors.New("Automation resource scope is already closed")
}

// Close releases all resources in reverse registration order. It is safe to
// call repeatedly; cleanup errors are combined and do not prevent later
// resources from being released.
func (s *AutomationResourceScope) Close() error {
	if s == nil {
		return nil
	}
	s.mu.Lock()
	if s.closed {
		done := s.closeDone
		s.mu.Unlock()
		<-done
		s.mu.Lock()
		err := s.closeErr
		s.mu.Unlock()
		return err
	}
	s.closed = true
	s.closeDone = make(chan struct{})
	done := s.closeDone
	resources := append([]*AutomationResource(nil), s.resources...)
	s.resources = nil
	s.mu.Unlock()

	var result error
	for i := len(resources) - 1; i >= 0; i-- {
		if err := resources[i].Close(); err != nil {
			result = errors.Join(result, fmt.Errorf("Automation resource %d cleanup: %w", i, err))
		}
	}
	s.mu.Lock()
	s.closeErr = result
	close(done)
	s.mu.Unlock()
	return result
}

// Close discharges this resource's cleanup obligation exactly once.
func (r *AutomationResource) Close() error {
	if r == nil {
		return nil
	}
	r.mu.Lock()
	if r.done {
		r.mu.Unlock()
		return nil
	}
	r.done = true
	cleanup := r.cleanup
	r.cleanup = nil
	r.mu.Unlock()
	if cleanup == nil {
		return nil
	}
	return cleanup()
}

// Disown marks the resource as transferred to another owner. Its cleanup
// callback will not run when either the resource or its former scope closes.
func (r *AutomationResource) Disown() error {
	if r == nil {
		return errors.New("nil Automation resource")
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.done {
		return errors.New("Automation resource is already closed or transferred")
	}
	r.done = true
	r.cleanup = nil
	return nil
}
