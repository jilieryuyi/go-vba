package interpreter

import (
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

func TestArrayTransactionsDetectRepeatedUDTArrayFieldStorage(t *testing.T) {
	for _, operation := range []string{
		"ReDim record.Values(0 To 2), record.Values(0 To 3)",
		"Erase record.Values, record.Values",
	} {
		t.Run(operation, func(t *testing.T) {
			ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
			module := &ast.Module{
				Name: "UDTArrayStorageIdentity",
				Declarations: []ast.Declaration{
					&ast.UserTypeDeclaration{
						Name: "Record",
						Fields: []*ast.VariableDeclarator{{
							Name: "Values",
							Type: &ast.TypeReference{Name: "Long"},
							IsArray: true,
						}},
					},
					&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{{
						Name: "record",
						Type: &ast.TypeReference{Name: "Record"},
					}}},
				},
			}
			if err := ctx.RegisterModule(module); err != nil {
				t.Fatalf("register module: %v", err)
			}
			if err := ctx.ExecuteModule(module.Name, parseStatementsForContext(
				"ReDim record.Values(0 To 1)\nrecord.Values(0) = 73",
			)); err != nil {
				t.Fatalf("initialize UDT array field: %v", err)
			}
			if err := ctx.ExecuteModule(module.Name, parseStatementsForContext(operation)); err == nil {
				t.Fatal("repeated UDT array field target must be rejected")
			}
			cell, err := ctx.modules[normalizeIdentifier(module.Name)].variables.findVariable("record")
			if err != nil {
				t.Fatalf("find UDT variable: %v", err)
			}
			value, err := cell.currentValue()
			if err != nil {
				t.Fatalf("read UDT variable: %v", err)
			}
			array, err := value.Field("Values")
			if err != nil {
				t.Fatalf("read UDT array field: %v", err)
			}
			bounds, err := array.ArrayBounds()
			if err != nil {
				t.Fatalf("read array bounds: %v", err)
			}
			if len(bounds) != 1 || bounds[0] != (runtime.ArrayBound{Lower: 0, Upper: 1}) {
				t.Fatalf("rejected transaction changed UDT array bounds: %#v", bounds)
			}
			element, err := array.ArrayAt([]int64{0})
			if err != nil {
				t.Fatalf("read preserved element: %v", err)
			}
			if got, _ := element.Int64(); got != 73 {
				t.Fatalf("element after rejected transaction = %v, want 73", element)
			}
			for _, owned := range []runtime.Variant{element, array, value} {
				if err := runtime.CloseOwnedObjectReferences(owned); err != nil {
					t.Fatalf("release snapshot: %v", err)
				}
			}
			if err := ctx.Close(); err != nil {
				t.Fatalf("close context: %v", err)
			}
		})
	}
}
