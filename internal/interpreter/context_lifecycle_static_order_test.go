package interpreter

import (
"github.com/jilieryuyi/go-vba/internal/ast"
"github.com/jilieryuyi/go-vba/internal/source"
"reflect"
"sort"
"testing"

"github.com/jilieryuyi/go-vba/internal/semantic"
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
		return procedureStaticLess(procedures[i], procedures[j], 0, 0)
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
	if !procedureStaticLess(valid, unknown, 0, 0) {
		t.Fatal("valid source span must sort before an unknown source span")
	}
	if procedureStaticLess(unknown, valid, 0, 0) {
		t.Fatal("unknown source span must not sort before a valid source span")
	}
}

func TestProcedureStaticLessUsesRegistrationSequenceForIdenticalSyntheticDeclarations(t *testing.T) {
	makeSynthetic := func() *ast.ProcedureDeclaration {
		return &ast.ProcedureDeclaration{Name: "Generated", Kind: ast.SubProcedure}
	}
	first := makeSynthetic()
	second := makeSynthetic()
	if !procedureStaticLess(first, second, 17, 23) {
		t.Fatal("earlier registered synthetic declaration must sort first")
	}
	if procedureStaticLess(second, first, 23, 17) {
		t.Fatal("later registered synthetic declaration must not sort first")
	}
	if procedureStaticLess(first, second, 17, 17) || procedureStaticLess(second, first, 17, 17) {
		t.Fatal("equal registration sequences must remain equivalent")
	}
}

func TestProcedureStaticEnvironmentAssignsDistinctRegistrationSequences(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	first := &ast.ProcedureDeclaration{Name: "Generated", Kind: ast.SubProcedure}
	second := &ast.ProcedureDeclaration{Name: "Generated", Kind: ast.SubProcedure}

	if _, err := ctx.procedureStaticEnvironment(first, ctx.Variables, nil); err != nil {
		t.Fatalf("create first Static environment: %v", err)
	}
	if _, err := ctx.procedureStaticEnvironment(second, ctx.Variables, nil); err != nil {
		t.Fatalf("create second Static environment: %v", err)
	}
	firstSequence, firstOK := ctx.staticLocalSequence[first]
	secondSequence, secondOK := ctx.staticLocalSequence[second]
	if !firstOK || !secondOK || firstSequence == 0 || secondSequence <= firstSequence {
		t.Fatalf("registration sequences = (%d, %v), (%d, %v); want distinct increasing nonzero values",
			firstSequence, firstOK, secondSequence, secondOK)
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	if len(ctx.staticLocalSequence) != 0 {
		t.Fatalf("registration sequence entries after Close = %d, want 0", len(ctx.staticLocalSequence))
	}
}
