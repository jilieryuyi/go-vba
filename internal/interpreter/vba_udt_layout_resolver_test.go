package interpreter

import (
	"strings"
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

func TestBuildVBAUDTLayoutUsesExplicitABIProfileRecursively(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	module := &ast.Module{
		Name: "LayoutTypes",
		Declarations: []ast.Declaration{
			&ast.UserTypeDeclaration{Name: "Child", Fields: []*ast.VariableDeclarator{
				udtField("Flag", "Byte"), udtField("Code", "Long"),
			}},
			&ast.UserTypeDeclaration{Name: "Parent", Fields: []*ast.VariableDeclarator{
				udtField("Prefix", "Byte"), udtField("Nested", "Child"), udtField("Tail", "Integer"),
			}},
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatal(err)
	}
	profile := VBAUDTLayoutProfile{
		StructAlignment: 4,
		FieldAlignment: map[runtime.Kind]int{
			runtime.ByteKind: 1, runtime.IntegerKind: 2, runtime.LongKind: 4,
		},
	}
	layout, err := ctx.BuildVBAUDTLayout("LayoutTypes", "Parent", profile)
	if err != nil {
		t.Fatal(err)
	}
	if layout.Size != 16 {
		t.Fatalf("layout size = %d, want 16", layout.Size)
	}
	want := map[string]int{"Prefix": 0, "Nested": 4, "Tail": 12}
	for _, field := range layout.Fields {
		if offset := want[field.Name]; field.Offset != offset {
			t.Errorf("%s offset = %d, want %d", field.Name, field.Offset, offset)
		}
	}
	if layout.Fields[1].Nested == nil || layout.Fields[1].Nested.Size != 8 {
		t.Fatalf("nested layout = %#v, want Child size 8", layout.Fields[1].Nested)
	}
}

func TestBuildVBAUDTLayoutRequiresExplicitAlignment(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	if err := ctx.RegisterModule(&ast.Module{
		Name: "MissingAlignment",
		Declarations: []ast.Declaration{
			&ast.UserTypeDeclaration{Name: "Record", Fields: []*ast.VariableDeclarator{udtField("Value", "Long")}},
		},
	}); err != nil {
		t.Fatal(err)
	}
	_, err := ctx.BuildVBAUDTLayout("MissingAlignment", "Record", VBAUDTLayoutProfile{
		StructAlignment: 4,
		FieldAlignment: map[runtime.Kind]int{},
	})
	if err == nil || !strings.Contains(err.Error(), "missing alignment") {
		t.Fatalf("error = %v, want missing alignment", err)
	}
}

func TestBuildVBAUDTLayoutRejectsUnsupportedStorageMetadata(t *testing.T) {
	for _, field := range []*ast.VariableDeclarator{
		udtField("Text", "String"),
		{Name: "Values", Type: udtType("Long"), IsArray: true},
		{Name: "Any", Type: &ast.TypeReference{Name: "Variant", IsVariant: true}},
	} {
		ctx := NewEvaluationContext(semantic.ModuleOptions{})
		if err := ctx.RegisterModule(&ast.Module{
			Name: "Unsupported",
			Declarations: []ast.Declaration{
				&ast.UserTypeDeclaration{Name: "Record", Fields: []*ast.VariableDeclarator{field}},
			},
		}); err != nil {
			t.Fatal(err)
		}
		_, err := ctx.BuildVBAUDTLayout("Unsupported", "Record", VBAUDTLayoutProfile{
			StructAlignment: 4,
			FieldAlignment: map[runtime.Kind]int{runtime.LongKind: 4},
		})
		if err == nil {
			t.Fatalf("field %s: expected unsupported storage metadata error", field.Name)
		}
	}
}


func TestRegisterVBAUDTLayoutPreservesProfileTailPadding(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	if err := ctx.RegisterModule(&ast.Module{
		Name: "TailPadding",
		Declarations: []ast.Declaration{
			&ast.UserTypeDeclaration{Name: "Record", Fields: []*ast.VariableDeclarator{
				udtField("Value", "Byte"),
			}},
		},
	}); err != nil {
		t.Fatal(err)
	}
	layout, err := ctx.BuildVBAUDTLayout("TailPadding", "Record", VBAUDTLayoutProfile{
		StructAlignment: 8,
		FieldAlignment: map[runtime.Kind]int{runtime.ByteKind: 1},
	})
	if err != nil {
		t.Fatal(err)
	}
	if layout.Size != 8 {
		t.Fatalf("built size = %d, want 8 bytes including tail padding", layout.Size)
	}
	if err := ctx.RegisterVBAUDTLayout(layout); err != nil {
		t.Fatal(err)
	}
	if got := ctx.udtLayouts["record"].Size; got != 8 {
		t.Fatalf("registered size = %d, want 8 bytes including tail padding", got)
	}
}
