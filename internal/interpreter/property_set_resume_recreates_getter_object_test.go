package interpreter

import (
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

// Bare Resume must re-evaluate an object-valued Property Get. The factory
// retains the first result so the first and second object instances can both
// be inspected after the failed setter frame has unwound.
func TestPropertySetResumeRecreatesObjectReturnedByNestedPropertyGet(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	longType := &ast.TypeReference{Name: "Long"}
	objectType := &ast.TypeReference{Name: "Object", IsObject: true}

	childModule := &ast.Module{
		Name: "ResumeRetryObjectChild",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{
				Access: ast.PublicAccess,
				Variables: []*ast.VariableDeclarator{{Name: "Value", Type: longType}},
			},
		},
	}
	factoryModule := &ast.Module{
		Name: "ResumeRetryObjectFactory",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{
				{Name: "getAttempts", Type: longType},
				{Name: "firstCreated", Type: objectType},
			}},
			&ast.ProcedureDeclaration{
				Kind: ast.PropertyGetProcedure,
				Name: "Value",
				ReturnType: objectType,
				Body: parseStatementsForContext(
					"getAttempts = getAttempts + 1\n" +
						"Set Value = New ResumeRetryObjectChild\n" +
						"Value.Value = getAttempts\n" +
						"If getAttempts = 1 Then Set firstCreated = Value",
				),
			},
			&ast.ProcedureDeclaration{
				Kind: ast.PropertyGetProcedure,
				Name: "FirstCreated",
				ReturnType: objectType,
				Body: parseStatementsForContext("Set FirstCreated = firstCreated"),
			},
			&ast.ProcedureDeclaration{
				Kind: ast.PropertyGetProcedure,
				Name: "Attempts",
				ReturnType: longType,
				Body: parseStatementsForContext("Attempts = getAttempts"),
			},
		},
	}
	sinkModule := &ast.Module{
		Name: "ResumeRetryObjectSink",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{
				{Name: "setAttempts", Type: longType},
				{Name: "stored", Type: objectType},
			}},
			&ast.ProcedureDeclaration{
				Kind: ast.PropertySetProcedure,
				Name: "Child",
				Parameters: []*ast.Parameter{{Name: "newValue", Type: objectType, Passing: ast.ByVal}},
				Body: parseStatementsForContext(
					"setAttempts = setAttempts + 1\n" +
						"If setAttempts = 1 Then Err.Raise 758, \"object.resume.retry\", \"retry object Property Set\"\n" +
						"Set stored = newValue",
				),
			},
			&ast.ProcedureDeclaration{
				Kind: ast.PropertyGetProcedure,
				Name: "Child",
				ReturnType: objectType,
				Body: parseStatementsForContext("Set Child = stored"),
			},
			&ast.ProcedureDeclaration{
				Kind: ast.PropertyGetProcedure,
				Name: "Attempts",
				ReturnType: longType,
				Body: parseStatementsForContext("Attempts = setAttempts"),
			},
		},
	}
	if err := ctx.RegisterClassModules([]*ast.Module{childModule, factoryModule, sinkModule}); err != nil {
		t.Fatalf("register classes: %v", err)
	}

	factory, err := ctx.Evaluate(parseExpressionForContext("New ResumeRetryObjectFactory"))
	if err != nil {
		t.Fatal(err)
	}
	sink, err := ctx.Evaluate(parseExpressionForContext("New ResumeRetryObjectSink"))
	if err != nil {
		t.Fatal(err)
	}
	for name, value := range map[string]runtime.Variant{
		"factory": factory,
		"sink": sink,
		"captured": runtime.Long(0),
		"continued": runtime.Long(0),
	} {
		if err := ctx.DeclareVariable(name, value); err != nil {
			t.Fatalf("declare %s: %v", name, err)
		}
	}

	program := parseStatementsForContext(
		"On Error GoTo Failed\n" +
			"Set sink.Child = factory.Value\n" +
			"continued = 1\n" +
			"GoTo Done\n" +
			"Failed:\n" +
			"captured = Err.Number\n" +
			"Resume\n" +
			"Done:",
	)
	if err := ctx.Execute(program); err != nil {
		t.Fatalf("Resume should retry the object-valued Property Set: %v", err)
	}

	for name, want := range map[string]int64{
		"captured": 758,
		"continued": 1,
		"factory.Attempts": 2,
		"sink.Attempts": 2,
		"factory.FirstCreated.Value": 1,
		"sink.Child.Value": 2,
	} {
		value, evalErr := ctx.Evaluate(parseExpressionForContext(name))
		if evalErr != nil {
			t.Fatalf("read %s: %v", name, evalErr)
		}
		if got, valueErr := value.Int64(); valueErr != nil || got != want {
			t.Errorf("%s = %v, %v; want %d", name, value, valueErr, want)
		}
	}

	assertErrMetadata(t, ctx, 758, "retry object Property Set", "object.resume.retry")
	assertProcedureFrameRestored(t, ctx)
	if ctx.handlerActive || ctx.resumeState.handlerActive {
		t.Fatal("handler state leaked after object-valued Property Set Resume retry")
	}
}
