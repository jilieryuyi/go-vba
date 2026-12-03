package interpreter

import (
	"strings"
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

func TestRegisterClassModulesResolvesImplementsDependencies(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	longType := &ast.TypeReference{Name: "Long"}
	implementation := &ast.Module{
		Name: "ConcreteReader", Kind: ast.ClassModule, Implements: []string{"IReader"},
		Declarations: []ast.Declaration{&ast.ProcedureDeclaration{
			Access: ast.PrivateAccess, Kind: ast.FunctionProcedure, Name: "_IReader_Read",
			ReturnType: longType,
			Parameters: []*ast.Parameter{{Name: "position", Type: longType, Passing: ast.ByVal}},
			Body:       parseStatementsForContext("_IReader_Read = position + 1"),
		}},
	}
	contract := &ast.Module{
		Name: "IReader", Kind: ast.ClassModule,
		Declarations: []ast.Declaration{&ast.ProcedureDeclaration{
			Access: ast.PublicAccess, Kind: ast.FunctionProcedure, Name: "Read",
			ReturnType: longType,
			Parameters: []*ast.Parameter{{Name: "offset", Type: longType, Passing: ast.ByVal}},
		}},
	}

	// Deliberately put the implementation before its interface contract.
	if err := ctx.RegisterClassModules([]*ast.Module{implementation, contract}); err != nil {
		t.Fatalf("RegisterClassModules: %v", err)
	}
	if err := ctx.Execute(parseStatementsForContext(`Dim reader As IReader
Set reader = New ConcreteReader`)); err != nil {
		t.Fatalf("assign implementation through interface: %v", err)
	}
	value, err := ctx.Evaluate(parseExpressionForContext("reader.Read(4)"))
	if err != nil {
		t.Fatalf("interface dispatch: %v", err)
	}
	if got, _ := value.Int64(); got != 5 {
		t.Fatalf("reader.Read(4) = %d, want 5", got)
	}
}

func TestRegisterClassModulesRejectsCyclesWithoutPartialRegistration(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	left := &ast.Module{Name: "Left", Kind: ast.ClassModule, Implements: []string{"Right"}}
	right := &ast.Module{Name: "Right", Kind: ast.ClassModule, Implements: []string{"Left"}}

	err := ctx.RegisterClassModules([]*ast.Module{left, right})
	if err == nil || !strings.Contains(err.Error(), "cyclic Implements dependency") {
		t.Fatalf("expected cyclic Implements error, got %v", err)
	}
	if len(ctx.classes) != 0 {
		t.Fatalf("failed batch left %d classes registered", len(ctx.classes))
	}
}

func TestRegisterClassModulesRejectsMissingDependencyBeforeMutation(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	implementation := &ast.Module{Name: "Concrete", Kind: ast.ClassModule, Implements: []string{"IMissing"}}

	err := ctx.RegisterClassModules([]*ast.Module{implementation})
	if err == nil {
		t.Fatal("expected missing Implements dependency error")
	}
	if len(ctx.classes) != 0 {
		t.Fatalf("failed batch left %d classes registered", len(ctx.classes))
	}
}

func TestRegisterClassModuleRequiresPrivateImplementsMembers(t *testing.T) {
	accessCases := []struct {
		name   string
		access ast.AccessModifier
	}{
		{name: "public", access: ast.PublicAccess},
		{name: "default", access: ast.DefaultAccess},
		{name: "friend", access: ast.FriendAccess},
		{name: "global", access: ast.GlobalAccess},
	}
	for _, test := range accessCases {
		t.Run(test.name, func(t *testing.T) {
			ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
			longType := &ast.TypeReference{Name: "Long"}
			contract := &ast.Module{
				Name: "IReader",
				Kind: ast.ClassModule,
				Declarations: []ast.Declaration{&ast.ProcedureDeclaration{
					Access: ast.PublicAccess, Kind: ast.FunctionProcedure, Name: "Read",
					ReturnType: longType,
					Parameters: []*ast.Parameter{{Name: "offset", Type: longType, Passing: ast.ByVal}},
				}},
			}
			if err := ctx.RegisterClassModule(contract); err != nil {
				t.Fatal(err)
			}
			implementation := &ast.Module{
				Name: "ConcreteReader", Kind: ast.ClassModule, Implements: []string{"IReader"},
				Declarations: []ast.Declaration{&ast.ProcedureDeclaration{
					Access: test.access, Kind: ast.FunctionProcedure, Name: "_IReader_Read",
					ReturnType: longType,
					Parameters: []*ast.Parameter{{Name: "position", Type: longType, Passing: ast.ByVal}},
				}},
			}
			if err := ctx.RegisterClassModule(implementation); err == nil {
				t.Fatalf("RegisterClassModule accepted %s Implements member; want Private-only validation", test.name)
			}
			if _, exists := ctx.classes["concretereader"]; exists {
				t.Fatal("failed class registration mutated the class registry")
			}
		})
	}
}

func TestRegisterClassModuleAcceptsPrivateImplementsMembers(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	longType := &ast.TypeReference{Name: "Long"}
	contract := &ast.Module{
		Name: "IReader", Kind: ast.ClassModule,
		Declarations: []ast.Declaration{&ast.ProcedureDeclaration{
			Access: ast.PublicAccess, Kind: ast.FunctionProcedure, Name: "Read",
			ReturnType: longType,
			Parameters: []*ast.Parameter{{Name: "offset", Type: longType, Passing: ast.ByVal}},
		}},
	}
	if err := ctx.RegisterClassModule(contract); err != nil {
		t.Fatal(err)
	}
	implementation := &ast.Module{
		Name: "ConcreteReader", Kind: ast.ClassModule, Implements: []string{"IReader"},
		Declarations: []ast.Declaration{&ast.ProcedureDeclaration{
			Access: ast.PrivateAccess, Kind: ast.FunctionProcedure, Name: "_IReader_Read",
			ReturnType: longType,
			Parameters: []*ast.Parameter{{Name: "position", Type: longType, Passing: ast.ByVal}},
		}},
	}
	if err := ctx.RegisterClassModule(implementation); err != nil {
		t.Fatalf("RegisterClassModule rejected Private Implements member: %v", err)
	}
}
