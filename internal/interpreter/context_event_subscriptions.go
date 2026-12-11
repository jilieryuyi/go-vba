package interpreter

import (
	"errors"
	"fmt"
	"sort"
	"sync"
)

var errContextEventUnsubscribeInProgress = errors.New("event subscription unsubscription is already in progress")

type contextEventSubscription struct {
	mu          sync.Mutex
	unsubscribe func()
	closed      bool
	closing     bool
}

func (s *contextEventSubscription) close() error {
	if s == nil {
		return nil
	}
	s.mu.Lock()
	if s.closed {
		s.mu.Unlock()
		return nil
	}
	if s.closing {
		s.mu.Unlock()
		return errContextEventUnsubscribeInProgress
	}
	if s.unsubscribe == nil {
		s.closed = true
		s.mu.Unlock()
		return nil
	}
	remove := s.unsubscribe
	s.closing = true
	s.mu.Unlock()

	// Never hold the subscription mutex while calling an external adapter:
	// the adapter may synchronously re-enter the returned unsubscribe closure.
	err := invokeContextCleanup(remove, func(callback func()) error {
		callback()
		return nil
	})

	s.mu.Lock()
	s.closing = false
	if err == nil {
		s.closed = true
	}
	s.mu.Unlock()
	return err
}

func (c *EvaluationContext) retainEventSubscription(unsubscribe func()) (func(), error) {
	if c == nil || unsubscribe == nil {
		return nil, errors.New("cannot retain a nil event subscription")
	}
	subscription := &contextEventSubscription{unsubscribe: unsubscribe}
	c.eventSubscriptionsMu.Lock()
	if c.closedState.Load() || c.closingState.Load() {
		c.eventSubscriptionsMu.Unlock()
		return nil, ErrEvaluationContextClosed
	}
	c.nextEventSubscriptionID++
	id := c.nextEventSubscriptionID
	if c.eventSubscriptions == nil {
		c.eventSubscriptions = make(map[uint64]*contextEventSubscription)
	}
	c.eventSubscriptions[id] = subscription
	c.eventSubscriptionsMu.Unlock()

	return func() {
		// Explicit host unsubscription is itself an external operation. Keep
		// Close from dismantling the Context while the adapter executes its
		// callback, which may synchronously re-enter GoVBA.
		release, admissionErr := c.beginExternalOperation()
		if admissionErr != nil {
			return
		}
		defer release()
		if err := subscription.close(); err != nil {
			// The obligation remains in the Context registry. Close will retry
			// it even though the public unsubscribe signature cannot return an error.
			return
		}
		c.eventSubscriptionsMu.Lock()
		delete(c.eventSubscriptions, id)
		c.eventSubscriptionsMu.Unlock()
	}, nil
}

func (c *EvaluationContext) closeEventSubscriptions() error {
	if c == nil {
		return nil
	}
	c.eventSubscriptionsMu.Lock()
	pending := make(map[uint64]*contextEventSubscription, len(c.eventSubscriptions))
	for id, subscription := range c.eventSubscriptions {
		pending[id] = subscription
	}
	c.eventSubscriptionsMu.Unlock()

	var result error
	ids := make([]uint64, 0, len(pending))
	for id := range pending {
		ids = append(ids, id)
	}
	sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
	for _, id := range ids {
		subscription := pending[id]
		if err := subscription.close(); err != nil {
			result = errors.Join(result, fmt.Errorf("unsubscribe Context event subscription %d: %w", id, err))
			continue
		}
		c.eventSubscriptionsMu.Lock()
		delete(c.eventSubscriptions, id)
		c.eventSubscriptionsMu.Unlock()
	}
	return result
}
