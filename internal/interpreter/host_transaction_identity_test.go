package interpreter

import (
	"errors"
	"testing"

	"github.com/jilieryuyi/go-vba/internal/runtime"
)

type hostTransactionIdentityProbe struct {
	identity string
	calls    int
}

func (p *hostTransactionIdentityProbe) ArgumentReferenceIdentity() string {
	return p.identity
}

func (p *hostTransactionIdentityProbe) HostArgumentTransactionIdentity() string {
	p.calls++
	return p.identity
}

func (p *hostTransactionIdentityProbe) Read() (runtime.Variant, error) {
	return runtime.Variant{}, nil
}

func (p *hostTransactionIdentityProbe) Write(runtime.Variant) error {
	return nil
}

type hostTransactionIdentityWithoutCapability struct{}

func (*hostTransactionIdentityWithoutCapability) Read() (runtime.Variant, error) {
	return runtime.Variant{}, nil
}

func (*hostTransactionIdentityWithoutCapability) Write(runtime.Variant) error {
	return nil
}

func TestHostArgumentTransactionIdentityPairValidation(t *testing.T) {
	tests := []struct {
		name          string
		leaseIdentity string
		versionedID   string
		wantMatch     bool
	}{
		{name: "matching identities", leaseIdentity: "tx-1", versionedID: "tx-1", wantMatch: true},
		{name: "different identities", leaseIdentity: "tx-1", versionedID: "tx-2"},
		{name: "empty lease identity", versionedID: "tx-1"},
		{name: "empty versioned identity", leaseIdentity: "tx-1"},
		{name: "both identities empty"},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			lease := &hostTransactionIdentityProbe{identity: test.leaseIdentity}
			versioned := &hostTransactionIdentityProbe{identity: test.versionedID}

			got, matchErr := hostArgumentTransactionIdentitiesMatch(lease, versioned)
			if matchErr != nil {
				t.Fatalf("identity match error = %v", matchErr)
			}
			if got != test.wantMatch {
				t.Fatalf("identity match = %v, want %v", got, test.wantMatch)
			}
			if lease.calls != 1 || versioned.calls != 1 {
				t.Fatalf("identity callback counts = %d/%d, want 1/1", lease.calls, versioned.calls)
			}
		})
	}
}

// A counterpart that claims versioned-reference participation without
// exposing the transaction identity capability is a contract violation, not
// a silent mismatch: the pair cannot be compared at all.
func TestHostArgumentTransactionIdentityPairRejectsMissingCapability(t *testing.T) {
	lease := &hostTransactionIdentityProbe{identity: "tx-1"}
	versioned := &hostTransactionIdentityWithoutCapability{}

	matched, matchErr := hostArgumentTransactionIdentitiesMatch(lease, versioned)
	if matchErr == nil || !errors.Is(matchErr, ErrUnsupportedArgument) {
		t.Fatalf("identity match error = %v, want ErrUnsupportedArgument", matchErr)
	}
	if matched {
		t.Fatal("identity pair without transaction identity capability unexpectedly matched")
	}
	if lease.calls != 1 {
		t.Fatalf("lease identity callback count = %d, want 1 (lease side is sampled before the counterpart capability check)", lease.calls)
	}
}

func TestHostArgumentTransactionIdentityPairRejectsTypedNilBeforeCallbacks(t *testing.T) {
	lease := &hostTransactionIdentityProbe{identity: "tx-1"}
	var versioned *hostTransactionIdentityProbe

	matched, matchErr := hostArgumentTransactionIdentitiesMatch(lease, versioned)
	if matchErr != nil {
		t.Fatalf("identity match error = %v", matchErr)
	}
	if matched {
		t.Fatal("typed-nil versioned reference unexpectedly matched")
	}
	if lease.calls != 0 {
		t.Fatalf("lease identity callback count = %d, want 0 for typed-nil pair", lease.calls)
	}
}
