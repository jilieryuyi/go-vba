package interpreter

import (
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

func TestWithEventsAutomaticallyBindsAndUnbindsClassEvents(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	longType := &ast.TypeReference{Name: "Long"}
	sourceClass := &ast.Module{
		Name: "ObservedSource",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.EventDeclaration{
				Access:     ast.PublicAccess,
				Name:       "Changed",
				Parameters: []*ast.Parameter{{Name: "value", Type: longType, Passing: ast.ByVal}},
			},
			&ast.ProcedureDeclaration{
				Access:     ast.PublicAccess,
				Kind:       ast.SubProcedure,
				Name:       "Fire",
				Parameters: []*ast.Parameter{{Name: "value", Type: longType, Passing: ast.ByVal}},
				Body:       parseStatementsForContext("RaiseEvent Changed(value)"),
			},
		},
	}
	sinkClass := &ast.Module{
		Name: "EventSink",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{
				Access:       ast.PrivateAccess,
				IsWithEvents: true,
				Variables:    []*ast.VariableDeclarator{{Name: "source", Type: &ast.TypeReference{Name: "ObservedSource", IsObject: true}}},
			},
			&ast.VariableDeclaration{
				Access:    ast.PrivateAccess,
				Variables: []*ast.VariableDeclarator{{Name: "mLast", Type: longType}},
			},
			&ast.ProcedureDeclaration{
				Access:     ast.PrivateAccess,
				Kind:       ast.SubProcedure,
				Name:       "source_Changed",
				Parameters: []*ast.Parameter{{Name: "value", Type: longType, Passing: ast.ByVal}},
				Body:       parseStatementsForContext("mLast = value"),
			},
			&ast.ProcedureDeclaration{
				Access:     ast.PublicAccess,
				Kind:       ast.SubProcedure,
				Name:       "Attach",
				Parameters: []*ast.Parameter{{Name: "item", Type: &ast.TypeReference{Name: "ObservedSource", IsObject: true}, Passing: ast.ByVal}},
				Body:       parseStatementsForContext("Set source = item"),
			},
			&ast.ProcedureDeclaration{
				Access: ast.PublicAccess,
				Kind:   ast.SubProcedure,
				Name:   "Detach",
				Body:   parseStatementsForContext("Set source = Nothing"),
			},
			&ast.ProcedureDeclaration{
				Access:     ast.PublicAccess,
				Kind:       ast.PropertyGetProcedure,
				Name:       "LastValue",
				ReturnType: longType,
				Body:       parseStatementsForContext("LastValue = mLast"),
			},
			&ast.ProcedureDeclaration{
				Kind: ast.SubProcedure,
				Name: "Class_Terminate",
				Body: parseStatementsForContext("missingVariable = 1"),
			},
		},
	}
	if err := ctx.RegisterClassModule(sourceClass); err != nil {
		t.Fatal(err)
	}
	if err := ctx.RegisterClassModule(sinkClass); err != nil {
		t.Fatal(err)
	}
	source, err := ctx.Evaluate(parseExpressionForContext("New ObservedSource"))
	if err != nil {
		t.Fatal(err)
	}
	sink, err := ctx.Evaluate(parseExpressionForContext("New EventSink"))
	if err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("source", source); err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("sink", sink); err != nil {
		t.Fatal(err)
	}
	if err := ctx.Execute(parseStatementsForContext("sink.Attach(source)")); err != nil {
		t.Fatal(err)
	}
	if err := ctx.Execute(parseStatementsForContext("source.Fire(17)")); err != nil {
		t.Fatal(err)
	}
	last, err := ctx.Evaluate(parseExpressionForContext("sink.LastValue"))
	if err != nil {
		t.Fatal(err)
	}
	if number, _ := last.Int64(); number != 17 {
		t.Fatalf("event handler value = %v, want 17", last)
	}
	sourceObject, err := source.Object()
	if err != nil {
		t.Fatal(err)
	}
	sourceInstance := sourceObject.(*classInstance)
	if len(sourceInstance.listeners["changed"]) != 1 {
		t.Fatalf("source listeners before detach = %d, want 1", len(sourceInstance.listeners["changed"]))
	}
	if err := ctx.Execute(parseStatementsForContext("sink.Detach()")); err != nil {
		t.Fatal(err)
	}
	if len(sourceInstance.listeners["changed"]) != 0 {
		t.Fatalf("source listeners after Set Nothing = %d, want 0", len(sourceInstance.listeners["changed"]))
	}
	if err := ctx.Execute(parseStatementsForContext("source.Fire(99)")); err != nil {
		t.Fatal(err)
	}
	last, err = ctx.Evaluate(parseExpressionForContext("sink.LastValue"))
	if err != nil {
		t.Fatal(err)
	}
	if number, _ := last.Int64(); number != 17 {
		t.Fatalf("detached event handler value = %v, want 17", last)
	}
	if err := ctx.Execute(parseStatementsForContext("sink.Attach(source)")); err != nil {
		t.Fatal(err)
	}
	if len(sourceInstance.listeners["changed"]) != 1 {
		t.Fatalf("source listeners before sink release = %d, want 1", len(sourceInstance.listeners["changed"]))
	}
	if err := ctx.ReleaseObject(sink); err == nil {
		t.Fatal("expected Class_Terminate failure")
	}
	if err := ctx.ReleaseObject(sink); err != nil {
		t.Fatalf("release after failed Class_Terminate should be idempotent: %v", err)
	}
	if len(sourceInstance.listeners["changed"]) != 0 {
		t.Fatalf("source listeners after sink release = %d, want 0", len(sourceInstance.listeners["changed"]))
	}
}


func TestClassInitializeFailureDetachesWithEventsSubscriptions(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	longType := &ast.TypeReference{Name: "Long"}
	sourceClass := &ast.Module{
		Name: "InitializationEventSource",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.EventDeclaration{
				Access: ast.PublicAccess, Name: "Changed",
				Parameters: []*ast.Parameter{{Name: "value", Type: longType, Passing: ast.ByVal}},
			},
			&ast.ProcedureDeclaration{
				Access: ast.PublicAccess, Kind: ast.SubProcedure, Name: "Fire",
				Parameters: []*ast.Parameter{{Name: "value", Type: longType, Passing: ast.ByVal}},
				Body: parseStatementsForContext("RaiseEvent Changed(value)"),
			},
		},
	}
	sinkClass := &ast.Module{
		Name: "InitializationEventSink",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{
				Access: ast.PrivateAccess, IsWithEvents: true,
				Variables: []*ast.VariableDeclarator{{Name: "source", Type: &ast.TypeReference{Name: "InitializationEventSource", IsObject: true}}},
			},
			&ast.ProcedureDeclaration{
				Access: ast.PrivateAccess, Kind: ast.SubProcedure, Name: "source_Changed",
				Parameters: []*ast.Parameter{{Name: "value", Type: longType, Passing: ast.ByVal}},
				Body: parseStatementsForContext("value = value"),
			},
			&ast.ProcedureDeclaration{
				Kind: ast.SubProcedure, Name: "Class_Initialize",
				Body: parseStatementsForContext("Set source = globalSource\nmissingVariable = 1"),
			},
		},
	}
	if err := ctx.RegisterClassModule(sourceClass); err != nil {
		t.Fatal(err)
	}
	if err := ctx.RegisterClassModule(sinkClass); err != nil {
		t.Fatal(err)
	}
	source, err := ctx.Evaluate(parseExpressionForContext("New InitializationEventSource"))
	if err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("globalSource", source); err != nil {
		t.Fatal(err)
	}
	object, err := source.Object()
	if err != nil {
		t.Fatal(err)
	}
	sourceInstance := object.(*classInstance)
	if _, err := ctx.Evaluate(parseExpressionForContext("New InitializationEventSink")); err == nil {
		t.Fatal("expected Class_Initialize to fail after subscribing")
	}
	if got := len(sourceInstance.listeners["changed"]); got != 0 {
		t.Fatalf("source listeners after failed initialization = %d, want 0", got)
	}
	if err := ctx.Execute(parseStatementsForContext("globalSource.Fire(23)")); err != nil {
		t.Fatalf("source event after failed initialization: %v", err)
	}
}
