package interpreter

import (
	"sync"
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

func TestRegisterModuleFailureClosesStagedEnvironment(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	root := ctx.projectEnvironment()

	module := &ast.Module{
		Name: "RejectedModule",
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{
				Variables: []*ast.VariableDeclarator{{
					Name: "Broken",
					Type: &ast.TypeReference{Name: "MissingType"},
				}},
			},
		},
	}
	if err := ctx.RegisterModule(module); err == nil {
		t.Fatal("RegisterModule with an unknown variable type succeeded; want validation failure")
	}
	if _, exists := ctx.modules["rejectedmodule"]; exists {
		t.Fatal("failed module registration published a module")
	}

	root.childrenMu.Lock()
	children := len(root.children)
	for child := range root.children {
		if child != nil && !child.closeComplete.Load() {
			root.childrenMu.Unlock()
			t.Fatal("failed module registration left a live staged child Environment")
		}
	}
	root.childrenMu.Unlock()
	if children != 0 {
		t.Fatalf("project root retains %d child Environments after failed registration; want 0", children)
	}

	// A failed staging pass must not poison the context: a corrected module
	// with the same name can be registered and later torn down normally.
	valid := &ast.Module{Name: "RejectedModule"}
	if err := ctx.RegisterModule(valid); err != nil {
		t.Fatalf("register corrected module after rollback: %v", err)
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("close context after corrected registration: %v", err)
	}
}

var _ sync.Locker
