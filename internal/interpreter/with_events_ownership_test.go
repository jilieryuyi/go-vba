package interpreter

import (
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

// A WithEvents field is a real object reference, not merely a callback
// registration. It must keep its source alive after the caller drops its
// ordinary alias, and release that reference when the field is detached.
func TestWithEventsBindingOwnsSourceUntilDetachment(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.DeclareVariable("terminationCount", runtime.Long(0)); err != nil {
		t.Fatalf("declare termination counter: %v", err)
	}
	// Close() detaches the root Environment, so post-close reads have to go
	// through a Go-side counter instead of a VBA binding.
	terminations := 0
	if err := ctx.RegisterBuiltinFunction("TickTermination", func([]runtime.Variant) (runtime.Variant, error) {
		terminations++
		return runtime.Long(0), nil
	}); err != nil {
		t.Fatalf("register termination probe: %v", err)
	}
	longType := &ast.TypeReference{Name: "Long"}
	sourceClass := &ast.Module{
		Name: "OwnedEventSource",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.EventDeclaration{
				Access: ast.PublicAccess,
				Name: "Changed",
				Parameters: []*ast.Parameter{{Name: "value", Type: longType, Passing: ast.ByVal}},
			},
			&ast.ProcedureDeclaration{
				Access: ast.PublicAccess, Kind: ast.SubProcedure, Name: "Fire",
				Parameters: []*ast.Parameter{{Name: "value", Type: longType, Passing: ast.ByVal}},
				Body: parseStatementsForContext("RaiseEvent Changed(value)"),
			},
			&ast.ProcedureDeclaration{
				Kind: ast.SubProcedure, Name: "Class_Terminate",
				Body: parseStatementsForContext("terminationCount = terminationCount + 1\nterminationCount = terminationCount + TickTermination()"),
			},
		},
	}
	sinkClass := &ast.Module{
		Name: "OwningEventSink",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{
				Access: ast.PrivateAccess, IsWithEvents: true,
				Variables: []*ast.VariableDeclarator{{Name: "source", Type: &ast.TypeReference{Name: "OwnedEventSource", IsObject: true}}},
			},
			&ast.VariableDeclaration{
				Access: ast.PrivateAccess,
				Variables: []*ast.VariableDeclarator{{Name: "mLast", Type: longType}},
			},
			&ast.ProcedureDeclaration{
				Access: ast.PrivateAccess, Kind: ast.SubProcedure, Name: "source_Changed",
				Parameters: []*ast.Parameter{{Name: "value", Type: longType, Passing: ast.ByVal}},
				Body: parseStatementsForContext("mLast = value"),
			},
			&ast.ProcedureDeclaration{
				Access: ast.PublicAccess, Kind: ast.SubProcedure, Name: "Attach",
				Parameters: []*ast.Parameter{{Name: "item", Type: &ast.TypeReference{Name: "OwnedEventSource", IsObject: true}, Passing: ast.ByVal}},
				Body: parseStatementsForContext("Set source = item"),
			},
			&ast.ProcedureDeclaration{
				Access: ast.PublicAccess, Kind: ast.SubProcedure, Name: "Detach",
				Body: parseStatementsForContext("Set source = Nothing"),
			},
			&ast.ProcedureDeclaration{
				Access: ast.PublicAccess, Kind: ast.SubProcedure, Name: "FireCurrent",
				Parameters: []*ast.Parameter{{Name: "value", Type: longType, Passing: ast.ByVal}},
				Body: parseStatementsForContext("source.Fire value"),
			},
			&ast.ProcedureDeclaration{
				Access: ast.PublicAccess, Kind: ast.PropertyGetProcedure, Name: "LastValue",
				ReturnType: longType, Body: parseStatementsForContext("LastValue = mLast"),
			},
		},
	}
	if err := ctx.RegisterClassModules([]*ast.Module{sourceClass, sinkClass}); err != nil {
		t.Fatalf("register classes: %v", err)
	}
	if err := ctx.Execute(parseStatementsForContext(`
Dim source As OwnedEventSource
Dim sink As OwningEventSink
Dim secondSink As OwningEventSink
Set source = New OwnedEventSource
Set sink = New OwningEventSink
Set secondSink = New OwningEventSink
sink.Attach source
secondSink.Attach source
`)); err != nil {
		t.Fatalf("create and bind source: %v", err)
	}

	if err := ctx.Execute(parseStatementsForContext("Set source = Nothing")); err != nil {
		t.Fatalf("drop caller's source alias: %v", err)
	}
	assertTerminationCount := func(want int64) {
		t.Helper()
		value, err := ctx.Evaluate(parseExpressionForContext("terminationCount"))
		if err != nil { t.Fatalf("read terminationCount: %v", err) }
		got, err := value.Int64()
		if err != nil || got != want {
			t.Fatalf("terminationCount = %v, %v; want %d", got, err, want)
		}
	}
	assertTerminationCount(0)

	if err := ctx.Execute(parseStatementsForContext("secondSink.FireCurrent 64")); err != nil {
		t.Fatalf("invoke source through second WithEvents binding: %v", err)
	}
	last, err := ctx.Evaluate(parseExpressionForContext("secondSink.LastValue"))
	if err != nil { t.Fatal(err) }
	if got, err := last.Int64(); err != nil || got != 64 {
		t.Fatalf("second event handler value = %v, %v; want 64", got, err)
	}
	assertTerminationCount(0)

	// Releasing one subscriber must not invalidate the source while another
	// WithEvents field still owns a reference to it.
	if err := ctx.Execute(parseStatementsForContext("sink.Detach")); err != nil {
		t.Fatalf("detach first WithEvents source: %v", err)
	}
	assertTerminationCount(0)
	if err := ctx.Execute(parseStatementsForContext("secondSink.FireCurrent 65")); err != nil {
		t.Fatalf("remaining WithEvents binding lost its source: %v", err)
	}
	last, err = ctx.Evaluate(parseExpressionForContext("secondSink.LastValue"))
	if err != nil { t.Fatal(err) }
	if got, err := last.Int64(); err != nil || got != 65 {
		t.Fatalf("remaining event handler value = %v, %v; want 65", got, err)
	}

	if err := ctx.Execute(parseStatementsForContext("secondSink.Detach")); err != nil {
		t.Fatalf("detach final WithEvents source: %v", err)
	}
	assertTerminationCount(1)
	if err := ctx.Close(); err != nil {
		t.Fatalf("close evaluation context: %v", err)
	}
	// The context detaches its root Environment on Close, so verify the
	// post-close state through the Go-side probe registered above.
	if terminations != 1 {
		t.Fatalf("Class_Terminate calls after close = %d; want 1", terminations)
	}
}
