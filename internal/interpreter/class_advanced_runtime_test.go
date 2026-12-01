package interpreter

import (
	"errors"
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

func TestClassRuntimeEnforcesPrivateAndPublicAccess(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	classModule := &ast.Module{
		Name: "AccessProbe",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Access: ast.PrivateAccess, Variables: []*ast.VariableDeclarator{{Name: "mSecret", Type: &ast.TypeReference{Name: "Long"}}}},
			&ast.VariableDeclaration{Access: ast.PublicAccess, Variables: []*ast.VariableDeclarator{{Name: "Count", Type: &ast.TypeReference{Name: "Long"}}}},
			&ast.ProcedureDeclaration{Access: ast.PrivateAccess, Kind: ast.SubProcedure, Name: "Hidden", Body: parseStatementsForContext("mSecret = 31")},
			&ast.ProcedureDeclaration{Access: ast.PublicAccess, Kind: ast.SubProcedure, Name: "CallHidden", Body: parseStatementsForContext("Me.Hidden()")},
		},
	}
	if err := ctx.RegisterClassModule(classModule); err != nil {
		t.Fatal(err)
	}
	probe, err := ctx.Evaluate(parseExpressionForContext("New AccessProbe"))
	if err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("probe", probe); err != nil {
		t.Fatal(err)
	}
	if err := ctx.Execute(parseStatementsForContext("probe.Count = 5")); err != nil {
		t.Fatal(err)
	}
	count, err := ctx.Evaluate(parseExpressionForContext("probe.Count"))
	if err != nil {
		t.Fatal(err)
	}
	if number, _ := count.Int64(); number != 5 {
		t.Fatalf("public Count = %v, want 5", count)
	}
	if _, err := ctx.Evaluate(parseExpressionForContext("probe.mSecret")); !errors.Is(err, ErrMemberNotAccessible) {
		t.Fatalf("private field read error = %v, want ErrMemberNotAccessible", err)
	}
	if err := ctx.Execute(parseStatementsForContext("probe.CallHidden()")); err != nil {
		t.Fatalf("private method should be callable from the same class: %v", err)
	}
	if err := ctx.Execute(parseStatementsForContext("probe.Hidden()")); !errors.Is(err, ErrMemberNotAccessible) {
		t.Fatalf("private method call error = %v, want ErrMemberNotAccessible", err)
	}
}

func TestClassDefaultMemberGetAndLet(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	longType := &ast.TypeReference{Name: "Long"}
	classModule := &ast.Module{
		Name: "IndexedDefault",
		Kind: ast.ClassModule,
		Attributes: []*ast.Attribute{
			{Name: "Item.VB_UserMemId", Value: parseExpressionForContext("0")},
		},
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Access: ast.PrivateAccess, Variables: []*ast.VariableDeclarator{{Name: "mValue", Type: longType}}},
			&ast.ProcedureDeclaration{
				Access: ast.PublicAccess, Kind: ast.PropertyGetProcedure, Name: "Item",
				Parameters: []*ast.Parameter{{Name: "index", Type: longType, Passing: ast.ByVal}},
				ReturnType: longType,
				Body:       parseStatementsForContext("Item = index + mValue"),
			},
			&ast.ProcedureDeclaration{
				Access: ast.PublicAccess, Kind: ast.PropertyLetProcedure, Name: "Item",
				Parameters: []*ast.Parameter{
					{Name: "index", Type: longType, Passing: ast.ByVal},
					{Name: "value", Type: longType, Passing: ast.ByVal},
				},
				Body: parseStatementsForContext("mValue = value + index"),
			},
		},
	}
	if err := ctx.RegisterClassModule(classModule); err != nil {
		t.Fatal(err)
	}
	box, err := ctx.Evaluate(parseExpressionForContext("New IndexedDefault"))
	if err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("box", box); err != nil {
		t.Fatal(err)
	}
	first, err := ctx.Evaluate(parseExpressionForContext("box(2)"))
	if err != nil {
		t.Fatal(err)
	}
	if number, _ := first.Int64(); number != 2 {
		t.Fatalf("default Property Get = %v, want 2", first)
	}
	if err := ctx.Execute(parseStatementsForContext("box(4) = 9")); err != nil {
		t.Fatal(err)
	}
	second, err := ctx.Evaluate(parseExpressionForContext("box(1)"))
	if err != nil {
		t.Fatal(err)
	}
	if number, _ := second.Int64(); number != 14 {
		t.Fatalf("default Property after Let = %v, want 14", second)
	}
}

func TestClassRaiseEventDispatchesToSubscribers(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	classModule := &ast.Module{
		Name: "EventSource",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.EventDeclaration{
				Access:     ast.PublicAccess,
				Name:       "Changed",
				Parameters: []*ast.Parameter{{Name: "value", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByVal}},
			},
			&ast.ProcedureDeclaration{
				Access: ast.PublicAccess, Kind: ast.SubProcedure, Name: "Fire",
				Body: parseStatementsForContext("RaiseEvent Changed(7)"),
			},
		},
	}
	if err := ctx.RegisterClassModule(classModule); err != nil {
		t.Fatal(err)
	}
	source, err := ctx.Evaluate(parseExpressionForContext("New EventSource"))
	if err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("source", source); err != nil {
		t.Fatal(err)
	}
	called := 0
	remove, err := ctx.SubscribeEvent(source, "changed", func(arguments []runtime.Variant) error {
		called++
		if len(arguments) != 1 {
			t.Fatalf("event arguments = %d, want 1", len(arguments))
		}
		if number, _ := arguments[0].Int64(); number != 7 {
			t.Fatalf("event value = %v, want 7", arguments[0])
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := ctx.Execute(parseStatementsForContext("source.Fire()")); err != nil {
		t.Fatal(err)
	}
	if called != 1 {
		t.Fatalf("event handler calls = %d, want 1", called)
	}
	remove()
	remove()
	if err := ctx.Execute(parseStatementsForContext("source.Fire()")); err != nil {
		t.Fatal(err)
	}
	if called != 1 {
		t.Fatalf("event handler calls after unsubscribe = %d, want 1", called)
	}
}

func TestClassDefaultMemberAssignmentPreservesNamedByRefArguments(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	longType := &ast.TypeReference{Name: "Long"}
	classModule := &ast.Module{
		Name:       "NamedDefaultMember",
		Kind:       ast.ClassModule,
		Attributes: []*ast.Attribute{{Name: "Item.VB_UserMemId", Value: parseExpressionForContext("0")}},
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Access: ast.PrivateAccess, Variables: []*ast.VariableDeclarator{
				{Name: "mIndex", Type: longType},
				{Name: "mValue", Type: longType},
			}},
			&ast.ProcedureDeclaration{Access: ast.PublicAccess, Kind: ast.PropertyGetProcedure, Name: "Index", ReturnType: longType, Body: parseStatementsForContext("Index = mIndex")},
			&ast.ProcedureDeclaration{Access: ast.PublicAccess, Kind: ast.PropertyGetProcedure, Name: "Value", ReturnType: longType, Body: parseStatementsForContext("Value = mValue")},
			&ast.ProcedureDeclaration{
				Access: ast.PublicAccess, Kind: ast.PropertyLetProcedure, Name: "Item",
				Parameters: []*ast.Parameter{
					{Name: "row", Type: longType, Passing: ast.ByRef},
					{Name: "column", Type: longType, Passing: ast.ByVal, Optional: true, Default: parseExpressionForContext("2")},
					{Name: "newValue", Type: longType, Passing: ast.ByVal},
				},
				Body: parseStatementsForContext("row = row + 1\nmIndex = row + column\nmValue = newValue"),
			},
		},
	}
	if err := ctx.RegisterClassModule(classModule); err != nil {
		t.Fatal(err)
	}
	object, err := ctx.Evaluate(parseExpressionForContext("New NamedDefaultMember"))
	if err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("box", object); err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("rowIndex", runtime.Long(3)); err != nil {
		t.Fatal(err)
	}
	if err := ctx.Execute(parseStatementsForContext("box(column:=4, row:=rowIndex) = 9")); err != nil {
		t.Fatal(err)
	}
	row, err := ctx.Resolve("rowIndex")
	if err != nil {
		t.Fatal(err)
	}
	row, err = runtime.Convert(row, runtime.LongKind)
	if err != nil {
		t.Fatal(err)
	}
	if n, _ := row.Int64(); n != 4 {
		t.Fatalf("default member ByRef row = %v, want 4", row)
	}
	index, err := ctx.Evaluate(parseExpressionForContext("box.Index"))
	if err != nil {
		t.Fatal(err)
	}
	if n, _ := index.Int64(); n != 8 {
		t.Fatalf("default member index = %v, want 8", index)
	}
	value, err := ctx.Evaluate(parseExpressionForContext("box.Value"))
	if err != nil {
		t.Fatal(err)
	}
	if n, _ := value.Int64(); n != 9 {
		t.Fatalf("default member value = %v, want 9", value)
	}
}

func TestObjectValuedPropertyGetDelegatesIndexedCallToReturnedDefaultMember(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	longType := &ast.TypeReference{Name: "Long"}
	childModule := &ast.Module{
		Name:       "ChildItem",
		Kind:       ast.ClassModule,
		Attributes: []*ast.Attribute{{Name: "Item.VB_UserMemId", Value: parseExpressionForContext("0")}},
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Access: ast.PublicAccess, Kind: ast.PropertyGetProcedure, Name: "Item",
				Parameters: []*ast.Parameter{{Name: "index", Type: longType, Passing: ast.ByVal}},
				ReturnType: longType,
				Body:       parseStatementsForContext("Item = index * 10"),
			},
		},
	}
	parentModule := &ast.Module{
		Name: "ChildContainer",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Access: ast.PublicAccess, Kind: ast.PropertyGetProcedure, Name: "Child",
				ReturnType: &ast.TypeReference{Name: "ChildItem", IsObject: true},
				Body:       parseStatementsForContext("Set Child = New ChildItem"),
			},
		},
	}
	if err := ctx.RegisterClassModule(childModule); err != nil {
		t.Fatal(err)
	}
	if err := ctx.RegisterClassModule(parentModule); err != nil {
		t.Fatal(err)
	}
	parent, err := ctx.Evaluate(parseExpressionForContext("New ChildContainer"))
	if err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("parent", parent); err != nil {
		t.Fatal(err)
	}
	got, err := ctx.Evaluate(parseExpressionForContext("parent.Child(7)"))
	if err != nil {
		t.Fatal(err)
	}
	if number, _ := got.Int64(); number != 70 {
		t.Fatalf("delegated default member result = %v, want 70", got)
	}
}

func TestObjectValuedPropertyGetDelegatesIndexedLetAssignment(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	longType := &ast.TypeReference{Name: "Long"}
	childType := &ast.TypeReference{Name: "ChildItem", IsObject: true}
	childModule := &ast.Module{
		Name:       "ChildItem",
		Kind:       ast.ClassModule,
		Attributes: []*ast.Attribute{{Name: "Item.VB_UserMemId", Value: parseExpressionForContext("0")}},
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Access: ast.PrivateAccess, Variables: []*ast.VariableDeclarator{{Name: "mValue", Type: longType}}},
			&ast.ProcedureDeclaration{
				Access: ast.PublicAccess, Kind: ast.PropertyGetProcedure, Name: "Item",
				Parameters: []*ast.Parameter{{Name: "index", Type: longType, Passing: ast.ByVal}},
				ReturnType: longType, Body: parseStatementsForContext("Item = mValue + index"),
			},
			&ast.ProcedureDeclaration{
				Access: ast.PublicAccess, Kind: ast.PropertyLetProcedure, Name: "Item",
				Parameters: []*ast.Parameter{
					{Name: "index", Type: longType, Passing: ast.ByVal},
					{Name: "newValue", Type: longType, Passing: ast.ByVal},
				},
				Body: parseStatementsForContext("mValue = newValue - index"),
			},
		},
	}
	parentModule := &ast.Module{
		Name: "ChildContainerWithStableChild",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Access: ast.PrivateAccess, Variables: []*ast.VariableDeclarator{{Name: "mChild", Type: childType}}},
			&ast.ProcedureDeclaration{
				Access: ast.PublicAccess, Kind: ast.SubProcedure, Name: "Class_Initialize",
				Body: parseStatementsForContext("Set mChild = New ChildItem"),
			},
			&ast.ProcedureDeclaration{
				Access: ast.PublicAccess, Kind: ast.PropertyGetProcedure, Name: "Child",
				ReturnType: childType, Body: parseStatementsForContext("Set Child = mChild"),
			},
		},
	}
	if err := ctx.RegisterClassModule(childModule); err != nil {
		t.Fatal(err)
	}
	if err := ctx.RegisterClassModule(parentModule); err != nil {
		t.Fatal(err)
	}
	parent, err := ctx.Evaluate(parseExpressionForContext("New ChildContainerWithStableChild"))
	if err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("parent", parent); err != nil {
		t.Fatal(err)
	}
	if err := ctx.Execute(parseStatementsForContext("parent.Child(2) = 99")); err != nil {
		t.Fatalf("indexed Let through object-valued Property Get: %v", err)
	}
	got, err := ctx.Evaluate(parseExpressionForContext("parent.Child(2)"))
	if err != nil {
		t.Fatal(err)
	}
	if number, _ := got.Int64(); number != 99 {
		t.Fatalf("delegated indexed property value = %v, want 99", got)
	}
}

func TestObjectValuedPropertyGetDelegatesIndexedSetAssignment(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	longType := &ast.TypeReference{Name: "Long"}
	objectType := &ast.TypeReference{Name: "Object", IsObject: true}
	childType := &ast.TypeReference{Name: "ChildObjectItem", IsObject: true}
	childModule := &ast.Module{
		Name:       "ChildObjectItem",
		Kind:       ast.ClassModule,
		Attributes: []*ast.Attribute{{Name: "Item.VB_UserMemId", Value: parseExpressionForContext("0")}},
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Access: ast.PrivateAccess, Variables: []*ast.VariableDeclarator{{Name: "mObject", Type: objectType}}},
			&ast.ProcedureDeclaration{
				Access: ast.PublicAccess, Kind: ast.PropertyGetProcedure, Name: "Item",
				Parameters: []*ast.Parameter{{Name: "index", Type: longType, Passing: ast.ByVal}},
				ReturnType: objectType, Body: parseStatementsForContext("Set Item = mObject"),
			},
			&ast.ProcedureDeclaration{
				Access: ast.PublicAccess, Kind: ast.PropertySetProcedure, Name: "Item",
				Parameters: []*ast.Parameter{
					{Name: "index", Type: longType, Passing: ast.ByVal},
					{Name: "newValue", Type: objectType, Passing: ast.ByVal},
				},
				Body: parseStatementsForContext("Set mObject = newValue"),
			},
		},
	}
	parentModule := &ast.Module{
		Name: "ObjectChildContainer",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Access: ast.PrivateAccess, Variables: []*ast.VariableDeclarator{{Name: "mChild", Type: childType}}},
			&ast.ProcedureDeclaration{Access: ast.PublicAccess, Kind: ast.SubProcedure, Name: "Class_Initialize", Body: parseStatementsForContext("Set mChild = New ChildObjectItem")},
			&ast.ProcedureDeclaration{Access: ast.PublicAccess, Kind: ast.PropertyGetProcedure, Name: "Child", ReturnType: childType, Body: parseStatementsForContext("Set Child = mChild")},
		},
	}
	if err := ctx.RegisterClassModule(childModule); err != nil {
		t.Fatal(err)
	}
	if err := ctx.RegisterClassModule(parentModule); err != nil {
		t.Fatal(err)
	}
	parent, err := ctx.Evaluate(parseExpressionForContext("New ObjectChildContainer"))
	if err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("parent", parent); err != nil {
		t.Fatal(err)
	}
	childObject := runtime.ObjectValue(&testHostObject{})
	if err := ctx.DeclareVariable("childObject", childObject); err != nil {
		t.Fatal(err)
	}
	if err := ctx.Execute(parseStatementsForContext("Set parent.Child(3) = childObject")); err != nil {
		t.Fatalf("indexed Set through object-valued Property Get: %v", err)
	}
	got, err := ctx.Evaluate(parseExpressionForContext("parent.Child(3)"))
	if err != nil {
		t.Fatal(err)
	}
	gotObject, err := got.Object()
	if err != nil {
		t.Fatal(err)
	}
	wantObject, _ := childObject.Object()
	if gotObject != wantObject {
		t.Fatalf("delegated indexed Property Set object = %T, want same object %T", gotObject, wantObject)
	}
}
