package interpreter

import (
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

func TestNestedForEachExitForTargetsInnermostLoop(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	for name, value := range map[string]runtime.Variant{
		"outerItems": runtime.Array([]runtime.Variant{runtime.Long(10), runtime.Long(20), runtime.Long(30)}),
		"innerItems": runtime.Array([]runtime.Variant{runtime.Long(1), runtime.Long(2), runtime.Long(3)}),
		"outerItem": runtime.Empty(),
		"innerItem": runtime.Empty(),
		"count": runtime.Long(0),
		"total": runtime.Long(0),
		"afterInner": runtime.Long(0),
		"afterOuter": runtime.Long(0),
	} {
		if err := ctx.DeclareVariable(name, value); err != nil {
			t.Fatalf("declare %s: %v", name, err)
		}
	}

	program := parseStatementsForContext(
		"For Each outerItem In outerItems\n"+
			"  For Each innerItem In innerItems\n"+
			"    count = count + 1\n"+
			"    total = total + outerItem + innerItem\n"+
			"    If innerItem = 2 Then Exit For\n"+
			"  Next innerItem\n"+
			"  afterInner = afterInner + 1\n"+
			"Next outerItem\n"+
			"afterOuter = 1",
	)
	if err := ctx.Execute(program); err != nil {
		t.Fatalf("nested For Each with inner Exit For: %v", err)
	}

	for name, want := range map[string]int64{
		"count": 6,
		"total": 129,
		"afterInner": 3,
		"afterOuter": 1,
	} {
		value, err := ctx.Resolve(name)
		if err != nil {
			t.Fatalf("resolve %s: %v", name, err)
		}
		if got, valueErr := value.Int64(); valueErr != nil || got != want {
			t.Errorf("%s = %v, %v; want %d", name, value, valueErr, want)
		}
	}
}

func TestGoSubReturnInsideNestedForEachPreservesBothEnumerators(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{Name: "NestedForEachGoSub", Declarations: []ast.Declaration{
		procedure("RunNestedWorker", ast.SubProcedure, nil, nil,
			"For Each outerItem In outerItems\n"+
				"  For Each innerItem In innerItems\n"+
				"    GoSub Worker\n"+
				"    afterReturn = afterReturn + 1\n"+
				"  Next innerItem\n"+
				"Next outerItem\n"+
				"completed = 1\n"+
				"Exit Sub\n"+
				"Worker:\n"+
				"  workerVisits = workerVisits + 1\n"+
				"  workerTotal = workerTotal + outerItem + innerItem\n"+
				"  Return"),
	}}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}
	for name, value := range map[string]runtime.Variant{
		"outerItems": runtime.Array([]runtime.Variant{runtime.Long(10), runtime.Long(20)}),
		"innerItems": runtime.Array([]runtime.Variant{runtime.Long(1), runtime.Long(2)}),
		"outerItem": runtime.Empty(),
		"innerItem": runtime.Empty(),
		"workerVisits": runtime.Long(0),
		"workerTotal": runtime.Long(0),
		"afterReturn": runtime.Long(0),
		"completed": runtime.Long(0),
	} {
		if err := ctx.DeclareVariable(name, value); err != nil {
			t.Fatalf("declare %s: %v", name, err)
		}
	}
	if err := ctx.Execute(parseStatementsForContext("RunNestedWorker")); err != nil {
		t.Fatalf("GoSub/Return inside nested For Each: %v", err)
	}
	for name, want := range map[string]int64{
		"workerVisits": 4,
		"workerTotal": 66,
		"afterReturn": 4,
		"completed": 1,
	} {
		value, err := ctx.Resolve(name)
		if err != nil {
			t.Fatalf("resolve %s: %v", name, err)
		}
		if got, valueErr := value.Int64(); valueErr != nil || got != want {
			t.Errorf("%s = %v, %v; want %d", name, value, valueErr, want)
		}
	}
	if len(ctx.callStack) != 0 || ctx.callDepth != 0 || ctx.executeDepth != 0 {
		t.Fatalf("procedure frame leaked: callStack=%#v callDepth=%d executeDepth=%d",
			ctx.callStack, ctx.callDepth, ctx.executeDepth)
	}
	if len(ctx.resumeState.goSubFrames) != 0 {
		t.Fatalf("GoSub frames leaked after nested enumeration: %+v", ctx.resumeState.goSubFrames)
	}
}
