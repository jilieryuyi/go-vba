package interpreter

import (
	"fmt"
	"strings"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

// InvokePublicProcedureWithHostArguments invokes a public standard-module
// procedure from a host adapter. Unlike InvokePublicProcedure, this entry point
// accepts host-owned ByRef locations and applies their updates transactionally.
// Stable ArgumentReferenceIdentity values preserve aliasing between parameters.
func (c *EvaluationContext) InvokePublicProcedureWithHostArguments(moduleName, procedureName string, supplied []HostCallArgument) (runtime.Variant, []HostCallArgument, error) {
	updated := cloneHostCallArguments(supplied)
	if c == nil {
		return runtime.Variant{}, updated, ErrUnknownProcedure
	}
	moduleState := c.modules[normalizeIdentifier(moduleName)]
	if moduleState == nil {
		return runtime.Variant{}, updated, fmt.Errorf("%w: module %s", ErrUnknownProcedure, moduleName)
	}
	if moduleState.options.PrivateModule {
		return runtime.Variant{}, updated, fmt.Errorf("%w: module %s is Option Private Module", ErrMemberNotAccessible, moduleName)
	}
	procedure := moduleState.procedures[normalizeIdentifier(procedureName)]
	if procedure == nil {
		return runtime.Variant{}, updated, fmt.Errorf("%w: %s.%s", ErrUnknownProcedure, moduleName, procedureName)
	}
	access := semantic.EffectiveAccess(moduleState.module.Kind, procedure)
	if access != ast.PublicAccess && access != ast.GlobalAccess {
		return runtime.Variant{}, updated, fmt.Errorf("%w: %s.%s", ErrMemberNotAccessible, moduleName, procedureName)
	}

	// Resolve the complete argument shape before reading any Host reference.
	parameters := procedure.Parameters
	paramArrayIndex := -1
	for i, parameter := range parameters {
		if parameter == nil {
			return runtime.Variant{}, updated, fmt.Errorf("%w: nil parameter at position %d", ErrUnsupportedArgument, i+1)
		}
		if parameter.ParamArray {
			if paramArrayIndex >= 0 || i != len(parameters)-1 || parameter.Passing != ast.ByVal || !isVariantParameter(parameter) || len(parameter.Dimensions) != 0 {
				return runtime.Variant{}, updated, fmt.Errorf("%w: invalid ParamArray declaration %s", ErrUnsupportedArgument, parameter.Name)
			}
			paramArrayIndex = i
		}
	}
	positions := make([]int, len(supplied))
	for i := range positions {
		positions[i] = -1
	}
	assigned := make([]bool, len(parameters))
	nextPosition := 0
	seenNamed := false
	for inputIndex, input := range supplied {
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
				return runtime.Variant{}, updated, fmt.Errorf("%w: %w: %s has no parameter named %q", ErrUnsupportedArgument, runtime.ErrNamedArgumentNotFound, procedure.Name, input.Name)
			}
			if parameters[position].ParamArray {
				return runtime.Variant{}, updated, fmt.Errorf("%w: ParamArray %s cannot be supplied by name", ErrUnsupportedArgument, parameters[position].Name)
			}
		} else {
			if seenNamed {
				return runtime.Variant{}, updated, fmt.Errorf("%w: %w: positional argument follows named argument", ErrUnsupportedArgument, runtime.ErrWrongNumberOfArguments)
			}
			for nextPosition < len(parameters) && assigned[nextPosition] {
				nextPosition++
			}
			position = nextPosition
			nextPosition++
			if paramArrayIndex >= 0 && position >= paramArrayIndex {
				if input.Value.Kind() == runtime.MissingKind {
					return runtime.Variant{}, updated, fmt.Errorf("%w: omitted placeholders are not valid ParamArray elements", ErrUnsupportedArgument)
				}
				positions[inputIndex] = -1
				continue
			}
			if position >= len(parameters) {
				return runtime.Variant{}, updated, fmt.Errorf("%w: %w: too many arguments", ErrUnsupportedArgument, runtime.ErrWrongNumberOfArguments)
			}
		}
		if parameters[position] == nil {
			return runtime.Variant{}, updated, fmt.Errorf("%w: nil parameter at position %d", ErrUnsupportedArgument, position+1)
		}
		if assigned[position] {
			return runtime.Variant{}, updated, fmt.Errorf("%w: %w: parameter %s supplied more than once", ErrUnsupportedArgument, runtime.ErrWrongNumberOfArguments, parameters[position].Name)
		}
		if input.Value.Kind() == runtime.MissingKind && (!parameters[position].Optional || !isVariantParameter(parameters[position]) || input.Reference != nil) {
			return runtime.Variant{}, updated, fmt.Errorf("%w: %w: parameter %s cannot be omitted", ErrUnsupportedArgument, runtime.ErrArgumentNotOptional, parameters[position].Name)
		}
		assigned[position] = true
		positions[inputIndex] = position
	}
	for i, parameter := range parameters {
		if parameter == nil {
			return runtime.Variant{}, updated, fmt.Errorf("%w: nil parameter at position %d", ErrUnsupportedArgument, i+1)
		}
		if !assigned[i] && !parameter.Optional {
			return runtime.Variant{}, updated, fmt.Errorf("%w: %w: omitted required parameter %s", ErrUnsupportedArgument, runtime.ErrArgumentNotOptional, parameter.Name)
		}

	}

	previousModule := c.currentModule
	c.currentModule = moduleState
	defer func() { c.currentModule = previousModule }()

	// Reject incompatible aliases before the first Host read.
	aliasType := make(map[string]string)
	aliasName := make(map[string]string)
	for inputIndex, parameterIndex := range positions {
		if parameterIndex < 0 {
			continue
		}
		if parameterIndex < 0 {
			continue
		}
		parameter := parameters[parameterIndex]
		input := supplied[inputIndex]
		if parameter.Passing != ast.ByRef || input.Reference == nil || input.Value.Kind() == runtime.MissingKind {
			continue
		}
		if identified, ok := input.Reference.(runtime.ArgumentReferenceIdentity); ok {
			identity := identified.ArgumentReferenceIdentity()
			if identity != "" {
				typeKey := hostByRefParameterTypeKey(c, parameter)
				if previous, exists := aliasType[identity]; exists && previous != typeKey {
					return runtime.Variant{}, updated, fmt.Errorf("%w: aliased ByRef arguments %s and %s have incompatible declarations (%s versus %s); Host storage type is not declared", ErrUnsupportedArgument, aliasName[identity], parameter.Name, previous, typeKey)
				}
				aliasType[identity] = typeKey
				if aliasName[identity] == "" {
					aliasName[identity] = parameter.Name
				}
			}
		}
	}

	type hostStage struct {
		reference runtime.ArgumentReference
		original runtime.Variant
		value runtime.Variant
		cells []*variable
		inputIndex int
	}
	stages := make([]*hostStage, 0)
	stageByKey := make(map[string]*hostStage)
	projectArguments := make([]ProjectProcedureArgument, 0, len(supplied))
	inputStage := make(map[int]*hostStage)

	for inputIndex, input := range supplied {
		parameterIndex := positions[inputIndex]
		if parameterIndex < 0 {
			continue
		}
		if parameterIndex < 0 {
			value := input.Value.Clone()
			if input.Reference != nil {
				var err error
				value, err = input.Reference.Read()
				if err != nil {
					return runtime.Variant{}, updated, fmt.Errorf("read ParamArray element: %w", err)
				}
			}
			projectArguments = append(projectArguments, ProjectProcedureArgument{Value: value})
			continue
		}
		parameter := parameters[parameterIndex]
		if input.Value.Kind() == runtime.MissingKind {
			projectArguments = append(projectArguments, ProjectProcedureArgument{Name: parameter.Name, Missing: true})
			continue
		}
		if parameter.Passing != ast.ByRef {
			value := input.Value.Clone()
			if input.Reference != nil {
				var err error
				value, err = input.Reference.Read()
				if err != nil {
					return runtime.Variant{}, updated, fmt.Errorf("read ByVal argument %s: %w", parameter.Name, err)
				}
			}
			projectArguments = append(projectArguments, ProjectProcedureArgument{Name: parameter.Name, Value: value})
			continue
		}
		if input.Reference == nil {
			return runtime.Variant{}, updated, fmt.Errorf("%w: ByRef parameter %s requires a Host reference", ErrUnsupportedArgument, parameter.Name)
		}
		key := fmt.Sprintf("argument:%d", inputIndex)
		if identified, ok := input.Reference.(runtime.ArgumentReferenceIdentity); ok && identified.ArgumentReferenceIdentity() != "" {
			key = "identity:" + identified.ArgumentReferenceIdentity()
		}
		stage := stageByKey[key]
		if stage == nil {
			value, err := input.Reference.Read()
			if err != nil {
				return runtime.Variant{}, updated, fmt.Errorf("snapshot ByRef argument %s: %w", parameter.Name, err)
			}
			stage = &hostStage{reference: input.Reference, original: value.Clone(), value: value.Clone(), inputIndex: inputIndex}
			stageByKey[key] = stage
			stages = append(stages, stage)
		}
		if parameter.IsArray || len(parameter.Dimensions) > 0 {
			return runtime.Variant{}, updated, fmt.Errorf("%w: Host ByRef array arguments to standard modules are not yet supported", ErrUnsupportedArgument)
		}
		cell, err := c.newHostProcedureReferenceCell(parameter, stage.value)
		if err != nil {
			return runtime.Variant{}, updated, err
		}
		stage.cells = append(stage.cells, cell)
		cell.readValue = func() (runtime.Variant, error) { return stage.value.Clone(), nil }
		cell.writeValue = func(value runtime.Variant, _ ast.AssignmentKind) error {
			stage.value = value.Clone()
			for _, alias := range stage.cells {
				alias.value = stage.value.Clone()
			}
			return nil
		}
		ref := &VariableReference{owner: c, cell: cell}
		projectArguments = append(projectArguments, ProjectProcedureArgument{Name: parameter.Name, Reference: ref})
		inputStage[inputIndex] = stage
	}

	result, err := c.InvokePublicProcedure(moduleName, procedureName, projectArguments)
	if err != nil {
		return result, updated, err
	}
	for i, stage := range stages {
		if writeErr := stage.reference.Write(stage.value.Clone()); writeErr != nil {
			rollbackErr := ""
			for j := i; j >= 0; j-- {
				if restoreErr := stages[j].reference.Write(stages[j].original.Clone()); restoreErr != nil {
					rollbackErr += fmt.Sprintf("; rollback argument %d: %v", stages[j].inputIndex+1, restoreErr)
				}
			}
			return result, updated, fmt.Errorf("write ByRef argument %d: %w%s", stage.inputIndex+1, writeErr, rollbackErr)
		}
	}
	for inputIndex, stage := range inputStage {
		updated[inputIndex].Value = stage.value.Clone()
	}
	return result, updated, nil
}

func (c *EvaluationContext) newHostProcedureReferenceCell(parameter *ast.Parameter, value runtime.Variant) (*variable, error) {
	cell := &variable{name: parameter.Name, value: value.Clone()}
	if parameter.Type == nil {
		cell.declaredVariant = true
		return cell, nil
	}
	_, kind, typed, err := c.variableDefault(parameter.Type)
	if err != nil {
		return nil, err
	}
	if typed {
		cell.declaredKind = kind
		cell.hasDeclaredKind = true
	}
	if isVariantParameter(parameter) {
		cell.declaredVariant = true
	}
	if objectType := c.declaredObjectType(parameter.Type); objectType != "" {
		cell.declaredObjectType = objectType
		cell.declaredObjectIdentity = c.declaredObjectIdentity(parameter.Type)
	}
	if enumType, enumIdentity := c.declaredEnumType(parameter.Type); enumType != "" {
		cell.declaredEnumType = enumType
		cell.declaredEnumIdentity = enumIdentity
	}
	if udtType := c.declaredUDTType(parameter.Type); udtType != "" {
		cell.declaredUDTType = udtType
		cell.declaredUDTIdentity = c.userTypeIdentity(udtType)
		if identity, identityErr := value.UserDefinedTypeIdentity(); identityErr == nil && identity == "" {
			cell.allowIdentitylessUDT = c.acceptsIdentitylessHostUDT(udtType, cell.declaredUDTIdentity)
		}
	}
	if length, fixed, lengthErr := fixedStringLength(parameter.Type); lengthErr != nil {
		return nil, lengthErr
	} else if fixed {
		cell.fixedStringLength = length
	}
	return cell, nil
}
