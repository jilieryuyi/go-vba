package interpreter

import (
	"fmt"
	"sort"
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
	return c.registerClassModulesWithIdentities(modules, nil)
}

// registerClassModulesWithIdentities registers one dependency graph spanning
// multiple VBA projects. The owner identity is applied only while each module
// is registered, so Implements dependencies can be topologically ordered
// across project boundaries without losing their declaration provenance.
func (c *EvaluationContext) registerClassModulesWithIdentities(modules []*ast.Module, identities map[*ast.Module]string) error {
	if c == nil {
		return fmt.Errorf("%w: nil evaluation context", ErrUnsupportedStatement)
	}

	release, err := c.beginOperation()
	if err != nil {
		return err
	}
	defer release()
	c.classRegistrationMu.Lock()
	defer c.classRegistrationMu.Unlock()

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

	keys := make([]string, 0, len(batch))
	for key := range batch {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	for _, key := range keys {
		if err := visit(key); err != nil {
			return err
		}
	}

	registered := make([]*ast.Module, 0, len(ordered))
	previousIdentity := c.projectIdentity
	defer func() { c.projectIdentity = previousIdentity }()
	for _, module := range ordered {
		if identity := identities[module]; identity != "" {
			c.projectIdentity = identity
		} else {
			c.projectIdentity = previousIdentity
		}
		if err := c.registerClassModule(module); err != nil {
			for _, registeredModule := range registered {
				delete(c.classes, normalizeIdentifier(registeredModule.Name))
				identity := identities[registeredModule]
				if identity == "" {
					identity = previousIdentity
				}
				delete(c.classesByIdentity, classDefinitionIdentityKey(identity, registeredModule.Name))
			}
			return err
		}
		registered = append(registered, module)
	}
	return nil
}
