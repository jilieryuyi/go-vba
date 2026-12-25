package interpreter

import (
	"fmt"
	"strings"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
)

// classInterfaceView is a typed VBA interface reference. It deliberately
// retains the concrete instance and the static interface name: the same class
// may implement multiple interfaces with members that have identical names.
type classInterfaceView struct {
	instance      *classInstance
	interfaceName string
	interfaceIdentity string
}

// RetainObjectReference makes a typed interface view participate in the same
// object ownership protocol as its concrete Class instance. A Variant cloned
// while stored in another scope must keep the underlying instance alive; the
// view itself is only a static-type projection and never owns a second object.
func (v *classInterfaceView) RetainObjectReference() (runtime.ObjectReferenceLease, error) {
	if v == nil || v.instance == nil {
		return nil, ErrObjectDisposed
	}
	return v.instance.RetainObjectReference()
}

// RetainObjectReferenceFor preserves owner-token accounting through the
// static interface projection instead of silently falling back to the legacy
// unscoped reference protocol.
func (v *classInterfaceView) RetainObjectReferenceFor(owner *runtime.ObjectReferenceOwnerToken) (runtime.ObjectReferenceLease, error) {
	if v == nil || v.instance == nil {
		return nil, ErrObjectDisposed
	}
	return v.instance.RetainObjectReferenceFor(owner)
}

func interfaceViewValue(value runtime.Variant, expected string) (runtime.Variant, error) {
	if value.Kind() != runtime.ObjectKind || expected == "" {
		return value, nil
	}
	object, err := value.Object()
	if err != nil {
		return runtime.Variant{}, err
	}
	if current, ok := object.(*externalInterfaceView); ok {
		if current == nil || current.instance == nil {
			return runtime.Variant{}, ErrObjectDisposed
		}
		if strings.EqualFold(current.interfaceName, expected) {
			return value, nil
		}
		object = current.instance
	}
	if _, isClass := object.(*classInstance); !isClass {
		if _, isClassView := object.(*classInterfaceView); !isClassView {
			provider, ok := object.(runtime.ObjectInterfaceProvider)
			if !ok || !provider.ImplementsVBAType(expected) {
				return value, nil
			}
			return runtime.ObjectValue(&externalInterfaceView{
				instance:      object,
				interfaceName: strings.TrimSpace(expected),
			}), nil
		}
	}
	var instance *classInstance
	switch current := object.(type) {
	case *classInstance:
		instance = current
	case *classInterfaceView:
		instance = current.instance
		if strings.EqualFold(current.interfaceName, expected) {
			return value, nil
		}
	}
	if instance == nil {
		return value, nil
	}
	if strings.EqualFold(instance.VBATypeName(), expected) {
		return runtime.ObjectValue(instance), nil
	}
	if !instance.ImplementsVBAType(expected) {
		return value, nil
	}
	interfaceIdentity := ""
	if contract := instance.context.classes[normalizeIdentifier(expected)]; contract != nil {
		interfaceIdentity = classDefinitionIdentityKey(contract.projectIdentity, contract.module.Name)
	}
	return runtime.ObjectValue(&classInterfaceView{
		instance: instance, interfaceName: expected, interfaceIdentity: interfaceIdentity,
	}), nil
}


// beginHostInvocation protects the concrete instance for the full duration of
// every public HostObject call made through a typed interface view. The
// instance-level admission is shared with direct class HostObject dispatch.
func (v *classInterfaceView) beginHostInvocation() error {
	if v == nil || v.instance == nil {
		return ErrObjectDisposed
	}
	return v.instance.beginInvocation()
}

func (v *classInterfaceView) VBATypeName() string {
	if v == nil || v.instance == nil {
		return ""
	}
	return v.instance.VBATypeName()
}

func (v *classInterfaceView) ImplementsVBAType(name string) bool {
	return v != nil && v.instance != nil && v.instance.ImplementsVBAType(name)
}

func (v *classInterfaceView) ImplementsVBATypeIdentity(identity string) bool {
	return v != nil && v.instance != nil && v.instance.ImplementsVBATypeIdentity(identity)
}

// VBAInterfaceTypeIdentity identifies the static interface contract carried
// by this view. VBATypeIdentity continues to identify the concrete instance.
func (v *classInterfaceView) VBAInterfaceTypeIdentity() string {
	if v == nil {
		return ""
	}
	return v.interfaceIdentity
}

// VBATypeIdentity preserves the concrete class identity through an interface
// view. Interface projection changes the static contract, not the underlying
// object's declared class identity.
func (v *classInterfaceView) VBATypeIdentity() string {
	if v == nil || v.instance == nil {
		return ""
	}
	return v.instance.VBATypeIdentity()
}

// VBAObjectIdentity makes interface references aliases of the concrete object
// for VBA's Is operator; creating a new interface view does not create an object.
func (v *classInterfaceView) VBAObjectIdentity() runtime.Object {
	if v == nil {
		return nil
	}
	return v.instance
}

func (v *classInterfaceView) contractMember(name string, kinds ...ast.ProcedureKind) (*ast.ProcedureDeclaration, *ast.ProcedureDeclaration, error) {
	if v == nil || v.instance == nil {
		return nil, nil, ErrObjectDisposed
	}
	if err := v.instance.ensureAlive(); err != nil {
		return nil, nil, err
	}
	contract := v.instance.context.classes[normalizeIdentifier(v.interfaceName)]
	if contract == nil {
		return nil, nil, fmt.Errorf("%w: interface %s is not registered", ErrInvalidInterfaceImplementation, v.interfaceName)
	}
	var required *ast.ProcedureDeclaration
	for _, candidate := range contract.procedures[normalizeIdentifier(name)] {
		if candidate == nil {
			continue
		}
		for _, kind := range kinds {
			if candidate.Kind == kind && (candidate.Access == ast.PublicAccess || candidate.Access == ast.DefaultAccess || candidate.Access == ast.GlobalAccess) {
				required = candidate
				break
			}
		}
		if required != nil {
			break
		}
	}
	if required == nil {
		return nil, nil, fmt.Errorf("%w: %s.%s", ErrUnknownProcedure, v.interfaceName, name)
	}
	implementationName := "_" + v.interfaceName + "_" + required.Name
	actual := v.instance.findProcedure(implementationName, required.Kind)
	if actual == nil || actual.Access != ast.PrivateAccess || !sameProcedureSignature(required, actual) {
		return nil, nil, fmt.Errorf("%w: missing, non-Private, or incompatible %s", ErrInvalidInterfaceImplementation, implementationName)
	}
	return required, actual, nil
}

func (v *classInterfaceView) ReadMember(name string) (runtime.Variant, error) {
	if err := v.beginHostInvocation(); err != nil {
		return runtime.Variant{}, err
	}
	defer v.instance.endInvocation()
	_, actual, err := v.contractMember(name, ast.PropertyGetProcedure)
	if err != nil {
		return runtime.Variant{}, err
	}
	return v.instance.invoke(actual, nil)
}

// ReadMemberWithNamedArguments exposes a typed interface Property Get to
// host adapters. Named parameters are resolved against the interface contract,
// then translated to the private implementation's parameter names.
func (v *classInterfaceView) ReadMemberWithNamedArguments(name string, supplied []runtime.NamedArgument) (runtime.Variant, []runtime.NamedArgument, error) {
	updated := make([]runtime.NamedArgument, len(supplied))
	if err := v.beginHostInvocation(); err != nil {
		for i, argument := range supplied {
			updated[i] = runtime.NamedArgument{Name: argument.Name, Value: argument.Value.Clone(), Reference: argument.Reference}
		}
		return runtime.Variant{}, updated, err
	}
	defer v.instance.endInvocation()
	hostArguments := make([]HostCallArgument, len(supplied))
	for i, argument := range supplied {
		updated[i] = runtime.NamedArgument{Name: argument.Name, Value: argument.Value.Clone(), Reference: argument.Reference}
		hostArguments[i] = HostCallArgument{Name: argument.Name, Value: argument.Value.Clone(), Reference: argument.Reference}
	}
	required, actual, err := v.contractMember(name, ast.PropertyGetProcedure)
	if err != nil {
		return runtime.Variant{}, updated, err
	}
	forwarded, err := remapHostInterfaceArguments(hostArguments, required, actual)
	if err != nil {
		return runtime.Variant{}, updated, err
	}
	value, returned, err := v.instance.invokeNamedProcedure(actual, forwarded)
	for i := range updated {
		if i < len(returned) {
			updated[i].Value = returned[i].Value.Clone()
		}
	}
	return value, updated, err
}

func (v *classInterfaceView) InvokeMember(name string, arguments []runtime.Variant) (runtime.Variant, error) {
	if err := v.beginHostInvocation(); err != nil {
		return runtime.Variant{}, err
	}
	defer v.instance.endInvocation()
	_, actual, err := v.contractMember(name, ast.SubProcedure, ast.FunctionProcedure, ast.PropertyGetProcedure)
	if err != nil {
		return runtime.Variant{}, err
	}
	return v.instance.invoke(actual, arguments)
}


// InvokeMemberWithNamedArguments exposes the same host argument/write-back
 // contract through a typed interface reference. Contract parameter names are
 // translated to implementation parameter names before binding.
func (v *classInterfaceView) InvokeMemberWithNamedArguments(name string, supplied []HostCallArgument) (runtime.Variant, []HostCallArgument, error) {
	if err := v.beginHostInvocation(); err != nil {
		return runtime.Variant{}, cloneHostCallArguments(supplied), err
	}
	defer v.instance.endInvocation()
	updated := cloneHostCallArguments(supplied)
	required, actual, err := v.contractMember(name, ast.SubProcedure, ast.FunctionProcedure, ast.PropertyGetProcedure)
	if err != nil {
		return runtime.Variant{}, updated, err
	}
	forwarded, err := remapHostInterfaceArguments(supplied, required, actual)
	if err != nil {
		return runtime.Variant{}, updated, err
	}
	result, values, err := v.instance.invokeNamedProcedure(actual, forwarded)
	for i := range updated {
		if i < len(values) {
			updated[i] = values[i]
		}
	}
	return result, updated, err
}

func (v *classInterfaceView) AssignPropertyWithNamedArguments(name string, supplied []HostCallArgument, kind ast.AssignmentKind) ([]HostCallArgument, error) {
	if err := v.beginHostInvocation(); err != nil {
		return cloneHostCallArguments(supplied), err
	}
	defer v.instance.endInvocation()
	updated := cloneHostCallArguments(supplied)
	procedureKind := ast.PropertyLetProcedure
	if kind == ast.SetAssignment {
		procedureKind = ast.PropertySetProcedure
	} else if kind != ast.LetAssignment {
		return updated, fmt.Errorf("%w: invalid property assignment kind", ErrUnsupportedArgument)
	}
	required, actual, err := v.contractMember(name, procedureKind)
	if err != nil {
		return updated, err
	}
	forwarded, err := remapHostInterfaceArguments(supplied, required, actual)
	if err != nil {
		return updated, err
	}
	_, updated, err = v.instance.invokeNamedProcedure(actual, forwarded)
	// The implementation uses private parameter names for binding, but the
	// Host contract is the public interface declaration. Preserve each
	// caller-supplied name and order in the returned write-back snapshot.
	for i := range updated {
		if i < len(supplied) {
			updated[i].Name = supplied[i].Name
		}
	}
	return updated, err
}

func (v *classInterfaceView) DefaultMemberName() (string, error) {
	if err := v.beginHostInvocation(); err != nil {
		return "", err
	}
	defer v.instance.endInvocation()
	if v == nil || v.instance == nil {
		return "", ErrObjectDisposed
	}
	if err := v.instance.ensureAlive(); err != nil {
		return "", err
	}
	contract := v.instance.context.classes[normalizeIdentifier(v.interfaceName)]
	if contract == nil {
		return "", fmt.Errorf("%w: interface %s is not registered", ErrInvalidInterfaceImplementation, v.interfaceName)
	}
	if contract.defaultMember == "" {
		return "", fmt.Errorf("%w: interface %s has no default member", ErrUnknownProcedure, v.interfaceName)
	}
	return contract.defaultMember, nil
}

// InvokeDefaultMemberWithNamedArguments dispatches through the static
// interface's default-member contract.
func (v *classInterfaceView) InvokeDefaultMemberWithNamedArguments(arguments []HostCallArgument) (runtime.Variant, []HostCallArgument, error) {
	if err := v.beginHostInvocation(); err != nil {
		return runtime.Variant{}, cloneHostCallArguments(arguments), err
	}
	defer v.instance.endInvocation()
	name, err := v.DefaultMemberName()
	if err != nil {
		return runtime.Variant{}, cloneHostCallArguments(arguments), err
	}
	return v.InvokeMemberWithNamedArguments(name, arguments)
}

// AssignDefaultPropertyWithNamedArguments assigns through the static
// interface's default Property Let/Set contract.
func (v *classInterfaceView) AssignDefaultPropertyWithNamedArguments(arguments []HostCallArgument, kind ast.AssignmentKind) ([]HostCallArgument, error) {
	if err := v.beginHostInvocation(); err != nil {
		return cloneHostCallArguments(arguments), err
	}
	defer v.instance.endInvocation()
	name, err := v.DefaultMemberName()
	if err != nil {
		return cloneHostCallArguments(arguments), err
	}
	return v.AssignPropertyWithNamedArguments(name, arguments, kind)
}

func (v *classInterfaceView) LetMember(name string, value runtime.Variant) error {
	if err := v.beginHostInvocation(); err != nil {
		return err
	}
	defer v.instance.endInvocation()
	_, actual, err := v.contractMember(name, ast.PropertyLetProcedure)
	if err != nil {
		return err
	}
	_, err = v.instance.invokePropertySetter(actual, []runtime.NamedArgument{{Value: value}}, value)
	return err
}

func (v *classInterfaceView) SetMember(name string, value runtime.Variant) error {
	if err := v.beginHostInvocation(); err != nil {
		return err
	}
	defer v.instance.endInvocation()
	_, actual, err := v.contractMember(name, ast.PropertySetProcedure)
	if err != nil {
		return err
	}
	_, err = v.instance.invokePropertySetter(actual, []runtime.NamedArgument{{Value: value}}, value)
	return err
}

func (v *classInterfaceView) LetMemberWithArguments(name string, arguments []runtime.Variant, value runtime.Variant) error {
	if err := v.beginHostInvocation(); err != nil {
		return err
	}
	defer v.instance.endInvocation()
	_, actual, err := v.contractMember(name, ast.PropertyLetProcedure)
	if err != nil {
		return err
	}
	named := make([]runtime.NamedArgument, len(arguments))
	for i, argument := range arguments {
		named[i] = runtime.NamedArgument{Value: argument}
	}
	_, err = v.instance.invokePropertySetter(actual, named, value)
	return err
}

func (v *classInterfaceView) SetMemberWithArguments(name string, arguments []runtime.Variant, value runtime.Variant) error {
	if err := v.beginHostInvocation(); err != nil {
		return err
	}
	defer v.instance.endInvocation()
	_, actual, err := v.contractMember(name, ast.PropertySetProcedure)
	if err != nil {
		return err
	}
	named := make([]runtime.NamedArgument, len(arguments))
	for i, argument := range arguments {
		named[i] = runtime.NamedArgument{Value: argument}
	}
	_, err = v.instance.invokePropertySetter(actual, named, value)
	return err
}

// invokeCall preserves the original AST arguments so interface calls retain
// named arguments, Optional/Missing values, ParamArray, and caller ByRef cells.
func (v *classInterfaceView) invokeCall(name string, call *ast.CallExpression, caller *EvaluationContext) (runtime.Variant, error) {
	if call == nil || caller == nil {
		return runtime.Variant{}, ErrUnsupportedArgument
	}
	required, actual, err := v.contractMember(name, ast.SubProcedure, ast.FunctionProcedure, ast.PropertyGetProcedure)
	if err != nil {
		return runtime.Variant{}, err
	}
	forwarded := *call
	forwarded.Arguments, err = remapInterfaceArgumentNames(call.Arguments, required, actual)
	if err != nil {
		return runtime.Variant{}, err
	}
	// Argument expressions execute in the caller's context, while the
	// Private implementation member's access check runs in the declaring
	// project's context. Mark the receiver as current in both contexts so
	// cross-project interface dispatch receives the same internal-caller
	// privilege as same-project interface dispatch.
	previousCallerObject := caller.currentObject
	caller.currentObject = runtime.ObjectValue(v.instance)
	ownerContext := v.instance.context
	previousOwnerObject := ownerContext.currentObject
	ownerContext.currentObject = runtime.ObjectValue(v.instance)
	defer func() {
		ownerContext.currentObject = previousOwnerObject
		caller.currentObject = previousCallerObject
	}()
	return v.instance.invokeCall(actual.Name, &forwarded, caller)
}

// assignPropertyWithArguments preserves AST argument metadata for indexed
// interface Property Let/Set, including named and ByRef index arguments.
func (v *classInterfaceView) assignPropertyWithArguments(name string, supplied []*ast.Argument, value runtime.Variant, valueExpression ast.Expression, kind ast.AssignmentKind, caller *EvaluationContext) error {
	if caller == nil {
		return ErrUnsupportedArgument
	}
	procedureKind := ast.PropertyLetProcedure
	if kind == ast.SetAssignment {
		procedureKind = ast.PropertySetProcedure
	}
	required, actual, err := v.contractMember(name, procedureKind)
	if err != nil {
		return err
	}
	forwarded, err := remapInterfaceArgumentNames(supplied, required, actual)
	if err != nil {
		return err
	}
	previousObject := caller.currentObject
	caller.currentObject = runtime.ObjectValue(v.instance)
	defer func() { caller.currentObject = previousObject }()
	return v.instance.assignPropertyWithArguments(actual.Name, forwarded, value, valueExpression, kind, caller)
}

func (v *classInterfaceView) invokeDefault(call *ast.CallExpression, caller *EvaluationContext) (runtime.Variant, error) {
	if v == nil || v.instance == nil {
		return runtime.Variant{}, ErrObjectDisposed
	}
	contract := v.instance.context.classes[normalizeIdentifier(v.interfaceName)]
	if contract == nil || contract.defaultMember == "" {
		return runtime.Variant{}, fmt.Errorf("%w: interface %s has no default member", ErrUnknownProcedure, v.interfaceName)
	}
	return v.invokeCall(contract.defaultMember, call, caller)
}

func (v *classInterfaceView) assignDefaultProperty(supplied []*ast.Argument, value runtime.Variant, valueExpression ast.Expression, kind ast.AssignmentKind, caller *EvaluationContext) error {
	if v == nil || v.instance == nil {
		return ErrObjectDisposed
	}
	contract := v.instance.context.classes[normalizeIdentifier(v.interfaceName)]
	if contract == nil || contract.defaultMember == "" {
		return fmt.Errorf("%w: interface %s has no default member", ErrUnknownProcedure, v.interfaceName)
	}
	return v.assignPropertyWithArguments(contract.defaultMember, supplied, value, valueExpression, kind, caller)
}

func remapInterfaceArgumentNames(supplied []*ast.Argument, required, actual *ast.ProcedureDeclaration) ([]*ast.Argument, error) {
	forwarded := make([]*ast.Argument, len(supplied))
	if required == nil || actual == nil {
		return nil, fmt.Errorf("%w: missing interface procedure signature", ErrInvalidInterfaceImplementation)
	}
	for i, argument := range supplied {
		if argument == nil {
			continue
		}
		copyArgument := *argument
		if argument.Name != "" {
			found := false
			for index, parameter := range required.Parameters {
				if parameter == nil || !strings.EqualFold(parameter.Name, argument.Name) {
					continue
				}
				if index >= len(actual.Parameters) || actual.Parameters[index] == nil {
					return nil, fmt.Errorf("%w: incompatible interface parameter %s", ErrInvalidInterfaceImplementation, parameter.Name)
				}
				copyArgument.Name = actual.Parameters[index].Name
				found = true
				break
			}
			if !found {
				return nil, fmt.Errorf("%w: unknown named argument %s", ErrUnsupportedArgument, argument.Name)
			}
		}
		forwarded[i] = &copyArgument
	}
	return forwarded, nil
}// remapHostInterfaceArguments validates host-supplied named arguments against
// the public interface signature and translates them to implementation names.
// Keeping this in one place prevents method/getter/setter dispatch from drifting.
func remapHostInterfaceArguments(supplied []HostCallArgument, required, actual *ast.ProcedureDeclaration) ([]HostCallArgument, error) {
	forwarded := cloneHostCallArguments(supplied)
	if required == nil || actual == nil {
		return nil, fmt.Errorf("%w: missing interface procedure signature", ErrInvalidInterfaceImplementation)
	}
	for i := range forwarded {
		if strings.TrimSpace(forwarded[i].Name) == "" {
			continue
		}
		found := false
		for parameterIndex, parameter := range required.Parameters {
			if parameter == nil || !strings.EqualFold(parameter.Name, forwarded[i].Name) {
				continue
			}
			if parameterIndex >= len(actual.Parameters) || actual.Parameters[parameterIndex] == nil {
				return nil, fmt.Errorf("%w: incompatible interface parameter %s", ErrInvalidInterfaceImplementation, parameter.Name)
			}
			forwarded[i].Name = actual.Parameters[parameterIndex].Name
			found = true
			break
		}
		if !found {
			return nil, fmt.Errorf("%w: unknown named argument %s", ErrUnsupportedArgument, forwarded[i].Name)
		}
	}
	return forwarded, nil
}


