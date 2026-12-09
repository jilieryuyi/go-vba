package interpreter

import (
	"fmt"
	"reflect"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
)

// HostObject is the stable interpreter-side contract exposed to Office and
// other host adapters. Concrete VBA classes and typed Implements views share
// this surface; callers do not need to depend on their private Go types.
type HostObject interface {
	runtime.ObjectTypeProvider
	runtime.ObjectInterfaceProvider
	ReadMember(name string) (runtime.Variant, error)
	ReadMemberWithNamedArguments(name string, arguments []runtime.NamedArgument) (runtime.Variant, []runtime.NamedArgument, error)
	LetMember(name string, value runtime.Variant) error
	SetMember(name string, value runtime.Variant) error
	LetMemberWithArguments(name string, indices []runtime.Variant, value runtime.Variant) error
	SetMemberWithArguments(name string, indices []runtime.Variant, value runtime.Variant) error
	InvokeMember(name string, arguments []runtime.Variant) (runtime.Variant, error)
	InvokeMemberWithNamedArguments(name string, arguments []HostCallArgument) (runtime.Variant, []HostCallArgument, error)
	AssignPropertyWithNamedArguments(name string, arguments []HostCallArgument, kind ast.AssignmentKind) ([]HostCallArgument, error)
	DefaultMemberName() (string, error)
	InvokeDefaultMemberWithNamedArguments(arguments []HostCallArgument) (runtime.Variant, []HostCallArgument, error)
	AssignDefaultPropertyWithNamedArguments(arguments []HostCallArgument, kind ast.AssignmentKind) ([]HostCallArgument, error)
}

// HostObjectFromVariant unwraps a VBA object Variant into the stable host
// invocation contract. Non-class host objects are intentionally rejected;
// they may expose their own adapter contract without pretending to be a VBA
// class instance.
func HostObjectFromVariant(value runtime.Variant) (HostObject, error) {
	if value.Kind() != runtime.ObjectKind {
		return nil, fmt.Errorf("%w: expected VBA object, got Variant kind %d", ErrUnsupportedArgument, value.Kind())
	}
	object, err := value.Object()
	if err != nil {
		return nil, err
	}
	hostObject, ok := object.(HostObject)
	if !ok || isNilHostAdapter(hostObject) {
		return nil, fmt.Errorf("%w: object %T does not expose a non-nil VBA HostObject contract", ErrUnsupportedArgument, object)
	}
	return hostObject, nil
}

func isNilHostAdapter(value HostObject) bool {
	if value == nil {
		return true
	}
	reflected := reflect.ValueOf(value)
	switch reflected.Kind() {
	case reflect.Chan, reflect.Func, reflect.Interface, reflect.Map, reflect.Ptr, reflect.Slice:
		return reflected.IsNil()
	default:
		return false
	}
}

var (
	_ HostObject = (*classInstance)(nil)
	_ HostObject = (*classInterfaceView)(nil)
)
