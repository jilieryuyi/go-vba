package interpreter

import (
	"fmt"
	"strings"

	"github.com/jilieryuyi/go-vba/internal/ast"
)

// RegisterClassModules registers a set of Class Modules as one dependency-aware
// batch. Implements targets may appear later in the input slice; they are
// registered before the classes that implement them. Existing registrations
// may be used as dependencies.
//
// The batch is validated before registration and rolled back if a class fails
// to register, so callers never observe a partially registered batch.
func (c *EvaluationContext) RegisterClassModules(modules []*ast.Module) error {
	if c == nil {
		return fmt.Errorf("%w: nil evaluation context", ErrUnsupportedStatement)
	}

	batch := make(map[string]*ast.Module, len(modules))
	for index, module := range modules {
		if module == nil || module.Kind != ast.ClassModule || strings.TrimSpace(module.Name) == "" {
			return fmt.Errorf("%w: class module batch item %d must be a named Class Module", ErrUnsupportedStatement, index)
		}
		key := normalizeIdentifier(module.Name)
		if _, exists := c.classes[key]; exists {
			return fmt.Errorf("%w: class %s is already registered", ErrDuplicateProcedure, module.Name)
		}
		if _, exists := batch[key]; exists {
			return fmt.Errorf("%w: duplicate class %s in registration batch", ErrDuplicateProcedure, module.Name)
		}
		batch[key] = module
	}

	const (
		unvisited = iota
		visiting
		visited
	)
	state := make(map[string]int, len(batch))
	ordered := make([]*ast.Module, 0, len(batch))
	var visit func(string) error
	visit = func(key string) error {
		switch state[key] {
		case visiting:
			module := batch[key]
			return fmt.Errorf("%w: cyclic Implements dependency involving %s", ErrInvalidInterfaceImplementation, module.Name)
		case visited:
			return nil
		}
		module := batch[key]
		if module == nil {
			return nil
		}
		state[key] = visiting
		for _, targetName := range module.Implements {
			targetKey := normalizeIdentifier(targetName)
			if targetKey == "" {
				return fmt.Errorf("%w: %s declares an empty Implements target", ErrInvalidInterfaceImplementation, module.Name)
			}
			if _, registered := c.classes[targetKey]; registered {
				continue
			}
			if _, inBatch := batch[targetKey]; !inBatch {
				return fmt.Errorf("%w: %s implements unregistered class %s", ErrInvalidInterfaceImplementation, module.Name, targetName)
			}
			if err := visit(targetKey); err != nil {
				return err
			}
		}
		state[key] = visited
		ordered = append(ordered, module)
		return nil
	}

	for key := range batch {
		if err := visit(key); err != nil {
			return err
		}
	}

	registered := make([]string, 0, len(ordered))
	for _, module := range ordered {
		if err := c.RegisterClassModule(module); err != nil {
			for _, key := range registered {
				delete(c.classes, key)
			}
			return err
		}
		registered = append(registered, normalizeIdentifier(module.Name))
	}
	return nil
}
