package interpreter

import (
    "testing"
    "github.com/jilieryuyi/go-vba/internal/ast"
    "github.com/jilieryuyi/go-vba/internal/runtime"
    "github.com/jilieryuyi/go-vba/internal/semantic"
)

func TestWithEventsCallbackCanReleaseAnotherObjectAndRunClassTerminate(t *testing.T) {
    ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
    for _, name := range []string{"receivedCount", "terminationCount"} {
        if err := ctx.DeclareVariable(name, runtime.Long(0)); err != nil { t.Fatalf("declare %s: %v", name, err) }
    }
    longType := &ast.TypeReference{Name: "Long"}
    source := &ast.Module{Name: "NestedEventSource", Kind: ast.ClassModule, Declarations: []ast.Declaration{
        &ast.EventDeclaration{Access: ast.PublicAccess, Name: "Changed", Parameters: []*ast.Parameter{{Name: "value", Type: longType, Passing: ast.ByVal}}},
        &ast.ProcedureDeclaration{Access: ast.PublicAccess, Kind: ast.SubProcedure, Name: "Fire", Parameters: []*ast.Parameter{{Name: "value", Type: longType, Passing: ast.ByVal}}, Body: parseStatementsForContext("RaiseEvent Changed(value)")},
    }}
    // ctx.Close detaches the root Environment, so the post-close assertion has
    // to observe Class_Terminate through a Go-side counter.
    terminations := 0
    if err := ctx.RegisterBuiltinFunction("TickTermination", func([]runtime.Variant) (runtime.Variant, error) {
        terminations++
        return runtime.Long(0), nil
    }); err != nil { t.Fatalf("register termination probe: %v", err) }
    target := &ast.Module{Name: "NestedTerminationTarget", Kind: ast.ClassModule, Declarations: []ast.Declaration{
        &ast.ProcedureDeclaration{Kind: ast.SubProcedure, Name: "Class_Terminate", Body: parseStatementsForContext("terminationCount = terminationCount + 1\nterminationCount = terminationCount + TickTermination()")},
    }}
    sink := &ast.Module{Name: "NestedEventSink", Kind: ast.ClassModule, Declarations: []ast.Declaration{
        &ast.VariableDeclaration{Access: ast.PrivateAccess, IsWithEvents: true, Variables: []*ast.VariableDeclarator{{Name: "source", Type: &ast.TypeReference{Name: "NestedEventSource", IsObject: true}}}},
        &ast.ProcedureDeclaration{Access: ast.PrivateAccess, Kind: ast.SubProcedure, Name: "source_Changed", Parameters: []*ast.Parameter{{Name: "value", Type: longType, Passing: ast.ByVal}}, Body: parseStatementsForContext("receivedCount = receivedCount + 1\nSet targetObject = Nothing")},
        &ast.ProcedureDeclaration{Access: ast.PublicAccess, Kind: ast.SubProcedure, Name: "Attach", Parameters: []*ast.Parameter{{Name: "item", Type: &ast.TypeReference{Name: "NestedEventSource", IsObject: true}, Passing: ast.ByVal}}, Body: parseStatementsForContext("Set source = item")},
    }}
    if err := ctx.RegisterClassModules([]*ast.Module{source, target, sink}); err != nil { t.Fatalf("register classes: %v", err) }
    setup := "Dim sourceObject As NestedEventSource\nDim targetObject As NestedTerminationTarget\nDim sinkObject As NestedEventSink\nSet sourceObject = New NestedEventSource\nSet targetObject = New NestedTerminationTarget\nSet sinkObject = New NestedEventSink\nsinkObject.Attach sourceObject"
    if err := ctx.Execute(parseStatementsForContext(setup)); err != nil { t.Fatalf("prepare event and target objects: %v", err) }
    if err := ctx.Execute(parseStatementsForContext("sourceObject.Fire 42")); err != nil { t.Fatalf("fire event: %v", err) }
    readLong := func(name string) int64 { t.Helper(); value, err := ctx.Evaluate(parseExpressionForContext(name)); if err != nil { t.Fatalf("read %s: %v", name, err) }; got, err := value.Int64(); if err != nil { t.Fatalf("convert %s: %v", name, err) }; return got }
    if got := readLong("receivedCount"); got != 1 { t.Fatalf("event callback count = %d, want 1", got) }
    if got := readLong("terminationCount"); got != 1 { t.Fatalf("nested Class_Terminate count = %d, want 1", got) }
    if err := ctx.Execute(parseStatementsForContext("sourceObject.Fire 43")); err != nil { t.Fatalf("fire event after target disposal: %v", err) }
    if got := readLong("receivedCount"); got != 2 { t.Fatalf("event callback count after second dispatch = %d, want 2", got) }
    if got := readLong("terminationCount"); got != 1 { t.Fatalf("target Class_Terminate replayed: %d", got) }
    if err := ctx.Close(); err != nil { t.Fatalf("close context: %v", err) }
    if terminations != 1 { t.Fatalf("context close replayed target termination: %d calls", terminations) }
}
