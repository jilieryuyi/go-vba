package interpreter

import (
	"errors"
	"testing"

	"github.com/jilieryuyi/go-vba/internal/runtime"
)

func TestByRefBorrowerKeepsOwnerEnvironmentAlive(t *testing.T) {
	owner := NewEnvironment()
	if err := owner.Declare("value", runtime.String("alive"), false); err != nil {
		t.Fatalf("declare owner value: %v", err)
	}
	cell, err := owner.findVariable("value")
	if err != nil {
		t.Fatalf("find owner cell: %v", err)
	}

	borrower := NewEnvironment()
	if err := borrower.BindReference("alias", cell); err != nil {
		t.Fatalf("bind ByRef alias: %v", err)
	}
	if err := owner.Close(); !errors.Is(err, ErrEnvironmentCleanupPending) {
		t.Fatalf("owner Close with active borrower = %v, want ErrEnvironmentCleanupPending", err)
	}
	if owner.closeComplete.Load() {
		t.Fatal("owner completed teardown while a ByRef borrower remained active")
	}
	got, err := borrower.Get("alias")
	if err != nil {
		t.Fatalf("read borrowed value after rejected owner Close: %v", err)
	}
	if text, _ := got.Text(); text != "alive" {
		t.Fatalf("borrowed value = %q, want alive", text)
	}

	if err := borrower.Close(); err != nil {
		t.Fatalf("close borrower: %v", err)
	}
	if err := owner.Close(); err != nil {
		t.Fatalf("close owner after borrower: %v", err)
	}
	if !owner.closeComplete.Load() {
		t.Fatal("owner did not complete teardown after borrower released dependency")
	}
}

func TestRejectedByRefBindingDoesNotRegisterBorrower(t *testing.T) {
	owner := NewEnvironment()
	if err := owner.Declare("value", runtime.String("alive"), false); err != nil {
		t.Fatalf("declare owner value: %v", err)
	}
	cell, err := owner.findVariable("value")
	if err != nil {
		t.Fatalf("find owner cell: %v", err)
	}
	borrower := NewEnvironment()
	if err := borrower.Declare("alias", runtime.String("occupied"), false); err != nil {
		t.Fatalf("declare occupied alias: %v", err)
	}
	if err := borrower.BindReference("alias", cell); !errors.Is(err, ErrDuplicateVariable) {
		t.Fatalf("duplicate BindReference = %v, want ErrDuplicateVariable", err)
	}
	if err := owner.Close(); err != nil {
		t.Fatalf("owner Close after rejected binding: %v", err)
	}
	if err := borrower.Close(); err != nil {
		t.Fatalf("close borrower: %v", err)
	}
}
