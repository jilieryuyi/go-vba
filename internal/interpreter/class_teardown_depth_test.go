package interpreter

import "testing"

func TestInvokeDuringContextTeardownRestoresDepthAfterPanic(t *testing.T) {
	context := &EvaluationContext{closing: true}
	context.closingState.Store(true)
	context.teardownDepth.Store(3)
	panicked := false
	func() {
		defer func() {
			if recover() != nil {
				panicked = true
			}
		}()
		_ = invokeDuringContextTeardown(context, func() error {
			if context.teardownDepth.Load() != 4 {
				t.Fatalf("teardown depth during callback = %d, want 4", context.teardownDepth.Load())
			}
			panic("injected lifecycle panic")
		})
	}()
	if !panicked {
		t.Fatal("lifecycle callback panic was not propagated")
	}
	if context.teardownDepth.Load() != 3 {
		t.Fatalf("teardown depth after panic = %d, want restored value 3", context.teardownDepth.Load())
	}
}

func TestInvokeDuringContextTeardownRestoresDepthAfterError(t *testing.T) {
	context := &EvaluationContext{closing: true}
	context.closingState.Store(true)
	context.teardownDepth.Store(2)
	wantErr := errInjectedTeardownCallback
	gotErr := invokeDuringContextTeardown(context, func() error {
		if context.teardownDepth.Load() != 3 {
			t.Fatalf("teardown depth during callback = %d, want 3", context.teardownDepth.Load())
		}
		return wantErr
	})
	if gotErr != wantErr {
		t.Fatalf("callback error = %v, want %v", gotErr, wantErr)
	}
	if context.teardownDepth.Load() != 2 {
		t.Fatalf("teardown depth after error = %d, want 2", context.teardownDepth.Load())
	}
}

var errInjectedTeardownCallback = &testTeardownError{}

type testTeardownError struct{}

func (*testTeardownError) Error() string { return "injected teardown callback error" }
