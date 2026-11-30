package interpreter

import (
	"fmt"
	"strings"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
)

type classDefinition struct {
	module     *ast.Module
	fields     []*ast.VariableDeclarator
	procedures map[string][]*ast.ProcedureDeclaration
}

type classInstance struct {
	context     *EvaluationContext
	class       *classDefinition
	fields      *Environment
	initialized bool
	disposed    bool
}

func (c *EvaluationContext) RegisterClassModule(module *ast.Module) error {
	if c == nil || module == nil || module.Kind != ast.ClassModule || strings.TrimSpace(module.Name) == "" {
		return fmt.Errorf("%w: expected a named Class Module", ErrUnsupportedStatement)
	}
	key := normalizeIdentifier(module.Name)
	if _, exists := c.classes[key]; exists {
		return fmt.Errorf("%w: class %s", ErrDuplicateProcedure, module.Name)
	}
	definition := &classDefinition{module: module, procedures: make(map[string][]*ast.ProcedureDeclaration)}
	for _, declaration := range module.Declarations {
		switch item := declaration.(type) {
		case *ast.VariableDeclaration:
			if item == nil {
				continue
			}
			if item.IsWithEvents {
				return fmt.Errorf("%w: WithEvents class field %s", ErrUnsupportedStatement, module.Name)
			}
			definition.fields = append(definition.fields, item.Variables...)
		case *ast.ProcedureDeclaration:
			if item == nil {
				continue
			}
			if item.Kind != ast.SubProcedure && item.Kind != ast.FunctionProcedure &&
				item.Kind != ast.PropertyGetProcedure && item.Kind != ast.PropertyLetProcedure && item.Kind != ast.PropertySetProcedure {
				continue
			}
			procedureKey := normalizeIdentifier(item.Name)
			for _, existing := range definition.procedures[procedureKey] {
				if existing.Kind == item.Kind {
					return fmt.Errorf("%w: class member %s.%s", ErrDuplicateProcedure, module.Name, item.Name)
				}
			}
			definition.procedures[procedureKey] = append(definition.procedures[procedureKey], item)
		}
	}
	c.classes[key] = definition
	return nil
}

func (c *EvaluationContext) newClassInstance(name string) (runtime.Variant, error) {
	definition, ok := c.classes[normalizeIdentifier(name)]
	if !ok {
		return runtime.Variant{}, fmt.Errorf("%w: class %s", ErrUnknownProcedure, name)
	}
	instance := &classInstance{context: c, class: definition, fields: NewChildEnvironment(c.Variables)}
	for _, field := range definition.fields {
		if field == nil {
			continue
		}
		if len(field.Dimensions) != 0 {
			return runtime.Variant{}, fmt.Errorf("%w: class array field %s", ErrUnsupportedStatement, field.Name)
		}
		initial, kind, typed, err := c.variableDefault(field.Type)
		if err != nil {
			return runtime.Variant{}, err
		}
		if typed {
			err = instance.fields.DeclareTyped(field.Name, initial, kind, false)
		} else {
			err = instance.fields.Declare(field.Name, initial, false)
		}
		if err != nil {
			return runtime.Variant{}, err
		}
	}
	if initializer := instance.findProcedure("Class_Initialize", ast.SubProcedure); initializer != nil {
		if len(initializer.Parameters) != 0 {
			return runtime.Variant{}, fmt.Errorf("%w: Class_Initialize must not declare parameters", ErrUnsupportedArgument)
		}
		if _, err := instance.invoke(initializer, nil); err != nil {
			instance.disposed = true
			return runtime.Variant{}, fmt.Errorf("Class_Initialize %s: %w", name, err)
		}
	}
	instance.initialized = true
	return runtime.ObjectValue(instance), nil
}

func (o *classInstance) findProcedure(name string, kinds ...ast.ProcedureKind) *ast.ProcedureDeclaration {
	for _, procedure := range o.class.procedures[normalizeIdentifier(name)] {
		for _, kind := range kinds {
			if procedure.Kind == kind {
				return procedure
			}
		}
	}
	return nil
}

func (o *classInstance) ensureAlive() error {
	if o == nil || o.disposed {
		return ErrObjectDisposed
	}
	return nil
}

func (o *classInstance) ReadMember(name string) (runtime.Variant, error) {
	if err := o.ensureAlive(); err != nil {
		return runtime.Variant{}, err
	}
	if getter := o.findProcedure(name, ast.PropertyGetProcedure); getter != nil {
		return o.invoke(getter, nil)
	}
	return o.fields.Get(name)
}

func (o *classInstance) InvokeMember(name string, arguments []runtime.Variant) (runtime.Variant, error) {
	if err := o.ensureAlive(); err != nil {
		return runtime.Variant{}, err
	}
	procedure := o.findProcedure(name, ast.SubProcedure, ast.FunctionProcedure, ast.PropertyGetProcedure)
	if procedure == nil {
		return runtime.Variant{}, fmt.Errorf("%w: class member %s", ErrUnknownProcedure, name)
	}
	return o.invoke(procedure, arguments)
}

func (o *classInstance) LetMember(name string, value runtime.Variant) error {
	if err := o.ensureAlive(); err != nil {
		return err
	}
	if setter := o.findProcedure(name, ast.PropertyLetProcedure); setter != nil {
		_, err := o.invoke(setter, []runtime.Variant{value})
		return err
	}
	return o.fields.Assign(name, value, ast.LetAssignment)
}

func (o *classInstance) SetMember(name string, value runtime.Variant) error {
	if err := o.ensureAlive(); err != nil {
		return err
	}
	if setter := o.findProcedure(name, ast.PropertySetProcedure); setter != nil {
		_, err := o.invoke(setter, []runtime.Variant{value})
		return err
	}
	return o.fields.Assign(name, value, ast.SetAssignment)
}

func (o *classInstance) LetMemberWithArguments(name string, arguments []runtime.Variant, value runtime.Variant) error {
	if err := o.ensureAlive(); err != nil {
		return err
	}
	setter := o.findProcedure(name, ast.PropertyLetProcedure)
	if setter == nil {
		return fmt.Errorf("%w: Property Let %s", ErrUnknownProcedure, name)
	}
	values := append([]runtime.Variant(nil), arguments...)
	values = append(values, value)
	_, err := o.invoke(setter, values)
	return err
}

func (o *classInstance) SetMemberWithArguments(name string, arguments []runtime.Variant, value runtime.Variant) error {
	if err := o.ensureAlive(); err != nil {
		return err
	}
	setter := o.findProcedure(name, ast.PropertySetProcedure)
	if setter == nil {
		return fmt.Errorf("%w: Property Set %s", ErrUnknownProcedure, name)
	}
	values := append([]runtime.Variant(nil), arguments...)
	values = append(values, value)
	_, err := o.invoke(setter, values)
	return err
}

func (o *classInstance) invoke(procedure *ast.ProcedureDeclaration, values []runtime.Variant) (runtime.Variant, error) {
	if procedure == nil || len(values) > len(procedure.Parameters) {
		return runtime.Variant{}, fmt.Errorf("%w: invalid arguments for class member", ErrUnsupportedArgument)
	}
	arguments := make([]procedureArgument, len(procedure.Parameters))
	for i, parameter := range procedure.Parameters {
		if parameter == nil {
			return runtime.Variant{}, fmt.Errorf("%w: nil class member parameter", ErrUnsupportedArgument)
		}
		if i < len(values) {
			if parameter.Passing == ast.ByRef {
				arguments[i].cell = &variable{name: parameter.Name, value: values[i].Clone()}
				arguments[i].value = values[i].Clone()
			} else if parameter.Passing == ast.ByVal {
				arguments[i].value = values[i].Clone()
			} else {
				return runtime.Variant{}, fmt.Errorf("%w: invalid class member parameter mode", ErrUnsupportedArgument)
			}
			continue
		}
		if !parameter.Optional {
			return runtime.Variant{}, fmt.Errorf("%w: missing class member argument %s", ErrUnsupportedArgument, parameter.Name)
		}
		if parameter.Default != nil {
			return runtime.Variant{}, fmt.Errorf("%w: optional class member defaults are not yet supported", ErrUnsupportedArgument)
		}
		arguments[i] = procedureArgument{value: runtime.Missing(), missing: true}
	}
	return o.invokeBound(procedure, arguments)
}

func (o *classInstance) invokeCall(name string, call *ast.CallExpression, caller *EvaluationContext) (runtime.Variant, error) {
	procedure := o.findProcedure(name, ast.SubProcedure, ast.FunctionProcedure, ast.PropertyGetProcedure)
	if procedure == nil {
		return runtime.Variant{}, fmt.Errorf("%w: class member %s", ErrUnknownProcedure, name)
	}
	if call == nil || caller == nil {
		return runtime.Variant{}, ErrUnsupportedArgument
	}
	parameters := procedure.Parameters
	arguments := make([]procedureArgument, len(parameters))
	assigned := make([]bool, len(parameters))
	required := 0
	nextPosition := 0
	seenNamed := false
	for _, parameter := range parameters {
		if parameter == nil {
			return runtime.Variant{}, fmt.Errorf("%w: nil class member parameter", ErrUnsupportedArgument)
		}
		if parameter.ParamArray {
			return runtime.Variant{}, fmt.Errorf("%w: ParamArray in class members is not yet supported", ErrUnsupportedArgument)
		}
		if parameter.Optional {
			if parameter.Default == nil && !isVariantParameter(parameter) {
				return runtime.Variant{}, fmt.Errorf("%w: Optional parameter %s without a default must be Variant", ErrUnsupportedArgument, parameter.Name)
			}
		} else {
			required++
		}
	}
	if len(call.Arguments) < required || len(call.Arguments) > len(parameters) {
		return runtime.Variant{}, fmt.Errorf("%w: %s expects at least %d and at most %d arguments, got %d", ErrUnsupportedArgument, name, required, len(parameters), len(call.Arguments))
	}
	for i, argument := range call.Arguments {
		if argument == nil || argument.Value == nil {
			return runtime.Variant{}, fmt.Errorf("%w: missing class member argument at position %d", ErrUnsupportedArgument, i+1)
		}
		position := -1
		if argument.Name != "" {
			seenNamed = true
			for j, parameter := range parameters {
				if strings.EqualFold(parameter.Name, argument.Name) {
					position = j
					break
				}
			}
			if position < 0 {
				return runtime.Variant{}, fmt.Errorf("%w: unknown named class member argument %q", ErrUnsupportedArgument, argument.Name)
			}
		} else {
			if seenNamed {
				return runtime.Variant{}, fmt.Errorf("%w: positional argument follows named class member argument", ErrUnsupportedArgument)
			}
			for nextPosition < len(parameters) && assigned[nextPosition] {
				nextPosition++
			}
			position = nextPosition
			nextPosition++
		}
		if position >= len(parameters) {
			return runtime.Variant{}, fmt.Errorf("%w: too many class member arguments", ErrUnsupportedArgument)
		}
		if assigned[position] {
			return runtime.Variant{}, fmt.Errorf("%w: class member parameter %s supplied more than once", ErrUnsupportedArgument, parameters[position].Name)
		}
		parameter := parameters[position]
		if parameter.Passing == ast.ByRef {
			identifier, ok := argument.Value.(*ast.IdentifierExpression)
			if !ok || identifier == nil {
				return runtime.Variant{}, fmt.Errorf("%w: ByRef parameter %s requires a variable argument", ErrUnsupportedArgument, parameter.Name)
			}
			cell, err := caller.Variables.findVariable(identifier.Name)
			if err != nil {
				return runtime.Variant{}, err
			}
			arguments[position] = procedureArgument{value: cell.value.Clone(), cell: cell}
		} else if parameter.Passing == ast.ByVal {
			value, err := caller.Evaluate(argument.Value)
			if err != nil {
				return runtime.Variant{}, err
			}
			arguments[position] = procedureArgument{value: value}
		} else {
			return runtime.Variant{}, fmt.Errorf("%w: invalid class member parameter mode", ErrUnsupportedArgument)
		}
		assigned[position] = true
	}
	for i, parameter := range parameters {
		if assigned[i] {
			continue
		}
		if !parameter.Optional {
			return runtime.Variant{}, fmt.Errorf("%w: missing class member argument %s", ErrUnsupportedArgument, parameter.Name)
		}
		if parameter.Default != nil {
			value, err := caller.Evaluate(parameter.Default)
			if err != nil {
				return runtime.Variant{}, fmt.Errorf("optional argument %s: %w", parameter.Name, err)
			}
			arguments[i] = procedureArgument{value: value}
		} else {
			arguments[i] = procedureArgument{value: runtime.Missing(), missing: true}
		}
	}
	return o.invokeBound(procedure, arguments)
}

func (o *classInstance) invokeBound(procedure *ast.ProcedureDeclaration, arguments []procedureArgument) (runtime.Variant, error) {
	ctx := o.context
	previousVariables, previousProcedures := ctx.Variables, ctx.procedures
	previousObject := ctx.currentObject
	merged := make(map[string]*ast.ProcedureDeclaration, len(previousProcedures)+len(o.class.procedures))
	for key, item := range previousProcedures {
		merged[key] = item
	}
	for key, items := range o.class.procedures {
		for _, item := range items {
			if item.Kind == ast.SubProcedure || item.Kind == ast.FunctionProcedure || item.Kind == ast.PropertyGetProcedure {
				merged[key] = item
				break
			}
		}
	}
	merged[normalizeIdentifier(procedure.Name)] = procedure
	ctx.Variables, ctx.procedures = o.fields, merged
	ctx.currentObject = runtime.ObjectValue(o)
	result, err := ctx.invokeProcedure(procedure.Name, arguments)
	ctx.Variables, ctx.procedures = previousVariables, previousProcedures
	ctx.currentObject = previousObject
	return result, err
}

// dispose runs Class_Terminate at most once. Explicit release is deterministic;
// automatic reference-counted destruction is intentionally not implied.
func (o *classInstance) dispose() error {
	if o == nil || o.disposed {
		return nil
	}
	o.disposed = true
	if !o.initialized {
		return nil
	}
	terminator := o.findProcedure("Class_Terminate", ast.SubProcedure)
	if terminator == nil {
		return nil
	}
	if len(terminator.Parameters) != 0 {
		return fmt.Errorf("%w: Class_Terminate must not declare parameters", ErrUnsupportedArgument)
	}
	_, err := o.invoke(terminator, nil)
	if err != nil {
		return fmt.Errorf("Class_Terminate %s: %w", o.class.module.Name, err)
	}
	return nil
}

// ReleaseObject deterministically releases a GoVBA class instance and runs its
// Class_Terminate procedure. Non-GoVBA host objects are left untouched.
func (c *EvaluationContext) ReleaseObject(value runtime.Variant) error {
	object, err := value.Object()
	if err != nil {
		if value.Kind() == runtime.NothingKind {
			return nil
		}
		return err
	}
	instance, ok := object.(*classInstance)
	if !ok {
		return nil
	}
	return instance.dispose()
}
