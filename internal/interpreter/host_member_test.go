package interpreter

import (
	"fmt"
	"strings"
	"testing"

	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

type testHostObject struct {
	members map[string]runtime.Variant
}

func (o *testHostObject) ReadMember(name string) (runtime.Variant, error) {
	value, ok := o.members[strings.ToLower(name)]
	if !ok {
		return runtime.Variant{}, fmt.Errorf("unknown host member %s", name)
	}
	return value.Clone(), nil
}

func (o *testHostObject) InvokeMember(name string, arguments []runtime.Variant) (runtime.Variant, error) {
	if !strings.EqualFold(name, "Add") || len(arguments) != 2 {
		return runtime.Variant{}, fmt.Errorf("unsupported host invocation %s", name)
	}
	left, err := arguments[0].Int64()
	if err != nil {
		return runtime.Variant{}, err
	}
	right, err := arguments[1].Int64()
	if err != nil {
		return runtime.Variant{}, err
	}
	return runtime.Long(int32(left + right)), nil
}

func (o *testHostObject) LetMember(name string, value runtime.Variant) error {
	if o.members == nil {
		o.members = make(map[string]runtime.Variant)
	}
	o.members[strings.ToLower(name)] = value.Clone()
	return nil
}

func (o *testHostObject) SetMember(name string, value runtime.Variant) error {
	if value.Kind() != runtime.ObjectKind && value.Kind() != runtime.NothingKind {
		return fmt.Errorf("Set requires object reference")
	}
	return o.LetMember(name, value)
}

func TestHostObjectMemberReadAndInvocation(t *testing.T) {
	host := &testHostObject{members: map[string]runtime.Variant{
		"caption": runtime.String("before"),
	}}
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.DeclareVariable("obj", runtime.ObjectValue(host)); err != nil {
		t.Fatal(err)
	}
	value, err := ctx.Evaluate(parseExpressionForContext("obj.Caption"))
	if err != nil {
		t.Fatal(err)
	}
	if text, _ := value.Text(); text != "before" {
		t.Fatalf("member value = %q, want before", text)
	}
	value, err = ctx.Evaluate(parseExpressionForContext("obj.Add(19, 23)"))
	if err != nil {
		t.Fatal(err)
	}
	if number, _ := value.Int64(); number != 42 {
		t.Fatalf("member call result = %d, want 42", number)
	}
}

func TestHostObjectMemberLetAndSetAssignments(t *testing.T) {
	host := &testHostObject{}
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.DeclareVariable("obj", runtime.ObjectValue(host)); err != nil {
		t.Fatal(err)
	}
	if err := ctx.Execute(parseStatementsForContext("obj.Caption = \"updated\"")); err != nil {
		t.Fatal(err)
	}
	if got, _ := host.members["caption"].Text(); got != "updated" {
		t.Fatalf("Let member = %q, want updated", got)
	}
	if err := ctx.Execute(parseStatementsForContext("Set obj.Child = Nothing")); err != nil {
		t.Fatal(err)
	}
	if host.members["child"].Kind() != runtime.NothingKind {
		t.Fatalf("Set member kind = %s, want Nothing", host.members["child"].Kind())
	}
}

func TestHostMemberInvocationRejectsNamedArguments(t *testing.T) {
	host := &testHostObject{}
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.DeclareVariable("obj", runtime.ObjectValue(host)); err != nil {
		t.Fatal(err)
	}
	if _, err := ctx.Evaluate(parseExpressionForContext("obj.Add(left:=1, right:=2)")); err == nil {
		t.Fatal("expected positional-only host adapter to reject named arguments")
	}
}

type namedTestHostObject struct {
	called bool
}

func (o *namedTestHostObject) InvokeMemberWithNamedArguments(name string, arguments []runtime.NamedArgument) (runtime.Variant, error) {
	if !strings.EqualFold(name, "Add") {
		return runtime.Variant{}, fmt.Errorf("unsupported host invocation %s", name)
	}
	values := make(map[string]int64, len(arguments))
	for _, argument := range arguments {
		if argument.Name == "" {
			return runtime.Variant{}, fmt.Errorf("expected named argument")
		}
		number, err := argument.Value.Int64()
		if err != nil {
			return runtime.Variant{}, err
		}
		key := strings.ToLower(argument.Name)
		if _, exists := values[key]; exists {
			return runtime.Variant{}, fmt.Errorf("duplicate named argument %s", argument.Name)
		}
		values[key] = number
	}
	left, hasLeft := values["left"]
	right, hasRight := values["right"]
	if !hasLeft || !hasRight || len(values) != 2 {
		return runtime.Variant{}, fmt.Errorf("Add requires left and right")
	}
	o.called = true
	return runtime.Long(int32(left + right)), nil
}

func TestHostMemberInvocationSupportsNamedArgumentsThroughAdapter(t *testing.T) {
	host := &namedTestHostObject{}
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.DeclareVariable("obj", runtime.ObjectValue(host)); err != nil {
		t.Fatal(err)
	}
	value, err := ctx.Evaluate(parseExpressionForContext("obj.Add(right:=23, left:=19)"))
	if err != nil {
		t.Fatal(err)
	}
	if number, _ := value.Int64(); number != 42 {
		t.Fatalf("named host call result = %d, want 42", number)
	}
	if !host.called {
		t.Fatal("named host adapter was not invoked")
	}
}


func TestHostCallArgumentPreflightRunsBeforeArgumentEvaluation(t *testing.T) {
	host := &namedTestHostObject{}
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.DeclareVariable("obj", runtime.ObjectValue(host)); err != nil {
		t.Fatal(err)
	}
	_, err := ctx.Evaluate(parseExpressionForContext("obj.Add(left:=UnknownSideEffect(), LEFT:=2)"))
	if err == nil {
		t.Fatal("expected duplicate named argument error")
	}
	if !strings.Contains(strings.ToLower(err.Error()), "duplicate named host argument") {
		t.Fatalf("argument expression was evaluated before structural validation: %v", err)
	}
	if host.called {
		t.Fatal("host adapter must not be invoked for structurally invalid arguments")
	}
}
