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
	// evaluating Optional defaults. This keeps invalid host calls side-effect free.
	assigned := make([]bool, len(parameters))
	inputs := make([]ProjectProcedureArgument, len(parameters))
	paramArrayInputs := make([]ProjectProcedureArgument, 0)
	nextPosition := 0
	seenNamed := false
	for _, input := range supplied {
		position := -1
		if strings.TrimSpace(input.Name) != "" {
			seenNamed = true
			for j, parameter := range parameters {
				if parameter != nil && strings.EqualFold(parameter.Name, strings.TrimSpace(input.Name)) {
					position = j
					break
				}
			}
			if position < 0 {
				return runtime.Variant{}, fmt.Errorf("%w: %w: %s has no parameter named %q", ErrUnsupportedArgument, runtime.ErrNamedArgumentNotFound, procedure.Name, input.Name)
			}
			if parameters[position].ParamArray {
				return runtime.Variant{}, fmt.Errorf("%w: ParamArray %s cannot be supplied by name", ErrUnsupportedArgument, parameters[position].Name)
			}
		} else {
			if seenNamed {
				return runtime.Variant{}, fmt.Errorf("%w: %w: positional argument follows named argument", ErrUnsupportedArgument, runtime.ErrWrongNumberOfArguments)
			}
			for nextPosition < len(parameters) && assigned[nextPosition] {
				nextPosition++
			}
			if paramArrayIndex >= 0 && nextPosition >= paramArrayIndex {
				if input.Missing {
					return runtime.Variant{}, fmt.Errorf("%w: omitted placeholders are not valid ParamArray elements", ErrUnsupportedArgument)
				}
				paramArrayInputs = append(paramArrayInputs, input)
				continue
			}
			position = nextPosition
			nextPosition++
			if position >= len(parameters) {
				return runtime.Variant{}, fmt.Errorf("%w: %w: too many arguments", ErrUnsupportedArgument, runtime.ErrWrongNumberOfArguments)
			}
		}
		if assigned[position] {
			return runtime.Variant{}, fmt.Errorf("%w: %w: parameter %s supplied more than once", ErrUnsupportedArgument, runtime.ErrWrongNumberOfArguments, parameters[position].Name)
		}
		if parameters[position] == nil {
			return runtime.Variant{}, fmt.Errorf("%w: nil parameter at position %d", ErrUnsupportedArgument, position+1)
		}
		if input.Missing && (!parameters[position].Optional || !isVariantParameter(parameters[position]) || input.Reference != nil) {
			return runtime.Variant{}, fmt.Errorf("%w: %w: parameter %s cannot be omitted", ErrUnsupportedArgument, runtime.ErrArgumentNotOptional, parameters[position].Name)
		}
		assigned[position] = true
		inputs[position] = input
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
			value, evalErr := c.Evaluate(parameter.Default)
			if evalErr != nil {
				return runtime.Variant{}, fmt.Errorf("default for %s: %w", parameter.Name, evalErr)
			}
			arguments[i] = procedureArgument{value: value, forcedByVal: parameter.Passing == ast.ByRef}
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
	result, err := c.invokeProcedureDeclaration(procedure, moduleState, arguments)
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

// InvokeReferencedPublicProcedure routes a fully qualified project-reference
// call through the registered alias while keeping execution in the target
// project's own EvaluationContext.
func (c *EvaluationContext) InvokeReferencedPublicProcedure(alias, moduleName, procedureName string, supplied []ProjectProcedureArgument) (runtime.Variant, error) {
	if c == nil {
		return runtime.Variant{}, ErrUnknownProcedure
	}
	target := c.projectReferences[normalizeIdentifier(alias)]
	if target == nil {
		return runtime.Variant{}, fmt.Errorf("%w: project reference %s", ErrUnknownProcedure, alias)
	}
	result, err := target.InvokePublicProcedure(moduleName, procedureName, supplied)
	if err != nil {
		return runtime.Variant{}, fmt.Errorf("project reference %s: %w", alias, err)
	}
	return result, nil
}
