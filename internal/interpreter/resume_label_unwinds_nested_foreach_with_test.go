package interpreter

import (
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

// Resume <label> abandons the faulting statement's suspended loop/With
// continuations and transfers control to the requested label. It must not
// replay the enumerator or leave the saved With receiver on the procedure.
func TestResumeLabelUnwindsNestedForEachAndWithState(t *testing.T) {
	collection := &testForEachCollection{values: []runtime.Variant{
		runtime.Long(1), runtime.Long(2),
	}}
	target := &withTestObject{values: map[string]runtime.Variant{
		"value": runtime.Long(0),
	}}
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "ResumeLabelUnwindsNestedForEachWith",
		Declarations: []ast.Declaration{
			procedure("ResumeLabelUnwindsNestedForEachWith", ast.SubProcedure, nil, nil,
				"On Error GoTo Failed\n"+
					"For Each item In items\n"+
					"  With target\n"+
					"    Err.Raise 764, \"resume.label\", \"leave nested scopes\"\n"+
					"  End With\n"+
					"Next item\n"+
					"afterLoop = afterLoop + 1\n"+
					"Exit Sub\n"+
					"Failed:\n"+
					"handlerCount = handlerCount + 1\n"+
					"capturedNumber = Err.Number\n"+
					"capturedDescription = Err.Description\n"+
					"capturedSource = Err.Source\n"+
					"Resume Finished\n"+
					"Finished:\n"+
					"afterResume = afterResume + 1"),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}
	for name, value := range map[string]runtime.Variant{
		"items":               runtime.ObjectValue(collection),
		"target":              runtime.ObjectValue(target),
		"item":                runtime.Long(0),
		"handlerCount":        runtime.Long(0),
		"afterLoop":           runtime.Long(0),
		"afterResume":         runtime.Long(0),
		"capturedNumber":      runtime.Long(0),
		"capturedDescription": runtime.Empty(),
		"capturedSource":      runtime.Empty(),
	} {
		if err := ctx.DeclareVariable(name, value); err != nil {
			t.Fatalf("declare %s: %v", name, err)
		}
	}

	if err := ctx.Execute(parseStatementsForContext("ResumeLabelUnwindsNestedForEachWith")); err != nil {
		t.Fatalf("Resume to label after nested For Each/With failure: %v", err)
	}
	for name, want := range map[string]int64{
		"item":         1,
		"handlerCount": 1,
		"afterLoop":    0,
		"afterResume":  1,
		"capturedNumber": 764,
	} {
		value, err := ctx.Resolve(name)
		if err != nil {
			t.Fatalf("resolve %s: %v", name, err)
		}
		if got, valueErr := value.Int64(); valueErr != nil || got != want {
			t.Errorf("%s = %v, %v; want %d", name, value, valueErr, want)
		}
	}
	for name, want := range map[string]string{
		"capturedDescription": "leave nested scopes",
		"capturedSource":      "resume.label",
	} {
		value, err := ctx.Resolve(name)
		if err != nil {
			t.Fatalf("resolve %s: %v", name, err)
		}
		got, textErr := value.Text()
		if textErr != nil || got != want {
			t.Errorf("%s = %q, %v, want %q", name, got, textErr, want)
		}
	}
	if collection.calls != 1 {
		t.Errorf("VBAForEach calls = %d, want 1; Resume label must not restart the enumerator", collection.calls)
	}
	if len(ctx.withStack) != 0 || len(ctx.withCellStack) != 0 {
		t.Fatalf("With receiver state leaked: values=%d cells=%d", len(ctx.withStack), len(ctx.withCellStack))
	}
	if len(ctx.resumeState.continuation) != 0 ||
		len(ctx.resumeState.retryContinuation) != 0 ||
		ctx.resumeState.loopContinuation != nil ||
		len(ctx.resumeState.goSubFrames) != 0 {
		t.Fatalf("Resume label retained abandoned recovery state: %+v", ctx.resumeState)
	}
	if ctx.resumeState.handlerActive {
		t.Fatal("Resume label left the error handler active")
	}
	// Resume to a label clears the public Err properties, so the handler must
	// capture the metadata before transferring control.
	assertProcedureFrameRestoredWithoutHandler(t, ctx)
}
