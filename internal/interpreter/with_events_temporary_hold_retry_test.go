package interpreter

import (
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

func TestWithEventsTemporarySourceHoldReleaseFailureRemainsRetryable(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.DeclareVariable("receivedCount", runtime.Long(0)); err != nil {
		t.Fatal(err)
	}
	longType := &ast.TypeReference{Name: "Long"}
	source := &ast.Module{
		Name: "RetryableTerminationSource", Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.EventDeclaration{Access: ast.PublicAccess, Name: "Changed",
				Parameters: []*ast.Parameter{{Name: "value", Type: longType, Passing: ast.ByVal}}},
			&ast.ProcedureDeclaration{Access: ast.PublicAccess, Kind: ast.SubProcedure, Name: "Fire",
				Parameters: []*ast.Parameter{{Name: "value", Type: longType, Passing: ast.ByVal}},
				Body: parseStatementsForContext("RaiseEvent Changed(value)")},
			&ast.ProcedureDeclaration{Kind: ast.SubProcedure, Name: "Class_Terminate",
				Body: parseStatementsForContext("RaiseEvent Changed(999)\nmissingTerminationVariable = 1")},
		},
	}
	sink := &ast.Module{
		Name: "RetryableTerminationSink", Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
	}
	sink.Declarations = []ast.Declaration{
		&ast.VariableDeclaration{Access: ast.PrivateAccess, IsWithEvents: true,
			Variables: []*ast.VariableDeclarator{{Name: "source", Type: &ast.TypeReference{Name: "RetryableTerminationSource", IsObject: true}}}},
		&ast.ProcedureDeclaration{Access: ast.PrivateAccess, Kind: ast.SubProcedure, Name: "source_Changed",
			Parameters: []*ast.Parameter{{Name: "value", Type: longType, Passing: ast.ByVal}},
			Body: parseStatementsForContext("receivedCount = receivedCount + 1")},
		&ast.ProcedureDeclaration{Access: ast.PublicAccess, Kind: ast.SubProcedure, Name: "Attach",
			Parameters: []*ast.Parameter{{Name: "item", Type: &ast.TypeReference{Name: "RetryableTerminationSource", IsObject: true}, Passing: ast.ByVal}},
			Body: parseStatementsForContext("Set source = item")},
		&ast.ProcedureDeclaration{Access: ast.PublicAccess, Kind: ast.SubProcedure, Name: "Detach",
			Body: parseStatementsForContext("Set source = Nothing")},
	}
	if err := ctx.RegisterClassModules([]*ast.Module{source, sink}); err != nil {
		t.Fatal(err)
	}
	if err := ctx.Execute(parseStatementsForContext(`
Dim sourceObject As RetryableTerminationSource
Dim sinkObject As RetryableTerminationSink
Set sourceObject = New RetryableTerminationSource
Set sinkObject = New RetryableTerminationSink
sinkObject.Attach sourceObject
sourceObject.Fire 1
Set sourceObject = Nothing
`)); err != nil {
		t.Fatalf("prepare binding: %v", err)
	}

	if err := ctx.Execute(parseStatementsForContext("sinkObject.Detach()")); err == nil {
		t.Fatal("expected old source Class_Terminate failure during temporary hold release")
	}
	readCount := func() int64 {
		t.Helper()
		value, err := ctx.Evaluate(parseExpressionForContext("receivedCount"))
		if err != nil {
			t.Fatal(err)
		}
		count, err := value.Int64()
		if err != nil {
			t.Fatal(err)
		}
		return count
	}
	if got := readCount(); got != 1 {
		t.Fatalf("termination event reached detached sink: receivedCount=%d, want 1", got)
	}
	// The failed temporary lease release must remain queued on the WithEvents
	// variable and be retried by Environment.Close. Class_Terminate is one-shot.
	if err := ctx.Close(); err != nil {
		t.Fatalf("context close should retry the already-committed release without rerunning Class_Terminate: %v", err)
	}
}
