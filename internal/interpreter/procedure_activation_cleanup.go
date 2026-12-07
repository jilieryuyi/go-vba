package interpreter

// closeProcedureActivation converts an unexpected panic from activation
// teardown into an error. Procedure invocation uses this boundary while a
// primary procedure panic may already be unwinding; allowing a cleanup panic
// to escape here would replace the original failure and lose the frame's
// retry obligation.
func closeProcedureActivation(frame *Environment) (err error) {
	if frame == nil {
		return nil
	}
	completed := false
	defer func() {
		if !completed {
			err = interpreterCallbackPanic("procedure activation cleanup panicked", recover())
		}
	}()
	err = frame.Close()
	completed = true
	return err
}
