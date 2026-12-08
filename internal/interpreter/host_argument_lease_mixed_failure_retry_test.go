package interpreter

import (
	"errors"
	"reflect"
	"testing"

	"github.com/jilieryuyi/go-vba/internal/runtime"
)

type mixedFailureHostLeaseReference struct {
	identity string
	events   *[]string
	held     int
	attempts int
	failWith error
	panicOnFirst bool
}

func (r *mixedFailureHostLeaseReference) Read() (runtime.Variant, error) {
	return runtime.Empty(), nil
}
func (r *mixedFailureHostLeaseReference) Write(runtime.Variant) error { return nil }
func (r *mixedFailureHostLeaseReference) ArgumentReferenceIdentity() string {
	return r.identity
}
func (r *mixedFailureHostLeaseReference) AcquireArgumentLease() (func() error, error) {
	*r.events = append(*r.events, "acquire:"+r.identity)
	r.held++
	return func() error {
		r.attempts++
		*r.events = append(*r.events, "release:"+r.identity)
		if r.attempts == 1 && r.panicOnFirst {
			panic(r.failWith)
		}
		if r.attempts == 1 && r.failWith != nil {
			return r.failWith
		}
		r.held--
		return nil
	}, nil
}

func TestAcquireHostArgumentLeasesRetriesMixedErrorAndPanicInLIFOOrder(t *testing.T) {
	events := []string{}
	panicCause := errors.New("lease C release panic")
	releaseCause := errors.New("lease B release error")
	first := &mixedFailureHostLeaseReference{identity: "a", events: &events}
	second := &mixedFailureHostLeaseReference{identity: "b", events: &events, failWith: releaseCause}
	third := &mixedFailureHostLeaseReference{identity: "c", events: &events, failWith: panicCause, panicOnFirst: true}

	release, err := acquireHostArgumentLeases([]hostArgumentLeaseRequest{
		{key: "c", reference: third},
		{key: "a", reference: first},
		{key: "b", reference: second},
	})
	if err != nil {
		t.Fatalf("acquire leases: %v", err)
	}

	firstErr := release()
	if !errors.Is(firstErr, releaseCause) || !errors.Is(firstErr, panicCause) {
		t.Fatalf("first release error = %v, want both error and panic causes", firstErr)
	}
	if first.held != 0 || second.held != 1 || third.held != 1 {
		t.Fatalf("held after first release = %d/%d/%d, want 0/1/1", first.held, second.held, third.held)
	}
	if first.attempts != 1 || second.attempts != 1 || third.attempts != 1 {
		t.Fatalf("attempts after first release = %d/%d/%d, want 1/1/1", first.attempts, second.attempts, third.attempts)
	}

	if err := release(); err != nil {
		t.Fatalf("retry release: %v", err)
	}
	if first.held != 0 || second.held != 0 || third.held != 0 {
		t.Fatalf("held after retry = %d/%d/%d, want 0/0/0", first.held, second.held, third.held)
	}
	if first.attempts != 1 || second.attempts != 2 || third.attempts != 2 {
		t.Fatalf("attempts after retry = %d/%d/%d, want 1/2/2", first.attempts, second.attempts, third.attempts)
	}
	if err := release(); err != nil {
		t.Fatalf("release after completion: %v", err)
	}
	if first.attempts != 1 || second.attempts != 2 || third.attempts != 2 {
		t.Fatal("completed cleanup replayed a release callback")
	}

	want := []string{
		"acquire:a", "acquire:b", "acquire:c",
		"release:c", "release:b", "release:a",
		"release:c", "release:b",
	}
	if !reflect.DeepEqual(events, want) {
		t.Fatalf("events = %#v, want %#v", events, want)
	}
}
