package interpreter

import (
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

func TestWithEventsDetachmentInvalidatesOldSourceBeforeClassTerminateRaisesEvent(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.DeclareVariable("terminationCount", runtime.Long(0)); err != nil { t.Fatal(err) }
	if err := ctx.DeclareVariable("receivedCount", runtime.Long(0)); err != nil { t.Fatal(err) }

	longType := &ast.TypeReference{Name: "Long"}
	source := &ast.Module{
		Name: "TerminatingEventSource", Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.EventDeclaration{Access: ast.PublicAccess, Name: "Changed",
				Parameters: []*ast.Parameter{{Name: "value", Type: longType, Passing: ast.ByVal}}},
			&ast.ProcedureDeclaration{Access: ast.PublicAccess, Kind: ast.SubProcedure, Name: "Fire",
				Parameters: []*ast.Parameter{{Name: "value", Type: longType, Passing: ast.ByVal}},
				Body: parseStatementsForContext("RaiseEvent Changed(value)")},
			&ast.ProcedureDeclaration{Kind: ast.SubProcedure, Name: "Class_Terminate",
				Body: parseStatementsForContext("terminationCount = terminationCount + 1\nRaiseEvent Changed(999)")},
		},
	}
	sink := &ast.Module{
		Name: "TerminatingEventSink", Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Access: ast.PrivateAccess, IsWithEvents: true,
				Variables: []*ast.VariableDeclarator{{Name: "source", Type: &ast.TypeReference{Name: "TerminatingEventSource", IsObject: true}}}},
			&ast.ProcedureDeclaration{Access: ast.PrivateAccess, Kind: ast.SubProcedure, Name: "source_Changed",
				Parameters: []*ast.Parameter{{Name: "value", Type: longType, Passing: ast.ByVal}},
				Body: parseStatementsForContext("receivedCount = receivedCount + 1")},
			&ast.ProcedureDeclaration{Access: ast.PublicAccess, Kind: ast.SubProcedure, Name: "Attach",
				Parameters: []*ast.Parameter{{Name: "item", Type: &ast.TypeReference{Name: "TerminatingEventSource", IsObject: true}, Passing: ast.ByVal}},
				Body: parseStatementsForContext("Set source = item")},
			&ast.ProcedureDeclaration{Access: ast.PublicAccess, Kind: ast.SubProcedure, Name: "Detach",
				Body: parseStatementsForContext("Set source = Nothing")},
		},
	}
	if err := ctx.RegisterClassModules([]*ast.Module{source, sink}); err != nil { t.Fatal(err) }
	if err := ctx.Execute(parseStatementsForContext(`
Dim sourceObject As TerminatingEventSource
Dim sinkObject As TerminatingEventSink
Set sourceObject = New TerminatingEventSource
Set sinkObject = New TerminatingEventSink
sinkObject.Attach sourceObject
sourceObject.Fire 1
Set sourceObject = Nothing
`)); err != nil { t.Fatalf("prepare WithEvents binding: %v", err) }

	readLong := func(name string) int64 {
		t.Helper()
		value, err := ctx.Evaluate(parseExpressionForContext(name))
		if err != nil { t.Fatalf("read %s: %v", name, err) }
		number, err := value.Int64()
		if err != nil { t.Fatalf("convert %s: %v", name, err) }
		return number
	}
	if got := readLong("receivedCount"); got != 1 { t.Fatalf("receivedCount before detach = %d, want 1", got) }
	if err := ctx.Execute(parseStatementsForContext("sinkObject.Detach")); err != nil {
		t.Fatalf("detach final WithEvents owner: %v", err)
	}
	if got := readLong("terminationCount"); got != 1 { t.Fatalf("terminationCount = %d, want 1", got) }
	if got := readLong("receivedCount"); got != 1 {
		t.Fatalf("old WithEvents handler received Class_Terminate event after detachment: count=%d, want 1", got)
	}
	if err := ctx.Close(); err != nil { t.Fatalf("close context: %v", err) }
}
