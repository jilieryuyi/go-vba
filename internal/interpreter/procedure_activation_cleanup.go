package interpreter

// closeProcedureActivation converts an unexpected panic from activation
// teardown into an error. Procedure invocation uses this boundary while a
// primary procedure panic may already be unwinding; allowing a cleanup panic
// to escape here would replace the original failure and lose the frame's
// retry obligation.
func closeProcedureActivation(frame *Environment) error {
	if frame == nil {
		return nil
	}
	return closeProcedureActivationWith(frame.CloseOwnedSubtree)
}

// closeProcedureActivationWith is split out so the panic boundary can be
// tested independently from Environment's own defensive cleanup callbacks.
func closeProcedureActivationWith(close func() error) (err error) {
	if close == nil {
		return nil
	}
	completed := false
	defer func() {
		if !completed {
			err = interpreterCallbackPanic("procedure activation cleanup panicked", recover())
		}
	}()
	err = close()
	completed = true
	return err
}
