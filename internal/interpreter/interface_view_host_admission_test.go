package interpreter

import (
	"errors"
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

func TestClassInterfaceViewHostObjectMethodsRejectContextClosing(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	ctx.closingState.Store(true)
	view := &classInterfaceView{
		instance: &classInstance{context: ctx},
		interfaceName: "ITest",
	}
	argument := runtime.Empty()
	callArgument := HostCallArgument{Value: argument}
	namedArgument := runtime.NamedArgument{Value: argument}

	checks := []struct {
		name string
		call func() error
	}{
		{"ReadMember", func() error { _, err := view.ReadMember("Value"); return err }},
		{"ReadMemberWithNamedArguments", func() error { _, _, err := view.ReadMemberWithNamedArguments("Value", []runtime.NamedArgument{namedArgument}); return err }},
		{"InvokeMember", func() error { _, err := view.InvokeMember("Run", nil); return err }},
		{"InvokeMemberWithNamedArguments", func() error { _, _, err := view.InvokeMemberWithNamedArguments("Run", []HostCallArgument{callArgument}); return err }},
		{"AssignPropertyWithNamedArguments", func() error { _, err := view.AssignPropertyWithNamedArguments("Value", []HostCallArgument{callArgument}, ast.LetAssignment); return err }},
		{"DefaultMemberName", func() error { _, err := view.DefaultMemberName(); return err }},
		{"InvokeDefaultMemberWithNamedArguments", func() error { _, _, err := view.InvokeDefaultMemberWithNamedArguments([]HostCallArgument{callArgument}); return err }},
		{"AssignDefaultPropertyWithNamedArguments", func() error { _, err := view.AssignDefaultPropertyWithNamedArguments([]HostCallArgument{callArgument}, ast.LetAssignment); return err }},
		{"LetMember", func() error { return view.LetMember("Value", argument) }},
		{"SetMember", func() error { return view.SetMember("Value", argument) }},
		{"LetMemberWithArguments", func() error { return view.LetMemberWithArguments("Value", nil, argument) }},
		{"SetMemberWithArguments", func() error { return view.SetMemberWithArguments("Value", nil, argument) }},
	}
	for _, check := range checks {
		t.Run(check.name, func(t *testing.T) {
			if err := check.call(); !errors.Is(err, ErrObjectDisposed) {
				t.Fatalf("HostObject call error = %v, want ErrObjectDisposed", err)
			}
		})
	}
}
