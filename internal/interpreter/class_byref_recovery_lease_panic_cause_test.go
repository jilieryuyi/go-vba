package interpreter

import (
	"errors"
	"testing"

	"github.com/jilieryuyi/go-vba/internal/runtime"
)

type panicCauseRecoveryLeaseProvider struct {
	panicValue any
}

func (p *panicCauseRecoveryLeaseProvider) AcquireArgumentRecoveryLease() (func() error, error) {
	panic(p.panicValue)
}

func TestByRefRecoveryLeaseAcquisitionPanicPreservesErrorCause(t *testing.T) {
	cause := errors.New("adapter acquisition panic cause")
	release, err := acquireHostByRefRecoveryLease(&panicCauseRecoveryLeaseProvider{panicValue: cause})
	if release != nil {
		t.Fatal("acquisition panic returned a release callback; no callback was transferred")
	}
	if !errors.Is(err, cause) {
		t.Fatalf("acquisition panic error = %v, want errors.Is cause", err)
	}
	var panicErr *hostByRefRecoveryLeasePanicError
	if !errors.As(err, &panicErr) || panicErr.callback != "acquisition" {
		t.Fatalf("acquisition panic error type = %T (%v), want typed acquisition panic", err, err)
	}
}

func TestByRefRecoveryLeaseReleasePanicPreservesErrorCause(t *testing.T) {
	cause := errors.New("adapter release panic cause")
	err := releaseHostByRefRecoveryLease(func() error {
		panic(cause)
	})
	if !errors.Is(err, cause) {
		t.Fatalf("release panic error = %v, want errors.Is cause", err)
	}
	var panicErr *hostByRefRecoveryLeasePanicError
	if !errors.As(err, &panicErr) || panicErr.callback != "release" {
		t.Fatalf("release panic error type = %T (%v), want typed release panic", err, err)
	}
}

// Compile-time assertion keeps the fake aligned with the optional runtime API.
var _ runtime.ArgumentReferenceRecoveryLease = (*panicCauseRecoveryLeaseProvider)(nil)


func TestByRefRecoveryLeaseAcquisitionPanicNilIsCaptured(t *testing.T) {
	release, err := acquireHostByRefRecoveryLease(&panicCauseRecoveryLeaseProvider{panicValue: nil})
	if release != nil {
		t.Fatal("panic(nil) acquisition returned a release callback")
	}
	var panicErr *hostByRefRecoveryLeasePanicError
	if !errors.As(err, &panicErr) || panicErr.callback != "acquisition" {
		t.Fatalf("acquisition panic(nil) error = %T (%v), want typed acquisition panic", err, err)
	}
}

func TestByRefRecoveryLeaseReleasePanicNilIsCaptured(t *testing.T) {
	err := releaseHostByRefRecoveryLease(func() error {
		panic(nil)
	})
	var panicErr *hostByRefRecoveryLeasePanicError
	if !errors.As(err, &panicErr) || panicErr.callback != "release" {
		t.Fatalf("release panic(nil) error = %T (%v), want typed release panic", err, err)
	}
}
