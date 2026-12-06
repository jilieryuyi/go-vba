package govba_test

import (
	"context"
	"errors"
	"reflect"
	"testing"

	govba "github.com/jilieryuyi/go-vba"
)

type metadataPanicArrayReference struct {
	value   govba.Value
	panic   error
	events  []string
	held    int
	writes  int
}

func (r *metadataPanicArrayReference) Read() (govba.Value, error) {
	r.events = append(r.events, "read")
	return r.value.Clone(), nil
}

func (r *metadataPanicArrayReference) Write(value govba.Value) error {
	r.events = append(r.events, "write")
	if r.held != 1 {
		return errors.New("array write without lease")
	}
	r.writes++
	r.value = value.Clone()
	return nil
}

func (r *metadataPanicArrayReference) ArrayMetadata() (govba.HostArrayArgumentMetadata, error) {
	r.events = append(r.events, "metadata")
	panic(r.panic)
}

func (r *metadataPanicArrayReference) ArgumentReferenceIdentity() string {
	return "metadata-panic-array"
}

func (r *metadataPanicArrayReference) ArrayStorageIdentity() string {
	return "metadata-panic-array"
}

func (r *metadataPanicArrayReference) AcquireArgumentLease() (func() error, error) {
	r.events = append(r.events, "acquire")
	r.held++
	return func() error {
		r.events = append(r.events, "release")
		r.held--
		return nil
	}, nil
}

var _ govba.HostArrayArgumentReference = (*metadataPanicArrayReference)(nil)
var _ govba.HostArrayArgumentReferenceIdentity = (*metadataPanicArrayReference)(nil)
var _ govba.HostArgumentLease = (*metadataPanicArrayReference)(nil)

func TestExternalSessionReleasesArrayLeaseWhenMetadataCallbackPanics(t *testing.T) {
	value, err := govba.ArrayWithBounds([]govba.ArrayBound{{Lower: 0, Upper: 0}}, govba.Long(7))
	if err != nil {
		t.Fatal(err)
	}
	panicCause := errors.New("Host array metadata panic")
	reference := &metadataPanicArrayReference{value: value, panic: panicCause}

	session := govba.NewSession()
	source := `Public Sub Touch(ByRef values() As Long)
    values(0) = values(0) + 1
End Sub`
	if err := session.RegisterModule("MetadataPanicLease", source); err != nil {
		t.Fatalf("register module: %v", err)
	}

	_, _, err = session.InvokePublicProcedureWithHostArgumentsContext(
		context.Background(),
		"MetadataPanicLease",
		"Touch",
		[]govba.HostProcedureArgument{{Value: govba.Empty(), Reference: reference}},
	)
	if !errors.Is(err, panicCause) {
		t.Fatalf("invocation error = %v, want original metadata panic cause", err)
	}
	var capabilityPanic *govba.HostArgumentCapabilityPanicError
	if !errors.As(err, &capabilityPanic) {
		t.Fatalf("invocation error type = %T, want *HostArgumentCapabilityPanicError", err)
	}
	if capabilityPanic.Capability != "array metadata" {
		t.Fatalf("panic capability = %q, want array metadata", capabilityPanic.Capability)
	}
	wantEvents := []string{"acquire", "metadata", "release"}
	if !reflect.DeepEqual(reference.events, wantEvents) {
		t.Fatalf("Host callback order = %#v, want %#v", reference.events, wantEvents)
	}
	if reference.held != 0 {
		t.Fatalf("remaining Host leases = %d, want 0", reference.held)
	}
	if reference.writes != 0 {
		t.Fatalf("Host writes = %d, want 0", reference.writes)
	}
}
