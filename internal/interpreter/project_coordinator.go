package interpreter

import (
	"sync"

	"github.com/jilieryuyi/go-vba/internal/runtime"
)

// ProjectExecutionCoordinator shares call-depth accounting and error frames
// across EvaluationContexts that participate in one VBA project-reference graph.
type ProjectExecutionCoordinator struct {
	mu         sync.Mutex
	depthValue int
	frames     []runtime.ErrorFrame
}

// NewProjectExecutionCoordinator creates an isolated coordinator for one
// connected set of VBA projects.
func NewProjectExecutionCoordinator() *ProjectExecutionCoordinator {
	return &ProjectExecutionCoordinator{}
}

func (s *ProjectExecutionCoordinator) depth() int {
	if s == nil {
		return 0
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.depthValue
}

func (s *ProjectExecutionCoordinator) enter(frame runtime.ErrorFrame) error {
	if s == nil {
		return ErrUnknownProcedure
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.depthValue >= maxProcedureCallDepth {
		return ErrProcedureDepth
	}
	s.depthValue++
	s.frames = append(s.frames, frame)
	return nil
}

func (s *ProjectExecutionCoordinator) leave() {
	if s == nil {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.depthValue > 0 {
		s.depthValue--
	}
	if len(s.frames) > 0 {
		s.frames = s.frames[:len(s.frames)-1]
	}
}

func (s *ProjectExecutionCoordinator) snapshot() []runtime.ErrorFrame {
	if s == nil {
		return nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	frames := make([]runtime.ErrorFrame, len(s.frames))
	copy(frames, s.frames)
	return frames
}

// UseProjectExecutionCoordinator joins this context to a shared project call
// graph. It must be configured before execution begins.
func (c *EvaluationContext) UseProjectExecutionCoordinator(coordinator *ProjectExecutionCoordinator) error {
	if c == nil || coordinator == nil {
		return ErrUnknownProcedure
	}
	if c.callDepth != 0 || c.executeDepth != 0 || coordinator.depth() != 0 {
		return ErrResetDuringExecution
	}
	c.projectExecution = coordinator
	return nil
}
