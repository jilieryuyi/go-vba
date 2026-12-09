package interpreter

import (
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

func TestRegisterModuleLateProcedureValidationFailureClosesStagedEnvironment(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	root := ctx.projectEnvironment()

	longType := &ast.TypeReference{Name: "Long"}
	module := &ast.Module{
		Name: "LateRejectedModule",
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{{
				Name: "StagedValue",
				Type: longType,
			}}},
			&ast.ProcedureDeclaration{Kind: ast.SubProcedure, Name: "Duplicate"},
			&ast.ProcedureDeclaration{Kind: ast.FunctionProcedure, Name: "Duplicate", ReturnType: longType},
		},
	}
	if err := ctx.RegisterModule(module); err == nil {
		t.Fatal("RegisterModule with duplicate procedure names succeeded; want validation failure")
	}
	if _, exists := ctx.modules["laterejectedmodule"]; exists {
		t.Fatal("late-failing module registration published a module")
	}
	if _, err := root.Get("StagedValue"); err == nil {
		t.Fatal("late-failing module registration leaked a module variable into the project root")
	}

	root.childrenMu.Lock()
	children := len(root.children)
	for child := range root.children {
		if child != nil && !child.closeComplete.Load() {
			root.childrenMu.Unlock()
			t.Fatal("late-failing module registration left a live staged child Environment")
		}
	}
	root.childrenMu.Unlock()
	if children != 0 {
		t.Fatalf("project root retains %d child Environments after late registration failure; want 0", children)
	}

	if err := ctx.Close(); err != nil {
		t.Fatalf("close context after late registration rollback: %v", err)
	}
}
