package interpreter

import (
	"errors"
	"reflect"
	"testing"

	"github.com/jilieryuyi/go-vba/internal/runtime"
)

type batchRetryHostLeaseReference struct {
	name       string
	events     *[]string
	failures   int
	acquisitions int
	releases   int
}

func (r *batchRetryHostLeaseReference) Read() (runtime.Variant, error) {
	return runtime.Long(1), nil
}

func (r *batchRetryHostLeaseReference) Write(runtime.Variant) error { return nil }

func (r *batchRetryHostLeaseReference) AcquireArgumentLease() (func() error, error) {
	r.acquisitions++
	return func() error {
		r.releases++
		*r.events = append(*r.events, r.name)
		if r.failures > 0 {
			r.failures--
			return errors.New("transient release failure: " + r.name)
		}
		return nil
	}, nil
}

func TestAcquireHostArgumentLeasesRetriesOnlyFailedReleasesInLIFOOrder(t *testing.T) {
	var events []string
	a := &batchRetryHostLeaseReference{name: "a", events: &events}
	b := &batchRetryHostLeaseReference{name: "b", events: &events, failures: 1}
	c := &batchRetryHostLeaseReference{name: "c", events: &events, failures: 1}

	// Requests intentionally arrive out of order. Acquisition is sorted by
	// logical identity; release is LIFO. Failed releases remain owned and are
	// retried without invoking already successful release callbacks again.
	release, err := acquireHostArgumentLeases([]hostArgumentLeaseRequest{
		{key: "c", reference: c},
		{key: "a", reference: a},
		{key: "b", reference: b},
	})
	if err != nil {
		t.Fatalf("acquire leases: %v", err)
	}
	firstErr := release()
	if firstErr == nil {
		t.Fatal("first release should report the two injected failures")
	}
	if want := []string{"c", "b", "a"}; !reflect.DeepEqual(events, want) {
		t.Fatalf("first release order = %v, want %v", events, want)
	}
	if a.releases != 1 || b.releases != 1 || c.releases != 1 {
		t.Fatalf("first release counts = a:%d b:%d c:%d, want 1 each", a.releases, b.releases, c.releases)
	}

	secondErr := release()
	if secondErr != nil {
		t.Fatalf("retry failed releases: %v", secondErr)
	}
	if want := []string{"c", "b", "a", "c", "b"}; !reflect.DeepEqual(events, want) {
		t.Fatalf("retry order/events = %v, want %v", events, want)
	}
	if a.releases != 1 || b.releases != 2 || c.releases != 2 {
		t.Fatalf("final release counts = a:%d b:%d c:%d, want 1/2/2", a.releases, b.releases, c.releases)
	}

	// The returned cleanup closure is idempotent after all obligations have
	// been discharged.
	if err := release(); err != nil {
		t.Fatalf("release after completion: %v", err)
	}
	if len(events) != 5 {
		t.Fatalf("completed cleanup invoked callbacks again: events=%v", events)
	}
}
