package interpreter

import (
	"fmt"
	"strings"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

// RegisterExternalMemberBinding installs one validated Type Library member
// binding for the VBA-visible receiver type. The binding is selected only
// when the host object's VBATypeName matches the Type Library type name.
func (c *EvaluationContext) RegisterExternalMemberBinding(symbol *semantic.Symbol) error {
	if c == nil {
		return fmt.Errorf("external member registration: nil evaluation context")
	}
	bound, err := semantic.BindExternalMember(symbol)
	if err != nil {
		return err
	}
	typeKey := normalizeIdentifier(bound.TypeName)
	memberKey := normalizeIdentifier(bound.Member.Name)
	if typeKey == "" || memberKey == "" {
		return fmt.Errorf("external member registration: empty type or member name")
	}
	if c.externalMembers == nil {
		c.externalMembers = make(map[string]map[string]*semantic.BoundExternalMember)
	}
	members := c.externalMembers[typeKey]
	if members == nil {
		members = make(map[string]*semantic.BoundExternalMember)
		c.externalMembers[typeKey] = members
	}
	if _, exists := members[memberKey]; exists {
		return fmt.Errorf("external member registration: %s.%s already registered", bound.TypeName, bound.Member.Name)
	}
	members[memberKey] = bound
	return nil
}

func (c *EvaluationContext) registeredExternalMember(object runtime.Object, memberName string) *semantic.BoundExternalMember {
	if c == nil || object == nil {
		return nil
	}
	provider, ok := object.(runtime.ObjectTypeProvider)
	if !ok {
		return nil
	}
	typeName := strings.TrimSpace(provider.VBATypeName())
	if typeName == "" {
		return nil
	}
	return c.externalMembers[normalizeIdentifier(typeName)][normalizeIdentifier(memberName)]
}

func (c *EvaluationContext) invokeRegisteredExternalMember(
	object runtime.Object,
	memberName string,
	call *ast.CallExpression,
) (runtime.Variant, bool, error) {
	bound := c.registeredExternalMember(object, memberName)
	if bound == nil {
		return runtime.Variant{}, false, nil
	}
	invoker, ok := object.(runtime.DispatchMemberInvoker)
	if !ok {
		return runtime.Variant{}, true, fmt.Errorf("%w: registered external member %s.%s requires DispatchMemberInvoker", ErrUnsupportedMember, bound.TypeName, bound.Member.Name)
	}
	if err := validateHostCallArgumentShape(call.Arguments); err != nil {
		return runtime.Variant{}, true, err
	}
	supplied := make([]semantic.ExternalArgument, len(call.Arguments))
	for i, argument := range call.Arguments {
		if argument == nil || argument.Value == nil {
			return runtime.Variant{}, true, fmt.Errorf("%w: invalid external member argument %d", ErrUnsupportedArgument, i+1)
		}
		value, err := c.Evaluate(argument.Value)
		if err != nil {
			return runtime.Variant{}, true, err
		}
		_, missing := argument.Value.(*ast.MissingExpression)
		supplied[i] = semantic.ExternalArgument{Name: argument.Name, Value: value.Clone(), Missing: missing}
	}
	slots, err := bound.BindArguments(supplied)
	if err != nil {
		return runtime.Variant{}, true, err
	}
	request, err := BuildExternalDispatchRequest(bound, slots)
	if err != nil {
		return runtime.Variant{}, true, err
	}
	value, err := invoker.InvokeDispatch(request)
	return value, true, err
}
