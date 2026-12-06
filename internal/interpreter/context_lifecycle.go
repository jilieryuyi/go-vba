package interpreter

import (
	"errors"
	"fmt"
	"sort"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
)

// ensureOpen prevents a context from being reused once teardown has started.
// Close remains callable while closing so failed releases can be retried.
func (c *EvaluationContext) ensureOpen() error {
	if c == nil || c.closing || c.closed {
		return ErrEvaluationContextClosed
	}
	return nil
}

// Close deterministically releases resources owned by this EvaluationContext.
// It is safe to call repeatedly: successfully released resources are detached,
// while resources whose cleanup failed remain attached for a later retry.
// A context must not be closed while one of its procedures or statements runs.
func (c *EvaluationContext) Close() error {
	if c == nil || c.closed {
		return nil
	}
	if c.executeDepth > 0 || c.callDepth > 0 || (c.projectExecution != nil && c.projectExecution.depth() > 0) {
		return ErrResetDuringExecution
	}
	c.closing = true

	var result error
	if err := c.CloseAllFiles(); err != nil {
		result = errors.Join(result, fmt.Errorf("close project files: %w", err))
	}

	// The module reset helper already implements retry-safe Static cleanup.
	if err := c.ResetAllModuleStaticLocals(); err != nil {
		result = errors.Join(result, err)
	}

	seen := make(map[*Environment]struct{})
	failedEnvironments := make(map[*Environment]error)
	closeEnvironment := func(label string, environment *Environment) error {
		if environment == nil {
			return nil
		}
		if _, exists := seen[environment]; exists {
			if err := failedEnvironments[environment]; err != nil {
				return fmt.Errorf("%s: %w", label, err)
			}
			return nil
		}
		seen[environment] = struct{}{}
		if err := environment.Close(); err != nil {
			failedEnvironments[environment] = err
			return fmt.Errorf("%s: %w", label, err)
		}
		return nil
	}

	// Module environments are children of the project environment. Closing
	// each environment releases only cells it owns, so the parent relationship
	// does not transfer ownership and each distinct environment is closed once.
	moduleNames := make([]string, 0, len(c.modules))
	for name := range c.modules {
		moduleNames = append(moduleNames, name)
	}
	sort.Strings(moduleNames)
	for _, name := range moduleNames {
		module := c.modules[name]
		if module == nil || module.variables == nil {
			continue
		}
		if err := closeEnvironment("module "+module.module.Name+" variables", module.variables); err != nil {
			result = errors.Join(result, err)
			continue
		}
		module.variables = nil
	}

	// Static locals for procedures not associated with a registered module
	// are stored separately from moduleRuntime.staticLocals.
	if c.staticLocals != nil {
		for procedure, environment := range c.staticLocals {
			name := "<unknown>"
			if procedure != nil {
				name = procedure.Name
			}
			if err := closeEnvironment("procedure Static locals "+name, environment); err != nil {
				result = errors.Join(result, err)
				continue
			}
			delete(c.staticLocals, procedure)
		}
	}

	root := c.projectEnvironment()
	if err := closeEnvironment("project variables", root); err != nil {
		result = errors.Join(result, err)
	} else {
		c.rootVariables = nil
	}
	if c.Variables != nil {
		if err := closeEnvironment("current variables", c.Variables); err != nil {
			result = errors.Join(result, err)
		} else {
			c.Variables = nil
		}
	}

	if result != nil {
		// Keep the context sealed against new work. A subsequent Close retries
		// only the resources that remain attached after successful cleanup.
		return result
	}

	c.modules = make(map[string]*moduleRuntime)
	c.staticLocals = make(map[*ast.ProcedureDeclaration]*Environment)
	c.openFiles = make(map[int]*vbaOpenFile)
	c.dirCursor = nil
	c.withStack = nil
	c.withCellStack = nil
	c.currentObject = runtime.Empty()
	c.closed = true
	c.closing = false
	return nil
}
