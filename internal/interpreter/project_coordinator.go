package interpreter

import (
	"sync"

	"github.com/jilieryuyi/go-vba/internal/runtime"
)

// projectExecutionFrame is the unique admission token for one active call.
type projectExecutionFrame struct {
	frame  runtime.ErrorFrame
	parent *projectExecutionFrame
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

func (s *ProjectExecutionCoordinator) enter(frame runtime.ErrorFrame, parent *projectExecutionFrame) (*projectExecutionFrame, error) {
	if s == nil {
		return nil, ErrUnknownProcedure
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	// A parent must still be active in this coordinator. This prevents an
	// unrelated or already-unwound invocation from becoming part of the chain.
	if parent != nil {
		found := false
		for _, active := range s.frames {
			if active == parent {
				found = true
				break
			}
		}
		if !found {
			return nil, ErrUnknownProcedure
		}
	}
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
	entry := &projectExecutionFrame{frame: frame, parent: parent}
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


func (s *ProjectExecutionCoordinator) snapshotFor(entry *projectExecutionFrame) []runtime.ErrorFrame {
	if s == nil || entry == nil {
		return nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()

	active := make(map[*projectExecutionFrame]struct{}, len(s.frames))
	for _, frame := range s.frames {
		active[frame] = struct{}{}
	}
	frames := make([]runtime.ErrorFrame, 0, maxProcedureCallDepth)
	for current := entry; current != nil; current = current.parent {
		if _, exists := active[current]; !exists {
			// A stale leaf or a partially unwound ancestry must never be
			// presented as the current VBA call stack.
			return nil
		}
		frames = append(frames, current.frame)
	}
	for left, right := 0, len(frames)-1; left < right; left, right = left+1, right-1 {
		frames[left], frames[right] = frames[right], frames[left]
	}
	return frames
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
