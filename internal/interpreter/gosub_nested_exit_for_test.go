package interpreter

import (
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

// Exit For from a nested GoSub target must unwind both GoSub frames while
// leaving the outer procedure activation intact for code after For Each.
func TestExitForFromNestedGoSubTargetsUnwindsBothReturnFrames(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{Name: "NestedGoSubExitFor", Declarations: []ast.Declaration{
		procedure("RunWorker", ast.SubProcedure, nil, nil,
			"For Each item In items\n"+
				"  GoSub OuterWorker\n"+
				"  afterOuterCall = afterOuterCall + 1\n"+
				"Next item\n"+
				"afterLoop = 97\n"+
				"Exit Sub\n"+
				"OuterWorker:\n"+
				"  outerVisits = outerVisits + 1\n"+
				"  GoSub InnerWorker\n"+
				"  outerTail = outerTail + 1\n"+
				"  Return\n"+
				"InnerWorker:\n"+
				"  innerVisits = innerVisits + 1\n"+
				"  Exit For\n"+
				"  innerTail = innerTail + 1\n"+
				"  Return"),
	}}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}
	for name, value := range map[string]runtime.Variant{
		"items": runtime.Array([]runtime.Variant{runtime.Long(1), runtime.Long(2), runtime.Long(3)}),
		"item": runtime.Long(0),
		"outerVisits": runtime.Long(0),
		"innerVisits": runtime.Long(0),
		"innerTail": runtime.Long(0),
		"outerTail": runtime.Long(0),
		"afterOuterCall": runtime.Long(0),
		"afterLoop": runtime.Long(0),
		"callerContinued": runtime.Long(0),
	} {
		if err := ctx.DeclareVariable(name, value); err != nil {
			t.Fatalf("declare %s: %v", name, err)
		}
	}
	if err := ctx.Execute(parseStatementsForContext("RunWorker\ncallerContinued = 1")); err != nil {
		t.Fatalf("nested GoSub Exit For: %v", err)
	}
	for name, want := range map[string]int64{
		"outerVisits": 1,
		"innerVisits": 1,
		"innerTail": 0,
		"outerTail": 0,
		"afterOuterCall": 0,
		"afterLoop": 97,
		"callerContinued": 1,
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
}

func TestExitForFromNestedGoSubStopsHostForEachEnumerator(t *testing.T) {
	collection := &exitForTrackingCollection{values: []runtime.Variant{
		runtime.Long(1), runtime.Long(2), runtime.Long(3),
	}}
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{Name: "NestedGoSubHostExitFor", Declarations: []ast.Declaration{
		procedure("RunWorker", ast.SubProcedure, nil, nil,
			"For Each item In items\n"+
				"  GoSub OuterWorker\n"+
				"  afterOuterCall = afterOuterCall + 1\n"+
				"Next item\n"+
				"afterLoop = 97\n"+
				"Exit Sub\n"+
				"OuterWorker:\n"+
				"  outerVisits = outerVisits + 1\n"+
				"  GoSub InnerWorker\n"+
				"  outerTail = outerTail + 1\n"+
				"  Return\n"+
				"InnerWorker:\n"+
				"  innerVisits = innerVisits + 1\n"+
				"  Exit For\n"+
				"  innerTail = innerTail + 1\n"+
				"  Return"),
	}}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}
	for name, value := range map[string]runtime.Variant{
		"items": runtime.ObjectValue(collection),
		"item": runtime.Long(0),
		"outerVisits": runtime.Long(0),
		"innerVisits": runtime.Long(0),
		"innerTail": runtime.Long(0),
		"outerTail": runtime.Long(0),
		"afterOuterCall": runtime.Long(0),
		"afterLoop": runtime.Long(0),
		"callerContinued": runtime.Long(0),
	} {
		if err := ctx.DeclareVariable(name, value); err != nil {
			t.Fatalf("declare %s: %v", name, err)
		}
	}
	if err := ctx.Execute(parseStatementsForContext("RunWorker\ncallerContinued = 1")); err != nil {
		t.Fatalf("nested GoSub Exit For with Host enumerator: %v", err)
	}
	for name, want := range map[string]int64{
		"outerVisits": 1,
		"innerVisits": 1,
		"innerTail": 0,
		"outerTail": 0,
		"afterOuterCall": 0,
		"afterLoop": 97,
		"callerContinued": 1,
	} {
		value, err := ctx.Resolve(name)
		if err != nil {
			t.Fatalf("resolve %s: %v", name, err)
		}
		if got, valueErr := value.Int64(); valueErr != nil || got != want {
			t.Errorf("%s = %v, %v; want %d", name, value, valueErr, want)
		}
	}
	if collection.providerCalls != 1 || collection.enumerator == nil {
		t.Fatalf("Host provider/enumerator = %d/%v; want one", collection.providerCalls, collection.enumerator)
	}
	if collection.enumerator.nextCalls != 1 || collection.enumerator.index != 1 {
		t.Errorf("Host enumerator state = %+v; want exactly one yielded item", collection.enumerator)
	}
	if ctx.resumeState.loopContinuation != nil || len(ctx.resumeState.goSubFrames) != 0 {
		t.Fatalf("Resume/GoSub state leaked: %+v", ctx.resumeState)
	}
	if len(ctx.callStack) != 0 || ctx.callDepth != 0 || ctx.executeDepth != 0 {
		t.Fatalf("procedure frame leaked: callStack=%#v callDepth=%d executeDepth=%d",
			ctx.callStack, ctx.callDepth, ctx.executeDepth)
	}
}
