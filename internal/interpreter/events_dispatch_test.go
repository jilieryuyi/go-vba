package interpreter

import (
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

func TestRaiseEventUsesStableHandlerSnapshotDuringMutation(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	sourceClass := &ast.Module{
		Name: "SnapshotEventSource",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.EventDeclaration{Access: ast.PublicAccess, Name: "Changed"},
			&ast.ProcedureDeclaration{
				Access: ast.PublicAccess, Kind: ast.SubProcedure, Name: "Fire",
				Body: parseStatementsForContext("RaiseEvent Changed"),
			},
		},
	}
	if err := ctx.RegisterClassModule(sourceClass); err != nil {
		t.Fatal(err)
	}
	source, err := ctx.Evaluate(parseExpressionForContext("New SnapshotEventSource"))
	if err != nil {
		t.Fatal(err)
	}

	firstCalls, secondCalls, thirdCalls := 0, 0, 0
	var unsubscribeSecond func()
	mutated := false
	_, err = ctx.SubscribeEvent(source, "Changed", func(_ []runtime.Variant) error {
		firstCalls++
		if !mutated {
			mutated = true
			unsubscribeSecond()
			_, subscribeErr := ctx.SubscribeEvent(source, "Changed", func(_ []runtime.Variant) error {
				thirdCalls++
				return nil
			})
			if subscribeErr != nil {
				return subscribeErr
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	unsubscribeSecond, err = ctx.SubscribeEvent(source, "Changed", func(_ []runtime.Variant) error {
		secondCalls++
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}

	if err := ctx.Execute(parseStatementsForContext("source.Fire()")); err == nil {
		// The source is deliberately evaluated through a local variable below.
	}
	if err := ctx.DeclareVariable("source", source); err != nil {
		t.Fatal(err)
	}
	if err := ctx.Execute(parseStatementsForContext("source.Fire()")); err != nil {
		t.Fatalf("first event dispatch: %v", err)
	}
	if firstCalls != 1 || secondCalls != 1 || thirdCalls != 0 {
		t.Fatalf("first dispatch calls = (%d,%d,%d), want (1,1,0)", firstCalls, secondCalls, thirdCalls)
	}
	if err := ctx.Execute(parseStatementsForContext("source.Fire()")); err != nil {
		t.Fatalf("second event dispatch: %v", err)
	}
	if firstCalls != 2 || secondCalls != 1 || thirdCalls != 1 {
		t.Fatalf("second dispatch calls = (%d,%d,%d), want (2,1,1)", firstCalls, secondCalls, thirdCalls)
	}
}
