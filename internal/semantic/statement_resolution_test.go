package semantic

import (
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
)

func TestResolveStatementsCollectsAssignmentsAndControlFlow(t *testing.T) {
	scope := NewScope("Run", ProcedureScope, nil)
	total := &Symbol{Name: "total", Kind: VariableSymbol}
	factor := &Symbol{Name: "factor", Kind: ParameterSymbol}
	index := &Symbol{Name: "i", Kind: VariableSymbol}
	for _, symbol := range []*Symbol{total, factor, index} {
		if err := scope.Declare(symbol); err != nil {
			t.Fatal(err)
		}
	}
	statements := []ast.Statement{
		&ast.AssignmentStatement{
			Target: &ast.IdentifierExpression{Name: "total"},
			Value: &ast.BinaryExpression{
				Left:  &ast.IdentifierExpression{Name: "total"},
				Right: &ast.IdentifierExpression{Name: "factor"},
			},
		},
		&ast.ForStatement{
			Variable: "i",
			From:     &ast.IdentifierExpression{Name: "total"},
			To:       &ast.IdentifierExpression{Name: "limit"},
			Body: []ast.Statement{
				&ast.ExpressionStatement{Expression: &ast.IdentifierExpression{Name: "factor"}},
			},
		},
	}
	bindings := ResolveStatements(statements, scope)
	resolved := map[string]*Symbol{}
	unresolved := map[string]bool{}
	for _, binding := range bindings {
		if binding.Symbol == nil {
			unresolved[binding.Name] = true
		} else {
			resolved[binding.Name] = binding.Symbol
		}
	}
	if resolved["total"] != total || resolved["factor"] != factor || resolved["i"] != index {
		t.Fatalf("resolved bindings = %#v", resolved)
	}
	if !unresolved["limit"] {
		t.Fatalf("unresolved references = %#v, want limit", unresolved)
	}
}

func TestResolveStatementsSkipsImplicitWithMemberNames(t *testing.T) {
	scope := NewScope("Run", ProcedureScope, nil)
	customer := &Symbol{Name: "customer", Kind: VariableSymbol}
	value := &Symbol{Name: "value", Kind: VariableSymbol}
	if err := scope.Declare(customer); err != nil {
		t.Fatal(err)
	}
	if err := scope.Declare(value); err != nil {
		t.Fatal(err)
	}
	statements := []ast.Statement{
		&ast.WithStatement{
			Receiver: &ast.IdentifierExpression{Name: "customer"},
			Body: []ast.Statement{
				&ast.AssignmentStatement{
					Target: &ast.MemberExpression{Name: "Name"},
					Value:  &ast.IdentifierExpression{Name: "value"},
				},
			},
		},
	}
	bindings := ResolveStatements(statements, scope)
	if len(bindings) != 2 || bindings[0].Symbol != customer || bindings[1].Symbol != value {
		t.Fatalf("With statement bindings = %#v", bindings)
	}
}


func TestResolveStatementsCollectsFileIOAndRemainingExpressionOperands(t *testing.T) {
	id := func(name string) ast.Expression { return &ast.IdentifierExpression{Name: name} }
	statements := []ast.Statement{
		&ast.RandomizeStatement{Seed: id("seed")},
		&ast.OpenFileStatement{Path: id("path"), FileNumber: id("fileNo"), RecordLength: id("recordLength")},
		&ast.CloseFileStatement{FileNumbers: []ast.Expression{id("closeNo")}},
		&ast.RenameFileStatement{OldPath: id("oldPath"), NewPath: id("newPath")},
		&ast.PrintFileStatement{FileNumber: id("printNo"), Items: []*ast.PrintFileItem{{Expression: id("printValue")}}},
		&ast.WidthFileStatement{FileNumber: id("widthNo"), LineWidth: id("lineWidth")},
		&ast.LineInputFileStatement{FileNumber: id("lineNo"), Target: id("lineTarget")},
		&ast.WriteFileStatement{FileNumber: id("writeNo"), Values: []ast.Expression{id("writeValue")}},
		&ast.InputFileStatement{FileNumber: id("inputNo"), Targets: []ast.Expression{id("inputTarget")}},
		&ast.PutFileStatement{FileNumber: id("putNo"), RecordNumber: id("putRecord"), Value: id("putValue")},
		&ast.SeekFileStatement{FileNumber: id("seekNo"), Position: id("seekPosition")},
		&ast.LockFileStatement{FileNumber: id("lockNo"), Range: &ast.FileRecordRange{Start: id("lockStart"), End: id("lockEnd")}},
		&ast.UnlockFileStatement{FileNumber: id("unlockNo"), Range: &ast.FileRecordRange{Start: id("unlockStart"), End: id("unlockEnd")}},
		&ast.ErrorStatement{Number: id("errorNumber")},
		&ast.OnBranchStatement{Expression: id("branchSelector")},
		&ast.LSetStatement{Target: id("leftTarget"), Value: id("leftValue")},
		&ast.RSetStatement{Target: id("rightTarget"), Value: id("rightValue")},
		&ast.RaiseEventStatement{Name: "Changed", Arguments: []*ast.Argument{{Value: id("eventValue")}}},
		&ast.ReDimStatement{Targets: []*ast.RedimTarget{{Name: "items", Target: id("arrayTarget"), Dimensions: []*ast.ArrayBound{{Lower: id("lower"), Upper: id("upper")}}}}},
		&ast.EraseStatement{Names: []string{"cache"}, Targets: []ast.Expression{id("eraseTarget")}},
	}
	bindings := ResolveStatements(statements, NewScope("Run", ProcedureScope, nil))
	got := make(map[string]int)
	for _, binding := range bindings {
		got[binding.Name]++
	}
	want := []string{
		"seed", "path", "fileNo", "recordLength", "closeNo", "oldPath", "newPath",
		"printNo", "printValue", "widthNo", "lineWidth", "lineNo", "lineTarget",
		"writeNo", "writeValue", "inputNo", "inputTarget", "putNo", "putRecord",
		"putValue", "seekNo", "seekPosition", "lockNo", "lockStart", "lockEnd",
		"unlockNo", "unlockStart", "unlockEnd", "errorNumber", "branchSelector",
		"leftTarget", "leftValue", "rightTarget", "rightValue", "Changed",
		"eventValue", "items", "arrayTarget", "lower", "upper", "cache", "eraseTarget",
	}
	for _, name := range want {
		if got[name] != 1 {
			t.Errorf("reference %q count = %d, want 1; all bindings = %#v", name, got[name], bindings)
		}
	}
	if len(bindings) != len(want) {
		t.Errorf("collected %d bindings, want %d", len(bindings), len(want))
	}
}


func TestResolveStatementsCollectsOptionAndLocalDeclarationExpressions(t *testing.T) {
	id := func(name string) ast.Expression { return &ast.IdentifierExpression{Name: name} }
	statements := []ast.Statement{
		&ast.OptionStatement{Value: id("optionValue")},
		&ast.LocalDeclarationStatement{Declaration: &ast.VariableDeclaration{
			Variables: []*ast.VariableDeclarator{{
				Name: "matrix",
				Dimensions: []*ast.ArrayBound{{Lower: id("lowerBound"), Upper: id("upperBound")}},
			}},
		}},
		&ast.LocalDeclarationStatement{Declaration: &ast.ConstantDeclaration{
			Name: "limit", Value: id("constantValue"),
		}},
	}
	bindings := ResolveStatements(statements, NewScope("Run", ProcedureScope, nil))
	got := make(map[string]int)
	for _, binding := range bindings {
		got[binding.Name]++
	}
	for _, name := range []string{"optionValue", "lowerBound", "upperBound", "constantValue"} {
		if got[name] != 1 {
			t.Errorf("reference %q count = %d, bindings = %#v", name, got[name], bindings)
		}
	}
	if len(bindings) != 4 {
		t.Errorf("collected %d bindings, want 4", len(bindings))
	}
}


func TestResolveStatementsCollectsGetFileOperands(t *testing.T) {
	id := func(name string) ast.Expression { return &ast.IdentifierExpression{Name: name} }
	statements := []ast.Statement{
		&ast.GetFileStatement{
			FileNumber: id("getFileNumber"),
			RecordNumber: id("getRecordNumber"),
			Target: id("getTarget"),
		},
	}
	bindings := ResolveStatements(statements, NewScope("Run", ProcedureScope, nil))
	got := make(map[string]int)
	for _, binding := range bindings {
		got[binding.Name]++
	}
	for _, name := range []string{"getFileNumber", "getRecordNumber", "getTarget"} {
		if got[name] != 1 {
			t.Errorf("reference %q count = %d, bindings = %#v", name, got[name], bindings)
		}
	}
	if len(bindings) != 3 {
		t.Errorf("collected %d bindings, want 3", len(bindings))
	}
}
