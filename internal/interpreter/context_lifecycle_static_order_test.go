package interpreter

import (
	"reflect"
	"sort"
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/source"
)

func TestProcedureStaticLessUsesSourcePositionForNameKindTies(t *testing.T) {
	makeProcedure := func(name string, offset int) *ast.ProcedureDeclaration {
		return &ast.ProcedureDeclaration{
			Name: name,
			Kind: ast.SubProcedure,
			NodeBase: ast.NodeBase{Span: source.Span{
				Start: source.Position{Offset: offset, Line: 1, Column: offset + 1},
				End:   source.Position{Offset: offset + 1, Line: 1, Column: offset + 2},
			}},
		}
	}

	late := makeProcedure("Refresh", 90)
	early := makeProcedure("Refresh", 12)
	middle := makeProcedure("Refresh", 45)
	procedures := []*ast.ProcedureDeclaration{late, middle, early}
	sort.Slice(procedures, func(i, j int) bool {
		return procedureStaticLess(procedures[i], procedures[j])
	})

	if want := []*ast.ProcedureDeclaration{early, middle, late}; !reflect.DeepEqual(procedures, want) {
		t.Fatalf("same-name/same-kind procedure order = %v, want source order %v",
			[]int{procedures[0].GetSpan().Start.Offset, procedures[1].GetSpan().Start.Offset, procedures[2].GetSpan().Start.Offset},
			[]int{12, 45, 90})
	}
}

func TestProcedureStaticLessOrdersValidSpansBeforeUnknownSpans(t *testing.T) {
	valid := &ast.ProcedureDeclaration{
		Name: "Refresh",
		Kind: ast.SubProcedure,
		NodeBase: ast.NodeBase{Span: source.Span{
			Start: source.Position{Offset: 1, Line: 1, Column: 2},
			End:   source.Position{Offset: 2, Line: 1, Column: 3},
		}},
	}
	unknown := &ast.ProcedureDeclaration{Name: "Refresh", Kind: ast.SubProcedure}
	if !procedureStaticLess(valid, unknown) {
		t.Fatal("valid source span must sort before an unknown source span")
	}
	if procedureStaticLess(unknown, valid) {
		t.Fatal("unknown source span must not sort before a valid source span")
	}
}
