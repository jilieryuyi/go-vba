package interpreter

import (
	"sync"

	"github.com/jilieryuyi/go-vba/internal/runtime"
)

// ProjectExecutionCoordinator shares call-depth accounting and error frames
// across EvaluationContexts that participate in one VBA project-reference graph.
type projectExecutionFrame struct {
	frame runtime.ErrorFrame
}

// ProjectExecutionCoordinator shares call-depth accounting and error frames
// across EvaluationContexts that participate in one VBA project-reference graph.
type ProjectExecutionCoordinator struct {
	mu         sync.Mutex
	depthValue int
	frames     []*projectExecutionFrame
	frozen     bool
}

// NewProjectExecutionCoordinator creates an isolated coordinator for one
// connected set of VBA projects.
func NewProjectExecutionCoordinator() *ProjectExecutionCoordinator {
	return &ProjectExecutionCoordinator{}
}

func (s *ProjectExecutionCoordinator) isFrozen() bool {
	if s == nil {
		return false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.frozen
}

func (s *ProjectExecutionCoordinator) depth() int {
	if s == nil {
		return 0
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.depthValue
}

func (s *ProjectExecutionCoordinator) enter(frame runtime.ErrorFrame) (*projectExecutionFrame, error) {
	if s == nil {
		return nil, ErrUnknownProcedure
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	// Reject admission before sealing the project-reference graph. A call
	// that never obtains a frame must not prevent the host from finishing
	// project-reference configuration.
	if s.depthValue >= maxProcedureCallDepth {
		return nil, ErrProcedureDepth
	}
	// The first admitted procedure frame seals the graph for the lifetime
	// of every execution and error frame.
	s.frozen = true
	s.depthValue++
	entry := &projectExecutionFrame{frame: frame}
	s.frames = append(s.frames, entry)
	return entry, nil
}

func (s *ProjectExecutionCoordinator) leave(entry *projectExecutionFrame) {
	if s == nil || entry == nil {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	for index, active := range s.frames {
		if active != entry {
			continue
		}
		copy(s.frames[index:], s.frames[index+1:])
		s.frames[len(s.frames)-1] = nil
		s.frames = s.frames[:len(s.frames)-1]
		s.depthValue--
		return
	}
}

func (s *ProjectExecutionCoordinator) snapshot() []runtime.ErrorFrame {
	if s == nil {
		return nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	frames := make([]runtime.ErrorFrame, len(s.frames))
	for index, entry := range s.frames {
		frames[index] = entry.frame
	}
	return frames
}

// UseProjectExecutionCoordinator joins this context to a shared project call
// graph. It must be configured before execution begins.
func (c *EvaluationContext) UseProjectExecutionCoordinator(coordinator *ProjectExecutionCoordinator) error {
	if c == nil || coordinator == nil {
		return ErrUnknownProcedure
	}
	// Validate the entire reachable reference graph before changing any
	// context. A late validation failure must not leave half the graph bound
	// to a new coordinator.
	if coordinator.depth() != 0 || coordinator.isFrozen() {
		return ErrResetDuringExecution
	}
	contexts := make([]*EvaluationContext, 0, 4)
	visited := make(map[*EvaluationContext]bool)
	var collect func(*EvaluationContext) error
	collect = func(current *EvaluationContext) error {
		if current == nil || visited[current] {
			return nil
		}
		visited[current] = true
		if current.callDepth != 0 || current.executeDepth != 0 {
			return ErrResetDuringExecution
		}
		if current.projectExecution != nil &&
			(current.projectExecution.depth() != 0 || current.projectExecution.isFrozen()) {
			return ErrResetDuringExecution
		}
		contexts = append(contexts, current)
		for _, referenced := range current.projectReferences {
			if err := collect(referenced); err != nil {
				return err
			}
		}
		return nil
	}
	if err := collect(c); err != nil {
		return err
	}
	for _, current := range contexts {
		current.projectExecution = coordinator
	}
	return nil
}
