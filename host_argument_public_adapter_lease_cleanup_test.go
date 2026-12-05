package govba_test

import (
	"context"
	"errors"
	"reflect"
	"testing"

	govba "github.com/jilieryuyi/go-vba"
)

type publicLeaseReference struct {
	identity  string
	value     govba.Value
	events    *[]string
	acquireErr error
	releaseErr error
	held      int
	writes    int
}

func (r *publicLeaseReference) Read() (govba.Value, error) {
	*r.events = append(*r.events, "read:"+r.identity)
	return r.value.Clone(), nil
}

func (r *publicLeaseReference) Write(value govba.Value) error {
	if r.held != 1 {
		return errors.New("Host write occurred without its Lease held")
	}
	*r.events = append(*r.events, "write:"+r.identity)
	r.writes++
	r.value = value.Clone()
	return nil
}

func (r *publicLeaseReference) ArgumentReferenceIdentity() string {
	return r.identity
}

func (r *publicLeaseReference) AcquireArgumentLease() (func() error, error) {
	*r.events = append(*r.events, "acquire:"+r.identity)
	if r.acquireErr != nil {
		return nil, r.acquireErr
	}
	r.held++
	return func() error {
		*r.events = append(*r.events, "release:"+r.identity)
		r.held--
		return r.releaseErr
	}, nil
}

func TestExternalSessionReleasesEarlierLeasesWhenLaterByRefAcquisitionFails(t *testing.T) {
	acquireFailure := errors.New("second Host location lease unavailable")
	releaseFailure := errors.New("first Host location lease release failed")
	events := []string{}
	first := &publicLeaseReference{
		identity: "a-location", value: govba.Long(10), events: &events,
		releaseErr: releaseFailure,
	}
	second := &publicLeaseReference{
		identity: "z-location", value: govba.Long(20), events: &events,
		acquireErr: acquireFailure,
	}

	session := govba.NewSession()
	source := `Public Sub ChangePair(ByRef firstValue As Long, ByRef secondValue As Long)
    firstValue = firstValue + 1
    secondValue = secondValue + 1
End Sub`
	if err := session.RegisterModule("PublicLeaseCleanup", source); err != nil {
		t.Fatalf("register module: %v", err)
	}

	_, _, err := session.InvokePublicProcedureWithHostArgumentsContext(
		context.Background(),
		"PublicLeaseCleanup",
		"ChangePair",
		[]govba.HostProcedureArgument{
			{Value: govba.Empty(), Reference: first},
			{Value: govba.Empty(), Reference: second},
		},
	)
	if !errors.Is(err, acquireFailure) {
		t.Fatalf("invocation error = %v, want acquisition failure", err)
	}
	if !errors.Is(err, releaseFailure) {
		t.Fatalf("invocation error = %v, want earlier lease release failure too", err)
	}
	var acquireErr *govba.HostArgumentLeaseAcquireError
	if !errors.As(err, &acquireErr) {
		t.Fatalf("invocation error type = %T, want *HostArgumentLeaseAcquireError", err)
	}
	if !errors.Is(acquireErr.CleanupError, releaseFailure) {
		t.Fatalf("cleanup error = %v, want %v", acquireErr.CleanupError, releaseFailure)
	}

	wantEvents := []string{
		"acquire:a-location",
		"acquire:z-location",
		"release:a-location",
	}
	if !reflect.DeepEqual(events, wantEvents) {
		t.Fatalf("Host callback order = %#v, want %#v", events, wantEvents)
	}
	if first.held != 0 || second.held != 0 {
		t.Fatalf("remaining lease counts = %d/%d, want 0/0", first.held, second.held)
	}
	if first.writes != 0 || second.writes != 0 {
		t.Fatalf("Host writes after acquisition failure = %d/%d, want 0/0", first.writes, second.writes)
	}
	valueA, _ := first.value.Int64()
	valueB, _ := second.value.Int64()
	if valueA != 10 || valueB != 20 {
		t.Fatalf("Host values after acquisition failure = %d/%d, want 10/20", valueA, valueB)
	}
}

func TestExternalSessionHoldsMultipleLeasesThroughWritebackAndReleasesInReverseOrder(t *testing.T) {
	events := []string{}
	first := &publicLeaseReference{identity: "z-location", value: govba.Long(1), events: &events}
	second := &publicLeaseReference{identity: "a-location", value: govba.Long(2), events: &events}
	session := govba.NewSession()
	source := "Public Sub ChangePair(ByRef firstValue As Long, ByRef secondValue As Long)\n" +
		"    firstValue = firstValue + 10\n" +
		"    secondValue = secondValue + 20\n" +
		"End Sub"
	if err := session.RegisterModule("PublicLeaseSuccess", source); err != nil {
		t.Fatalf("register module: %v", err)
	}
	_, _, err := session.InvokePublicProcedureWithHostArgumentsContext(context.Background(), "PublicLeaseSuccess", "ChangePair", []govba.HostProcedureArgument{
		{Value: govba.Empty(), Reference: first},
		{Value: govba.Empty(), Reference: second},
	})
	if err != nil { t.Fatalf("invoke: %v", err) }
	want := []string{
		"acquire:a-location", "acquire:z-location",
		"read:z-location", "read:a-location",
		"write:z-location", "write:a-location",
		"release:z-location", "release:a-location",
	}
	if !reflect.DeepEqual(events, want) { t.Fatalf("Host callback order = %#v, want %#v", events, want) }
	if first.held != 0 || second.held != 0 { t.Fatalf("remaining leases = %d/%d, want 0/0", first.held, second.held) }
	valueA, _ := first.value.Int64()
	valueB, _ := second.value.Int64()
	if valueA != 11 || valueB != 22 { t.Fatalf("Host values = %d/%d, want 11/22", valueA, valueB) }
	if first.writes != 1 || second.writes != 1 { t.Fatalf("Host writes = %d/%d, want 1/1", first.writes, second.writes) }
}
