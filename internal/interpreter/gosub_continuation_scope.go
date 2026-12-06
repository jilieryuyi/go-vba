package interpreter

// withPendingGoSubFrames scopes the compatibility handoff used by nested loop
// continuations. The prior value is restored even when replay returns an error
// (or panics), so one continuation cannot erase or leak another execution
// frame's pending GoSub return addresses.
func (c *EvaluationContext) withPendingGoSubFrames(frames []goSubReturnFrame, run func() error) (err error) {
	if c == nil || run == nil {
		return ErrUnsupportedStatement
	}
	previous := c.resumeState.pendingGoSubFrames
	c.resumeState.pendingGoSubFrames = append([]goSubReturnFrame(nil), frames...)
	defer func() {
		c.resumeState.pendingGoSubFrames = previous
	}()
	return run()
}
