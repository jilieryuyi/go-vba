package interpreter

import (
	"errors"
	"testing"
	"time"

	"github.com/jilieryuyi/go-vba/internal/runtime"
)

func TestEnvironmentCloseRetryOwnsFailedReleaseAfterConcurrentContenders(t *testing.T) {
	const contenders = 32
	releaseFailure := errors.New("temporary Host Release failure")

	env := NewEnvironment()
	state := &environmentCloseReentrantState{}
	entered := make(chan struct{})
	unblock := make(chan struct{})
	attempts := 0
	object := &environmentCloseReentrantObject{state: state}
	object.onClose = func() {
		close(entered)
		<-unblock
	}
	object.closeError = func() error {
		attempts++
		if attempts == 1 {
			return releaseFailure
		}
		return nil
	}
	if err := env.Declare("resource", runtime.ObjectValue(object), false); err != nil {
		t.Fatalf("declare resource: %v", err)
	}

	firstResult := make(chan error, 1)
	go func() { firstResult <- env.Close() }()
	select {
	case <-entered:
	case <-time.After(5 * time.Second):
		close(unblock)
		t.Fatal("timed out waiting for initial Host Release")
	}

	results := make(chan error, contenders)
	for i := 0; i < contenders; i++ {
		go func() { results <- env.Close() }()
	}
	for i := 0; i < contenders; i++ {
		select {
		case err := <-results:
			if !errors.Is(err, ErrEnvironmentClosing) {
				close(unblock)
				<-firstResult
				t.Fatalf("contender %d returned %v, want ErrEnvironmentClosing", i, err)
			}
		case <-time.After(5 * time.Second):
			close(unblock)
			<-firstResult
			t.Fatalf("timed out waiting for contender %d", i)
		}
	}

	close(unblock)
	select {
	case err := <-firstResult:
		if !errors.Is(err, releaseFailure) {
			t.Fatalf("initial Close error = %v, want release failure", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("timed out waiting for failed owning Close")
	}
	if env.closeComplete.Load() {
		t.Fatal("Environment marked complete after failed Host Release")
	}

	if err := env.Close(); err != nil {
		t.Fatalf("retry Close: %v", err)
	}
	if attempts != 2 {
		t.Fatalf("Host Release attempts = %d, want failed attempt plus one successful retry", attempts)
	}
	if state.closeCalls != 2 {
		t.Fatalf("Host Close callback calls = %d, want 2 attempts", state.closeCalls)
	}
	if !env.closeComplete.Load() || env.closing {
		t.Fatalf("Environment lifecycle after successful retry: complete=%v closing=%v", env.closeComplete.Load(), env.closing)
	}
	if err := env.Close(); err != nil {
		t.Fatalf("idempotent Close after retry: %v", err)
	}
	if attempts != 2 {
		t.Fatalf("Host Release attempts after idempotent Close = %d, want 2", attempts)
	}
}
