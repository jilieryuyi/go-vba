package interpreter

import (
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

func optionCompareModule(name, mode string, declarations ...ast.Declaration) *ast.Module {
	return &ast.Module{
		Name: name,
		Options: []*ast.OptionStatement{{
			Name: "Compare",
			Value: &ast.IdentifierExpression{Name: mode},
		}},
		Declarations: declarations,
	}
}

func TestOptionCompareIsScopedToDeclaringModuleAcrossCalls(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Compare: semantic.CompareBinary})
	booleanType := &ast.TypeReference{Name: "Boolean"}

	textModule := optionCompareModule("TextRules", "Text",
		procedure("MatchesText", ast.FunctionProcedure, nil, booleanType,
			`MatchesText = "Alpha" Like "a*"`),
		procedure("MatchesEqual", ast.FunctionProcedure, nil, booleanType,
			`MatchesEqual = "Alpha" = "alpha"`),
	)
	binaryModule := optionCompareModule("BinaryRules", "Binary",
		procedure("MatchesBinary", ast.FunctionProcedure, nil, booleanType,
			`MatchesBinary = "Alpha" Like "a*"`),
		procedure("CallTextModule", ast.FunctionProcedure, nil, booleanType,
			"CallTextModule = TextRules.MatchesText()"),
		procedure("CallTextEqual", ast.FunctionProcedure, nil, booleanType,
			"CallTextEqual = TextRules.MatchesEqual()"),
	)
	if err := ctx.RegisterModule(textModule); err != nil {
		t.Fatalf("register text module: %v", err)
	}
	if err := ctx.RegisterModule(binaryModule); err != nil {
		t.Fatalf("register binary module: %v", err)
	}

	tests := []struct {
		expression string
		want       bool
	}{
		{"TextRules.MatchesText()", true},
		{"TextRules.MatchesEqual()", true},
		{"BinaryRules.MatchesBinary()", false},
		{"BinaryRules.CallTextModule()", true},
		{"BinaryRules.CallTextEqual()", true},
		{"BinaryRules.MatchesBinary()", false},
	}
	for _, tc := range tests {
		t.Run(tc.expression, func(t *testing.T) {
			value, err := ctx.Evaluate(parseExpressionForContext(tc.expression))
			if err != nil {
				t.Fatalf("evaluate %s: %v", tc.expression, err)
			}
			got, err := value.Bool()
			if err != nil || got != tc.want {
				t.Fatalf("%s = %v (%v), want %v", tc.expression, got, err, tc.want)
			}
		})
	}

	// The caller's module options must be restored after returning from the
	// callee; an external expression evaluation uses the context default.
	value, err := ctx.Evaluate(parseExpressionForContext(`"Alpha" Like "a*"`))
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := value.Bool(); got {
		t.Fatal("context-level evaluation inherited Option Compare Text from a module")
	}
}

func TestExecuteModuleUsesItsOwnOptionCompareMode(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Compare: semantic.CompareBinary})
	module := optionCompareModule("TextExecution", "Text",
		&ast.VariableDeclaration{
			Access: ast.PublicAccess,
			Variables: []*ast.VariableDeclarator{{
				Name: "Matched",
				Type: &ast.TypeReference{Name: "Boolean"},
			}},
		},
	)
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatal(err)
	}
	if err := ctx.ExecuteModule("TextExecution", parseStatementsForContext(`Matched = ("Alpha" Like "a*")`)); err != nil {
		t.Fatalf("execute module: %v", err)
	}
	value, err := ctx.Evaluate(parseExpressionForContext("TextExecution.Matched"))
	if err != nil {
		t.Fatal(err)
	}
	if got, err := value.Bool(); err != nil || !got {
		t.Fatalf("TextExecution.Matched = %v (%v), want true", got, err)
	}
	if value.Kind() != runtime.BooleanKind {
		t.Fatalf("Matched kind = %s, want Boolean", value.Kind())
	}
}
