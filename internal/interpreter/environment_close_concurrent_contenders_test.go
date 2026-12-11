package interpreter

import (
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/jilieryuyi/go-vba/internal/runtime"
)

// A single in-flight teardown must remain the sole owner even when many
// independent callers attempt Close while a Host Release callback is blocked.
func TestEnvironmentCloseRejectsConcurrentContenderBatch(t *testing.T) {
	const contenders = 32

	env := NewEnvironment()
	state := &environmentCloseReentrantState{}
	entered := make(chan struct{})
	release := make(chan struct{})
	object := &environmentCloseReentrantObject{state: state}
	object.onClose = func() {
		close(entered)
		<-release
	}
	if err := env.Declare("resource", runtime.ObjectValue(object), false); err != nil {
		t.Fatalf("declare resource: %v", err)
	}

	firstResult := make(chan error, 1)
	go func() { firstResult <- env.Close() }()

	select {
	case <-entered:
	case <-time.After(5 * time.Second):
		close(release)
		t.Fatal("timed out waiting for the first Close to enter Host Release")
	}

	results := make(chan error, contenders)
	for i := 0; i < contenders; i++ {
		go func() { results <- env.Close() }()
	}

	for i := 0; i < contenders; i++ {
		select {
		case err := <-results:
			if !errors.Is(err, ErrEnvironmentClosing) {
				close(release)
				<-firstResult
				t.Fatalf("concurrent Close contender %d returned %v, want ErrEnvironmentClosing", i, err)
			}
		case <-time.After(5 * time.Second):
			close(release)
			<-firstResult
			t.Fatalf("timed out waiting for concurrent Close contender %d: %s", i, fmt.Sprintf("received %d of %d", i, contenders))
		}
	}

	close(release)
	select {
	case err := <-firstResult:
		if err != nil {
			t.Fatalf("owning Close: %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("timed out waiting for owning Close after releasing Host callback")
	}

	if state.closeCalls != 1 {
		t.Fatalf("Host Release callback count = %d, want exactly 1", state.closeCalls)
	}
	if !env.closed || env.closing {
		t.Fatalf("Environment lifecycle after Close: closed=%v closing=%v, want true/false", env.closed, env.closing)
	}
	if err := env.Close(); err != nil {
		t.Fatalf("idempotent Close: %v", err)
	}
	if state.closeCalls != 1 {
		t.Fatalf("Host Release callback count after idempotent Close = %d, want 1", state.closeCalls)
	}
}
