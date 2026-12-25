package interpreter

import (
	"fmt"
	"strings"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

// VariableReference is an explicit reference to a variable cell owned by an
// EvaluationContext. It can be passed to another project's public procedure
// as a ByRef argument without moving the variable into the callee's project.
type VariableReference struct {
	owner *EvaluationContext
	cell  *variable
}

// ReferenceVariable returns a stable cell handle for a visible, non-constant
// variable. The handle preserves declaration metadata and write-through
// semantics when used by InvokePublicProcedure.
func (c *EvaluationContext) ReferenceVariable(name string) (*VariableReference, error) {
	if c == nil {
		return nil, ErrUnknownVariable
	}
	releaseOperation, err := c.beginExternalOperation()
	if err != nil {
		return nil, err
	}
	defer releaseOperation()
	cell, err := c.findVisibleVariable(name)
	if err != nil {
		return nil, err
	}
	if cell == nil || cell.constant {
		return nil, fmt.Errorf("%w: ByRef argument %s", ErrUnsupportedArgument, name)
	}
	return &VariableReference{owner: c, cell: cell}, nil
}

// ReferenceModuleVariable returns a reference to a variable declared in a
// registered module. It is useful when a host invokes a referenced project's
// public procedure while preserving the caller's module-level storage.
func (c *EvaluationContext) ReferenceModuleVariable(moduleName, variableName string) (*VariableReference, error) {
	if c == nil {
		return nil, ErrUnknownVariable
	}
	releaseOperation, err := c.beginExternalOperation()
	if err != nil {
		return nil, err
	}
	defer releaseOperation()
	moduleState := c.modules[normalizeIdentifier(moduleName)]
	if moduleState == nil {
		return nil, fmt.Errorf("%w: module %s", ErrUnknownProcedure, moduleName)
	}
	cell := moduleState.variables.values[normalizeIdentifier(variableName)]
	if cell == nil || cell.constant {
		return nil, fmt.Errorf("%w: %s.%s", ErrUnknownVariable, moduleName, variableName)
	}
	return &VariableReference{owner: c, cell: cell}, nil
}

// ProjectProcedureArgument supplies one already evaluated argument to a
// public procedure in another VBA project. ByRef parameters require Reference;
// ByVal parameters consume Value. Missing may be used only for an Optional
// Variant parameter. ParamArray is supplied as one Array value.
type ProjectProcedureArgument struct {
	// Name selects a parameter by name. Leave empty for positional binding.
	// Positional arguments must precede named arguments.
	Name      string
	Value     runtime.Variant
	Reference *VariableReference
	Missing   bool
}

// InvokePublicProcedure executes a Public Sub or Function in this project's
// own module, variable, Static, option, and UDT declaration scopes. It is an
// explicit runtime bridge for project loaders/host adapters; it does not
// resolve source-level ProjectName.Module.Procedure syntax.
func (c *EvaluationContext) InvokePublicProcedure(moduleName, procedureName string, supplied []ProjectProcedureArgument) (runtime.Variant, error) {
	if c == nil {
		return runtime.Variant{}, ErrUnknownProcedure
	}
	releaseOperation, err := c.beginExternalOperation()
	if err != nil {
		return runtime.Variant{}, err
	}
	defer releaseOperation()
	return c.invokePublicProcedureWithParent(moduleName, procedureName, supplied, c.activeProjectFrame)
}

func (c *EvaluationContext) invokePublicProcedureWithParent(moduleName, procedureName string, supplied []ProjectProcedureArgument, parentFrame *projectExecutionFrame) (runtime.Variant, error) {
	if c == nil {
		return runtime.Variant{}, ErrUnknownProcedure
	}
	// Keep the target Context alive for the entire lookup, argument binding,
	// activation, and return-value handoff. Internal re-entry remains legal
	// during teardown because beginOperation honors teardownDepth.
	releaseOperation, err := c.beginOperation()
	if err != nil {
		return runtime.Variant{}, err
	}
	defer releaseOperation()
	moduleState := c.modules[normalizeIdentifier(moduleName)]
	if moduleState == nil {
		return runtime.Variant{}, fmt.Errorf("%w: module %s", ErrUnknownProcedure, moduleName)
	}
	if moduleState.options.PrivateModule {
		return runtime.Variant{}, fmt.Errorf("%w: module %s is Option Private Module", ErrMemberNotAccessible, moduleName)
	}
	procedure := moduleState.procedures[normalizeIdentifier(procedureName)]
	if procedure == nil {
		return runtime.Variant{}, fmt.Errorf("%w: %s.%s", ErrUnknownProcedure, moduleName, procedureName)
	}
	access := semantic.EffectiveAccess(moduleState.module.Kind, procedure)
	if access != ast.PublicAccess && access != ast.GlobalAccess {
		return runtime.Variant{}, fmt.Errorf("%w: %s.%s", ErrMemberNotAccessible, moduleName, procedureName)
	}
	parameters := procedure.Parameters
	paramArrayIndex := -1
	for i, parameter := range parameters {
		if parameter != nil && parameter.ParamArray {
			if paramArrayIndex >= 0 || i != len(parameters)-1 || parameter.Passing != ast.ByVal || !isVariantParameter(parameter) || len(parameter.Dimensions) != 0 {
				return runtime.Variant{}, fmt.Errorf("%w: invalid ParamArray declaration %s", ErrUnsupportedArgument, parameter.Name)
			}
			paramArrayIndex = i
		}
	}
	if paramArrayIndex < 0 && len(supplied) > len(parameters) {
		return runtime.Variant{}, fmt.Errorf("%w: %w: %s accepts at most %d arguments, got %d", ErrUnsupportedArgument, runtime.ErrWrongNumberOfArguments, procedure.Name, len(parameters), len(supplied))
	}

	// Resolve the complete argument shape before reading caller references or
	// evaluating Optional defaults. The same planner is used by Host entry points.
	bindingInputs := make([]hostArgumentBindingInput, len(supplied))
	for i, input := range supplied {
		bindingInputs[i] = hostArgumentBindingInput{Name: input.Name, Missing: input.Missing, HasReference: input.Reference != nil}
	}
	positions, planErr := planHostProcedureArgumentPositions(parameters, bindingInputs, paramArrayIndex, procedure.Name)
	if planErr != nil {
		return runtime.Variant{}, planErr
	}
	// A ProjectProcedureArgument reference is a storage alias, not an
	// alternate way to supply a value. Keep it exclusive to non-omitted ByRef
	// parameters; ByVal and ParamArray inputs must carry detached values.
	for inputIndex, parameterIndex := range positions {
		input := supplied[inputIndex]
		if parameterIndex < 0 {
			if input.Reference != nil {
				return runtime.Variant{}, fmt.Errorf("%w: ParamArray element cannot carry a VariableReference", ErrUnsupportedArgument)
			}
			continue
		}
		parameter := parameters[parameterIndex]
		if input.Missing {
			if input.Reference != nil {
				return runtime.Variant{}, fmt.Errorf("%w: omitted Optional parameter %s cannot carry a VariableReference", ErrUnsupportedArgument, parameter.Name)
			}
			continue
		}
		if input.Reference != nil && parameter.Passing != ast.ByRef {
			return runtime.Variant{}, fmt.Errorf("%w: ByVal parameter %s cannot carry a VariableReference", ErrUnsupportedArgument, parameter.Name)
		}
	}
	assigned := make([]bool, len(parameters))
	inputs := make([]ProjectProcedureArgument, len(parameters))
	paramArrayInputs := make([]ProjectProcedureArgument, 0)
	for i, position := range positions {
		if position == omittedParamArrayArgumentPosition {
			continue
		}
		if position < 0 {
			paramArrayInputs = append(paramArrayInputs, supplied[i])
			continue
		}
		assigned[position] = true
		inputs[position] = supplied[i]
	}

	arguments := make([]procedureArgument, len(parameters))
	previousModule := c.currentModule
	c.currentModule = moduleState
	defer func() { c.currentModule = previousModule }()
	for i, parameter := range parameters {
		if parameter == nil {
			return runtime.Variant{}, fmt.Errorf("%w: nil parameter at position %d", ErrUnsupportedArgument, i+1)
		}
		if i == paramArrayIndex {
			values := make([]runtime.Variant, 0, len(paramArrayInputs))
			for _, input := range paramArrayInputs {
				if input.Missing {
					return runtime.Variant{}, fmt.Errorf("%w: omitted placeholders are not valid ParamArray elements", ErrUnsupportedArgument)
				}
				if input.Reference != nil {
					if input.Reference.cell == nil || input.Reference.owner == nil {
						return runtime.Variant{}, fmt.Errorf("%w: invalid ParamArray variable reference", ErrUnsupportedArgument)
					}
					value, evalErr := input.Reference.cell.currentValue()
					if evalErr != nil {
						return runtime.Variant{}, evalErr
					}
					values = append(values, value)
				} else {
					values = append(values, input.Value.Clone())
				}
			}
			arguments[i] = procedureArgument{value: runtime.Array(values)}
			continue
		}
		if !assigned[i] {
			if !parameter.Optional {
				return runtime.Variant{}, fmt.Errorf("%w: %w: omitted required parameter %s", ErrUnsupportedArgument, runtime.ErrArgumentNotOptional, parameter.Name)
			}
			if parameter.Default == nil {
				if !isVariantParameter(parameter) {
					return runtime.Variant{}, fmt.Errorf("%w: Optional parameter %s without a default must be Variant", ErrUnsupportedArgument, parameter.Name)
				}
				arguments[i] = procedureArgument{value: runtime.Missing(), missing: true}
				continue
			}
			bound, bindErr := bindOptionalProcedureArgumentInModule(c, moduleState, parameter)
			if bindErr != nil {
				return runtime.Variant{}, fmt.Errorf("default for %s: %w", parameter.Name, bindErr)
			}
			arguments[i] = bound
			continue
		}

		input := inputs[i]
		if input.Missing {
			arguments[i] = procedureArgument{value: runtime.Missing(), missing: true}
			continue
		}
		if parameter.Passing == ast.ByRef {
			if input.Reference == nil || input.Reference.cell == nil || input.Reference.owner == nil {
				return runtime.Variant{}, fmt.Errorf("%w: ByRef parameter %s requires a VariableReference", ErrUnsupportedArgument, parameter.Name)
			}
			if input.Reference.cell.constant {
				return runtime.Variant{}, fmt.Errorf("%w: ByRef parameter %s is constant", ErrUnsupportedArgument, parameter.Name)
			}
			value, evalErr := input.Reference.cell.currentValue()
			if evalErr != nil {
				return runtime.Variant{}, evalErr
			}
			arguments[i] = procedureArgument{value: value, cell: input.Reference.cell}
			continue
		}
		if input.Reference != nil {
			if input.Reference.cell == nil {
				return runtime.Variant{}, fmt.Errorf("%w: invalid variable reference for %s", ErrUnsupportedArgument, parameter.Name)
			}
			value, evalErr := input.Reference.cell.currentValue()
			if evalErr != nil {
				return runtime.Variant{}, evalErr
			}
			arguments[i] = procedureArgument{value: value}
		} else {
			arguments[i] = procedureArgument{value: input.Value.Clone()}
		}
	}
	result, err := c.invokeProcedureDeclarationWithParent(procedure, moduleState, arguments, parentFrame)
	if err != nil {
		return runtime.Variant{}, fmt.Errorf("invoke public VBA procedure %s.%s: %w", moduleName, procedureName, err)
	}
	return result, nil
}

// RegisterProjectReference binds a VBA project-reference alias to the target
// project's independent EvaluationContext and joins both contexts to the
// same call-depth/error-stack coordinator.
func (c *EvaluationContext) RegisterProjectReference(alias string, target *EvaluationContext) error {
	if c == nil || target == nil || normalizeIdentifier(alias) == "" || target == c {
		return ErrUnknownProcedure
	}
	if c.projectReferences == nil {
		c.projectReferences = make(map[string]*EvaluationContext)
	}
	if _, exists := c.projectReferences[normalizeIdentifier(alias)]; exists {
		return fmt.Errorf("%w: project reference alias %s", ErrAmbiguousProcedure, alias)
	}
	if c.projectExecution != nil && c.projectExecution.isFrozen() {
		return ErrProjectReferencesFrozen
	}
	if target.projectExecution != c.projectExecution {
		if err := target.UseProjectExecutionCoordinator(c.projectExecution); err != nil {
			return err
		}
	}
	c.projectReferences[normalizeIdentifier(alias)] = target
	return nil
}

// resolveReferencedProjectPath follows a source-level Project Reference alias
// chain. Each hop remains an independent EvaluationContext; the terminal
// context owns the module state and procedure activation.
func (c *EvaluationContext) resolveReferencedProjectPath(aliases []string) (*EvaluationContext, error) {
	if c == nil || len(aliases) == 0 {
		return nil, ErrUnknownProcedure
	}
	current := c
	visited := map[*EvaluationContext]bool{c: true}
	for _, alias := range aliases {
		next := current.projectReferences[normalizeIdentifier(alias)]
		if next == nil {
			return nil, fmt.Errorf("%w: project reference %s", ErrUnknownProcedure, alias)
		}
		if visited[next] {
			return nil, fmt.Errorf("%w: runtime project reference path repeats at %s", semantic.ErrCyclicProjectReference, alias)
		}
		visited[next] = true
		current = next
	}
	return current, nil
}

// projectQualifiedCallPath recognizes Alias.Module.Procedure and
// Alias1.Alias2.Module.Procedure without confusing arbitrary object chains.
// aliases are returned in traversal order, from the calling project outward.
func projectQualifiedCallPath(expression ast.Expression) (aliases []string, moduleName, procedureName string, ok bool) {
	procedure, isMember := expression.(*ast.MemberExpression)
	if !isMember || procedure == nil || procedure.Receiver == nil {
		return nil, "", "", false
	}
	var collect func(ast.Expression) (string, []string, bool)
	collect = func(node ast.Expression) (string, []string, bool) {
		switch current := node.(type) {
		case *ast.IdentifierExpression:
			if current == nil || normalizeIdentifier(current.Name) == "" {
				return "", nil, false
			}
			return current.Name, nil, true
		case *ast.MemberExpression:
			if current == nil || current.Receiver == nil {
				return "", nil, false
			}
			root, parts, valid := collect(current.Receiver)
			if !valid {
				return "", nil, false
			}
			return root, append(parts, current.Name), true
		default:
			return "", nil, false
		}
	}
	root, parts, valid := collect(procedure.Receiver)
	if !valid || len(parts) == 0 {
		return nil, "", "", false
	}
	aliases = append([]string{root}, parts[:len(parts)-1]...)
	return aliases, parts[len(parts)-1], procedure.Name, true
}

func referencedClassIsExposed(module *ast.Module) bool {
	if module == nil || module.Kind != ast.ClassModule {
		return false
	}
	for _, attribute := range module.Attributes {
		if attribute == nil || !strings.EqualFold(strings.TrimSpace(attribute.Name), "VB_Exposed") {
			continue
		}
		switch value := attribute.Value.(type) {
		case *ast.IdentifierExpression:
			return strings.EqualFold(strings.TrimSpace(value.Name), "True")
		case *ast.LiteralExpression:
			return strings.EqualFold(strings.TrimSpace(value.Token.Lexeme), "True")
		default:
			return false
		}
	}
	return false
}

// NewReferencedClassInterface constructs a referenced Class instance and
// projects it through one of the interfaces implemented by that class. The
// interface contract is resolved in the declaring project's context, so
// same-named interfaces in the consumer cannot change dispatch semantics.
func (c *EvaluationContext) NewReferencedClassInterface(aliases []string, className, interfaceName string) (runtime.Variant, error) {
	if c == nil || len(aliases) == 0 || strings.TrimSpace(className) == "" {
		return runtime.Variant{}, fmt.Errorf("%w: referenced Class construction requires an alias path and class name", ErrUnsupportedStatement)
	}
	if strings.TrimSpace(interfaceName) == "" {
		return runtime.Variant{}, fmt.Errorf("%w: referenced interface name is empty", ErrInvalidInterfaceImplementation)
	}
	releaseCaller, err := c.beginExternalOperation()
	if err != nil {
		return runtime.Variant{}, err
	}
	defer releaseCaller()
	target, err := c.resolveReferencedProjectPath(aliases)
	if err != nil {
		return runtime.Variant{}, err
	}
	releaseTarget, err := target.beginExternalOperation()
	if err != nil {
		return runtime.Variant{}, err
	}
	defer releaseTarget()

	// Validate the requested public interface before running the class
	// constructor. A missing/private interface must not trigger Initialize or
	// other user code as a side effect of a request that cannot succeed.
	target.classRegistrationMu.Lock()
	contract := target.classes[normalizeIdentifier(interfaceName)]
	target.classRegistrationMu.Unlock()
	if contract == nil || contract.module == nil || !referencedClassIsExposed(contract.module) {
		return runtime.Variant{}, fmt.Errorf("%w: interface %s is not exposed by the declaring project", ErrMemberNotAccessible, interfaceName)
	}

	created, err := newReferencedClassInstanceInTarget(target, className)
	if err != nil {
		return runtime.Variant{}, err
	}
	object, err := created.Object()
	if err != nil {
		return runtime.Variant{}, err
	}
	instance, ok := object.(*classInstance)
	if !ok || instance == nil || instance.class == nil || instance.context != target {
		return runtime.Variant{}, fmt.Errorf("%w: referenced class factory returned %T", ErrInvalidInterfaceImplementation, object)
	}
	if !instance.ImplementsVBAType(contract.module.Name) {
		return runtime.Variant{}, fmt.Errorf("%w: class %s does not implement %s", ErrInvalidInterfaceImplementation, className, interfaceName)
	}
	projected, err := interfaceViewValue(created, contract.module.Name)
	if err != nil {
		return runtime.Variant{}, err
	}
	if projected.Kind() != runtime.ObjectKind {
		return runtime.Variant{}, fmt.Errorf("%w: interface projection did not produce an object", ErrInvalidInterfaceImplementation)
	}
	return projected, nil
}

// NewReferencedClassInstance constructs a class declared by a referenced
// project. The instance is created by the owning project's EvaluationContext,
// not by the consumer, so its fields, Static locals, lifecycle handlers, and
// procedure execution retain the declaration project's runtime scope.
func (c *EvaluationContext) NewReferencedClassInstance(aliases []string, className string) (runtime.Variant, error) {
	if c == nil || len(aliases) == 0 || strings.TrimSpace(className) == "" {
		return runtime.Variant{}, fmt.Errorf("%w: referenced Class construction requires an alias path and class name", ErrUnsupportedStatement)
	}
	releaseCaller, err := c.beginExternalOperation()
	if err != nil {
		return runtime.Variant{}, err
	}
	defer releaseCaller()
	target, err := c.resolveReferencedProjectPath(aliases)
	if err == nil {
		releaseTarget, targetErr := target.beginExternalOperation()
		if targetErr != nil {
			return runtime.Variant{}, targetErr
		}
		defer releaseTarget()
		return newReferencedClassInstanceInTarget(target, className)
	}

	// Compile-time-only references have no independent runtime context. Their
	// Class modules were imported into this context with their owning identity;
	// resolve the exact semantic path rather than falling back to a name-only
	// class lookup.
	identity := c.projectReferenceIdentities[projectReferenceIdentityPathKey(aliases)]
	if identity == "" {
		return runtime.Variant{}, err
	}
	// When the reference was used only for compile-time discovery, there is
	// no caller-supplied runtime context. Bootstrap and retain one owner
	// context lazily so the instance's module state and lifecycle belong to
	// the declaring project rather than the consumer.
	target, targetErr := c.referencedProjectRuntimeContext(identity)
	if targetErr != nil {
		return runtime.Variant{}, fmt.Errorf("bootstrap referenced project %s runtime context: %w", identity, targetErr)
	}
	releaseTarget, targetErr := target.beginExternalOperation()
	if targetErr != nil {
		return runtime.Variant{}, targetErr
	}
	defer releaseTarget()
	return newReferencedClassInstanceInTarget(target, className)
	/*
	c.classRegistrationMu.Lock()
	definition := c.classesByIdentity[classDefinitionIdentityKey(identity, className)]
	c.classRegistrationMu.Unlock()
	if definition == nil || definition.module == nil {
		return runtime.Variant{}, fmt.Errorf("%w: class %s in referenced project %s", ErrUnknownProcedure, className, identity)
	}
	if definition.options.PrivateModule {
		return runtime.Variant{}, fmt.Errorf("%w: class %s is Option Private Module", ErrMemberNotAccessible, className)
	}
	if !referencedClassIsExposed(definition.module) {
		return runtime.Variant{}, fmt.Errorf("%w: class %s is not exposed by its declaring project", ErrMemberNotAccessible, className)
	}
	if !strings.EqualFold(definition.projectIdentity, identity) {
		return runtime.Variant{}, fmt.Errorf("%w: class %s belongs to project %q, reference path resolves to %q", ErrSemanticBindingMismatch, className, definition.projectIdentity, identity)
	}
	return c.newClassInstanceDefinition(definition)
	*/
}

func (c *EvaluationContext) referencedProjectRuntimeContext(identity string) (*EvaluationContext, error) {
	if c == nil || strings.TrimSpace(identity) == "" || strings.EqualFold(identity, c.projectIdentity) {
		return nil, ErrUnknownProcedure
	}
	c.projectReferenceContextMu.Lock()
	defer c.projectReferenceContextMu.Unlock()
	if target := c.ownedProjectReferenceContexts[identity]; target != nil {
		return target, nil
	}
	model := c.projectReferenceProjects[identity]
	if model == nil || !strings.EqualFold(model.Identity(), identity) {
		return nil, fmt.Errorf("%w: no loaded project model for identity %s", ErrUnknownProcedure, identity)
	}
	target, _, err := NewEvaluationContextFromProject(model, nil)
	if err != nil {
		return nil, err
	}
	if !strings.EqualFold(target.projectIdentity, identity) {
		_ = target.Close()
		return nil, fmt.Errorf("%w: bootstrapped owner identity %q does not match %q", ErrSemanticBindingMismatch, target.projectIdentity, identity)
	}
	if c.ownedProjectReferenceContexts == nil {
		c.ownedProjectReferenceContexts = make(map[string]*EvaluationContext)
	}
	c.ownedProjectReferenceContexts[identity] = target
	return target, nil
}

func newReferencedClassInstanceInTarget(target *EvaluationContext, className string) (runtime.Variant, error) {
	if target == nil || strings.TrimSpace(className) == "" {
		return runtime.Variant{}, ErrUnknownProcedure
	}
	target.classRegistrationMu.Lock()
	definition := target.classes[normalizeIdentifier(className)]
	target.classRegistrationMu.Unlock()
	if definition == nil || definition.module == nil {
		return runtime.Variant{}, fmt.Errorf("%w: class %s in referenced project %s", ErrUnknownProcedure, className, target.projectIdentity)
	}
	if definition.options.PrivateModule {
		return runtime.Variant{}, fmt.Errorf("%w: class %s is Option Private Module", ErrMemberNotAccessible, className)
	}
	if !referencedClassIsExposed(definition.module) {
		return runtime.Variant{}, fmt.Errorf("%w: class %s is not exposed by its declaring project", ErrMemberNotAccessible, className)
	}
	if definition.projectIdentity != "" && target.projectIdentity != "" &&
		!strings.EqualFold(definition.projectIdentity, target.projectIdentity) {
		return runtime.Variant{}, fmt.Errorf("%w: class %s belongs to project %q, runtime context is %q",
			ErrSemanticBindingMismatch, className, definition.projectIdentity, target.projectIdentity)
	}
	return target.newClassInstanceDefinition(definition)
}

// InvokeReferencedPublicProcedure routes a one-hop project-reference call
// through the registered alias while keeping execution in the target project's
// own EvaluationContext.
func (c *EvaluationContext) InvokeReferencedPublicProcedure(alias, moduleName, procedureName string, supplied []ProjectProcedureArgument) (runtime.Variant, error) {
	return c.InvokeReferencedPublicProcedurePath([]string{alias}, moduleName, procedureName, supplied)
}

// InvokeReferencedPublicProcedurePath resolves a possibly transitive project
// reference path and invokes a Public procedure in the terminal project's own
// module and execution context. The caller's alias chain is never flattened
// into the consumer's module registry.
func (c *EvaluationContext) InvokeReferencedPublicProcedurePath(aliases []string, moduleName, procedureName string, supplied []ProjectProcedureArgument) (runtime.Variant, error) {
	if c == nil || len(aliases) == 0 {
		return runtime.Variant{}, ErrUnknownProcedure
	}
	releaseCaller, err := c.beginExternalOperation()
	if err != nil {
		return runtime.Variant{}, err
	}
	defer releaseCaller()
	target, err := c.resolveReferencedProjectPath(aliases)
	if err != nil {
		return runtime.Variant{}, err
	}
	// Admission is acquired before reading target-owned module/procedure state.
	// The callee's internal operation lease then covers execution itself.
	releaseTarget, err := target.beginExternalOperation()
	if err != nil {
		return runtime.Variant{}, err
	}
	defer releaseTarget()
	result, err := target.invokePublicProcedureWithParent(moduleName, procedureName, supplied, c.activeProjectFrame)
	if err != nil {
		return runtime.Variant{}, fmt.Errorf("project reference %s: %w", strings.Join(aliases, "."), err)
	}
	return result, nil
}
