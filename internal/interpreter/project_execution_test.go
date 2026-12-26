package interpreter

import (
	"errors"
	"strings"
	"sync"
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/project"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

func TestInvokePublicProcedureUsesTargetProjectModuleState(t *testing.T) {
	library, _ := project.New("ExecutionLibrary")
	library.GUID = "{EXECUTION-LIBRARY}"
	target := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := target.SetProjectIdentity(library.Identity()); err != nil {
		t.Fatal(err)
	}
	module := &ast.Module{Name: "Services", Kind: ast.StandardModule, Declarations: []ast.Declaration{
		&ast.VariableDeclaration{Access: ast.PublicAccess, Variables: []*ast.VariableDeclarator{{Name: "Calls", Type: &ast.TypeReference{Name: "Long"}}}},
		procedure("NextCall", ast.FunctionProcedure, nil, &ast.TypeReference{Name: "Long"}, "Calls = Calls + 1\nNextCall = Calls"),
	}}
	if err := target.RegisterModule(module); err != nil {
		t.Fatal(err)
	}

	caller := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := caller.DeclareVariable("Calls", runtime.Long(90)); err != nil {
		t.Fatal(err)
	}
	first, err := target.InvokePublicProcedure("Services", "NextCall", nil)
	if err != nil {
		t.Fatal(err)
	}
	second, err := target.InvokePublicProcedure("Services", "NextCall", nil)
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := first.Int64(); got != 1 {
		t.Fatalf("first result = %d, want 1", got)
	}
	if got, _ := second.Int64(); got != 2 {
		t.Fatalf("second result = %d, want 2", got)
	}
	callerValue, _ := caller.Variables.Get("Calls")
	if got, _ := callerValue.Int64(); got != 90 {
		t.Fatalf("caller Calls = %d, target module state leaked into caller", got)
	}
}

func TestInvokePublicProcedureSupportsCrossContextByRef(t *testing.T) {
	target := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := target.RegisterModule(&ast.Module{Name: "Api", Kind: ast.StandardModule, Declarations: []ast.Declaration{
		procedure("Increment", ast.SubProcedure, []*ast.Parameter{{Name: "value", Passing: ast.ByRef, Type: &ast.TypeReference{Name: "Long"}}}, nil, "value = value + 1"),
	}}); err != nil {
		t.Fatal(err)
	}
	caller := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := caller.DeclareVariable("counter", runtime.Long(4)); err != nil {
		t.Fatal(err)
	}
	reference, err := caller.ReferenceVariable("counter")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := target.InvokePublicProcedure("Api", "Increment", []ProjectProcedureArgument{{Reference: reference}}); err != nil {
		t.Fatal(err)
	}
	value, _ := caller.Variables.Get("counter")
	if got, _ := value.Float64(); got != 5 {
		t.Fatalf("cross-context ByRef result = %v, want 5", got)
	}
}

func TestInvokePublicProcedurePreservesPublicUDTIdentityAcrossProjects(t *testing.T) {
	library, _ := project.New("UDTExecutionLibrary")
	library.GUID = "{UDT-EXECUTION-LIBRARY}"
	typeModule := &ast.Module{Name: "Types", Kind: ast.StandardModule, Declarations: []ast.Declaration{
		&ast.UserTypeDeclaration{Access: ast.PublicAccess, Name: "Record", Fields: []*ast.VariableDeclarator{{Name: "Value", Type: &ast.TypeReference{Name: "Long"}}}},
	}}
	if _, err := library.AddModule(typeModule, "Types.bas"); err != nil {
		t.Fatal(err)
	}
	target := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := target.SetProjectIdentity(library.Identity()); err != nil {
		t.Fatal(err)
	}
	if err := target.RegisterModule(typeModule); err != nil {
		t.Fatal(err)
	}
	serviceModule := &ast.Module{Name: "Api", Kind: ast.StandardModule, Declarations: []ast.Declaration{
		procedure("Echo", ast.FunctionProcedure, []*ast.Parameter{{Name: "input", Passing: ast.ByVal, Type: &ast.TypeReference{Name: "Record"}}}, &ast.TypeReference{Name: "Record"}, "Echo = input"),
	}}
	if err := target.RegisterModule(serviceModule); err != nil {
		t.Fatal(err)
	}

	consumer, _ := project.New("UDTExecutionConsumer")
	consumer.GUID = "{UDT-EXECUTION-CONSUMER}"
	if err := consumer.AddProjectReference("Lib", library); err != nil {
		t.Fatal(err)
	}
	resolver, err := semantic.BuildProjectReferenceResolver(consumer)
	if err != nil {
		t.Fatal(err)
	}
	caller := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := caller.SetProjectIdentity(consumer.Identity()); err != nil {
		t.Fatal(err)
	}
	if err := caller.ImportReferencedUserTypeGraphFromResolver(resolver, "Lib", "Types", "Record"); err != nil {
		t.Fatal(err)
	}
	if err := caller.RegisterModule(&ast.Module{Name: "Client", Kind: ast.StandardModule, Declarations: []ast.Declaration{
		&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{{Name: "item", Type: &ast.TypeReference{Name: "Record"}}}},
	}}); err != nil {
		t.Fatal(err)
	}
	reference, err := caller.ReferenceModuleVariable("Client", "item")
	if err != nil {
		t.Fatal(err)
	}
	// The public bridge models VBA ByVal: read the source value and pass a
	// detached value, rather than attaching a ByRef storage reference.
	value, err := reference.cell.currentValue()
	if err != nil {
		t.Fatal(err)
	}
	result, err := target.InvokePublicProcedure("Api", "Echo", []ProjectProcedureArgument{{Value: value}})
	if err != nil {
		t.Fatal(err)
	}
	if result.Kind() != runtime.UserDefinedKind {
		t.Fatalf("Echo result kind = %s, want UDT", result.Kind())
	}
	identity, err := result.UserDefinedTypeIdentity()
	if err != nil {
		t.Fatal(err)
	}
	want := library.Identity() + ".types.record"
	if identity != want {
		t.Fatalf("Echo result identity = %q, want %q", identity, want)
	}
}

func TestInvokePublicProcedureRejectsReferencesOutsideNonMissingByRef(t *testing.T) {
	target := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := target.RegisterModule(&ast.Module{Name: "Api", Kind: ast.StandardModule, Declarations: []ast.Declaration{
		procedure("ConsumeValue", ast.SubProcedure, []*ast.Parameter{{Name: "value", Passing: ast.ByVal, Type: &ast.TypeReference{Name: "Long"}}}, nil, ""),
		procedure("ConsumeOptional", ast.SubProcedure, []*ast.Parameter{{Name: "value", Passing: ast.ByRef, Optional: true, Type: &ast.TypeReference{Name: "Variant", IsVariant: true}}}, nil, ""),
		procedure("ConsumeMany", ast.SubProcedure, []*ast.Parameter{{Name: "items", Passing: ast.ByVal, ParamArray: true, IsArray: true, Type: &ast.TypeReference{Name: "Variant", IsVariant: true}}}, nil, ""),
	}}); err != nil {
		t.Fatal(err)
	}
	caller := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := caller.DeclareVariable("value", runtime.Long(17)); err != nil {
		t.Fatal(err)
	}
	reference, err := caller.ReferenceVariable("value")
	if err != nil {
		t.Fatal(err)
	}

	cases := []struct {
		name string
		procedure string
		arguments []ProjectProcedureArgument
	}{
		{name: "ByVal", procedure: "ConsumeValue", arguments: []ProjectProcedureArgument{{Value: runtime.Long(99), Reference: reference}}},
		{name: "MissingOptional", procedure: "ConsumeOptional", arguments: []ProjectProcedureArgument{{Missing: true, Reference: reference}}},
		{name: "ParamArrayElement", procedure: "ConsumeMany", arguments: []ProjectProcedureArgument{{Value: runtime.Long(17), Reference: reference}}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := target.InvokePublicProcedure("Api", tc.procedure, tc.arguments); !errors.Is(err, ErrUnsupportedArgument) {
				t.Fatalf("InvokePublicProcedure error = %v, want ErrUnsupportedArgument", err)
			}
		})
	}
	value, err := caller.Variables.Get("value")
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := value.Int64(); got != 17 {
		t.Fatalf("caller value = %d after rejected calls, want 17", got)
	}
}

func TestInvokePublicProcedureRejectsPrivateProcedureAndInvalidByRef(t *testing.T) {
	target := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := target.RegisterModule(&ast.Module{Name: "Api", Kind: ast.StandardModule, Declarations: []ast.Declaration{
		func() *ast.ProcedureDeclaration {
			p := procedure("Hidden", ast.SubProcedure, nil, nil, "")
			p.Access = ast.PrivateAccess
			return p
		}(),
		procedure("NeedsRef", ast.SubProcedure, []*ast.Parameter{{Name: "value", Passing: ast.ByRef}}, nil, ""),
	}}); err != nil {
		t.Fatal(err)
	}
	if _, err := target.InvokePublicProcedure("Api", "Hidden", nil); !errors.Is(err, ErrMemberNotAccessible) {
		t.Fatalf("Private procedure error = %v, want ErrMemberNotAccessible", err)
	}
	if _, err := target.InvokePublicProcedure("Api", "NeedsRef", []ProjectProcedureArgument{{Value: runtime.Long(1)}}); !errors.Is(err, ErrUnsupportedArgument) {
		t.Fatalf("ByRef value argument error = %v, want ErrUnsupportedArgument", err)
	}
	if _, err := target.InvokePublicProcedure("Api", "Missing", nil); !errors.Is(err, ErrUnknownProcedure) {
		t.Fatalf("missing procedure error = %v, want ErrUnknownProcedure", err)
	}
	privateModule := &ast.Module{
		Name: "PrivateApi", Kind: ast.StandardModule,
		Options:      []*ast.OptionStatement{{Name: "Private", Value: &ast.IdentifierExpression{Name: "Module"}}},
		Declarations: []ast.Declaration{procedure("VisibleInSource", ast.SubProcedure, nil, nil, "")},
	}
	if err := target.RegisterModule(privateModule); err != nil {
		t.Fatal(err)
	}
	if _, err := target.InvokePublicProcedure("PrivateApi", "VisibleInSource", nil); !errors.Is(err, ErrMemberNotAccessible) {
		t.Fatalf("Option Private Module call error = %v, want ErrMemberNotAccessible", err)
	}
}

func TestRegisterProjectReferenceRoutesAndSharesExecutionCoordinator(t *testing.T) {
	target := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := target.RegisterModule(&ast.Module{Name: "Api", Kind: ast.StandardModule, Declarations: []ast.Declaration{
		procedure("Answer", ast.FunctionProcedure, nil, &ast.TypeReference{Name: "Long"}, "Answer = 42"),
	}}); err != nil {
		t.Fatal(err)
	}
	caller := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := caller.RegisterProjectReference("Lib", target); err != nil {
		t.Fatal(err)
	}
	if caller.projectExecution != target.projectExecution {
		t.Fatal("caller and target do not share the project execution coordinator")
	}
	grandchild := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := target.RegisterProjectReference("Nested", grandchild); err != nil {
		t.Fatal(err)
	}
	if grandchild.projectExecution != caller.projectExecution {
		t.Fatal("nested referenced project did not join the shared coordinator")
	}
	result, err := caller.InvokeReferencedPublicProcedure("lib", "Api", "Answer", nil)
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := result.Int64(); got != 42 {
		t.Fatalf("referenced project result = %d, want 42", got)
	}
	if err := caller.RegisterProjectReference("LIB", target); !errors.Is(err, ErrAmbiguousProcedure) {
		t.Fatalf("duplicate alias error = %v, want ErrAmbiguousProcedure", err)
	}
	if _, err := caller.InvokeReferencedPublicProcedure("Missing", "Api", "Answer", nil); !errors.Is(err, ErrUnknownProcedure) {
		t.Fatalf("unknown alias error = %v, want ErrUnknownProcedure", err)
	}
}


func TestSourceLevelTransitiveProjectQualifiedCallPreservesByRefAndProjectScope(t *testing.T) {
	third := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := third.RegisterModule(&ast.Module{Name: "Api", Kind: ast.StandardModule, Declarations: []ast.Declaration{
		&ast.VariableDeclaration{Access: ast.PublicAccess, Variables: []*ast.VariableDeclarator{{Name: "Calls", Type: &ast.TypeReference{Name: "Long"}}}},
		procedure("Bump", ast.FunctionProcedure,
			[]*ast.Parameter{{Name: "value", Passing: ast.ByRef, Type: &ast.TypeReference{Name: "Long"}}},
			&ast.TypeReference{Name: "Long"},
			"value = value + 1\nCalls = Calls + 1\nBump = value"),
	}}); err != nil {
		t.Fatal(err)
	}

	second := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := second.RegisterProjectReference("ThirdAlias", third); err != nil {
		t.Fatal(err)
	}
	caller := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := caller.RegisterProjectReference("SecondAlias", second); err != nil {
		t.Fatal(err)
	}
	if caller.projectExecution != second.projectExecution || second.projectExecution != third.projectExecution {
		t.Fatal("transitive project contexts do not share one execution coordinator")
	}

	client := &ast.Module{Name: "Client", Kind: ast.StandardModule, Declarations: []ast.Declaration{
		&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{{Name: "Counter", Type: &ast.TypeReference{Name: "Long"}}}},
		procedure("Run", ast.FunctionProcedure, nil, &ast.TypeReference{Name: "Long"},
			"Run = SecondAlias.ThirdAlias.Api.Bump(Counter)"),
	}}
	if err := caller.RegisterModule(client); err != nil {
		t.Fatal(err)
	}

	result, err := caller.Evaluate(parseExpressionForContext("Run()"))
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := result.Int64(); got != 1 {
		t.Fatalf("Run result = %d, want 1", got)
	}
	counter, _ := caller.modules["client"].variables.Get("Counter")
	if got, _ := counter.Int64(); got != 1 {
		t.Fatalf("caller Counter = %d, want ByRef write-through value 1", got)
	}
	calls, _ := third.modules["api"].variables.Get("Calls")
	if got, _ := calls.Int64(); got != 1 {
		t.Fatalf("terminal project Calls = %d, want 1", got)
	}
}

func TestResolveReferencedProjectPathRejectsRuntimeReferenceCycle(t *testing.T) {
	first := NewEvaluationContext(semantic.ModuleOptions{})
	second := NewEvaluationContext(semantic.ModuleOptions{})
	third := NewEvaluationContext(semantic.ModuleOptions{})
	if err := first.RegisterProjectReference("Second", second); err != nil {
		t.Fatal(err)
	}
	if err := second.RegisterProjectReference("Third", third); err != nil {
		t.Fatal(err)
	}
	if err := third.RegisterProjectReference("First", first); err != nil {
		t.Fatal(err)
	}
	if _, err := first.resolveReferencedProjectPath([]string{"Second", "Third", "First"}); !errors.Is(err, semantic.ErrCyclicProjectReference) {
		t.Fatalf("runtime path error = %v, want semantic.ErrCyclicProjectReference", err)
	}
}

func TestProjectExecutionCoordinatorEnforcesSharedCallDepth(t *testing.T) {
	coordinator := NewProjectExecutionCoordinator()
	target := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := target.RegisterModule(&ast.Module{Name: "Api", Kind: ast.StandardModule, Declarations: []ast.Declaration{
		procedure("Answer", ast.FunctionProcedure, nil, &ast.TypeReference{Name: "Long"}, "Answer = 42"),
	}}); err != nil {
		t.Fatal(err)
	}
	if err := target.UseProjectExecutionCoordinator(coordinator); err != nil {
		t.Fatal(err)
	}
	entries := make([]*projectExecutionFrame, 0, maxProcedureCallDepth)
	for i := 0; i < maxProcedureCallDepth; i++ {
		entry, err := coordinator.enter(runtime.ErrorFrame{Module: "Caller", Procedure: "Nested"}, nil)
		if err != nil {
			t.Fatalf("enter frame %d: %v", i, err)
		}
		entries = append(entries, entry)
	}
	if _, err := target.InvokePublicProcedure("Api", "Answer", nil); !errors.Is(err, ErrProcedureDepth) {
		t.Fatalf("shared depth error = %v, want ErrProcedureDepth", err)
	}
	for i := len(entries) - 1; i >= 0; i-- {
		coordinator.leave(entries[i])
	}
	if got := coordinator.depth(); got != 0 {
		t.Fatalf("coordinator depth after unwind = %d, want 0", got)
	}
}

func TestSourceLevelProjectQualifiedCallPreservesCallerByRefAndTargetScope(t *testing.T) {
	target := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := target.RegisterModule(&ast.Module{Name: "Api", Kind: ast.StandardModule, Declarations: []ast.Declaration{
		&ast.VariableDeclaration{Access: ast.PublicAccess, Variables: []*ast.VariableDeclarator{{Name: "Calls", Type: &ast.TypeReference{Name: "Long"}}}},
		procedure("Bump", ast.FunctionProcedure, []*ast.Parameter{{Name: "value", Passing: ast.ByRef, Type: &ast.TypeReference{Name: "Long"}}}, &ast.TypeReference{Name: "Long"}, "value = value + 1\nCalls = Calls + 1\nBump = value"),
	}}); err != nil {
		t.Fatal(err)
	}

	caller := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := caller.RegisterProjectReference("Lib", target); err != nil {
		t.Fatal(err)
	}
	client := &ast.Module{Name: "Client", Kind: ast.StandardModule, Declarations: []ast.Declaration{
		&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{{Name: "Counter", Type: &ast.TypeReference{Name: "Long"}}}},
		procedure("Run", ast.FunctionProcedure, nil, &ast.TypeReference{Name: "Long"}, "Run = Lib.Api.Bump(Counter)"),
	}}
	if err := caller.RegisterModule(client); err != nil {
		t.Fatal(err)
	}
	result, err := caller.Evaluate(parseExpressionForContext("Run()"))
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := result.Int64(); got != 1 {
		t.Fatalf("Run result = %d, want 1", got)
	}
	counter, _ := caller.modules["client"].variables.Get("Counter")
	if got, _ := counter.Int64(); got != 1 {
		t.Fatalf("caller Counter = %d, want ByRef write-through value 1", got)
	}
	calls, _ := target.modules["api"].variables.Get("Calls")
	if got, _ := calls.Int64(); got != 1 {
		t.Fatalf("target project Calls = %d, want 1", got)
	}
}

func TestSourceLevelProjectQualifiedCallRejectsPrivateExports(t *testing.T) {
	target := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	privateProcedure := procedure("Hidden", ast.FunctionProcedure, nil, &ast.TypeReference{Name: "Long"}, "Hidden = 7")
	privateProcedure.Access = ast.PrivateAccess
	if err := target.RegisterModule(&ast.Module{Name: "Api", Kind: ast.StandardModule, Declarations: []ast.Declaration{privateProcedure}}); err != nil {
		t.Fatal(err)
	}
	caller := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := caller.RegisterProjectReference("Lib", target); err != nil {
		t.Fatal(err)
	}
	if _, err := caller.Evaluate(parseExpressionForContext("Lib.Api.Hidden()")); !errors.Is(err, ErrMemberNotAccessible) {
		t.Fatalf("Private project procedure error = %v, want ErrMemberNotAccessible", err)
	}

	privateModule := &ast.Module{Name: "PrivateApi", Kind: ast.StandardModule,
		Options:      []*ast.OptionStatement{{Name: "Private", Value: &ast.IdentifierExpression{Name: "Module"}}},
		Declarations: []ast.Declaration{procedure("Visible", ast.FunctionProcedure, nil, &ast.TypeReference{Name: "Long"}, "Visible = 9")},
	}
	if err := target.RegisterModule(privateModule); err != nil {
		t.Fatal(err)
	}
	if _, err := caller.Evaluate(parseExpressionForContext("Lib.PrivateApi.Visible()")); !errors.Is(err, ErrMemberNotAccessible) {
		t.Fatalf("Option Private Module error = %v, want ErrMemberNotAccessible", err)
	}
}

func TestSourceLevelProjectQualifiedCallsPreserveForeignUDTIdentity(t *testing.T) {
	library, err := project.New("UDTCallLibrary")
	if err != nil {
		t.Fatal(err)
	}
	library.GUID = "{UDT-CALL-LIBRARY}"
	typesModule := &ast.Module{
		Name: "Types", Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			&ast.UserTypeDeclaration{
				Name: "Record", Access: ast.PublicAccess,
				Fields: []*ast.VariableDeclarator{{Name: "Count", Type: &ast.TypeReference{Name: "Long"}}},
			},
		},
	}
	apiModule := &ast.Module{
		Name: "Api", Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			procedure("Increment", ast.SubProcedure,
				[]*ast.Parameter{{Name: "item", Passing: ast.ByRef, Type: &ast.TypeReference{Name: "Record"}}},
				nil, "item.Count = item.Count + 1"),
			procedure("CopyRecord", ast.FunctionProcedure,
				[]*ast.Parameter{{Name: "value", Passing: ast.ByVal, Type: &ast.TypeReference{Name: "Record"}}},
				&ast.TypeReference{Name: "Record"}, "CopyRecord = value"),
		},
	}
	if _, err := library.AddModule(typesModule, "Types.bas"); err != nil {
		t.Fatal(err)
	}
	if _, err := library.AddModule(apiModule, "Api.bas"); err != nil {
		t.Fatal(err)
	}

	target := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := target.SetProjectIdentity(library.Identity()); err != nil {
		t.Fatal(err)
	}
	if err := target.RegisterModule(typesModule); err != nil {
		t.Fatal(err)
	}
	if err := target.RegisterModule(apiModule); err != nil {
		t.Fatal(err)
	}

	consumer, err := project.New("UDTCallConsumer")
	if err != nil {
		t.Fatal(err)
	}
	if err := consumer.AddProjectReference("Lib", library); err != nil {
		t.Fatal(err)
	}
	resolver, err := semantic.BuildProjectReferenceResolver(consumer)
	if err != nil {
		t.Fatal(err)
	}
	caller := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := caller.SetProjectIdentity(consumer.Identity()); err != nil {
		t.Fatal(err)
	}
	if err := caller.ImportReferencedUserTypeGraphFromResolver(resolver, "Lib", "Types", "Record"); err != nil {
		t.Fatalf("import referenced UDT declaration graph: %v", err)
	}
	if err := caller.RegisterProjectReference("Lib", target); err != nil {
		t.Fatal(err)
	}
	clientModule := &ast.Module{
		Name: "Client", Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{
				{Name: "source", Type: &ast.TypeReference{Name: "Record"}},
				{Name: "copy", Type: &ast.TypeReference{Name: "Record"}},
			}},
			procedure("Run", ast.SubProcedure, nil, nil,
				"Lib.Api.Increment(source)\ncopy = Lib.Api.CopyRecord(source)\ncopy.Count = copy.Count + 10"),
		},
	}
	if err := caller.RegisterModule(clientModule); err != nil {
		t.Fatal(err)
	}
	if err := caller.ExecuteModule("Client", parseStatementsForContext("source.Count = 4\nRun()")); err != nil {
		t.Fatalf("execute source-level foreign UDT call chain: %v", err)
	}

	for _, tc := range []struct {
		name string
		want int64
	}{
		{"source", 5},
		{"copy", 15},
	} {
		value, getErr := caller.modules["client"].variables.Get(tc.name)
		if getErr != nil {
			t.Fatal(getErr)
		}
		count, fieldErr := value.Field("Count")
		if fieldErr != nil {
			t.Fatalf("%s.Count: %v", tc.name, fieldErr)
		}
		if got, _ := count.Int64(); got != tc.want {
			t.Errorf("%s.Count = %v, want %d", tc.name, count, tc.want)
		}
		identity, identityErr := value.UserDefinedTypeIdentity()
		wantIdentity := library.Identity() + ".types.record"
		if identityErr != nil || identity != wantIdentity {
			t.Errorf("%s UDT identity = %q, err = %v; want %q", tc.name, identity, identityErr, wantIdentity)
		}
	}
}

func TestSourceLevelProjectQualifiedCallsSupportAtoBtoAAndSameModuleNames(t *testing.T) {
	projectA := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	projectB := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})

	// Both projects deliberately export a module named Api. The qualified
	// alias, not the module/procedure name, determines the execution context.
	if err := projectA.RegisterModule(&ast.Module{Name: "Api", Kind: ast.StandardModule, Declarations: []ast.Declaration{
		procedure("Leaf", ast.FunctionProcedure, nil, &ast.TypeReference{Name: "Long"}, "Leaf = 41"),
	}}); err != nil {
		t.Fatal(err)
	}
	if err := projectB.RegisterModule(&ast.Module{Name: "Api", Kind: ast.StandardModule, Declarations: []ast.Declaration{
		procedure("Middle", ast.FunctionProcedure, nil, &ast.TypeReference{Name: "Long"}, "Middle = Root.Api.Leaf() + 1"),
	}}); err != nil {
		t.Fatal(err)
	}
	if err := projectA.RegisterModule(&ast.Module{Name: "Client", Kind: ast.StandardModule, Declarations: []ast.Declaration{
		procedure("Run", ast.FunctionProcedure, nil, &ast.TypeReference{Name: "Long"}, "Run = Lib.Api.Middle()"),
	}}); err != nil {
		t.Fatal(err)
	}
	if err := projectA.RegisterProjectReference("Lib", projectB); err != nil {
		t.Fatal(err)
	}
	if err := projectB.RegisterProjectReference("Root", projectA); err != nil {
		t.Fatal(err)
	}

	result, err := projectA.Evaluate(parseExpressionForContext("Run()"))
	if err != nil {
		t.Fatalf("execute A -> B -> A source call: %v", err)
	}
	if got, _ := result.Int64(); got != 42 {
		t.Fatalf("nested project result = %d, want 42", got)
	}
	if got := projectA.projectExecution.depth(); got != 0 {
		t.Fatalf("shared project call depth after nested return = %d, want 0", got)
	}
	if got := len(projectA.callStack); got != 0 {
		t.Fatalf("project A call stack after nested return has %d frames, want 0", got)
	}
	if got := len(projectB.callStack); got != 0 {
		t.Fatalf("project B call stack after nested return has %d frames, want 0", got)
	}
}

func TestSourceLevelProjectQualifiedRuntimeErrorUnwindsAndAllowsNextCall(t *testing.T) {
	target := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := target.RegisterModule(&ast.Module{Name: "Api", Kind: ast.StandardModule, Declarations: []ast.Declaration{
		procedure("Fail", ast.FunctionProcedure, nil, &ast.TypeReference{Name: "Long"}, "Fail = 1 / 0"),
		procedure("Answer", ast.FunctionProcedure, nil, &ast.TypeReference{Name: "Long"}, "Answer = 42"),
	}}); err != nil {
		t.Fatal(err)
	}
	caller := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := caller.RegisterProjectReference("Lib", target); err != nil {
		t.Fatal(err)
	}
	if _, err := caller.Evaluate(parseExpressionForContext("Lib.Api.Fail()")); err == nil {
		t.Fatal("expected target project runtime error")
	}
	if got := caller.projectExecution.depth(); got != 0 {
		t.Fatalf("shared call depth after runtime error = %d, want 0", got)
	}
	if got := len(caller.callStack); got != 0 {
		t.Fatalf("caller call stack after runtime error has %d frames, want 0", got)
	}
	if got := len(target.callStack); got != 0 {
		t.Fatalf("target call stack after runtime error has %d frames, want 0", got)
	}
	result, err := caller.Evaluate(parseExpressionForContext("Lib.Api.Answer()"))
	if err != nil {
		t.Fatalf("normal call after target runtime error: %v", err)
	}
	if got, _ := result.Int64(); got != 42 {
		t.Fatalf("normal call after error = %d, want 42", got)
	}
	if got := caller.projectExecution.depth(); got != 0 {
		t.Fatalf("shared call depth after recovery call = %d, want 0", got)
	}
}

func TestSourceLevelProjectQualifiedCallsReuseNamedOptionalAndParamArrayBinding(t *testing.T) {
	target := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	named := procedure("Named", ast.FunctionProcedure, []*ast.Parameter{
		{Name: "left", Passing: ast.ByVal, Type: &ast.TypeReference{Name: "Long"}},
		{Name: "right", Passing: ast.ByVal, Type: &ast.TypeReference{Name: "Long"}},
	}, &ast.TypeReference{Name: "Long"}, "Named = left * 10 + right")
	optionalProbe := procedure("OptionalProbe", ast.FunctionProcedure, []*ast.Parameter{
		{Name: "first", Passing: ast.ByVal, Type: &ast.TypeReference{Name: "Long"}},
		{Name: "value", Passing: ast.ByVal, Optional: true, Type: &ast.TypeReference{Name: "Variant", IsVariant: true}},
	}, nil, "OptionalProbe = IsMissing(value)")
	probe := procedure("Probe", ast.FunctionProcedure, []*ast.Parameter{
		{Name: "first", Passing: ast.ByVal, Type: &ast.TypeReference{Name: "Long"}},
		{Name: "rest", Passing: ast.ByVal, ParamArray: true, IsArray: true, Type: &ast.TypeReference{Name: "Variant", IsVariant: true}},
	}, &ast.TypeReference{Name: "Long"}, "Probe = first + rest(0) + rest(1)")
	if err := target.RegisterModule(&ast.Module{Name: "Api", Kind: ast.StandardModule, Declarations: []ast.Declaration{named, optionalProbe, probe}}); err != nil {
		t.Fatal(err)
	}
	caller := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := caller.RegisterProjectReference("Lib", target); err != nil {
		t.Fatal(err)
	}

	namedResult, err := caller.Evaluate(parseExpressionForContext("Lib.Api.Named(right:=4, left:=3)"))
	if err != nil {
		t.Fatalf("cross-project named argument call: %v", err)
	}
	if got, _ := namedResult.Int64(); got != 34 {
		t.Fatalf("named argument result = %d, want 34", got)
	}

	optionalResult, err := caller.Evaluate(parseExpressionForContext("Lib.Api.OptionalProbe(10)"))
	if err != nil {
		t.Fatalf("cross-project omitted Optional Variant call: %v", err)
	}
	if got, _ := optionalResult.Bool(); !got {
		t.Fatalf("omitted Optional Variant IsMissing = %v, want True", optionalResult)
	}
	explicitEmptyResult, err := caller.Evaluate(parseExpressionForContext("Lib.Api.OptionalProbe(10, Empty)"))
	if err != nil {
		t.Fatalf("cross-project explicit Empty Optional Variant call: %v", err)
	}
	if got, _ := explicitEmptyResult.Bool(); got {
		t.Fatalf("explicit Empty Optional Variant IsMissing = %v, want False", explicitEmptyResult)
	}

	paramArrayResult, err := caller.Evaluate(parseExpressionForContext("Lib.Api.Probe(10, 2, 3)"))
	if err != nil {
		t.Fatalf("cross-project ParamArray call: %v", err)
	}
	if got, _ := paramArrayResult.Int64(); got != 15 {
		t.Fatalf("ParamArray result = %d, want 15", got)
	}
	if got := caller.projectExecution.depth(); got != 0 {
		t.Fatalf("shared call depth after argument binding = %d, want 0", got)
	}
}

func TestProjectReferenceGraphFreezesAfterFirstExecution(t *testing.T) {
	target := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := target.RegisterModule(&ast.Module{Name: "Api", Kind: ast.StandardModule, Declarations: []ast.Declaration{
		procedure("Answer", ast.FunctionProcedure, nil, &ast.TypeReference{Name: "Long"}, "Answer = 42"),
	}}); err != nil {
		t.Fatal(err)
	}
	caller := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := caller.RegisterProjectReference("Lib", target); err != nil {
		t.Fatal(err)
	}
	// Multiple aliases may refer to the same project while the graph is still
	// being assembled. They share one coordinator and one execution identity.
	if err := caller.RegisterProjectReference("Library", target); err != nil {
		t.Fatalf("register second alias before execution: %v", err)
	}
	if caller.projectExecution != target.projectExecution {
		t.Fatal("aliases to the same project do not share a coordinator")
	}
	if _, err := caller.Evaluate(parseExpressionForContext("Lib.Api.Answer()")); err != nil {
		t.Fatal(err)
	}

	late := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := caller.RegisterProjectReference("Late", late); !errors.Is(err, ErrProjectReferencesFrozen) {
		t.Fatalf("late reference registration error = %v, want ErrProjectReferencesFrozen", err)
	}
	if _, exists := caller.projectReferences["late"]; exists {
		t.Fatal("failed late registration mutated the project reference graph")
	}
	if err := target.RegisterProjectReference("Late", late); !errors.Is(err, ErrProjectReferencesFrozen) {
		t.Fatalf("target late reference registration error = %v, want ErrProjectReferencesFrozen", err)
	}
	if err := caller.UseProjectExecutionCoordinator(NewProjectExecutionCoordinator()); !errors.Is(err, ErrResetDuringExecution) {
		t.Fatalf("coordinator replacement after execution error = %v, want ErrResetDuringExecution", err)
	}
	if !caller.projectExecution.isFrozen() || !target.projectExecution.isFrozen() {
		t.Fatal("first execution did not freeze the shared project graph")
	}
	if got := caller.projectExecution.depth(); got != 0 {
		t.Fatalf("coordinator depth after completed call = %d, want 0", got)
	}
}

func TestRegisterProjectReferenceRejectsPreviouslyExecutedTargetWithoutMutation(t *testing.T) {
	target := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := target.RegisterModule(&ast.Module{Name: "Api", Kind: ast.StandardModule, Declarations: []ast.Declaration{
		procedure("Answer", ast.FunctionProcedure, nil, &ast.TypeReference{Name: "Long"}, "Answer = 42"),
	}}); err != nil {
		t.Fatal(err)
	}
	if _, err := target.Evaluate(parseExpressionForContext("Api.Answer()")); err != nil {
		t.Fatal(err)
	}

	caller := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := caller.RegisterProjectReference("Lib", target); !errors.Is(err, ErrResetDuringExecution) {
		t.Fatalf("joining previously executed target error = %v, want ErrResetDuringExecution", err)
	}
	if len(caller.projectReferences) != 0 {
		t.Fatalf("failed graph merge registered %d references, want none", len(caller.projectReferences))
	}
	if caller.projectExecution == target.projectExecution {
		t.Fatal("failed graph merge unexpectedly replaced caller coordinator")
	}
}

func TestCrossProjectPanicRestoresEveryExecutionFrame(t *testing.T) {
	caller := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	target := NewEvaluationContext(semantic.ModuleOptions{Explicit: false})
	if err := target.RegisterBuiltinFunction("InjectedPanic", func([]runtime.Variant) (runtime.Variant, error) {
		panic("injected interpreter panic")
	}); err != nil {
		t.Fatal(err)
	}
	if err := target.RegisterModule(&ast.Module{Name: "Api", Kind: ast.StandardModule, Declarations: []ast.Declaration{
		procedure("Boom", ast.FunctionProcedure, nil, &ast.TypeReference{Name: "Long"}, "Boom = InjectedPanic()"),
	}}); err != nil {
		t.Fatal(err)
	}
	if err := caller.RegisterModule(&ast.Module{Name: "Client", Kind: ast.StandardModule, Declarations: []ast.Declaration{
		procedure("Run", ast.FunctionProcedure, nil, &ast.TypeReference{Name: "Long"}, "Run = Lib.Api.Boom()"),
	}}); err != nil {
		t.Fatal(err)
	}
	if err := caller.RegisterProjectReference("Lib", target); err != nil {
		t.Fatal(err)
	}

	callerVariables, targetVariables := caller.Variables, target.Variables
	callerOptions, targetOptions := caller.Options, target.Options
	func() {
		defer func() {
			if recovered := recover(); recovered != "injected interpreter panic" {
				t.Fatalf("panic = %v, want injected interpreter panic", recovered)
			}
		}()
		_, _ = caller.Evaluate(parseExpressionForContext("Run()"))
	}()

	for name, context := range map[string]*EvaluationContext{"caller": caller, "target": target} {
		if context.callDepth != 0 || context.executeDepth != 0 {
			t.Errorf("%s depths after panic = call:%d execute:%d, want 0/0", name, context.callDepth, context.executeDepth)
		}
		if len(context.callStack) != 0 {
			t.Errorf("%s call stack after panic has %d frames, want 0", name, len(context.callStack))
		}
		if context.currentModule != nil || context.currentStaticLocals != nil || context.currentProcedureStatic {
			t.Errorf("%s module/static frame leaked after panic", name)
		}
		if context.resumeState.resumeNext || context.resumeState.errorLabel != "" || context.resumeState.handlerActive || context.resumeState.index != 0 {
			t.Errorf("%s error-handler state leaked after panic", name)
		}
	}
	if caller.Variables != callerVariables || target.Variables != targetVariables {
		t.Fatal("Variables environment was not restored after cross-project panic")
	}
	if caller.Options != callerOptions || target.Options != targetOptions {
		t.Fatal("module Options were not restored after cross-project panic")
	}
	if got := caller.projectExecution.depth(); got != 0 {
		t.Fatalf("shared coordinator depth after panic = %d, want 0", got)
	}
	if frames := caller.projectExecution.snapshot(); len(frames) != 0 {
		t.Fatalf("shared coordinator retained %d error frames after panic", len(frames))
	}
}

func TestCoordinatorRebindingValidatesWholeReferenceGraphBeforeMutation(t *testing.T) {
	root := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	child := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := child.RegisterModule(&ast.Module{Name: "Api", Kind: ast.StandardModule, Declarations: []ast.Declaration{
		procedure("Answer", ast.FunctionProcedure, nil, &ast.TypeReference{Name: "Long"}, "Answer = 42"),
	}}); err != nil {
		t.Fatal(err)
	}
	if _, err := child.Evaluate(parseExpressionForContext("Api.Answer()")); err != nil {
		t.Fatal(err)
	}
	root.projectReferences = map[string]*EvaluationContext{"child": child}
	rootCoordinator, childCoordinator := root.projectExecution, child.projectExecution
	replacement := NewProjectExecutionCoordinator()
	if err := root.UseProjectExecutionCoordinator(replacement); !errors.Is(err, ErrResetDuringExecution) {
		t.Fatalf("rebind graph containing executed child error = %v, want ErrResetDuringExecution", err)
	}
	if root.projectExecution != rootCoordinator {
		t.Fatal("root coordinator changed despite graph validation failure")
	}
	if child.projectExecution != childCoordinator {
		t.Fatal("child coordinator changed despite graph validation failure")
	}
}

func TestCrossProjectErrorFrameSnapshotPreservesNestedCallOrder(t *testing.T) {
	caller := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	target := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	var captured []runtime.ErrorFrame
	if err := target.RegisterBuiltinFunction("CaptureFramesAndFail", func([]runtime.Variant) (runtime.Variant, error) {
		captured = caller.projectExecution.snapshotFor(target.activeProjectFrame)
		return runtime.Variant{}, errors.New("injected target failure")
	}); err != nil {
		t.Fatal(err)
	}
	if err := target.RegisterModule(&ast.Module{Name: "Api", Kind: ast.StandardModule, Declarations: []ast.Declaration{
		procedure("Fail", ast.FunctionProcedure, nil, &ast.TypeReference{Name: "Long"}, "Fail = CaptureFramesAndFail()"),
	}}); err != nil {
		t.Fatal(err)
	}
	if err := caller.RegisterModule(&ast.Module{Name: "Client", Kind: ast.StandardModule, Declarations: []ast.Declaration{
		procedure("Run", ast.FunctionProcedure, nil, &ast.TypeReference{Name: "Long"}, "Run = lIb.aPi.Fail()"),
	}}); err != nil {
		t.Fatal(err)
	}
	if err := caller.RegisterProjectReference("Lib", target); err != nil {
		t.Fatal(err)
	}

	_, err := caller.Evaluate(parseExpressionForContext("Run()"))
	if err == nil {
		t.Fatal("expected injected target failure")
	}
	if len(captured) != 2 {
		t.Fatalf("captured %d error frames, want caller and target frames: %+v", len(captured), captured)
	}
	if captured[0].Module != "Client" || captured[0].Procedure != "Run" {
		t.Errorf("outer error frame = %s.%s, want Client.Run", captured[0].Module, captured[0].Procedure)
	}
	if captured[1].Module != "Api" || captured[1].Procedure != "Fail" {
		t.Errorf("inner error frame = %s.%s, want Api.Fail", captured[1].Module, captured[1].Procedure)
	}
	if got := caller.projectExecution.depth(); got != 0 {
		t.Errorf("coordinator depth after propagated error = %d, want 0", got)
	}
	if frames := caller.projectExecution.snapshot(); len(frames) != 0 {
		t.Errorf("coordinator retained %d frames after propagated error", len(frames))
	}
}

func TestCrossProjectByValVariantArrayIsIsolatedFromCaller(t *testing.T) {
	target := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := target.RegisterModule(&ast.Module{Name: "Api", Kind: ast.StandardModule, Declarations: []ast.Declaration{
		procedure("Mutate", ast.SubProcedure, []*ast.Parameter{
			{Name: "items", Passing: ast.ByVal, Type: &ast.TypeReference{Name: "Variant", IsVariant: true}},
		}, nil, "items(0) = items(0) + 10"),
	}}); err != nil {
		t.Fatal(err)
	}
	caller := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := caller.RegisterProjectReference("Lib", target); err != nil {
		t.Fatal(err)
	}
	if err := caller.RegisterModule(&ast.Module{Name: "Client", Kind: ast.StandardModule, Declarations: []ast.Declaration{
		&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{
			{Name: "payload", Type: &ast.TypeReference{Name: "Variant", IsVariant: true}},
		}},
		procedure("Run", ast.SubProcedure, nil, nil, "Lib.Api.Mutate(payload)"),
	}}); err != nil {
		t.Fatal(err)
	}
	if err := caller.ExecuteModule("Client", parseStatementsForContext(`payload = Array(1, 2)
Run()`)); err != nil {
		t.Fatalf("execute cross-project ByVal Variant array call: %v", err)
	}
	value, err := caller.modules["client"].variables.Get("payload")
	if err != nil {
		t.Fatal(err)
	}
	first, err := value.ArrayAt([]int64{0})
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := first.Int64(); got != 1 {
		t.Fatalf("caller payload(0) = %d, want 1 after callee ByVal mutation", got)
	}
}

func TestSourceLevelCrossProjectByRefArrayAndElementWriteBack(t *testing.T) {
	target := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	arrayParameter := &ast.Parameter{
		Name: "items", Passing: ast.ByRef, Type: &ast.TypeReference{Name: "Long"},
		Dimensions: []*ast.ArrayBound{{Upper: parseExpressionForContext("2")}},
	}
	if err := target.RegisterModule(&ast.Module{Name: "Api", Kind: ast.StandardModule, Declarations: []ast.Declaration{
		procedure("MutateArray", ast.SubProcedure, []*ast.Parameter{arrayParameter}, nil,
			"items(0) = items(0) + 10\nitems(2) = items(2) + 20"),
		procedure("Increment", ast.SubProcedure, []*ast.Parameter{
			{Name: "value", Passing: ast.ByRef, Type: &ast.TypeReference{Name: "Long"}},
		}, nil, "value = value + 1"),
	}}); err != nil {
		t.Fatal(err)
	}

	caller := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := caller.RegisterProjectReference("Lib", target); err != nil {
		t.Fatal(err)
	}
	arrayDeclaration := &ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{{
		Name: "payload", Type: &ast.TypeReference{Name: "Long"}, IsArray: true,
		Dimensions: []*ast.ArrayBound{{Upper: parseExpressionForContext("2")}},
	}}}
	if err := caller.RegisterModule(&ast.Module{Name: "Client", Kind: ast.StandardModule, Declarations: []ast.Declaration{
		arrayDeclaration,
		procedure("Run", ast.SubProcedure, nil, nil,
			"payload(0) = 1\npayload(1) = 5\npayload(2) = 7\nCall Lib.Api.MutateArray(payload)\nCall Lib.Api.Increment(payload(1))"),
	}}); err != nil {
		t.Fatal(err)
	}
	if err := caller.ExecuteModule("Client", parseStatementsForContext("Run()")); err != nil {
		t.Fatalf("execute cross-project array ByRef chain: %v", err)
	}
	payload, err := caller.modules["client"].variables.Get("payload")
	if err != nil {
		t.Fatal(err)
	}
	for index, want := range []int64{11, 6, 27} {
		value, valueErr := payload.ArrayAt([]int64{int64(index)})
		if valueErr != nil {
			t.Fatal(valueErr)
		}
		got, _ := value.Int64()
		if got != want {
			t.Errorf("payload(%d) = %d, want %d", index, got, want)
		}
	}
}

func TestSourceLevelCrossProjectParenthesizedArrayByRefIsRejected(t *testing.T) {
	target := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := target.RegisterModule(&ast.Module{Name: "Api", Kind: ast.StandardModule, Declarations: []ast.Declaration{
		procedure("Mutate", ast.SubProcedure, []*ast.Parameter{{
			Name: "items", Passing: ast.ByRef, Type: &ast.TypeReference{Name: "Long"},
			Dimensions: []*ast.ArrayBound{{Upper: parseExpressionForContext("1")}},
		}}, nil, "items(0) = 99"),
	}}); err != nil {
		t.Fatal(err)
	}
	caller := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := caller.RegisterProjectReference("Lib", target); err != nil {
		t.Fatal(err)
	}
	if err := caller.RegisterModule(&ast.Module{Name: "Client", Kind: ast.StandardModule, Declarations: []ast.Declaration{
		&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{{
			Name: "payload", Type: &ast.TypeReference{Name: "Long"}, IsArray: true,
			Dimensions: []*ast.ArrayBound{{Upper: parseExpressionForContext("1")}},
		}}},
		procedure("Run", ast.SubProcedure, nil, nil, "Call Lib.Api.Mutate((payload))"),
	}}); err != nil {
		t.Fatal(err)
	}
	if err := caller.ExecuteModule("Client", parseStatementsForContext("Run()")); !errors.Is(err, ErrUnsupportedArgument) {
		t.Fatalf("parenthesized whole-array ByRef error = %v, want ErrUnsupportedArgument", err)
	}
	payload, err := caller.modules["client"].variables.Get("payload")
	if err != nil {
		t.Fatal(err)
	}
	if payload.Kind() != runtime.ArrayKind {
		t.Fatalf("payload kind after rejected call = %s, want Array", payload.Kind())
	}
}

func TestSourceLevelCrossProjectDynamicArrayByRefForwardsAcrossProcedureFrames(t *testing.T) {
	target := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	arrayParameter := &ast.Parameter{
		Name: "items", Passing: ast.ByRef, Type: &ast.TypeReference{Name: "Long"},
		Dimensions: []*ast.ArrayBound{{Upper: parseExpressionForContext("3")}},
	}
	if err := target.RegisterModule(&ast.Module{Name: "Api", Kind: ast.StandardModule, Declarations: []ast.Declaration{
		procedure("Mutate", ast.SubProcedure, []*ast.Parameter{arrayParameter}, nil,
			"items(1) = items(1) + 10\nitems(3) = items(3) + 30"),
		procedure("Forward", ast.SubProcedure, []*ast.Parameter{{
			Name: "values", Passing: ast.ByRef, Type: &ast.TypeReference{Name: "Long"},
			Dimensions: []*ast.ArrayBound{{Upper: parseExpressionForContext("3")}},
		}}, nil, "Call Mutate(values)"),
	}}); err != nil {
		t.Fatal(err)
	}
	caller := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := caller.RegisterProjectReference("Lib", target); err != nil {
		t.Fatal(err)
	}
	if err := caller.RegisterModule(&ast.Module{Name: "Client", Kind: ast.StandardModule, Declarations: []ast.Declaration{
		&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{{
			Name: "payload", Type: &ast.TypeReference{Name: "Long"}, IsArray: true,
		}}},
		procedure("Run", ast.SubProcedure, nil, nil,
			"ReDim payload(1 To 3)\npayload(1) = 2\npayload(2) = 5\npayload(3) = 7\nCall Lib.Api.Forward(payload)"),
	}}); err != nil {
		t.Fatal(err)
	}
	if err := caller.ExecuteModule("Client", parseStatementsForContext("Run()")); err != nil {
		t.Fatalf("execute dynamic array ByRef forwarding: %v", err)
	}
	payload, err := caller.modules["client"].variables.Get("payload")
	if err != nil {
		t.Fatal(err)
	}
	for index, want := range map[int64]int64{1: 12, 2: 5, 3: 37} {
		value, valueErr := payload.ArrayAt([]int64{index})
		if valueErr != nil {
			t.Fatal(valueErr)
		}
		got, _ := value.Int64()
		if got != want {
			t.Errorf("payload(%d) = %d, want %d", index, got, want)
		}
	}
}

func TestSourceLevelCrossProjectArrayTypeMismatchDoesNotEnterCallee(t *testing.T) {
	target := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := target.RegisterModule(&ast.Module{Name: "Api", Kind: ast.StandardModule, Declarations: []ast.Declaration{
		&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{{
			Name: "Calls", Type: &ast.TypeReference{Name: "Long"},
		}}},
		procedure("Mutate", ast.SubProcedure, []*ast.Parameter{{
			Name: "items", Passing: ast.ByRef, Type: &ast.TypeReference{Name: "Long"},
			Dimensions: []*ast.ArrayBound{{Upper: parseExpressionForContext("1")}},
		}}, nil, "Calls = Calls + 1\nitems(0) = 99"),
	}}); err != nil {
		t.Fatal(err)
	}
	caller := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := caller.RegisterProjectReference("Lib", target); err != nil {
		t.Fatal(err)
	}
	if err := caller.RegisterModule(&ast.Module{Name: "Client", Kind: ast.StandardModule, Declarations: []ast.Declaration{
		&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{{
			Name: "payload", Type: &ast.TypeReference{Name: "String"}, IsArray: true,
			Dimensions: []*ast.ArrayBound{{Upper: parseExpressionForContext("1")}},
		}}},
		procedure("Run", ast.SubProcedure, nil, nil,
			"payload(0) = \"before\"\nCall Lib.Api.Mutate(payload)"),
	}}); err != nil {
		t.Fatal(err)
	}
	if err := caller.ExecuteModule("Client", parseStatementsForContext("Run()")); !errors.Is(err, ErrUnsupportedArgument) {
		t.Fatalf("cross-project mismatched array element type error = %v, want ErrUnsupportedArgument", err)
	}
	calls, err := target.modules["api"].variables.Get("Calls")
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := calls.Int64(); got != 0 {
		t.Fatalf("callee Calls = %d, want 0 because binding must fail before entering procedure", got)
	}
	payload, err := caller.modules["client"].variables.Get("payload")
	if err != nil {
		t.Fatal(err)
	}
	value, err := payload.ArrayAt([]int64{0})
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := value.Text(); got != "before" {
		t.Fatalf("caller payload(0) = %q, want before after rejected binding", got)
	}
}

func TestSourceLevelCrossProjectByRefMultidimensionalArrayPreservesNonZeroBounds(t *testing.T) {
	target := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	arrayParameter := &ast.Parameter{
		Name: "items", Passing: ast.ByRef, Type: &ast.TypeReference{Name: "Long"},
		Dimensions: []*ast.ArrayBound{
			{Lower: parseExpressionForContext("-1"), Upper: parseExpressionForContext("1")},
			{Lower: parseExpressionForContext("2"), Upper: parseExpressionForContext("3")},
		},
	}
	if err := target.RegisterModule(&ast.Module{Name: "Api", Kind: ast.StandardModule, Declarations: []ast.Declaration{
		procedure("Mutate", ast.SubProcedure, []*ast.Parameter{arrayParameter}, nil,
			"items(-1, 2) = items(-1, 2) + 10\nitems(1, 3) = items(1, 3) + 20"),
	}}); err != nil {
		t.Fatal(err)
	}
	caller := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := caller.RegisterProjectReference("Lib", target); err != nil {
		t.Fatal(err)
	}
	if err := caller.RegisterModule(&ast.Module{Name: "Client", Kind: ast.StandardModule, Declarations: []ast.Declaration{
		&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{{
			Name: "payload", Type: &ast.TypeReference{Name: "Long"}, IsArray: true,
		}}},
		procedure("Run", ast.SubProcedure, nil, nil,
			"ReDim payload(-1 To 1, 2 To 3)\npayload(-1, 2) = 5\npayload(1, 3) = 7\nCall Lib.Api.Mutate(payload)"),
	}}); err != nil {
		t.Fatal(err)
	}
	if err := caller.ExecuteModule("Client", parseStatementsForContext("Run()")); err != nil {
		t.Fatalf("execute cross-project two-dimensional ByRef array: %v", err)
	}
	payload, err := caller.modules["client"].variables.Get("payload")
	if err != nil {
		t.Fatal(err)
	}
	for _, check := range []struct {
		indices []int64
		want    int64
	}{{[]int64{-1, 2}, 15}, {[]int64{1, 3}, 27}} {
		value, valueErr := payload.ArrayAt(check.indices)
		if valueErr != nil {
			t.Fatal(valueErr)
		}
		if got, _ := value.Int64(); got != check.want {
			t.Errorf("payload%v = %d, want %d", check.indices, got, check.want)
		}
	}
}

func TestSourceLevelCrossProjectByRefArrayRankMismatchDoesNotEnterCallee(t *testing.T) {
	target := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := target.RegisterModule(&ast.Module{Name: "Api", Kind: ast.StandardModule, Declarations: []ast.Declaration{
		&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{{Name: "Calls", Type: &ast.TypeReference{Name: "Long"}}}},
		procedure("Mutate", ast.SubProcedure, []*ast.Parameter{{
			Name: "items", Passing: ast.ByRef, Type: &ast.TypeReference{Name: "Long"},
			Dimensions: []*ast.ArrayBound{
				{Upper: parseExpressionForContext("1")},
				{Upper: parseExpressionForContext("1")},
			},
		}}, nil, "Calls = Calls + 1\nitems(0, 0) = 99"),
	}}); err != nil {
		t.Fatal(err)
	}
	caller := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := caller.RegisterProjectReference("Lib", target); err != nil {
		t.Fatal(err)
	}
	if err := caller.RegisterModule(&ast.Module{Name: "Client", Kind: ast.StandardModule, Declarations: []ast.Declaration{
		&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{{
			Name: "payload", Type: &ast.TypeReference{Name: "Long"}, IsArray: true,
		}}},
		procedure("Run", ast.SubProcedure, nil, nil,
			"ReDim payload(0 To 1)\npayload(0) = 4\nCall Lib.Api.Mutate(payload)"),
	}}); err != nil {
		t.Fatal(err)
	}
	if err := caller.ExecuteModule("Client", parseStatementsForContext("Run()")); !errors.Is(err, ErrUnsupportedArgument) {
		t.Fatalf("array rank mismatch error = %v, want ErrUnsupportedArgument", err)
	}
	calls, err := target.modules["api"].variables.Get("Calls")
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := calls.Int64(); got != 0 {
		t.Fatalf("callee Calls = %d, want 0 because rank binding must fail before procedure entry", got)
	}
	payload, err := caller.modules["client"].variables.Get("payload")
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := payload.ArrayAt([]int64{0}); func() bool { n, _ := got.Int64(); return n != 4 }() {
		t.Fatalf("caller array changed after rejected rank binding: %v", got)
	}
}

func TestSourceLevelCrossProjectByRefUDTArrayPreservesForeignDeclarationIdentity(t *testing.T) {
	library, err := project.New("UDTArrayLibrary")
	if err != nil {
		t.Fatal(err)
	}
	library.GUID = "{UDT-ARRAY-LIBRARY}"
	typeModule := &ast.Module{Name: "Types", Kind: ast.StandardModule, Declarations: []ast.Declaration{
		&ast.UserTypeDeclaration{Access: ast.PublicAccess, Name: "Record", Fields: []*ast.VariableDeclarator{
			{Name: "Count", Type: &ast.TypeReference{Name: "Long"}},
		}},
	}}
	if _, err := library.AddModule(typeModule, "Types.bas"); err != nil {
		t.Fatal(err)
	}
	target := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := target.SetProjectIdentity(library.Identity()); err != nil {
		t.Fatal(err)
	}
	if err := target.RegisterModule(typeModule); err != nil {
		t.Fatal(err)
	}
	if err := target.RegisterModule(&ast.Module{Name: "Api", Kind: ast.StandardModule, Declarations: []ast.Declaration{
		procedure("Increment", ast.SubProcedure, []*ast.Parameter{{
			Name: "items", Passing: ast.ByRef, Type: &ast.TypeReference{Name: "Record"},
			Dimensions: []*ast.ArrayBound{{Upper: parseExpressionForContext("1")}},
		}}, nil, "items(1).Count = items(1).Count + 5"),
	}}); err != nil {
		t.Fatal(err)
	}
	consumer, err := project.New("UDTArrayConsumer")
	if err != nil {
		t.Fatal(err)
	}
	consumer.GUID = "{UDT-ARRAY-CONSUMER}"
	if err := consumer.AddProjectReference("Lib", library); err != nil {
		t.Fatal(err)
	}
	resolver, err := semantic.BuildProjectReferenceResolver(consumer)
	if err != nil {
		t.Fatal(err)
	}
	caller := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := caller.SetProjectIdentity(consumer.Identity()); err != nil {
		t.Fatal(err)
	}
	if err := caller.ImportReferencedUserTypeGraphFromResolver(resolver, "Lib", "Types", "Record"); err != nil {
		t.Fatal(err)
	}
	if err := caller.RegisterProjectReference("Lib", target); err != nil {
		t.Fatal(err)
	}
	if err := caller.RegisterModule(&ast.Module{Name: "Client", Kind: ast.StandardModule, Declarations: []ast.Declaration{
		&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{{
			Name: "items", Type: &ast.TypeReference{Name: "Record"}, IsArray: true,
		}}},
		procedure("Run", ast.SubProcedure, nil, nil,
			"ReDim items(0 To 1)\nitems(1).Count = 10\nCall Lib.Api.Increment(items)"),
	}}); err != nil {
		t.Fatal(err)
	}
	if err := caller.ExecuteModule("Client", parseStatementsForContext("Run()")); err != nil {
		t.Fatalf("execute foreign UDT array ByRef call: %v", err)
	}
	items, err := caller.modules["client"].variables.Get("items")
	if err != nil {
		t.Fatal(err)
	}
	record, err := items.ArrayAt([]int64{1})
	if err != nil {
		t.Fatal(err)
	}
	count, err := record.Field("Count")
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := count.Int64(); got != 15 {
		t.Fatalf("foreign UDT array element Count = %d, want 15", got)
	}
	identity, err := record.UserDefinedTypeIdentity()
	if err != nil {
		t.Fatal(err)
	}
	if want := library.Identity() + ".types.record"; identity != want {
		t.Fatalf("UDT array element identity = %q, want %q", identity, want)
	}
}

func TestSourceLevelCrossProjectByRefUnallocatedDynamicArrayCanBeAllocatedByCallee(t *testing.T) {
	target := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := target.RegisterModule(&ast.Module{Name: "Api", Kind: ast.StandardModule, Declarations: []ast.Declaration{
		procedure("Initialize", ast.SubProcedure, []*ast.Parameter{{
			Name: "items", Passing: ast.ByRef, Type: &ast.TypeReference{Name: "Long"},
			Dimensions: []*ast.ArrayBound{{Upper: parseExpressionForContext("1")}},
		}}, nil, "ReDim items(0 To 1)\nitems(0) = 41\nitems(1) = 42"),
	}}); err != nil {
		t.Fatal(err)
	}
	caller := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := caller.RegisterProjectReference("Lib", target); err != nil {
		t.Fatal(err)
	}
	if err := caller.RegisterModule(&ast.Module{Name: "Client", Kind: ast.StandardModule, Declarations: []ast.Declaration{
		&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{{
			Name: "payload", Type: &ast.TypeReference{Name: "Long"}, IsArray: true,
		}}},
		procedure("Run", ast.SubProcedure, nil, nil, "Call Lib.Api.Initialize(payload)"),
	}}); err != nil {
		t.Fatal(err)
	}
	if err := caller.ExecuteModule("Client", parseStatementsForContext("Run()")); err != nil {
		t.Fatalf("pass unallocated dynamic array ByRef and allocate in callee: %v", err)
	}
	payload, err := caller.modules["client"].variables.Get("payload")
	if err != nil {
		t.Fatal(err)
	}
	for index, want := range []int64{41, 42} {
		value, valueErr := payload.ArrayAt([]int64{int64(index)})
		if valueErr != nil {
			t.Fatal(valueErr)
		}
		if got, _ := value.Int64(); got != want {
			t.Errorf("payload(%d) = %d, want %d", index, got, want)
		}
	}
}

func TestSourceLevelCrossProjectByRefVariantArrayRejectsTypedArray(t *testing.T) {
	target := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := target.RegisterModule(&ast.Module{Name: "Api", Kind: ast.StandardModule, Declarations: []ast.Declaration{
		&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{{
			Name: "Calls", Type: &ast.TypeReference{Name: "Long"},
		}}},
		procedure("Mutate", ast.SubProcedure, []*ast.Parameter{{
			Name: "items", Passing: ast.ByRef, Type: &ast.TypeReference{Name: "Variant", IsVariant: true},
			Dimensions: []*ast.ArrayBound{{Upper: parseExpressionForContext("1")}},
		}}, nil, "Calls = Calls + 1\nitems(0) = \"changed\""),
	}}); err != nil {
		t.Fatal(err)
	}
	caller := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := caller.RegisterProjectReference("Lib", target); err != nil {
		t.Fatal(err)
	}
	if err := caller.RegisterModule(&ast.Module{Name: "Client", Kind: ast.StandardModule, Declarations: []ast.Declaration{
		&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{{
			Name: "payload", Type: &ast.TypeReference{Name: "Long"}, IsArray: true,
			Dimensions: []*ast.ArrayBound{{Upper: parseExpressionForContext("1")}},
		}}},
		procedure("Run", ast.SubProcedure, nil, nil,
			"payload(0) = 7\nCall Lib.Api.Mutate(payload)"),
	}}); err != nil {
		t.Fatal(err)
	}
	if err := caller.ExecuteModule("Client", parseStatementsForContext("Run()")); !errors.Is(err, ErrUnsupportedArgument) {
		t.Fatalf("typed array passed to Variant() ByRef parameter error = %v, want ErrUnsupportedArgument", err)
	}
	calls, err := target.modules["api"].variables.Get("Calls")
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := calls.Int64(); got != 0 {
		t.Fatalf("callee Calls = %d, want 0 because Variant array binding must fail before procedure entry", got)
	}
	payload, err := caller.modules["client"].variables.Get("payload")
	if err != nil {
		t.Fatal(err)
	}
	value, err := payload.ArrayAt([]int64{0})
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := value.Int64(); got != 7 {
		t.Fatalf("caller payload(0) = %v, want 7 after rejected binding", value)
	}
}

func TestSourceLevelCrossProjectByRefVariantArrayPreservesElementSubtypes(t *testing.T) {
	target := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := target.RegisterModule(&ast.Module{Name: "Api", Kind: ast.StandardModule, Declarations: []ast.Declaration{
		procedure("Mutate", ast.SubProcedure, []*ast.Parameter{{
			Name: "items", Passing: ast.ByRef, Type: &ast.TypeReference{Name: "Variant", IsVariant: true},
			Dimensions: []*ast.ArrayBound{{Upper: parseExpressionForContext("1")}},
		}}, nil, "items(0) = \"updated\"\nitems(1) = 99"),
	}}); err != nil {
		t.Fatal(err)
	}
	caller := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := caller.RegisterProjectReference("Lib", target); err != nil {
		t.Fatal(err)
	}
	if err := caller.RegisterModule(&ast.Module{Name: "Client", Kind: ast.StandardModule, Declarations: []ast.Declaration{
		&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{{
			Name: "payload", Type: &ast.TypeReference{Name: "Variant", IsVariant: true}, IsArray: true,
			Dimensions: []*ast.ArrayBound{{Upper: parseExpressionForContext("1")}},
		}}},
		procedure("Run", ast.SubProcedure, nil, nil,
			"payload(0) = 7\npayload(1) = \"before\"\nCall Lib.Api.Mutate(payload)"),
	}}); err != nil {
		t.Fatal(err)
	}
	if err := caller.ExecuteModule("Client", parseStatementsForContext("Run()")); err != nil {
		t.Fatalf("pass Variant array ByRef: %v", err)
	}
	payload, err := caller.modules["client"].variables.Get("payload")
	if err != nil {
		t.Fatal(err)
	}
	first, err := payload.ArrayAt([]int64{0})
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := first.Text(); got != "updated" {
		t.Fatalf("payload(0) = %q, want updated", got)
	}
	second, err := payload.ArrayAt([]int64{1})
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := second.Int64(); got != 99 {
		t.Fatalf("payload(1) = %d, want 99", got)
	}
}

func TestSourceLevelCrossProjectArrayBindingFailureLeavesExecutionStateUntouched(t *testing.T) {
	target := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := target.RegisterModule(&ast.Module{Name: "Api", Kind: ast.StandardModule, Declarations: []ast.Declaration{
		&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{{
			Name: "Calls", Type: &ast.TypeReference{Name: "Long"},
		}}},
		procedure("Mutate", ast.SubProcedure, []*ast.Parameter{{
			Name: "items", Passing: ast.ByRef, Type: &ast.TypeReference{Name: "Long"},
			Dimensions: []*ast.ArrayBound{{Upper: parseExpressionForContext("1")}},
		}}, nil, "Calls = Calls + 1"),
	}}); err != nil {
		t.Fatal(err)
	}
	caller := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := caller.RegisterProjectReference("Lib", target); err != nil {
		t.Fatal(err)
	}
	if err := caller.RegisterModule(&ast.Module{Name: "Client", Kind: ast.StandardModule, Declarations: []ast.Declaration{
		&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{{
			Name: "payload", Type: &ast.TypeReference{Name: "String"}, IsArray: true,
			Dimensions: []*ast.ArrayBound{{Upper: parseExpressionForContext("1")}},
		}}},
		procedure("Run", ast.SubProcedure, nil, nil, "Call Lib.Api.Mutate(payload)"),
	}}); err != nil {
		t.Fatal(err)
	}
	callerVariables, targetVariables := caller.Variables, target.Variables
	callerModule, targetModule := caller.currentModule, target.currentModule
	callerOptions, targetOptions := caller.Options, target.Options
	if err := caller.ExecuteModule("Client", parseStatementsForContext("Run()")); !errors.Is(err, ErrUnsupportedArgument) {
		t.Fatalf("binding failure = %v, want ErrUnsupportedArgument", err)
	}
	if caller.Variables != callerVariables || target.Variables != targetVariables {
		t.Fatal("variable environment pointer changed after rejected cross-project binding")
	}
	if caller.currentModule != callerModule || target.currentModule != targetModule {
		t.Fatal("current module was not restored after rejected cross-project binding")
	}
	if caller.Options != callerOptions || target.Options != targetOptions {
		t.Fatal("module options changed after rejected cross-project binding")
	}
	if caller.callDepth != 0 || target.callDepth != 0 || len(caller.callStack) != 0 || len(target.callStack) != 0 {
		t.Fatalf("call state leaked after binding failure: caller depth/stack=%d/%d target=%d/%d",
			caller.callDepth, len(caller.callStack), target.callDepth, len(target.callStack))
	}
	if caller.projectExecution.depth() != 0 || target.projectExecution.depth() != 0 ||
		len(caller.projectExecution.snapshot()) != 0 || len(target.projectExecution.snapshot()) != 0 {
		t.Fatal("project execution coordinator retained a frame after rejected binding")
	}
	if module := target.modules["api"]; module == nil || len(module.staticLocals) != 0 {
		t.Fatal("failed argument binding allocated callee Static-local state")
	}
	calls, err := target.modules["api"].variables.Get("Calls")
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := calls.Int64(); got != 0 {
		t.Fatalf("callee Calls = %d, want 0 because binding failed before procedure entry", got)
	}
}

type crossProjectArrayHostCounter struct {
	calls int
}

func (c *crossProjectArrayHostCounter) InvokeMember(name string, arguments []runtime.Variant) (runtime.Variant, error) {
	if !strings.EqualFold(name, "Increment") {
		return runtime.Variant{}, ErrUnsupportedMember
	}
	if len(arguments) != 0 {
		return runtime.Variant{}, ErrUnsupportedArgument
	}
	c.calls++
	return runtime.Long(int32(c.calls)), nil
}

func TestSourceLevelCrossProjectByValVariantArrayPreservesObjectReferenceIdentity(t *testing.T) {
	counter := &crossProjectArrayHostCounter{}
	caller := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := caller.DeclareVariable("payload", runtime.Array([]runtime.Variant{runtime.ObjectValue(counter)})); err != nil {
		t.Fatal(err)
	}
	target := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := target.RegisterModule(&ast.Module{Name: "Api", Kind: ast.StandardModule, Declarations: []ast.Declaration{
		procedure("Touch", ast.SubProcedure, []*ast.Parameter{{
			Name: "items", Passing: ast.ByVal, Type: &ast.TypeReference{Name: "Variant", IsVariant: true},
		}}, nil, "items(0).Increment"),
	}}); err != nil {
		t.Fatal(err)
	}
	if err := caller.RegisterProjectReference("Lib", target); err != nil {
		t.Fatal(err)
	}
	if err := caller.RegisterModule(&ast.Module{Name: "Client", Kind: ast.StandardModule, Declarations: []ast.Declaration{
		procedure("Run", ast.SubProcedure, nil, nil, "Call Lib.Api.Touch(payload)"),
	}}); err != nil {
		t.Fatal(err)
	}
	if err := caller.ExecuteModule("Client", parseStatementsForContext("Run()")); err != nil {
		t.Fatalf("execute ByVal Variant array object-reference call: %v", err)
	}
	if counter.calls != 1 {
		t.Fatalf("host object Increment calls = %d, want 1 (ByVal array clone must retain object identity)", counter.calls)
	}
}

func TestSourceLevelCrossProjectStringArrayByRefTypeAndBoundsMatrix(t *testing.T) {
	target := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := target.RegisterModule(&ast.Module{Name: "Api", Kind: ast.StandardModule, Declarations: []ast.Declaration{
		procedure("Mutate", ast.SubProcedure, []*ast.Parameter{{
			Name: "items", Passing: ast.ByRef, Type: &ast.TypeReference{Name: "String"},
			Dimensions: []*ast.ArrayBound{{Upper: parseExpressionForContext("3")}},
		}}, nil, "items(-2) = items(-2) & \"-updated\"\nitems(1) = \"last\""),
		procedure("LongOnly", ast.SubProcedure, []*ast.Parameter{{
			Name: "items", Passing: ast.ByRef, Type: &ast.TypeReference{Name: "Long"},
			Dimensions: []*ast.ArrayBound{{Upper: parseExpressionForContext("3")}},
		}}, nil, "items(0) = 99"),
		procedure("ByValArray", ast.SubProcedure, []*ast.Parameter{{
			Name: "items", Passing: ast.ByVal, Type: &ast.TypeReference{Name: "String"},
			Dimensions: []*ast.ArrayBound{{Upper: parseExpressionForContext("3")}},
		}}, nil, "items(0) = \"changed\""),
	}}); err != nil {
		t.Fatal(err)
	}
	caller := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := caller.RegisterProjectReference("Lib", target); err != nil {
		t.Fatal(err)
	}
	if err := caller.RegisterModule(&ast.Module{Name: "Client", Kind: ast.StandardModule, Declarations: []ast.Declaration{
		&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{{
			Name: "strings", Type: &ast.TypeReference{Name: "String"}, IsArray: true,
			Dimensions: []*ast.ArrayBound{{Lower: parseExpressionForContext("-2"), Upper: parseExpressionForContext("1")}},
		}}},
		&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{{
			Name: "numbers", Type: &ast.TypeReference{Name: "Long"}, IsArray: true,
			Dimensions: []*ast.ArrayBound{{Lower: parseExpressionForContext("-2"), Upper: parseExpressionForContext("1")}},
		}}},
		procedure("Run", ast.SubProcedure, nil, nil,
			"strings(-2) = \"first\"\nstrings(1) = \"original\"\nCall Lib.Api.Mutate(strings)"),
	}}); err != nil {
		t.Fatal(err)
	}
	if err := caller.ExecuteModule("Client", parseStatementsForContext("Run()")); err != nil {
		t.Fatalf("pass String() ByRef with non-zero lower bound: %v", err)
	}
	stringsValue, err := caller.modules["client"].variables.Get("strings")
	if err != nil {
		t.Fatal(err)
	}
	first, err := stringsValue.ArrayAt([]int64{-2})
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := first.Text(); got != "first-updated" {
		t.Fatalf("strings(-2) = %q, want first-updated", got)
	}
	last, err := stringsValue.ArrayAt([]int64{1})
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := last.Text(); got != "last" {
		t.Fatalf("strings(1) = %q, want last", got)
	}

	// A Long() array must not be accepted by a String() ByRef parameter,
	// even though both values share the same Array runtime kind.
	if err := caller.ExecuteModule("Client", parseStatementsForContext("Call Lib.Api.LongOnly(numbers)")); err != nil {
		t.Fatalf("Long() array passed to Long() ByRef parameter: %v", err)
	}
	if err := caller.ExecuteModule("Client", parseStatementsForContext("Call Lib.Api.Mutate(numbers)")); !errors.Is(err, ErrUnsupportedArgument) {
		t.Fatalf("Long() passed to String() ByRef parameter error = %v, want ErrUnsupportedArgument", err)
	}

	// A ByVal array parameter receives a value snapshot; object elements and
	// host references keep identity, but caller element writes are isolated.
	if err := caller.ExecuteModule("Client", parseStatementsForContext("Call Lib.Api.ByValArray(strings)")); err != nil {
		t.Fatalf("ByVal String() parameter: %v", err)
	}
	updated, err := caller.modules["client"].variables.Get("strings")
	if err != nil {
		t.Fatal(err)
	}
	if element, err := updated.ArrayAt([]int64{1}); err != nil {
		t.Fatalf("read caller array after ByVal call: %v", err)
	} else if got, _ := element.Text(); got != "last" {
		t.Fatalf("ByVal array parameter mutated caller element: %q, want last", got)
	}
}

func TestSourceLevelCrossProjectByRefUDTArrayRejectsSameNamedForeignDeclaration(t *testing.T) {
	library, err := project.New("SameNameLibrary")
	if err != nil {
		t.Fatal(err)
	}
	library.GUID = "{SAME-NAME-LIBRARY}"
	libraryTypes := &ast.Module{Name: "Types", Kind: ast.StandardModule, Declarations: []ast.Declaration{
		&ast.UserTypeDeclaration{Access: ast.PublicAccess, Name: "Record", Fields: []*ast.VariableDeclarator{
			{Name: "Count", Type: &ast.TypeReference{Name: "Long"}},
		}},
	}}
	if _, err := library.AddModule(libraryTypes, "Types.bas"); err != nil {
		t.Fatal(err)
	}
	target := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := target.SetProjectIdentity(library.Identity()); err != nil {
		t.Fatal(err)
	}
	if err := target.RegisterModule(libraryTypes); err != nil {
		t.Fatal(err)
	}
	if err := target.RegisterModule(&ast.Module{Name: "Api", Kind: ast.StandardModule, Declarations: []ast.Declaration{
		&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{{Name: "Calls", Type: &ast.TypeReference{Name: "Long"}}}},
		procedure("Mutate", ast.SubProcedure, []*ast.Parameter{{
			Name: "items", Passing: ast.ByRef, Type: &ast.TypeReference{Name: "Record"},
			Dimensions: []*ast.ArrayBound{{Upper: parseExpressionForContext("1")}},
		}}, nil, "Calls = Calls + 1\nitems(0).Count = 999"),
	}}); err != nil {
		t.Fatal(err)
	}

	consumer, err := project.New("SameNameConsumer")
	if err != nil {
		t.Fatal(err)
	}
	consumer.GUID = "{SAME-NAME-CONSUMER}"
	caller := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := caller.SetProjectIdentity(consumer.Identity()); err != nil {
		t.Fatal(err)
	}
	callerTypes := &ast.Module{Name: "Types", Kind: ast.StandardModule, Declarations: []ast.Declaration{
		&ast.UserTypeDeclaration{Access: ast.PublicAccess, Name: "Record", Fields: []*ast.VariableDeclarator{
			{Name: "Count", Type: &ast.TypeReference{Name: "Long"}},
		}},
	}}
	if err := caller.RegisterModule(callerTypes); err != nil {
		t.Fatal(err)
	}
	if err := caller.RegisterProjectReference("Lib", target); err != nil {
		t.Fatal(err)
	}
	if err := caller.RegisterModule(&ast.Module{Name: "Client", Kind: ast.StandardModule, Declarations: []ast.Declaration{
		&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{{
			Name: "items", Type: &ast.TypeReference{Name: "Record"}, IsArray: true,
		}}},
		procedure("Run", ast.SubProcedure, nil, nil,
			"ReDim items(0 To 1)\nitems(0).Count = 7\nCall Lib.Api.Mutate(items)"),
	}}); err != nil {
		t.Fatal(err)
	}
	if err := caller.ExecuteModule("Client", parseStatementsForContext("Run()")); !errors.Is(err, ErrUDTTypeMismatch) {
		t.Fatalf("same-named foreign UDT array binding error = %v, want ErrUDTTypeMismatch", err)
	}
	calls, err := target.modules["api"].variables.Get("Calls")
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := calls.Int64(); got != 0 {
		t.Fatalf("callee Calls = %d, want 0 because declaration identity mismatch must fail before entry", got)
	}
	items, err := caller.modules["client"].variables.Get("items")
	if err != nil {
		t.Fatal(err)
	}
	record, err := items.ArrayAt([]int64{0})
	if err != nil {
		t.Fatal(err)
	}
	count, err := record.Field("Count")
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := count.Int64(); got != 7 {
		t.Fatalf("caller Record.Count = %d, want 7 after rejected binding", got)
	}
}

func TestSourceLevelCrossProjectByRefNestedUDTFieldAndArrayWriteBack(t *testing.T) {
	library, err := project.New("NestedUDTLibrary")
	if err != nil {
		t.Fatal(err)
	}
	library.GUID = "{NESTED-UDT-LIBRARY}"
	types := &ast.Module{Name: "Types", Kind: ast.StandardModule, Declarations: []ast.Declaration{
		&ast.UserTypeDeclaration{Access: ast.PublicAccess, Name: "LineItem", Fields: []*ast.VariableDeclarator{
			{Name: "Count", Type: &ast.TypeReference{Name: "Long"}},
			{Name: "Values", Type: &ast.TypeReference{Name: "Long"}, IsArray: true},
		}},
		&ast.UserTypeDeclaration{Access: ast.PublicAccess, Name: "Invoice", Fields: []*ast.VariableDeclarator{
			udtField("Item", "LineItem"),
		}},
	}}
	if _, err := library.AddModule(types, "Types.bas"); err != nil {
		t.Fatal(err)
	}
	target := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := target.SetProjectIdentity(library.Identity()); err != nil {
		t.Fatal(err)
	}
	if err := target.RegisterModule(types); err != nil {
		t.Fatal(err)
	}
	if err := target.RegisterModule(&ast.Module{Name: "Api", Kind: ast.StandardModule, Declarations: []ast.Declaration{
		procedure("Mutate", ast.SubProcedure, []*ast.Parameter{{
			Name: "item", Passing: ast.ByRef, Type: &ast.TypeReference{Name: "LineItem"},
		}}, nil, `item.Count = item.Count + 4
item.Values(2) = item.Values(2) + 8`),
	}}); err != nil {
		t.Fatal(err)
	}

	consumer, err := project.New("NestedUDTConsumer")
	if err != nil {
		t.Fatal(err)
	}
	consumer.GUID = "{NESTED-UDT-CONSUMER}"
	if err := consumer.AddProjectReference("Lib", library); err != nil {
		t.Fatal(err)
	}
	resolver, err := semantic.BuildProjectReferenceResolver(consumer)
	if err != nil {
		t.Fatal(err)
	}
	caller := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := caller.SetProjectIdentity(consumer.Identity()); err != nil {
		t.Fatal(err)
	}
	if err := caller.ImportReferencedUserTypeGraphFromResolver(resolver, "Lib", "Types", "Invoice"); err != nil {
		t.Fatal(err)
	}
	if err := caller.RegisterProjectReference("Lib", target); err != nil {
		t.Fatal(err)
	}
	if err := caller.RegisterModule(&ast.Module{Name: "Client", Kind: ast.StandardModule, Declarations: []ast.Declaration{
		&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{{
			Name: "invoice", Type: &ast.TypeReference{Name: "Invoice"},
		}}},
		procedure("Run", ast.SubProcedure, nil, nil,
			`invoice.Item.Count = 3
ReDim invoice.Item.Values(1 To 3)
invoice.Item.Values(2) = 10
Call Lib.Api.Mutate(invoice.Item)`),
	}}); err != nil {
		t.Fatal(err)
	}
	if err := caller.ExecuteModule("Client", parseStatementsForContext("Run()")); err != nil {
		t.Fatalf("pass nested UDT field ByRef across project: %v", err)
	}
	invoice, err := caller.modules["client"].variables.Get("invoice")
	if err != nil {
		t.Fatal(err)
	}
	item, err := invoice.Field("Item")
	if err != nil {
		t.Fatal(err)
	}
	count, err := item.Field("Count")
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := count.Int64(); got != 7 {
		t.Fatalf("invoice.Item.Count = %d, want 7", got)
	}
	values, err := item.Field("Values")
	if err != nil {
		t.Fatal(err)
	}
	value, err := values.ArrayAt([]int64{2})
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := value.Int64(); got != 18 {
		t.Fatalf("invoice.Item.Values(2) = %d, want 18", got)
	}
	identity, err := item.UserDefinedTypeIdentity()
	if err != nil {
		t.Fatal(err)
	}
	if want := library.Identity() + ".types.lineitem"; identity != want {
		t.Fatalf("nested UDT identity = %q, want %q", identity, want)
	}
}

func TestSourceLevelCrossProjectByRefNestedUDTArrayFieldWriteBackAndTypeIsolation(t *testing.T) {
	library, err := project.New("NestedArrayFieldLibrary")
	if err != nil {
		t.Fatal(err)
	}
	library.GUID = "{NESTED-ARRAY-FIELD-LIBRARY}"
	types := &ast.Module{Name: "Types", Kind: ast.StandardModule, Declarations: []ast.Declaration{
		&ast.UserTypeDeclaration{Access: ast.PublicAccess, Name: "LineItem", Fields: []*ast.VariableDeclarator{
			{Name: "Values", Type: &ast.TypeReference{Name: "Long"}, IsArray: true},
			{Name: "Labels", Type: &ast.TypeReference{Name: "String"}, IsArray: true},
		}},
		&ast.UserTypeDeclaration{Access: ast.PublicAccess, Name: "Invoice", Fields: []*ast.VariableDeclarator{
			udtField("Item", "LineItem"),
		}},
	}}
	if _, err := library.AddModule(types, "Types.bas"); err != nil {
		t.Fatal(err)
	}
	target := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := target.SetProjectIdentity(library.Identity()); err != nil {
		t.Fatal(err)
	}
	if err := target.RegisterModule(types); err != nil {
		t.Fatal(err)
	}
	if err := target.RegisterModule(&ast.Module{Name: "Api", Kind: ast.StandardModule, Declarations: []ast.Declaration{
		&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{{Name: "LongCalls", Type: &ast.TypeReference{Name: "Long"}}}},
		procedure("MutateLongs", ast.SubProcedure, []*ast.Parameter{{
			Name: "values", Passing: ast.ByRef, Type: &ast.TypeReference{Name: "Long"},
			Dimensions: []*ast.ArrayBound{{Upper: parseExpressionForContext("2")}},
		}}, nil, `LongCalls = LongCalls + 1
values(2) = values(2) + 11`),
		procedure("MutateStrings", ast.SubProcedure, []*ast.Parameter{{
			Name: "values", Passing: ast.ByRef, Type: &ast.TypeReference{Name: "String"},
			Dimensions: []*ast.ArrayBound{{Upper: parseExpressionForContext("2")}},
		}}, nil, `values(2) = "changed"`),
	}}); err != nil {
		t.Fatal(err)
	}

	consumer, err := project.New("NestedArrayFieldConsumer")
	if err != nil {
		t.Fatal(err)
	}
	consumer.GUID = "{NESTED-ARRAY-FIELD-CONSUMER}"
	if err := consumer.AddProjectReference("Lib", library); err != nil {
		t.Fatal(err)
	}
	resolver, err := semantic.BuildProjectReferenceResolver(consumer)
	if err != nil {
		t.Fatal(err)
	}
	caller := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := caller.SetProjectIdentity(consumer.Identity()); err != nil {
		t.Fatal(err)
	}
	if err := caller.ImportReferencedUserTypeGraphFromResolver(resolver, "Lib", "Types", "Invoice"); err != nil {
		t.Fatal(err)
	}
	if err := caller.RegisterProjectReference("Lib", target); err != nil {
		t.Fatal(err)
	}
	if err := caller.RegisterModule(&ast.Module{Name: "Client", Kind: ast.StandardModule, Declarations: []ast.Declaration{
		&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{{
			Name: "invoice", Type: &ast.TypeReference{Name: "Invoice"},
		}}},
		procedure("Run", ast.SubProcedure, nil, nil,
			`ReDim invoice.Item.Values(-1 To 2)
invoice.Item.Values(2) = 31
Call Lib.Api.MutateLongs(invoice.Item.Values)`),
	}}); err != nil {
		t.Fatal(err)
	}
	if err := caller.ExecuteModule("Client", parseStatementsForContext("Run()")); err != nil {
		t.Fatalf("pass nested UDT array field ByRef across project: %v", err)
	}
	invoice, err := caller.modules["client"].variables.Get("invoice")
	if err != nil {
		t.Fatal(err)
	}
	item, err := invoice.Field("Item")
	if err != nil {
		t.Fatal(err)
	}
	values, err := item.Field("Values")
	if err != nil {
		t.Fatal(err)
	}
	value, err := values.ArrayAt([]int64{2})
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := value.Int64(); got != 42 {
		t.Fatalf("invoice.Item.Values(2) = %d, want 42", got)
	}
	lower, err := values.ArrayAt([]int64{-1})
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := lower.Int64(); got != 0 {
		t.Fatalf("invoice.Item.Values(-1) = %d, want 0", got)
	}

	// A nested Long() field must not bind to a String() ByRef array parameter.
	if err := caller.ExecuteModule("Client", parseStatementsForContext("Call Lib.Api.MutateStrings(invoice.Item.Values)")); !errors.Is(err, ErrUnsupportedArgument) {
		t.Fatalf("Long() nested field passed to String() ByRef parameter error = %v, want ErrUnsupportedArgument", err)
	}
	calls, err := target.modules["api"].variables.Get("LongCalls")
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := calls.Int64(); got != 1 {
		t.Fatalf("target LongCalls = %d, want 1 (rejected call must not enter a procedure)", got)
	}
	value, err = values.ArrayAt([]int64{2})
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := value.Int64(); got != 42 {
		t.Fatalf("nested array value changed after rejected binding: got %d, want 42", got)
	}
}

func TestSourceLevelCrossProjectByRefThreeLevelUDTArrayElementWriteBack(t *testing.T) {
	library, err := project.New("DeepUDTLibrary")
	if err != nil {
		t.Fatal(err)
	}
	library.GUID = "{DEEP-UDT-LIBRARY}"
	types := &ast.Module{Name: "Types", Kind: ast.StandardModule, Declarations: []ast.Declaration{
		&ast.UserTypeDeclaration{Access: ast.PublicAccess, Name: "Leaf", Fields: []*ast.VariableDeclarator{
			{Name: "Values", Type: &ast.TypeReference{Name: "Long"}, IsArray: true},
		}},
		&ast.UserTypeDeclaration{Access: ast.PublicAccess, Name: "Middle", Fields: []*ast.VariableDeclarator{
			udtField("Leaf", "Leaf"),
		}},
		&ast.UserTypeDeclaration{Access: ast.PublicAccess, Name: "Root", Fields: []*ast.VariableDeclarator{
			udtField("Middle", "Middle"),
		}},
	}}
	if _, err := library.AddModule(types, "Types.bas"); err != nil {
		t.Fatal(err)
	}
	target := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := target.SetProjectIdentity(library.Identity()); err != nil {
		t.Fatal(err)
	}
	if err := target.RegisterModule(types); err != nil {
		t.Fatal(err)
	}
	if err := target.RegisterModule(&ast.Module{Name: "Api", Kind: ast.StandardModule, Declarations: []ast.Declaration{
		&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{
			{Name: "Calls", Type: &ast.TypeReference{Name: "Long"}},
			{Name: "TextCalls", Type: &ast.TypeReference{Name: "Long"}},
		}},
		procedure("MutateScalar", ast.SubProcedure, []*ast.Parameter{{
			Name: "value", Passing: ast.ByRef, Type: &ast.TypeReference{Name: "Long"},
		}}, nil, "Calls = Calls + 1\nvalue = value + 9"),
		procedure("MutateText", ast.SubProcedure, []*ast.Parameter{{
			Name: "value", Passing: ast.ByRef, Type: &ast.TypeReference{Name: "String"},
		}}, nil, "TextCalls = TextCalls + 1\nvalue = \"changed\""),
	}}); err != nil {
		t.Fatal(err)
	}

	consumer, err := project.New("DeepUDTConsumer")
	if err != nil {
		t.Fatal(err)
	}
	consumer.GUID = "{DEEP-UDT-CONSUMER}"
	if err := consumer.AddProjectReference("Lib", library); err != nil {
		t.Fatal(err)
	}
	resolver, err := semantic.BuildProjectReferenceResolver(consumer)
	if err != nil {
		t.Fatal(err)
	}
	caller := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := caller.SetProjectIdentity(consumer.Identity()); err != nil {
		t.Fatal(err)
	}
	if err := caller.ImportReferencedUserTypeGraphFromResolver(resolver, "Lib", "Types", "Root"); err != nil {
		t.Fatal(err)
	}
	if err := caller.RegisterProjectReference("Lib", target); err != nil {
		t.Fatal(err)
	}
	if err := caller.RegisterModule(&ast.Module{Name: "Client", Kind: ast.StandardModule, Declarations: []ast.Declaration{
		&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{{Name: "root", Type: &ast.TypeReference{Name: "Root"}}}},
		procedure("Run", ast.SubProcedure, nil, nil, "ReDim root.Middle.Leaf.Values(-2 To 2)\nroot.Middle.Leaf.Values(2) = 33\nCall Lib.Api.MutateScalar(root.Middle.Leaf.Values(2))"),
	}}); err != nil {
		t.Fatal(err)
	}
	if err := caller.ExecuteModule("Client", parseStatementsForContext("Run()")); err != nil {
		t.Fatalf("pass three-level nested UDT array element ByRef across project: %v", err)
	}
	root, err := caller.modules["client"].variables.Get("root")
	if err != nil {
		t.Fatal(err)
	}
	middle, err := root.Field("Middle")
	if err != nil {
		t.Fatal(err)
	}
	leaf, err := middle.Field("Leaf")
	if err != nil {
		t.Fatal(err)
	}
	values, err := leaf.Field("Values")
	if err != nil {
		t.Fatal(err)
	}
	value, err := values.ArrayAt([]int64{2})
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := value.Int64(); got != 42 {
		t.Fatalf("root.Middle.Leaf.Values(2) = %d, want 42", got)
	}
	lower, err := values.ArrayAt([]int64{-2})
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := lower.Int64(); got != 0 {
		t.Fatalf("root.Middle.Leaf.Values(-2) = %d, want 0", got)
	}
	calls, err := target.modules["api"].variables.Get("Calls")
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := calls.Int64(); got != 1 {
		t.Fatalf("target Calls = %d, want 1", got)
	}

	// Snapshot the target module's Static-local map before rejected calls.
	// A failed bind must not create a persistent procedure environment.
	staticLocalsBefore := make(map[string]*Environment, len(target.modules["api"].staticLocals))
	for key, environment := range target.modules["api"].staticLocals {
		staticLocalsBefore[key] = environment
	}

	// Invalid deep lvalues must fail before the referenced procedure is entered.
	if err := caller.ExecuteModule("Client", parseStatementsForContext("Call Lib.Api.MutateScalar(root.Middle.Leaf.Values(99))")); !errors.Is(err, runtime.ErrArraySubscriptOutOfRange) {
		t.Fatalf("out-of-range nested array element ByRef error = %v, want ErrArraySubscriptOutOfRange", err)
	}
	if err := caller.ExecuteModule("Client", parseStatementsForContext("Call Lib.Api.MutateText(root.Middle.Leaf.Values(2))")); !errors.Is(err, ErrUnsupportedArgument) {
		t.Fatalf("Long array element passed to String ByRef error = %v, want ErrUnsupportedArgument", err)
	}
	if err := caller.ExecuteModule("Client", parseStatementsForContext("Erase root.Middle.Leaf.Values")); err != nil {
		t.Fatalf("erase nested dynamic array: %v", err)
	}
	if err := caller.ExecuteModule("Client", parseStatementsForContext("Call Lib.Api.MutateScalar(root.Middle.Leaf.Values(2))")); !errors.Is(err, runtime.ErrArrayNotAllocated) {
		t.Fatalf("unallocated nested array element ByRef error = %v, want ErrArrayNotAllocated", err)
	}
	textCalls, err := target.modules["api"].variables.Get("TextCalls")
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := textCalls.Int64(); got != 0 {
		t.Fatalf("target TextCalls = %d, want 0 (type-rejected call must not enter)", got)
	}
	calls, err = target.modules["api"].variables.Get("Calls")
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := calls.Int64(); got != 1 {
		t.Fatalf("target Calls = %d, want 1 (invalid lvalues must not enter)", got)
	}
	if caller.callDepth != 0 || len(caller.callStack) != 0 || caller.executeDepth != 0 {
		t.Fatalf("caller execution state leaked after rejected ByRef binding: callDepth=%d callStack=%d executeDepth=%d", caller.callDepth, len(caller.callStack), caller.executeDepth)
	}
	staticLocalsAfter := target.modules["api"].staticLocals
	if len(staticLocalsAfter) != len(staticLocalsBefore) {
		t.Fatalf("callee Static-local map size changed after rejected bindings: before=%d after=%d", len(staticLocalsBefore), len(staticLocalsAfter))
	}
	for key, before := range staticLocalsBefore {
		if after := staticLocalsAfter[key]; after != before {
			t.Fatalf("callee Static-local environment %q changed after rejected bindings", key)
		}
	}
}

func TestInvokePublicProcedureBindsNamedAndOmittedOptionalArguments(t *testing.T) {
	target := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := target.RegisterModule(&ast.Module{Name: "Api", Kind: ast.StandardModule, Declarations: []ast.Declaration{
		procedure("Compose", ast.FunctionProcedure, []*ast.Parameter{
			{Name: "prefix", Passing: ast.ByVal, Type: &ast.TypeReference{Name: "Long"}},
			{Name: "suffix", Passing: ast.ByVal, Optional: true, Default: parseExpressionForContext("7"), Type: &ast.TypeReference{Name: "Long"}},
			{Name: "flag", Passing: ast.ByVal, Optional: true, Type: &ast.TypeReference{Name: "Variant", IsVariant: true}},
		}, &ast.TypeReference{Name: "Long"}, "Compose = prefix * 100 + suffix"),
	}}); err != nil {
		t.Fatal(err)
	}

	result, err := target.InvokePublicProcedure("Api", "Compose", []ProjectProcedureArgument{
		{Name: "suffix", Value: runtime.Long(9)},
		{Name: "prefix", Value: runtime.Long(2)},
	})
	if err != nil {
		t.Fatalf("invoke with reordered named arguments and omitted Optional Variant: %v", err)
	}
	if got, _ := result.Int64(); got != 209 {
		t.Fatalf("named invocation result = %d, want 209", got)
	}

	result, err = target.InvokePublicProcedure("Api", "Compose", []ProjectProcedureArgument{
		{Name: "prefix", Value: runtime.Long(3)},
	})
	if err != nil {
		t.Fatalf("invoke with omitted typed Optional default: %v", err)
	}
	if got, _ := result.Int64(); got != 307 {
		t.Fatalf("defaulted invocation result = %d, want 307", got)
	}
}

func TestInvokePublicProcedureRejectsInvalidNamedShapeBeforeBinding(t *testing.T) {
	target := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := target.RegisterModule(&ast.Module{Name: "Api", Kind: ast.StandardModule, Declarations: []ast.Declaration{
		procedure("Touch", ast.SubProcedure, []*ast.Parameter{
			{Name: "first", Passing: ast.ByVal},
			{Name: "second", Passing: ast.ByVal, Optional: true, Default: parseExpressionForContext("1")},
		}, nil, ""),
	}}); err != nil {
		t.Fatal(err)
	}
	for _, supplied := range [][]ProjectProcedureArgument{
		{{Name: "unknown", Value: runtime.Long(1)}},
		{{Name: "first", Value: runtime.Long(1)}, {Name: "first", Value: runtime.Long(2)}},
		{{Name: "second", Value: runtime.Long(2)}, {Value: runtime.Long(1)}},
		{{Name: "first", Value: runtime.Long(1)}, {Name: "unknown", Value: runtime.Long(2)}},
	} {
		if _, err := target.InvokePublicProcedure("Api", "Touch", supplied); !errors.Is(err, ErrUnsupportedArgument) {
			t.Errorf("invalid argument shape error = %v, want ErrUnsupportedArgument", err)
		}
	}
}

func TestInvokePublicProcedurePacksParamArrayValues(t *testing.T) {
	target := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := target.RegisterModule(&ast.Module{Name: "Api", Kind: ast.StandardModule, Declarations: []ast.Declaration{
		procedure("SumValues", ast.FunctionProcedure, []*ast.Parameter{
			{Name: "offset", Passing: ast.ByVal, Type: &ast.TypeReference{Name: "Long"}},
			{Name: "values", Passing: ast.ByVal, ParamArray: true, IsArray: true, Type: &ast.TypeReference{Name: "Variant", IsVariant: true}},
		}, &ast.TypeReference{Name: "Long"}, "SumValues = offset + values(0) + values(1)"),
		procedure("ArrayLength", ast.FunctionProcedure, []*ast.Parameter{
			{Name: "values", Passing: ast.ByVal, ParamArray: true, IsArray: true, Type: &ast.TypeReference{Name: "Variant", IsVariant: true}},
		}, &ast.TypeReference{Name: "Long"}, "ArrayLength = UBound(values) + 1"),
	}}); err != nil {
		t.Fatal(err)
	}

	result, err := target.InvokePublicProcedure("Api", "SumValues", []ProjectProcedureArgument{
		{Value: runtime.Long(10)},
		{Value: runtime.Long(2)},
		{Value: runtime.Long(3)},
	})
	if err != nil {
		t.Fatalf("invoke with ParamArray values: %v", err)
	}
	if got, _ := result.Int64(); got != 15 {
		t.Fatalf("ParamArray invocation result = %d, want 15", got)
	}

	result, err = target.InvokePublicProcedure("Api", "ArrayLength", nil)
	if err != nil {
		t.Fatalf("invoke with empty ParamArray: %v", err)
	}
	if got, _ := result.Int64(); got != 0 {
		t.Fatalf("empty ParamArray length = %d, want 0", got)
	}

	result, err = target.InvokePublicProcedure("Api", "ArrayLength", []ProjectProcedureArgument{{Value: runtime.Long(9)}})
	if err != nil {
		t.Fatalf("invoke with one ParamArray value: %v", err)
	}
	if got, _ := result.Int64(); got != 1 {
		t.Fatalf("one-element ParamArray length = %d, want 1", got)
	}
}

func TestInvokePublicProcedureRejectsInvalidParamArrayArguments(t *testing.T) {
	target := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := target.RegisterModule(&ast.Module{Name: "Api", Kind: ast.StandardModule, Declarations: []ast.Declaration{
		procedure("Collect", ast.SubProcedure, []*ast.Parameter{
			{Name: "values", Passing: ast.ByVal, ParamArray: true, IsArray: true, Type: &ast.TypeReference{Name: "Variant", IsVariant: true}},
		}, nil, ""),
		procedure("NoArray", ast.SubProcedure, []*ast.Parameter{
			{Name: "value", Passing: ast.ByVal},
		}, nil, ""),
	}}); err != nil {
		t.Fatal(err)
	}

	if _, err := target.InvokePublicProcedure("Api", "Collect", []ProjectProcedureArgument{{Name: "values", Value: runtime.Long(1)}}); !errors.Is(err, ErrUnsupportedArgument) {
		t.Fatalf("named ParamArray argument error = %v, want ErrUnsupportedArgument", err)
	}
	if _, err := target.InvokePublicProcedure("Api", "NoArray", []ProjectProcedureArgument{{Value: runtime.Long(1)}, {Value: runtime.Long(2)}}); !errors.Is(err, ErrUnsupportedArgument) {
		t.Fatalf("extra positional argument error = %v, want ErrUnsupportedArgument", err)
	}
}

func TestInvokeReferencedPublicProcedureRestoresFramesAfterRuntimeError(t *testing.T) {
	caller := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	target := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})

	if err := caller.RegisterModule(&ast.Module{Name: "Client", Kind: ast.StandardModule, Declarations: []ast.Declaration{
		&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{{Name: "value", Type: &ast.TypeReference{Name: "Long"}}}},
	}}); err != nil {
		t.Fatal(err)
	}
	if err := target.RegisterModule(&ast.Module{Name: "Api", Kind: ast.StandardModule, Declarations: []ast.Declaration{
		&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{{Name: "Calls", Type: &ast.TypeReference{Name: "Long"}}}},
		procedure("MutateThenRaise", ast.SubProcedure, []*ast.Parameter{{
			Name: "value", Passing: ast.ByRef, Type: &ast.TypeReference{Name: "Long"},
		}}, nil, "value = value + 1\nCalls = Calls + 1\nErr.Raise 5"),
	}}); err != nil {
		t.Fatal(err)
	}
	if err := caller.RegisterProjectReference("Lib", target); err != nil {
		t.Fatal(err)
	}

	reference, err := caller.ReferenceModuleVariable("Client", "value")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := caller.InvokeReferencedPublicProcedure("Lib", "Api", "MutateThenRaise", []ProjectProcedureArgument{{
		Reference: reference,
	}}); err == nil {
		t.Fatal("expected the callee runtime error")
	}

	value, err := caller.modules["client"].variables.Get("value")
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := value.Int64(); got != 1 {
		t.Fatalf("ByRef value after callee error = %d, want 1 (writes before the error remain visible)", got)
	}
	calls, err := target.modules["api"].variables.Get("Calls")
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := calls.Int64(); got != 1 {
		t.Fatalf("callee Calls = %d, want 1", got)
	}
	if caller.callDepth != 0 || target.callDepth != 0 ||
		len(caller.callStack) != 0 || len(target.callStack) != 0 ||
		caller.executeDepth != 0 || target.executeDepth != 0 {
		t.Fatalf("execution frame leaked: caller depth/stack/execute=%d/%d/%d target=%d/%d/%d",
			caller.callDepth, len(caller.callStack), caller.executeDepth,
			target.callDepth, len(target.callStack), target.executeDepth)
	}
	if caller.currentModule != nil || target.currentModule != nil {
		t.Fatalf("current module leaked after failed call: caller=%v target=%v", caller.currentModule, target.currentModule)
	}
	if caller.Variables != caller.rootVariables || target.Variables != target.rootVariables {
		t.Fatal("procedure environment was not restored after failed cross-project call")
	}
}

func TestSourceLevelCrossProjectByRefRestoresFramesAfterRuntimeError(t *testing.T) {
	caller := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	target := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})

	if err := target.RegisterModule(&ast.Module{Name: "Api", Kind: ast.StandardModule, Declarations: []ast.Declaration{
		&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{{Name: "Calls", Type: &ast.TypeReference{Name: "Long"}}}},
		procedure("MutateThenRaise", ast.SubProcedure, []*ast.Parameter{{
			Name: "value", Passing: ast.ByRef, Type: &ast.TypeReference{Name: "Long"},
		}}, nil, "value = value + 4\nCalls = Calls + 1\nErr.Raise 5"),
	}}); err != nil {
		t.Fatal(err)
	}
	if err := caller.RegisterProjectReference("Lib", target); err != nil {
		t.Fatal(err)
	}
	if err := caller.RegisterModule(&ast.Module{Name: "Client", Kind: ast.StandardModule, Declarations: []ast.Declaration{
		&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{{Name: "value", Type: &ast.TypeReference{Name: "Long"}}}},
		procedure("Run", ast.SubProcedure, nil, nil, "value = 10\nCall Lib.Api.MutateThenRaise(value)"),
	}}); err != nil {
		t.Fatal(err)
	}

	if err := caller.ExecuteModule("Client", parseStatementsForContext("Run()")); err == nil {
		t.Fatal("expected source-level cross-project runtime error")
	}
	value, err := caller.modules["client"].variables.Get("value")
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := value.Int64(); got != 14 {
		t.Fatalf("caller value after callee error = %d, want 14", got)
	}
	calls, err := target.modules["api"].variables.Get("Calls")
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := calls.Int64(); got != 1 {
		t.Fatalf("callee Calls = %d, want 1", got)
	}
	if caller.callDepth != 0 || target.callDepth != 0 ||
		len(caller.callStack) != 0 || len(target.callStack) != 0 ||
		caller.executeDepth != 0 || target.executeDepth != 0 {
		t.Fatalf("source-level frame leaked: caller=%d/%d/%d target=%d/%d/%d",
			caller.callDepth, len(caller.callStack), caller.executeDepth,
			target.callDepth, len(target.callStack), target.executeDepth)
	}
	if caller.currentModule != nil || target.currentModule != nil {
		t.Fatalf("source-level current module leaked: caller=%v target=%v", caller.currentModule, target.currentModule)
	}
	if caller.Variables != caller.rootVariables || target.Variables != target.rootVariables {
		t.Fatal("source-level procedure environment was not restored")
	}
}

func TestSourceLevelAtoBtoAByRefCallbackRestoresFramesAfterRuntimeError(t *testing.T) {
	projectA := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	projectB := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})

	if err := projectA.RegisterModule(&ast.Module{Name: "Api", Kind: ast.StandardModule, Declarations: []ast.Declaration{
		procedure("Leaf", ast.SubProcedure, []*ast.Parameter{{
			Name: "value", Passing: ast.ByRef, Type: &ast.TypeReference{Name: "Long"},
		}}, nil, "value = value + 5\nErr.Raise 5"),
	}}); err != nil {
		t.Fatal(err)
	}
	if err := projectA.RegisterModule(&ast.Module{Name: "Client", Kind: ast.StandardModule, Declarations: []ast.Declaration{
		&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{{Name: "value", Type: &ast.TypeReference{Name: "Long"}}}},
		procedure("Run", ast.SubProcedure, nil, nil, "value = 10\nCall Lib.Api.Middle(value)"),
	}}); err != nil {
		t.Fatal(err)
	}
	if err := projectB.RegisterModule(&ast.Module{Name: "Api", Kind: ast.StandardModule, Declarations: []ast.Declaration{
		&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{{Name: "Calls", Type: &ast.TypeReference{Name: "Long"}}}},
		procedure("Middle", ast.SubProcedure, []*ast.Parameter{{
			Name: "value", Passing: ast.ByRef, Type: &ast.TypeReference{Name: "Long"},
		}}, nil, "Calls = Calls + 1\nCall Root.Api.Leaf(value)"),
	}}); err != nil {
		t.Fatal(err)
	}
	if err := projectA.RegisterProjectReference("Lib", projectB); err != nil {
		t.Fatal(err)
	}
	if err := projectB.RegisterProjectReference("Root", projectA); err != nil {
		t.Fatal(err)
	}

	err := projectA.ExecuteModule("Client", parseStatementsForContext("Run()"))
	if err == nil {
		t.Fatal("expected callback runtime error to propagate to project A")
	}
	value, getErr := projectA.modules["client"].variables.Get("value")
	if getErr != nil {
		t.Fatal(getErr)
	}
	if got, _ := value.Int64(); got != 15 {
		t.Fatalf("caller value after A -> B -> A callback error = %d, want 15", got)
	}
	calls, getErr := projectB.modules["api"].variables.Get("Calls")
	if getErr != nil {
		t.Fatal(getErr)
	}
	if got, _ := calls.Int64(); got != 1 {
		t.Fatalf("project B Calls = %d, want 1", got)
	}
	if projectA.callDepth != 0 || projectB.callDepth != 0 ||
		len(projectA.callStack) != 0 || len(projectB.callStack) != 0 ||
		projectA.executeDepth != 0 || projectB.executeDepth != 0 ||
		projectA.projectExecution.depth() != 0 {
		t.Fatalf("A -> B -> A callback leaked frames: A=%d/%d/%d B=%d/%d/%d coordinator=%d",
			projectA.callDepth, len(projectA.callStack), projectA.executeDepth,
			projectB.callDepth, len(projectB.callStack), projectB.executeDepth,
			projectA.projectExecution.depth())
	}
	if projectA.currentModule != nil || projectB.currentModule != nil {
		t.Fatalf("current module leaked: A=%v B=%v", projectA.currentModule, projectB.currentModule)
	}
	if projectA.Variables != projectA.rootVariables || projectB.Variables != projectB.rootVariables {
		t.Fatal("root variable environment was not restored after callback error")
	}
}

func TestCrossProjectErrorIsHandledByCallingProjectsResumeNext(t *testing.T) {
	target := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := target.RegisterModule(&ast.Module{Name: "Api", Kind: ast.StandardModule, Declarations: []ast.Declaration{
		&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{{Name: "Calls", Type: &ast.TypeReference{Name: "Long"}}}},
		procedure("Fail", ast.SubProcedure, nil, nil, "Calls = Calls + 1\nErr.Raise 5"),
	}}); err != nil {
		t.Fatal(err)
	}

	caller := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := caller.RegisterProjectReference("Lib", target); err != nil {
		t.Fatal(err)
	}
	if err := caller.RegisterModule(&ast.Module{Name: "Client", Kind: ast.StandardModule, Declarations: []ast.Declaration{
		&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{
			{Name: "After", Type: &ast.TypeReference{Name: "Long"}},
			{Name: "ErrorNumber", Type: &ast.TypeReference{Name: "Long"}},
		}},
		procedure("Run", ast.SubProcedure, nil, nil,
			"On Error Resume Next\nCall Lib.Api.Fail\nErrorNumber = Err.Number\nAfter = After + 1"),
	}}); err != nil {
		t.Fatal(err)
	}

	if err := caller.ExecuteModule("Client", parseStatementsForContext("Run()")); err != nil {
		t.Fatalf("caller On Error Resume Next did not handle referenced-project error: %v", err)
	}
	for _, tc := range []struct {
		name string
		want int64
	}{{"After", 1}, {"ErrorNumber", 5}} {
		value, err := caller.modules["client"].variables.Get(tc.name)
		if err != nil {
			t.Fatal(err)
		}
		if got, _ := value.Int64(); got != tc.want {
			t.Errorf("caller %s = %d, want %d", tc.name, got, tc.want)
		}
	}
	calls, _ := target.modules["api"].variables.Get("Calls")
	if got, _ := calls.Int64(); got != 1 {
		t.Fatalf("target Calls = %d, want 1", got)
	}
	if target.resumeState.resumeNext || target.resumeState.handlerActive || target.resumeState.errorLabel != "" {
		t.Fatalf("caller error handler leaked into target context: resumeNext=%v active=%v label=%q",
			target.resumeState.resumeNext, target.resumeState.handlerActive, target.resumeState.errorLabel)
	}
	if caller.callDepth != 0 || target.callDepth != 0 ||
		len(caller.callStack) != 0 || len(target.callStack) != 0 ||
		caller.projectExecution.depth() != 0 {
		t.Fatal("cross-project Resume Next left execution frames behind")
	}
}

func TestReferencedProjectResumeNextRemainsLocalToTargetProcedure(t *testing.T) {
	target := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := target.RegisterModule(&ast.Module{Name: "Api", Kind: ast.StandardModule, Declarations: []ast.Declaration{
		&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{{Name: "After", Type: &ast.TypeReference{Name: "Long"}}}},
		procedure("Fail", ast.SubProcedure, nil, nil, "Err.Raise 5"),
		procedure("Handle", ast.SubProcedure, nil, nil,
			"On Error Resume Next\nCall Fail\nAfter = After + 1"),
	}}); err != nil {
		t.Fatal(err)
	}

	caller := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := caller.RegisterProjectReference("Lib", target); err != nil {
		t.Fatal(err)
	}
	if err := caller.RegisterModule(&ast.Module{Name: "Client", Kind: ast.StandardModule, Declarations: []ast.Declaration{
		&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{{Name: "After", Type: &ast.TypeReference{Name: "Long"}}}},
		procedure("Run", ast.SubProcedure, nil, nil, "Call Lib.Api.Handle\nAfter = After + 1"),
	}}); err != nil {
		t.Fatal(err)
	}

	if err := caller.ExecuteModule("Client", parseStatementsForContext("Run()")); err != nil {
		t.Fatalf("target-local Resume Next did not handle target's own error: %v", err)
	}
	for _, tc := range []struct {
		context *EvaluationContext
		module  string
		name    string
		want    int64
	}{{target, "api", "After", 1}, {caller, "client", "After", 1}} {
		value, err := tc.context.modules[tc.module].variables.Get(tc.name)
		if err != nil {
			t.Fatal(err)
		}
		if got, _ := value.Int64(); got != tc.want {
			t.Errorf("%s.%s = %d, want %d", tc.module, tc.name, got, tc.want)
		}
	}
	if caller.resumeState.resumeNext || caller.resumeState.handlerActive || caller.resumeState.errorLabel != "" {
		t.Fatalf("target Resume Next leaked into caller context: resumeNext=%v active=%v label=%q",
			caller.resumeState.resumeNext, caller.resumeState.handlerActive, caller.resumeState.errorLabel)
	}
	if caller.projectExecution.depth() != 0 || caller.callDepth != 0 || target.callDepth != 0 {
		t.Fatal("project-local Resume Next left execution depth behind")
	}
}

func TestSourceLevelCrossProjectByRefArrayWritesSurviveRuntimeError(t *testing.T) {
	caller := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	target := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})

	if err := target.RegisterModule(&ast.Module{Name: "Api", Kind: ast.StandardModule, Declarations: []ast.Declaration{
		&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{{Name: "Calls", Type: &ast.TypeReference{Name: "Long"}}}},
		procedure("MutateThenRaise", ast.SubProcedure, []*ast.Parameter{{
			Name: "items", Passing: ast.ByRef, Type: &ast.TypeReference{Name: "Long"},
			Dimensions: []*ast.ArrayBound{{Upper: parseExpressionForContext("2")}},
		}}, nil, "items(-1) = items(-1) + 10\nitems(2) = 99\nCalls = Calls + 1\nErr.Raise 5"),
	}}); err != nil {
		t.Fatal(err)
	}
	if err := caller.RegisterProjectReference("Lib", target); err != nil {
		t.Fatal(err)
	}
	if err := caller.RegisterModule(&ast.Module{Name: "Client", Kind: ast.StandardModule, Declarations: []ast.Declaration{
		&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{{Name: "items", Type: &ast.TypeReference{Name: "Long"}, IsArray: true,
			Dimensions: []*ast.ArrayBound{{Lower: parseExpressionForContext("-1"), Upper: parseExpressionForContext("2")}}}}},
		procedure("Run", ast.SubProcedure, nil, nil, "items(-1) = 1\nitems(2) = 2\nCall Lib.Api.MutateThenRaise(items)"),
	}}); err != nil {
		t.Fatal(err)
	}

	if err := caller.ExecuteModule("Client", parseStatementsForContext("Run()")); err == nil {
		t.Fatal("expected source-level cross-project array runtime error")
	}
	arrayValue, err := caller.modules["client"].variables.Get("items")
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		index int64
		want  int64
	}{{index: -1, want: 11}, {index: 2, want: 99}} {
		gotValue, getErr := arrayValue.ArrayAt([]int64{tc.index})
		if getErr != nil {
			t.Fatalf("read items(%d): %v", tc.index, getErr)
		}
		got, _ := gotValue.Int64()
		if got != tc.want {
			t.Fatalf("items(%d) after callee error = %d, want %d", tc.index, got, tc.want)
		}
	}
	calls, err := target.modules["api"].variables.Get("Calls")
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := calls.Int64(); got != 1 {
		t.Fatalf("callee Calls = %d, want 1", got)
	}
	if caller.callDepth != 0 || target.callDepth != 0 ||
		len(caller.callStack) != 0 || len(target.callStack) != 0 ||
		caller.executeDepth != 0 || target.executeDepth != 0 ||
		caller.projectExecution.depth() != 0 {
		t.Fatalf("cross-project array error leaked frames: caller=%d/%d/%d target=%d/%d/%d coordinator=%d",
			caller.callDepth, len(caller.callStack), caller.executeDepth,
			target.callDepth, len(target.callStack), target.executeDepth,
			caller.projectExecution.depth())
	}
	if caller.currentModule != nil || target.currentModule != nil {
		t.Fatalf("current module leaked: caller=%v target=%v", caller.currentModule, target.currentModule)
	}
	if caller.Variables != caller.rootVariables || target.Variables != target.rootVariables {
		t.Fatal("root variable environment was not restored after array callback error")
	}
}

func TestCrossProjectRuntimeErrorIsRecordedInBothProjectErrStates(t *testing.T) {
	target := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := target.RegisterModule(&ast.Module{Name: "Api", Kind: ast.StandardModule, Declarations: []ast.Declaration{
		procedure("Fail", ast.SubProcedure, nil, nil, "Err.Raise 5, \"CrossProjectTest\", \"target failure\", \"office-help.chm\", 88"),
	}}); err != nil {
		t.Fatal(err)
	}

	caller := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := caller.RegisterProjectReference("Lib", target); err != nil {
		t.Fatal(err)
	}
	if err := caller.RegisterModule(&ast.Module{Name: "Client", Kind: ast.StandardModule, Declarations: []ast.Declaration{
		&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{
			{Name: "ErrorNumber", Type: &ast.TypeReference{Name: "Long"}},
			{Name: "ErrorDescription", Type: &ast.TypeReference{Name: "String"}},
			{Name: "ErrorSource", Type: &ast.TypeReference{Name: "String"}},
			{Name: "ErrorHelpFile", Type: &ast.TypeReference{Name: "String"}},
			{Name: "ErrorHelpContext", Type: &ast.TypeReference{Name: "Long"}},
			{Name: "ClearedNumber", Type: &ast.TypeReference{Name: "Long"}},
		}},
		procedure("Run", ast.SubProcedure, nil, nil,
			"On Error Resume Next\nCall Lib.Api.Fail\nErrorNumber = Err.Number\nErrorDescription = Err.Description\nErrorSource = Err.Source\nErrorHelpFile = Err.HelpFile\nErrorHelpContext = Err.HelpContext\nErr.Clear\nClearedNumber = Err.Number"),
	}}); err != nil {
		t.Fatal(err)
	}

	if err := caller.ExecuteModule("Client", parseStatementsForContext("Run()")); err != nil {
		t.Fatalf("caller Resume Next did not handle referenced-project error: %v", err)
	}
	number, err := caller.modules["client"].variables.Get("ErrorNumber")
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := number.Int64(); got != 5 {
		t.Fatalf("caller Err.Number = %d, want 5", got)
	}
	description, err := caller.modules["client"].variables.Get("ErrorDescription")
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := description.Text(); got != "target failure" {
		t.Fatalf("caller Err.Description = %q, want target failure", got)
	}
	for _, tc := range []struct {
		name string
		want string
	}{
		{"ErrorSource", "CrossProjectTest"},
		{"ErrorHelpFile", "office-help.chm"},
	} {
		value, getErr := caller.modules["client"].variables.Get(tc.name)
		if getErr != nil {
			t.Fatal(getErr)
		}
		if got, _ := value.Text(); got != tc.want {
			t.Errorf("caller %s = %q, want %q", tc.name, got, tc.want)
		}
	}
	helpContext, err := caller.modules["client"].variables.Get("ErrorHelpContext")
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := helpContext.Int64(); got != 88 {
		t.Fatalf("caller Err.HelpContext = %d, want 88", got)
	}
	clearedNumber, err := caller.modules["client"].variables.Get("ClearedNumber")
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := clearedNumber.Int64(); got != 0 {
		t.Fatalf("caller Err.Number after Err.Clear = %d, want 0", got)
	}
	if caller.errState.number != 0 || caller.errState.description != "" {
		t.Fatalf("caller Err state after Err.Clear = (%d, %q), want cleared", caller.errState.number, caller.errState.description)
	}
	if target.errState.number != 5 || target.errState.description != "target failure" ||
		target.errState.source != "CrossProjectTest" || target.errState.helpFile != "office-help.chm" ||
		target.errState.helpContext != 88 {
		t.Fatalf("target Err state = %#v, want preserved source/help metadata", target.errState)
	}
	if caller.callDepth != 0 || target.callDepth != 0 ||
		len(caller.callStack) != 0 || len(target.callStack) != 0 ||
		caller.projectExecution.depth() != 0 {
		t.Fatal("cross-project Err state propagation left execution frames behind")
	}
}

func TestSourceLevelCrossProjectByRefNestedUDTWritesSurviveRuntimeError(t *testing.T) {
	library, err := project.New("NestedUDTErrorLibrary")
	if err != nil {
		t.Fatal(err)
	}
	library.GUID = "{NESTED-UDT-ERROR-LIBRARY}"
	types := &ast.Module{Name: "Types", Kind: ast.StandardModule, Declarations: []ast.Declaration{
		&ast.UserTypeDeclaration{Access: ast.PublicAccess, Name: "LineItem", Fields: []*ast.VariableDeclarator{
			{Name: "Count", Type: &ast.TypeReference{Name: "Long"}},
			{Name: "Values", Type: &ast.TypeReference{Name: "Long"}, IsArray: true},
		}},
		&ast.UserTypeDeclaration{Access: ast.PublicAccess, Name: "Invoice", Fields: []*ast.VariableDeclarator{
			udtField("Item", "LineItem"),
		}},
	}}
	if _, err := library.AddModule(types, "Types.bas"); err != nil {
		t.Fatal(err)
	}
	target := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := target.SetProjectIdentity(library.Identity()); err != nil {
		t.Fatal(err)
	}
	if err := target.RegisterModule(types); err != nil {
		t.Fatal(err)
	}
	if err := target.RegisterModule(&ast.Module{Name: "Api", Kind: ast.StandardModule, Declarations: []ast.Declaration{
		&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{{Name: "Calls", Type: &ast.TypeReference{Name: "Long"}}}},
		procedure("MutateThenRaise", ast.SubProcedure, []*ast.Parameter{{
			Name: "item", Passing: ast.ByRef, Type: &ast.TypeReference{Name: "LineItem"},
		}}, nil, `item.Count = item.Count + 4
item.Values(2) = item.Values(2) + 8
Calls = Calls + 1
Err.Raise 5, "NestedUDTTest", "nested UDT mutation completed"`),
	}}); err != nil {
		t.Fatal(err)
	}

	consumer, err := project.New("NestedUDTErrorConsumer")
	if err != nil {
		t.Fatal(err)
	}
	consumer.GUID = "{NESTED-UDT-ERROR-CONSUMER}"
	if err := consumer.AddProjectReference("Lib", library); err != nil {
		t.Fatal(err)
	}
	resolver, err := semantic.BuildProjectReferenceResolver(consumer)
	if err != nil {
		t.Fatal(err)
	}
	caller := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := caller.SetProjectIdentity(consumer.Identity()); err != nil {
		t.Fatal(err)
	}
	if err := caller.ImportReferencedUserTypeGraphFromResolver(resolver, "Lib", "Types", "Invoice"); err != nil {
		t.Fatal(err)
	}
	if err := caller.RegisterProjectReference("Lib", target); err != nil {
		t.Fatal(err)
	}
	if err := caller.RegisterModule(&ast.Module{Name: "Client", Kind: ast.StandardModule, Declarations: []ast.Declaration{
		&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{{Name: "invoice", Type: &ast.TypeReference{Name: "Invoice"}}}},
		procedure("Run", ast.SubProcedure, nil, nil, `invoice.Item.Count = 3
ReDim invoice.Item.Values(1 To 3)
invoice.Item.Values(2) = 10
Call Lib.Api.MutateThenRaise(invoice.Item)`),
	}}); err != nil {
		t.Fatal(err)
	}

	if err := caller.ExecuteModule("Client", parseStatementsForContext("Run()")); err == nil {
		t.Fatal("expected cross-project nested UDT runtime error")
	}
	invoice, err := caller.modules["client"].variables.Get("invoice")
	if err != nil {
		t.Fatal(err)
	}
	item, err := invoice.Field("Item")
	if err != nil {
		t.Fatal(err)
	}
	count, err := item.Field("Count")
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := count.Int64(); got != 7 {
		t.Fatalf("invoice.Item.Count after callee error = %d, want 7", got)
	}
	values, err := item.Field("Values")
	if err != nil {
		t.Fatal(err)
	}
	value, err := values.ArrayAt([]int64{2})
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := value.Int64(); got != 18 {
		t.Fatalf("invoice.Item.Values(2) after callee error = %d, want 18", got)
	}
	identity, err := item.UserDefinedTypeIdentity()
	if err != nil {
		t.Fatal(err)
	}
	if want := library.Identity() + ".types.lineitem"; identity != want {
		t.Fatalf("nested UDT identity after error = %q, want %q", identity, want)
	}
	calls, err := target.modules["api"].variables.Get("Calls")
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := calls.Int64(); got != 1 {
		t.Fatalf("target Calls = %d, want 1", got)
	}
	if caller.callDepth != 0 || target.callDepth != 0 ||
		len(caller.callStack) != 0 || len(target.callStack) != 0 ||
		caller.executeDepth != 0 || target.executeDepth != 0 ||
		caller.projectExecution.depth() != 0 {
		t.Fatalf("cross-project UDT error leaked frames: caller=%d/%d/%d target=%d/%d/%d coordinator=%d",
			caller.callDepth, len(caller.callStack), caller.executeDepth,
			target.callDepth, len(target.callStack), target.executeDepth,
			caller.projectExecution.depth())
	}
	if caller.currentModule != nil || target.currentModule != nil ||
		caller.Variables != caller.rootVariables || target.Variables != target.rootVariables {
		t.Fatal("cross-project UDT error did not restore module and root variable environments")
	}
}

func TestCrossProjectUnhandledErrorEntersCallerGoToHandlerAndResumesNext(t *testing.T) {
	target := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := target.RegisterModule(&ast.Module{Name: "Api", Kind: ast.StandardModule, Declarations: []ast.Declaration{
		&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{{Name: "Calls", Type: &ast.TypeReference{Name: "Long"}}}},
		procedure("Fail", ast.SubProcedure, nil, nil, "Calls = Calls + 1\nErr.Raise 5, \"TargetApi\", \"cross-project failure\""),
	}}); err != nil {
		t.Fatal(err)
	}

	caller := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := caller.RegisterProjectReference("Lib", target); err != nil {
		t.Fatal(err)
	}
	if err := caller.RegisterModule(&ast.Module{Name: "Client", Kind: ast.StandardModule, Declarations: []ast.Declaration{
		&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{
			{Name: "After", Type: &ast.TypeReference{Name: "Long"}},
			{Name: "HandledNumber", Type: &ast.TypeReference{Name: "Long"}},
		}},
		procedure("Run", ast.SubProcedure, nil, nil, `On Error GoTo Handler
Call Lib.Api.Fail
After = After + 100
GoTo Done
Handler:
HandledNumber = Err.Number
Resume Next
Done:
After = After + 1`),
	}}); err != nil {
		t.Fatal(err)
	}

	if err := caller.ExecuteModule("Client", parseStatementsForContext("Run()")); err != nil {
		t.Fatalf("caller GoTo handler did not handle referenced-project error: %v", err)
	}
	for _, tc := range []struct {
		name string
		want int64
	}{{"After", 101}, {"HandledNumber", 5}} {
		value, err := caller.modules["client"].variables.Get(tc.name)
		if err != nil {
			t.Fatal(err)
		}
		if got, _ := value.Int64(); got != tc.want {
			t.Errorf("caller %s = %d, want %d", tc.name, got, tc.want)
		}
	}
	calls, err := target.modules["api"].variables.Get("Calls")
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := calls.Int64(); got != 1 {
		t.Fatalf("target Calls = %d, want 1", got)
	}
	if caller.resumeState.handlerActive || caller.resumeState.errorLabel != "" {
		t.Fatalf("caller handler state after Resume Next = active:%v label:%q", caller.resumeState.handlerActive, caller.resumeState.errorLabel)
	}
	if target.resumeState.resumeNext || target.resumeState.handlerActive || target.resumeState.errorLabel != "" {
		t.Fatalf("caller handler leaked into target: resumeNext=%v active=%v label=%q",
			target.resumeState.resumeNext, target.resumeState.handlerActive, target.resumeState.errorLabel)
	}
	if caller.callDepth != 0 || target.callDepth != 0 ||
		len(caller.callStack) != 0 || len(target.callStack) != 0 ||
		caller.executeDepth != 0 || target.executeDepth != 0 ||
		caller.projectExecution.depth() != 0 {
		t.Fatal("cross-project GoTo handler left execution frames behind")
	}
}

func TestSourceLevelAtoBtoAErrorHandlersRemainScopedAcrossCallbacks(t *testing.T) {
	projectA := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	projectB := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})

	if err := projectA.RegisterModule(&ast.Module{Name: "Api", Kind: ast.StandardModule, Declarations: []ast.Declaration{
		procedure("Leaf", ast.SubProcedure, nil, nil, `On Error GoTo LeafHandler
Err.Raise 5, "Leaf", "leaf failure"
GoTo LeafDone
LeafHandler:
Resume Next
LeafDone:`),
	}}); err != nil {
		t.Fatal(err)
	}
	if err := projectA.RegisterModule(&ast.Module{Name: "Client", Kind: ast.StandardModule, Declarations: []ast.Declaration{
		&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{{Name: "After", Type: &ast.TypeReference{Name: "Long"}}}},
		procedure("Run", ast.SubProcedure, nil, nil, `On Error GoTo CallerHandler
Call Lib.Api.Middle
After = After + 10
GoTo CallerDone
CallerHandler:
After = After + 100
Resume Next
CallerDone:
After = After + 1`),
	}}); err != nil {
		t.Fatal(err)
	}
	if err := projectB.RegisterModule(&ast.Module{Name: "Api", Kind: ast.StandardModule, Declarations: []ast.Declaration{
		&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{{Name: "After", Type: &ast.TypeReference{Name: "Long"}}}},
		procedure("Middle", ast.SubProcedure, nil, nil, `On Error GoTo MiddleHandler
Call Root.Api.Leaf
Err.Raise 6, "Middle", "middle failure"
GoTo MiddleDone
MiddleHandler:
After = After + 1
Resume Next
MiddleDone:`),
	}}); err != nil {
		t.Fatal(err)
	}
	if err := projectA.RegisterProjectReference("Lib", projectB); err != nil {
		t.Fatal(err)
	}
	if err := projectB.RegisterProjectReference("Root", projectA); err != nil {
		t.Fatal(err)
	}

	if err := projectA.ExecuteModule("Client", parseStatementsForContext("Run()")); err != nil {
		t.Fatalf("nested project-local handlers should handle their own errors: %v", err)
	}
	for _, tc := range []struct {
		ctx  *EvaluationContext
		mod  string
		name string
		want int64
	}{{projectA, "client", "After", 11}, {projectB, "api", "After", 1}} {
		value, err := tc.ctx.modules[tc.mod].variables.Get(tc.name)
		if err != nil {
			t.Fatal(err)
		}
		if got, _ := value.Int64(); got != tc.want {
			t.Errorf("%s.%s = %d, want %d", tc.mod, tc.name, got, tc.want)
		}
	}
	for name, ctx := range map[string]*EvaluationContext{"A": projectA, "B": projectB} {
		if ctx.resumeState.handlerActive || ctx.resumeState.resumeNext || ctx.resumeState.errorLabel != "" {
			t.Errorf("project %s retained handler state: active=%v resumeNext=%v label=%q",
				name, ctx.resumeState.handlerActive, ctx.resumeState.resumeNext, ctx.resumeState.errorLabel)
		}
		if ctx.callDepth != 0 || len(ctx.callStack) != 0 || ctx.executeDepth != 0 {
			t.Errorf("project %s retained execution frames: depth=%d stack=%d execute=%d",
				name, ctx.callDepth, len(ctx.callStack), ctx.executeDepth)
		}
		if ctx.currentModule != nil || ctx.Variables != ctx.rootVariables {
			t.Errorf("project %s did not restore module/root environment", name)
		}
	}
	if projectA.projectExecution.depth() != 0 {
		t.Fatalf("shared coordinator depth = %d, want 0", projectA.projectExecution.depth())
	}
}

func TestCrossProjectResumeRetriesTheFailingCallSite(t *testing.T) {
	target := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := target.RegisterModule(&ast.Module{Name: "Api", Kind: ast.StandardModule, Declarations: []ast.Declaration{
		&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{{Name: "Calls", Type: &ast.TypeReference{Name: "Long"}}}},
		procedure("FailOnce", ast.SubProcedure, nil, nil, `Calls = Calls + 1
If Calls = 1 Then
Err.Raise 5, "FailOnce", "retry me"
End If`),
	}}); err != nil {
		t.Fatal(err)
	}
	caller := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := caller.RegisterProjectReference("Lib", target); err != nil {
		t.Fatal(err)
	}
	if err := caller.RegisterModule(&ast.Module{Name: "Client", Kind: ast.StandardModule, Declarations: []ast.Declaration{
		&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{{Name: "After", Type: &ast.TypeReference{Name: "Long"}}}},
		procedure("Run", ast.SubProcedure, nil, nil, `On Error GoTo Handler
Call Lib.Api.FailOnce
After = After + 1
GoTo Done
Handler:
Resume
Done:`),
	}}); err != nil {
		t.Fatal(err)
	}
	if err := caller.ExecuteModule("Client", parseStatementsForContext("Run()")); err != nil {
		t.Fatalf("cross-project Resume retry failed: %v", err)
	}
	calls, err := target.modules["api"].variables.Get("Calls")
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := calls.Int64(); got != 2 {
		t.Fatalf("target Calls = %d, want 2 (failed call must be retried)", got)
	}
	after, err := caller.modules["client"].variables.Get("After")
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := after.Int64(); got != 1 {
		t.Fatalf("caller After = %d, want 1", got)
	}
	if caller.resumeState.handlerActive || caller.resumeState.errorLabel != "" || target.resumeState.handlerActive || target.resumeState.errorLabel != "" {
		t.Fatal("Resume retry left an active handler in one of the projects")
	}
	if caller.projectExecution.depth() != 0 || caller.callDepth != 0 || target.callDepth != 0 {
		t.Fatal("cross-project Resume retry leaked execution depth")
	}
}

func TestCrossProjectResumeLabelContinuesAtCallerLabel(t *testing.T) {
	target := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := target.RegisterModule(&ast.Module{Name: "Api", Kind: ast.StandardModule, Declarations: []ast.Declaration{
		&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{{Name: "Calls", Type: &ast.TypeReference{Name: "Long"}}}},
		procedure("Fail", ast.SubProcedure, nil, nil, `Calls = Calls + 1
Err.Raise 5, "Fail", "jump to caller label"`),
	}}); err != nil {
		t.Fatal(err)
	}
	caller := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := caller.RegisterProjectReference("Lib", target); err != nil {
		t.Fatal(err)
	}
	if err := caller.RegisterModule(&ast.Module{Name: "Client", Kind: ast.StandardModule, Declarations: []ast.Declaration{
		&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{{Name: "BeforeLabel", Type: &ast.TypeReference{Name: "Long"}}, {Name: "AfterLabel", Type: &ast.TypeReference{Name: "Long"}}}},
		procedure("Run", ast.SubProcedure, nil, nil, `On Error GoTo Handler
Call Lib.Api.Fail
BeforeLabel = 99
GoTo Done
Handler:
Resume ContinueAt
ContinueAt:
AfterLabel = AfterLabel + 1
Done:`),
	}}); err != nil {
		t.Fatal(err)
	}
	if err := caller.ExecuteModule("Client", parseStatementsForContext("Run()")); err != nil {
		t.Fatalf("cross-project Resume label failed: %v", err)
	}
	for _, tc := range []struct {
		name string
		want int64
	}{{"BeforeLabel", 0}, {"AfterLabel", 1}} {
		value, err := caller.modules["client"].variables.Get(tc.name)
		if err != nil {
			t.Fatal(err)
		}
		if got, _ := value.Int64(); got != tc.want {
			t.Errorf("%s = %d, want %d", tc.name, got, tc.want)
		}
	}
	calls, err := target.modules["api"].variables.Get("Calls")
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := calls.Int64(); got != 1 {
		t.Fatalf("target Calls = %d, want 1", got)
	}
	if caller.resumeState.handlerActive || caller.resumeState.errorLabel != "" || caller.projectExecution.depth() != 0 {
		t.Fatal("cross-project Resume label left caller handler/coordinator state behind")
	}
}

func TestAtoBtoAHandlerRemainsActiveAcrossNestedProjectHandler(t *testing.T) {
	projectA := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	projectB := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})

	if err := projectA.RegisterModule(&ast.Module{Name: "Api", Kind: ast.StandardModule, Declarations: []ast.Declaration{
		&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{
			{Name: "AfterCallback", Type: &ast.TypeReference{Name: "Long"}},
			{Name: "HandlerEntered", Type: &ast.TypeReference{Name: "Long"}},
			{Name: "HandlerAfterNestedCall", Type: &ast.TypeReference{Name: "Long"}},
		}},
		procedure("Callback", ast.SubProcedure, nil, nil, `On Error GoTo Handler
Call Lib.Api.Fail
AfterCallback = AfterCallback + 10
GoTo Done
Handler:
HandlerEntered = HandlerEntered + 1
Call Lib.Api.FailHandled
HandlerAfterNestedCall = HandlerAfterNestedCall + 1
Resume Next
Done:
AfterCallback = AfterCallback + 100`),
	}}); err != nil {
		t.Fatal(err)
	}
	if err := projectB.RegisterModule(&ast.Module{Name: "Api", Kind: ast.StandardModule, Declarations: []ast.Declaration{
		&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{
			{Name: "NestedHandled", Type: &ast.TypeReference{Name: "Long"}},
		}},
		procedure("Middle", ast.SubProcedure, nil, nil, `Call Root.Api.Callback`),
		procedure("Fail", ast.SubProcedure, nil, nil, `Err.Raise 5, "ProjectB.Fail", "initial failure"`),
		procedure("FailHandled", ast.SubProcedure, nil, nil, `On Error GoTo Handler
Err.Raise 6, "ProjectB.FailHandled", "nested handled failure"
GoTo Done
Handler:
NestedHandled = NestedHandled + 1
Resume Next
Done:`),
	}}); err != nil {
		t.Fatal(err)
	}
	if err := projectA.RegisterProjectReference("Lib", projectB); err != nil {
		t.Fatal(err)
	}
	if err := projectB.RegisterProjectReference("Root", projectA); err != nil {
		t.Fatal(err)
	}
	if err := projectA.ExecuteModule("Api", parseStatementsForContext("Call Lib.Api.Middle")); err != nil {
		t.Fatalf("nested project handler should return to the still-active A handler: %v", err)
	}

	for _, tc := range []struct {
		ctx  *EvaluationContext
		mod  string
		name string
		want int64
	}{
		{projectA, "api", "AfterCallback", 110},
		{projectA, "api", "HandlerEntered", 1},
		{projectA, "api", "HandlerAfterNestedCall", 1},
		{projectB, "api", "NestedHandled", 1},
	} {
		value, err := tc.ctx.modules[tc.mod].variables.Get(tc.name)
		if err != nil {
			t.Fatal(err)
		}
		if got, _ := value.Int64(); got != tc.want {
			t.Errorf("%s.%s = %d, want %d", tc.mod, tc.name, got, tc.want)
		}
	}
	for name, ctx := range map[string]*EvaluationContext{"A": projectA, "B": projectB} {
		if ctx.resumeState.handlerActive || ctx.resumeState.resumeNext || ctx.resumeState.errorLabel != "" {
			t.Errorf("project %s retained handler state: active=%v resumeNext=%v label=%q",
				name, ctx.resumeState.handlerActive, ctx.resumeState.resumeNext, ctx.resumeState.errorLabel)
		}
		if ctx.callDepth != 0 || len(ctx.callStack) != 0 || ctx.executeDepth != 0 {
			t.Errorf("project %s retained execution frames: depth=%d stack=%d execute=%d",
				name, ctx.callDepth, len(ctx.callStack), ctx.executeDepth)
		}
		if ctx.currentModule != nil || ctx.Variables != ctx.rootVariables {
			t.Errorf("project %s did not restore module/root environment", name)
		}
	}
	if projectA.projectExecution.depth() != 0 {
		t.Fatalf("shared coordinator depth = %d, want 0", projectA.projectExecution.depth())
	}
}


func TestInvokePublicProcedureEvaluatesOptionalDefaultInDeclaringModuleScope(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	longType := &ast.TypeReference{Name: "Long"}
	module := &ast.Module{
		Name: "OptionalDefaults",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			&ast.ConstantDeclaration{
				Name: "DefaultValue",
				Type: longType,
				Value: parseExpressionForContext("7"),
			},
			procedure("ReadDefault", ast.FunctionProcedure, []*ast.Parameter{{
				Name: "value", Type: longType, Passing: ast.ByVal,
				Optional: true, Default: &ast.IdentifierExpression{Name: "DefaultValue"},
			}}, longType, "ReadDefault = value"),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("DefaultValue", runtime.Long(99)); err != nil {
		t.Fatal(err)
	}
	result, err := ctx.InvokePublicProcedure("OptionalDefaults", "ReadDefault", nil)
	if err != nil {
		t.Fatalf("invoke public procedure: %v", err)
	}
	if got, _ := result.Int64(); got != 7 {
		t.Fatalf("Optional default = %d, want declaring-module constant 7", got)
	}
}


func TestReferencedProjectOptionalDefaultUsesTargetModuleAfterNestedCall(t *testing.T) {
	target := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	longType := &ast.TypeReference{Name: "Long"}
	module := &ast.Module{
		Name: "OptionalDefaults",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Access: ast.PrivateAccess, Variables: []*ast.VariableDeclarator{{
				Name: "seed", Type: longType,
			}}},
			procedure("SetSeed", ast.SubProcedure, []*ast.Parameter{{
				Name: "value", Passing: ast.ByVal, Type: longType,
			}}, nil, "seed = value"),
			procedure("ReadSeed", ast.FunctionProcedure, nil,
				&ast.TypeReference{Name: "Long"}, "ReadSeed = seed"),
			procedure("DefaultValue", ast.FunctionProcedure, []*ast.Parameter{{
				Name: "fallback", Passing: ast.ByVal, Optional: true,
				Default: parseExpressionForContext("ReadSeed() + seed"),
				Type: longType,
			}}, longType, "DefaultValue = fallback"),
		},
	}
	// Assemble the project-reference graph before registering or executing
	// the target module. Registration validates nested Optional defaults, and
	// must not be allowed to observe a coordinator that has already been used.
	caller := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := caller.RegisterProjectReference("Lib", target); err != nil {
		t.Fatalf("register project reference: %v", err)
	}
	if err := target.RegisterModule(module); err != nil {
		t.Fatalf("register referenced project module: %v", err)
	}
	if err := target.Execute(parseStatementsForContext("OptionalDefaults.SetSeed 40")); err != nil {
		t.Fatalf("initialize referenced project module: %v", err)
	}
	if err := caller.DeclareVariable("seed", runtime.Long(7)); err != nil {
		t.Fatal(err)
	}
	result, err := caller.InvokeReferencedPublicProcedure("Lib", "OptionalDefaults", "DefaultValue", nil)
	if err != nil {
		t.Fatalf("invoke referenced Optional default: %v", err)
	}
	if got, convErr := runtime.Convert(result, runtime.LongKind); convErr != nil {
		t.Fatal(convErr)
	} else if number, _ := got.Int64(); number != 80 {
		t.Fatalf("referenced Optional default = %v, want 80 from target module seed 40", result)
	}

	callerSeed, err := caller.Resolve("seed")
	if err != nil {
		t.Fatal(err)
	}
	if got, convErr := callerSeed.Int64(); convErr != nil || got != 7 {
		t.Fatalf("caller seed after referenced call = %v, %v; want 7", callerSeed, convErr)
	}
	targetSeed, err := target.Evaluate(parseExpressionForContext("OptionalDefaults.ReadSeed()"))
	if err != nil {
		t.Fatalf("read target module after invocation: %v", err)
	}
	if got, convErr := targetSeed.Int64(); convErr != nil || got != 40 {
		t.Fatalf("target module seed after invocation = %v, %v; want 40", targetSeed, convErr)
	}
}


func TestCrossProjectPanicUnwindsEveryFrameAndPreservesStaticStorage(t *testing.T) {
	target := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	panicOnce := true
	if err := target.RegisterBuiltinFunction("PanicOnce", func([]runtime.Variant) (runtime.Variant, error) {
		if panicOnce {
			panicOnce = false
			panic("cross-project panic")
		}
		return runtime.Empty(), nil
	}); err != nil {
		t.Fatalf("register panic builtin: %v", err)
	}
	if err := target.RegisterModule(&ast.Module{
		Name: "Api",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			procedure("Boom", ast.FunctionProcedure, nil, &ast.TypeReference{Name: "Long"},
				"Static count As Long\ncount = count + 1\nPanicOnce()\nBoom = count"),
		},
	}); err != nil {
		t.Fatalf("register target module: %v", err)
	}

	caller := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := caller.RegisterProjectReference("Lib", target); err != nil {
		t.Fatalf("register project reference: %v", err)
	}
	run := procedure("Run", ast.FunctionProcedure, nil, &ast.TypeReference{Name: "Long"},
		"Static calls As Long\ncalls = calls + 1\nRun = Lib.Api.Boom()")
	run.IsStatic = true
	if err := caller.RegisterModule(&ast.Module{
		Name: "Client",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{run},
	}); err != nil {
		t.Fatalf("register caller module: %v", err)
	}

	// Establish a non-default caller error mode in both projects so the
	// panic-unwind assertions verify restoration rather than default state.
	for name, context := range map[string]*EvaluationContext{"caller": caller, "target": target} {
		if err := context.Execute(parseStatementsForContext("On Error Resume Next")); err != nil {
			t.Fatalf("configure %s Resume Next mode: %v", name, err)
		}
	}

	func() {
		defer func() {
			if recovered := recover(); recovered != "cross-project panic" {
				t.Fatalf("panic = %v, want cross-project panic", recovered)
			}
		}()
		_, _ = caller.invokeProcedureDeclaration(run, caller.modules["client"], nil)
	}()

	assertProcedureFrameRestored(t, caller)
	assertProcedureFrameRestored(t, target)
	if got := caller.projectExecution.depth(); got != 0 {
		t.Fatalf("shared coordinator depth after panic = %d, want 0", got)
	}
	if frames := caller.projectExecution.snapshot(); len(frames) != 0 {
		t.Fatalf("shared coordinator retained error frames after panic: %#v", frames)
	}
	if len(caller.modules["client"].staticLocals) == 0 {
		t.Fatal("caller Static storage was lost after nested panic")
	}
	if len(target.modules["api"].staticLocals) == 0 {
		t.Fatal("target Static storage was lost after nested panic")
	}

	result, err := caller.Evaluate(parseExpressionForContext("Run()"))
	if err != nil {
		t.Fatalf("retry after cross-project panic: %v", err)
	}
	if got, convErr := result.Int64(); convErr != nil || got != 2 {
		t.Fatalf("retry result = %v, %v; want 2", result, convErr)
	}
	assertProcedureFrameRestored(t, caller)
	assertProcedureFrameRestored(t, target)
	if got := caller.projectExecution.depth(); got != 0 {
		t.Fatalf("shared coordinator depth after retry = %d, want 0", got)
	}
}


func TestNewReferencedClassInstanceUsesOwningProjectContext(t *testing.T) {
	thirdProject, err := project.New("ReferencedClassOwner")
	if err != nil {
		t.Fatal(err)
	}
	thirdProject.GUID = "{REFERENCED-CLASS-OWNER}"
	third := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := third.SetProjectIdentity(thirdProject.Identity()); err != nil {
		t.Fatal(err)
	}
	classModule := &ast.Module{
		Name: "Widget",
		Kind: ast.ClassModule,
		Attributes: []*ast.Attribute{{Name: "VB_Exposed", Value: &ast.IdentifierExpression{Name: "True"}}},
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Access: ast.PrivateAccess, Variables: []*ast.VariableDeclarator{{Name: "Counter", Type: &ast.TypeReference{Name: "Long"}}}},
			&ast.ProcedureDeclaration{
				Access: ast.PublicAccess, Kind: ast.FunctionProcedure, Name: "Increment",
				ReturnType: &ast.TypeReference{Name: "Long"},
				Body: parseStatementsForContext("Counter = Counter + 1\nIncrement = Counter"),
			},
			&ast.ProcedureDeclaration{
				Access: ast.PublicAccess, Kind: ast.PropertyGetProcedure, Name: "Value",
				ReturnType: &ast.TypeReference{Name: "Long"},
				Body: parseStatementsForContext("Value = Counter"),
			},
			&ast.ProcedureDeclaration{
				Access: ast.PublicAccess, Kind: ast.PropertyLetProcedure, Name: "Value",
				Parameters: []*ast.Parameter{{Name: "newValue", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByVal}},
				Body: parseStatementsForContext("Counter = newValue"),
			},
		},
	}
	if err := third.RegisterClassModule(classModule); err != nil {
		t.Fatalf("register owner class: %v", err)
	}

	second := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := second.RegisterProjectReference("ThirdAlias", third); err != nil {
		t.Fatal(err)
	}
	consumer := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := consumer.RegisterProjectReference("SecondAlias", second); err != nil {
		t.Fatal(err)
	}

	created, err := consumer.Evaluate(parseExpressionForContext("New SecondAlias.ThirdAlias.Widget"))
	if err != nil {
		t.Fatalf("evaluate project-qualified New expression: %v", err)
	}
	object, err := created.Object()
	if err != nil {
		t.Fatal(err)
	}
	instance, ok := object.(*classInstance)
	if !ok {
		t.Fatalf("created object = %T, want *classInstance", object)
	}
	if instance.context != third {
		t.Fatal("referenced class instance was not created in its declaring project's context")
	}
	if err := consumer.DeclareVariable("widget", created); err != nil {
		t.Fatal(err)
	}
	if err := consumer.Execute(parseStatementsForContext("widget.Value = 10")); err != nil {
		t.Fatalf("assign referenced Property Let: %v", err)
	}
	propertyValue, err := consumer.Evaluate(parseExpressionForContext("widget.Value"))
	if err != nil {
		t.Fatalf("read referenced Property Get: %v", err)
	}
	if got, _ := propertyValue.Int64(); got != 10 {
		t.Fatalf("referenced Property Get = %d, want 10", got)
	}
	if got := instance.VBAProjectIdentity(); got != thirdProject.Identity() {
		t.Fatalf("instance project identity = %q, want %q", got, thirdProject.Identity())
	}

	first, err := instance.InvokeMember("Increment", nil)
	if err != nil {
		t.Fatal(err)
	}
	secondResult, err := instance.InvokeMember("Increment", nil)
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := first.Int64(); got != 11 {
		t.Fatalf("first Increment result = %d, want 11", got)
	}
	if got, _ := secondResult.Int64(); got != 12 {
		t.Fatalf("second Increment result = %d, want 12", got)
	}
	independent, err := consumer.NewReferencedClassInstance([]string{"SecondAlias", "ThirdAlias"}, "Widget")
	if err != nil {
		t.Fatalf("create second referenced class instance: %v", err)
	}
	independentObject, err := independent.Object()
	if err != nil {
		t.Fatal(err)
	}
	independentInstance, ok := independentObject.(*classInstance)
	if !ok {
		t.Fatalf("second created object = %T, want *classInstance", independentObject)
	}
	independentResult, err := independentInstance.InvokeMember("Increment", nil)
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := independentResult.Int64(); got != 1 {
		t.Fatalf("independent instance Increment result = %d, want 1", got)
	}
}

func TestNewReferencedClassInstanceRejectsMissingAliasAndPrivateModule(t *testing.T) {
	target := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := target.SetProjectIdentity("target-project"); err != nil {
		t.Fatal(err)
	}
	if err := target.RegisterClassModule(&ast.Module{
		Name: "HiddenWidget",
		Kind: ast.ClassModule,
		Options: []*ast.OptionStatement{{Name: "Private", Value: &ast.IdentifierExpression{Name: "Module"}}},
	}); err != nil {
		t.Fatal(err)
	}
	if err := target.RegisterClassModule(&ast.Module{
		Name: "UnexposedWidget",
		Kind: ast.ClassModule,
	}); err != nil {
		t.Fatal(err)
	}
	caller := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := caller.RegisterProjectReference("Lib", target); err != nil {
		t.Fatal(err)
	}
	if _, err := caller.NewReferencedClassInstance([]string{"Missing"}, "HiddenWidget"); !errors.Is(err, ErrUnknownProcedure) {
		t.Fatalf("missing alias error = %v, want ErrUnknownProcedure", err)
	}
	if _, err := caller.NewReferencedClassInstance([]string{"Lib"}, "HiddenWidget"); !errors.Is(err, ErrMemberNotAccessible) {
		t.Fatalf("private class error = %v, want ErrMemberNotAccessible", err)
	}
	if _, err := caller.NewReferencedClassInstance([]string{"Lib"}, "UnexposedWidget"); !errors.Is(err, ErrMemberNotAccessible) {
		t.Fatalf("unexposed class error = %v, want ErrMemberNotAccessible", err)
	}
}


func TestNewReferencedClassInterfaceDispatchesInDeclaringProject(t *testing.T) {
	ownerProject, err := project.New("ReferencedInterfaceOwner")
	if err != nil {
		t.Fatal(err)
	}
	ownerProject.GUID = "{REFERENCED-INTERFACE-OWNER}"
	owner := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := owner.SetProjectIdentity(ownerProject.Identity()); err != nil {
		t.Fatal(err)
	}
	exposed := []*ast.Attribute{{Name: "VB_Exposed", Value: &ast.IdentifierExpression{Name: "True"}}}
	longType := &ast.TypeReference{Name: "Long"}
	contract := &ast.Module{
		Name: "IReader", Kind: ast.ClassModule,
		Attributes: exposed,
		Declarations: []ast.Declaration{&ast.ProcedureDeclaration{
			Access: ast.PublicAccess, Kind: ast.FunctionProcedure, Name: "Read",
			ReturnType: longType,
			Parameters: []*ast.Parameter{{Name: "offset", Type: longType, Passing: ast.ByVal}},
		}},
	}
	if err := owner.RegisterClassModule(contract); err != nil {
		t.Fatalf("register interface contract: %v", err)
	}
	implementation := &ast.Module{
		Name: "Reader", Kind: ast.ClassModule,
		Attributes: exposed,
		Implements: []string{"IReader"},
		Declarations: []ast.Declaration{&ast.ProcedureDeclaration{
			Access: ast.PrivateAccess, Kind: ast.FunctionProcedure, Name: "_IReader_Read",
			ReturnType: longType,
			Parameters: []*ast.Parameter{{Name: "offset", Type: longType, Passing: ast.ByVal}},
			Body: parseStatementsForContext("_IReader_Read = offset + 40"),
		}},
	}
	if err := owner.RegisterClassModule(implementation); err != nil {
		t.Fatalf("register implementation: %v", err)
	}

	bridge := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := bridge.RegisterProjectReference("OwnerAlias", owner); err != nil {
		t.Fatal(err)
	}
	consumer := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := consumer.RegisterProjectReference("BridgeAlias", bridge); err != nil {
		t.Fatal(err)
	}

	value, err := consumer.NewReferencedClassInterface(
		[]string{"BridgeAlias", "OwnerAlias"}, "Reader", "IReader",
	)
	if err != nil {
		t.Fatalf("create referenced interface view: %v", err)
	}
	object, err := value.Object()
	if err != nil {
		t.Fatal(err)
	}
	view, ok := object.(*classInterfaceView)
	if !ok {
		t.Fatalf("referenced interface value = %T, want *classInterfaceView", object)
	}
	if view.instance.context != owner {
		t.Fatal("interface view lost the declaring project's execution context")
	}
	if view.VBATypeIdentity() != classDefinitionIdentityKey(ownerProject.Identity(), "Reader") {
		t.Fatalf("interface view type identity = %q", view.VBATypeIdentity())
	}
	result, err := view.InvokeMember("Read", []runtime.Variant{runtime.Long(2)})
	if err != nil {
		t.Fatalf("invoke referenced interface member: %v", err)
	}
	if got, _ := result.Int64(); got != 42 {
		t.Fatalf("IReader.Read(2) = %d, want 42", got)
	}
}

func TestNewReferencedClassInterfaceRejectsUnimplementedOrHiddenContract(t *testing.T) {
	owner := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := owner.RegisterClassModule(&ast.Module{
		Name: "IHidden", Kind: ast.ClassModule,
	}); err != nil {
		t.Fatal(err)
	}
	if err := owner.RegisterClassModule(&ast.Module{
		Name: "Plain", Kind: ast.ClassModule,
		Attributes: []*ast.Attribute{{Name: "VB_Exposed", Value: &ast.IdentifierExpression{Name: "True"}}},
		// A failed interface request must be rejected before this constructor
		// can execute user code and raise an unrelated runtime error.
		Declarations: []ast.Declaration{
			procedure("Class_Initialize", ast.SubProcedure, nil, nil, "Err.Raise 5, \"Plain.Initialize\", \"must not run\""),
		},
	}); err != nil {
		t.Fatal(err)
	}
	caller := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := caller.RegisterProjectReference("Lib", owner); err != nil {
		t.Fatal(err)
	}
	if _, err := caller.NewReferencedClassInterface([]string{"Lib"}, "Plain", "IHidden"); !errors.Is(err, ErrMemberNotAccessible) {
		t.Fatalf("hidden interface error = %v, want ErrMemberNotAccessible", err)
	}
}


func TestInvokePublicProcedurePreservesCrossProjectByRefObjectIdentity(t *testing.T) {
	library, err := project.New("ObjectBridgeLibrary")
	if err != nil {
		t.Fatal(err)
	}
	library.GUID = "{OBJECT-BRIDGE-LIBRARY}"
	target := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := target.SetProjectIdentity(library.Identity()); err != nil {
		t.Fatal(err)
	}
	objectType := &ast.TypeReference{Name: "Object", IsObject: true}
	bridge := &ast.Module{
		Name: "ObjectBridge", Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			procedure("Increment", ast.SubProcedure, []*ast.Parameter{{
				Name: "value", Type: objectType, Passing: ast.ByRef,
			}}, nil, "value.Increment"),
			procedure("Clear", ast.SubProcedure, []*ast.Parameter{{
				Name: "value", Type: objectType, Passing: ast.ByRef,
			}}, nil, "Set value = Nothing"),
			procedure("TouchByVal", ast.SubProcedure, []*ast.Parameter{{
				Name: "value", Type: objectType, Passing: ast.ByVal,
			}}, nil, "value.Increment\nSet value = Nothing"),
		},
	}
	if err := target.RegisterModule(bridge); err != nil {
		t.Fatalf("register bridge module: %v", err)
	}

	caller := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	counter := &ast.Module{
		Name: "CallerCounter", Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Access: ast.PublicAccess, Variables: []*ast.VariableDeclarator{{
				Name: "Value", Type: &ast.TypeReference{Name: "Long"},
			}}},
			procedure("Increment", ast.SubProcedure, nil, nil, "Value = Value + 1"),
		},
	}
	if err := caller.RegisterClassModule(counter); err != nil {
		t.Fatalf("register caller class: %v", err)
	}
	if err := caller.Execute(parseStatementsForContext(
		"Dim item As Object\nSet item = New CallerCounter\nitem.Value = 10",
	)); err != nil {
		t.Fatalf("initialize caller object: %v", err)
	}
	reference, err := caller.ReferenceVariable("item")
	if err != nil {
		t.Fatalf("reference caller object: %v", err)
	}
	if _, err := target.InvokePublicProcedure("ObjectBridge", "Increment", []ProjectProcedureArgument{{
		Reference: reference,
	}}); err != nil {
		t.Fatalf("invoke cross-project ByRef object method: %v", err)
	}
	value, err := caller.Evaluate(parseExpressionForContext("item.Value"))
	if err != nil {
		t.Fatalf("read object after cross-project call: %v", err)
	}
	if got, _ := value.Int64(); got != 11 {
		t.Fatalf("caller object Value = %d, want 11", got)
	}
	// ByVal copies the reference, not the object: mutations remain visible,
	// while rebinding the callee's local slot must not clear the caller.
	current, err := caller.Evaluate(parseExpressionForContext("item"))
	if err != nil {
		t.Fatalf("read caller object before ByVal call: %v", err)
	}
	if _, err := target.InvokePublicProcedure("ObjectBridge", "TouchByVal", []ProjectProcedureArgument{{
		Value: current,
	}}); err != nil {
		t.Fatalf("invoke cross-project ByVal object method: %v", err)
	}
	value, err = caller.Evaluate(parseExpressionForContext("item.Value"))
	if err != nil {
		t.Fatalf("read caller object after ByVal call: %v", err)
	}
	if got, _ := value.Int64(); got != 12 {
		t.Fatalf("caller object Value after ByVal mutation = %d, want 12", got)
	}
	identity, err := caller.Evaluate(parseExpressionForContext("item Is Nothing"))
	if err != nil {
		t.Fatalf("read caller object after ByVal local rebinding: %v", err)
	}
	if got, _ := identity.Bool(); got {
		t.Fatal("ByVal local Nothing assignment cleared caller's object reference")
	}
	if _, err := target.InvokePublicProcedure("ObjectBridge", "Clear", []ProjectProcedureArgument{{
		Reference: reference,
	}}); err != nil {
		t.Fatalf("rebind cross-project ByRef object: %v", err)
	}
	cleared, err := caller.Evaluate(parseExpressionForContext("item Is Nothing"))
	if err != nil {
		t.Fatalf("read caller reference after ByRef clear: %v", err)
	}
	if got, _ := cleared.Bool(); !got {
		t.Fatal("caller object reference was not cleared by cross-project ByRef assignment")
	}
}


func TestInvokePublicProcedureReturnsClassOwnedByReferencedProject(t *testing.T) {
	library, err := project.New("ObjectReturnLibrary")
	if err != nil {
		t.Fatal(err)
	}
	library.GUID = "{OBJECT-RETURN-LIBRARY}"
	owner := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := owner.SetProjectIdentity(library.Identity()); err != nil {
		t.Fatal(err)
	}
	widget := &ast.Module{
		Name: "Widget", Kind: ast.ClassModule,
		Attributes: []*ast.Attribute{{Name: "VB_Exposed", Value: &ast.IdentifierExpression{Name: "True"}}},
		Declarations: []ast.Declaration{
			procedure("Ping", ast.FunctionProcedure, nil, &ast.TypeReference{Name: "Long"}, "Ping = 73"),
		},
	}
	if err := owner.RegisterClassModule(widget); err != nil {
		t.Fatalf("register referenced Widget: %v", err)
	}
	factory := &ast.Module{
		Name: "Factories", Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			procedure("CreateWidget", ast.FunctionProcedure, nil, &ast.TypeReference{Name: "Object", IsObject: true}, "Set CreateWidget = New Widget"),
		},
	}
	if err := owner.RegisterModule(factory); err != nil {
		t.Fatalf("register factory: %v", err)
	}
	consumer := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := consumer.RegisterProjectReference("Library", owner); err != nil {
		t.Fatalf("register project reference: %v", err)
	}

	returned, err := owner.InvokePublicProcedure("Factories", "CreateWidget", nil)
	if err != nil {
		t.Fatalf("invoke object factory: %v", err)
	}
	if returned.Kind() != runtime.ObjectKind {
		t.Fatalf("factory return kind = %s, want Object", returned.Kind())
	}
	object, err := returned.Object()
	if err != nil {
		t.Fatalf("read returned object: %v", err)
	}
	instance, ok := object.(*classInstance)
	if !ok {
		t.Fatalf("returned object = %T, want *classInstance", object)
	}
	if instance.context != owner {
		t.Fatal("returned Class instance lost its declaring project's EvaluationContext")
	}
	if instance.VBATypeIdentity() != classDefinitionIdentityKey(library.Identity(), "Widget") {
		t.Fatalf("returned object identity = %q", instance.VBATypeIdentity())
	}
	value, err := instance.InvokeMember("Ping", nil)
	if err != nil {
		t.Fatalf("invoke returned object member: %v", err)
	}
	if got, _ := value.Int64(); got != 73 {
		t.Fatalf("returned Widget.Ping() = %d, want 73", got)
	}
	if err := consumer.DeclareVariable("widget", returned); err != nil {
		t.Fatalf("retain returned object in consumer: %v", err)
	}
	consumerValue, err := consumer.Evaluate(parseExpressionForContext("widget.Ping()"))
	if err != nil {
		t.Fatalf("invoke returned object from consumer context: %v", err)
	}
	if got, _ := consumerValue.Int64(); got != 73 {
		t.Fatalf("consumer Widget.Ping() = %d, want 73", got)
	}
}


func TestNewReferencedClassInterfaceProjectsDeclaringProjectContract(t *testing.T) {
	library, err := project.New("ReferencedInterfaceLibrary")
	if err != nil {
		t.Fatal(err)
	}
	library.GUID = "{REFERENCED-INTERFACE-LIBRARY}"
	owner := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := owner.SetProjectIdentity(library.Identity()); err != nil {
		t.Fatal(err)
	}
	exposed := func() []*ast.Attribute {
		return []*ast.Attribute{{Name: "VB_Exposed", Value: &ast.IdentifierExpression{Name: "True"}}}
	}
	contract := &ast.Module{
		Name: "IReader", Kind: ast.ClassModule, Attributes: exposed(),
		Declarations: []ast.Declaration{
			procedure("Read", ast.FunctionProcedure, nil, &ast.TypeReference{Name: "Long"}, ""),
		},
	}
	implementationMember := procedure("_IReader_Read", ast.FunctionProcedure, nil, &ast.TypeReference{Name: "Long"}, "_IReader_Read = 314")
	implementationMember.Access = ast.PrivateAccess
	implementation := &ast.Module{
		Name: "Reader", Kind: ast.ClassModule, Attributes: exposed(),
		Implements: []string{"IReader"},
		Declarations: []ast.Declaration{implementationMember},
	}
	if err := owner.RegisterClassModules([]*ast.Module{implementation, contract}); err != nil {
		t.Fatalf("register exposed interface and implementation: %v", err)
	}
	consumer := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := consumer.RegisterProjectReference("Lib", owner); err != nil {
		t.Fatalf("register Library reference: %v", err)
	}

	projected, err := consumer.NewReferencedClassInterface([]string{"Lib"}, "Reader", "IReader")
	if err != nil {
		t.Fatalf("construct referenced IReader: %v", err)
	}
	if projected.Kind() != runtime.ObjectKind {
		t.Fatalf("projected interface kind = %s, want Object", projected.Kind())
	}
	object, err := projected.Object()
	if err != nil {
		t.Fatal(err)
	}
	view, ok := object.(*classInterfaceView)
	if !ok {
		t.Fatalf("projected object = %T, want *classInterfaceView", object)
	}
	if view.interfaceName != "IReader" {
		t.Fatalf("static interface = %q, want IReader", view.interfaceName)
	}
	if view.instance.context != owner {
		t.Fatal("interface view lost the declaring project's EvaluationContext")
	}
	if got, want := view.VBATypeIdentity(), classDefinitionIdentityKey(library.Identity(), "Reader"); got != want {
		t.Fatalf("concrete type identity = %q, want %q", got, want)
	}
	result, err := view.InvokeMember("Read", nil)
	if err != nil {
		t.Fatalf("dispatch IReader.Read through referenced interface: %v", err)
	}
	if got, _ := result.Int64(); got != 314 {
		t.Fatalf("IReader.Read() = %d, want 314", got)
	}
	if err := consumer.DeclareVariable("reader", projected); err != nil {
		t.Fatalf("store projected interface in consumer: %v", err)
	}
	fromConsumer, err := consumer.Evaluate(parseExpressionForContext("reader.Read()"))
	if err != nil {
		t.Fatalf("invoke interface from consumer context: %v", err)
	}
	if got, _ := fromConsumer.Int64(); got != 314 {
		t.Fatalf("consumer IReader.Read() = %d, want 314", got)
	}
}

func TestNewReferencedClassInterfaceRejectsUnexposedOrUnimplementedContract(t *testing.T) {
	owner := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	class := &ast.Module{
		Name: "PlainReader", Kind: ast.ClassModule,
		Attributes: []*ast.Attribute{{Name: "VB_Exposed", Value: &ast.IdentifierExpression{Name: "True"}}},
	}
	hiddenContract := &ast.Module{Name: "IHiddenReader", Kind: ast.ClassModule}
	unimplemented := &ast.Module{
		Name: "IUnimplementedReader", Kind: ast.ClassModule,
		Attributes: []*ast.Attribute{{Name: "VB_Exposed", Value: &ast.IdentifierExpression{Name: "True"}}},
	}
	if err := owner.RegisterClassModules([]*ast.Module{class, hiddenContract, unimplemented}); err != nil {
		t.Fatal(err)
	}
	consumer := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := consumer.RegisterProjectReference("Lib", owner); err != nil {
		t.Fatal(err)
	}
	if _, err := consumer.NewReferencedClassInterface([]string{"Lib"}, "PlainReader", "IHiddenReader"); !errors.Is(err, ErrMemberNotAccessible) {
		t.Fatalf("hidden interface error = %v, want ErrMemberNotAccessible", err)
	}
	if _, err := consumer.NewReferencedClassInterface([]string{"Lib"}, "PlainReader", "IUnimplementedReader"); !errors.Is(err, ErrInvalidInterfaceImplementation) {
		t.Fatalf("unimplemented interface error = %v, want ErrInvalidInterfaceImplementation", err)
	}
}


func TestInvokeReferencedPublicProcedurePathUsesTerminalProjectContext(t *testing.T) {
	ownerProject, err := project.New("TransitiveProcedureOwner")
	if err != nil {
		t.Fatal(err)
	}
	ownerProject.GUID = "{TRANSITIVE-PROCEDURE-OWNER}"
	owner := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := owner.SetProjectIdentity(ownerProject.Identity()); err != nil {
		t.Fatal(err)
	}
	api := &ast.Module{
		Name: "Api", Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			procedure("Answer", ast.FunctionProcedure, nil, &ast.TypeReference{Name: "Long"}, "Answer = 42"),
		},
	}
	if err := owner.RegisterModule(api); err != nil {
		t.Fatalf("register owner API: %v", err)
	}

	bridge := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := bridge.RegisterProjectReference("OwnerAlias", owner); err != nil {
		t.Fatalf("register bridge reference: %v", err)
	}
	consumer := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := consumer.RegisterProjectReference("BridgeAlias", bridge); err != nil {
		t.Fatalf("register consumer reference: %v", err)
	}

	got, err := consumer.InvokeReferencedPublicProcedurePath(
		[]string{"BridgeAlias", "OwnerAlias"}, "Api", "Answer", nil,
	)
	if err != nil {
		t.Fatalf("invoke transitive referenced procedure: %v", err)
	}
	if value, _ := got.Int64(); value != 42 {
		t.Fatalf("transitive procedure result = %d, want 42", value)
	}

	if _, err := consumer.InvokeReferencedPublicProcedurePath(
		[]string{"BridgeAlias", "MissingAlias"}, "Api", "Answer", nil,
	); !errors.Is(err, ErrUnknownProcedure) {
		t.Fatalf("missing terminal alias error = %v, want ErrUnknownProcedure", err)
	}
}


func TestInvokeReferencedPublicProcedurePathRejectsReferenceCycle(t *testing.T) {
	first := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	second := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := first.RegisterProjectReference("Second", second); err != nil {
		t.Fatalf("register first-to-second reference: %v", err)
	}
	if err := second.RegisterProjectReference("First", first); err != nil {
		t.Fatalf("register second-to-first reference: %v", err)
	}
	if _, err := first.InvokeReferencedPublicProcedurePath(
		[]string{"Second", "First", "Second"}, "Api", "Answer", nil,
	); !errors.Is(err, semantic.ErrCyclicProjectReference) {
		t.Fatalf("cyclic path error = %v, want ErrCyclicProjectReference", err)
	}
}

func TestInvokeReferencedPublicProcedurePathRejectsEmptyPath(t *testing.T) {
	caller := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if _, err := caller.InvokeReferencedPublicProcedurePath(nil, "Api", "Answer", nil); !errors.Is(err, ErrUnknownProcedure) {
		t.Fatalf("empty path error = %v, want ErrUnknownProcedure", err)
	}
}


func TestProcedureStaticEnvironmentFailureReleasesCoordinatorReservation(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{Name: "ClosedStaticParent", Kind: ast.StandardModule}
	closedParent := NewEnvironment()
	if err := closedParent.Close(); err != nil {
		t.Fatalf("close Static parent: %v", err)
	}
	moduleState := &moduleRuntime{
		module: module,
		variables: closedParent,
		staticLocals: make(map[string]*Environment),
	}
	procedureDecl := procedure("StaticFailure", ast.SubProcedure, nil, nil, "")
	_, err := ctx.invokeProcedureDeclaration(procedureDecl, moduleState, nil)
	if !errors.Is(err, ErrEnvironmentParentClosed) {
		t.Fatalf("procedure invocation error = %v, want ErrEnvironmentParentClosed", err)
	}
	if got := ctx.projectExecution.depth(); got != 0 {
		t.Fatalf("coordinator depth after pre-activation failure = %d, want 0", got)
	}
	if ctx.callDepth != 0 || len(ctx.callStack) != 0 {
		t.Fatalf("context call state after failed admission: depth=%d frames=%d, want 0/0", ctx.callDepth, len(ctx.callStack))
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("close context after failed invocation: %v", err)
	}
}


func TestProjectExecutionCoordinatorRemovesTheExactConcurrentFrame(t *testing.T) {
	coordinator := NewProjectExecutionCoordinator()
	first, err := coordinator.enter(runtime.ErrorFrame{Module: "FirstProject", Procedure: "FirstCall"}, nil)
	if err != nil {
		t.Fatalf("enter first frame: %v", err)
	}
	second, err := coordinator.enter(runtime.ErrorFrame{Module: "SecondProject", Procedure: "SecondCall"}, nil)
	if err != nil {
		t.Fatalf("enter second frame: %v", err)
	}

	// The first invocation may finish before the second even though it entered
	// first. Leaving it must not pop the still-active second invocation.
	coordinator.leave(first)
	frames := coordinator.snapshot()
	if len(frames) != 1 {
		t.Fatalf("active frame count after out-of-order leave = %d, want 1", len(frames))
	}
	if frames[0].Module != "SecondProject" || frames[0].Procedure != "SecondCall" {
		t.Fatalf("remaining frame = %#v, want SecondProject.SecondCall", frames[0])
	}
	if got := coordinator.depth(); got != 1 {
		t.Fatalf("coordinator depth after first leave = %d, want 1", got)
	}

	coordinator.leave(second)
	if got := coordinator.depth(); got != 0 {
		t.Fatalf("coordinator depth after all frames leave = %d, want 0", got)
	}
	if frames := coordinator.snapshot(); len(frames) != 0 {
		t.Fatalf("frames after all invocations leave = %#v, want none", frames)
	}
}


func TestProjectExecutionCoordinatorSnapshotsOnlyTheSelectedLineage(t *testing.T) {
	coordinator := NewProjectExecutionCoordinator()
	firstRoot, err := coordinator.enter(runtime.ErrorFrame{Module: "FirstProject", Procedure: "Run"}, nil)
	if err != nil {
		t.Fatalf("enter first root: %v", err)
	}
	secondRoot, err := coordinator.enter(runtime.ErrorFrame{Module: "SecondProject", Procedure: "Run"}, nil)
	if err != nil {
		t.Fatalf("enter second root: %v", err)
	}
	firstChild, err := coordinator.enter(runtime.ErrorFrame{Module: "FirstProject", Procedure: "Nested"}, firstRoot)
	if err != nil {
		t.Fatalf("enter first child: %v", err)
	}

	frames := coordinator.snapshotFor(firstChild)
	if len(frames) != 2 {
		t.Fatalf("first lineage frame count = %d, want 2: %+v", len(frames), frames)
	}
	if frames[0].Module != "FirstProject" || frames[0].Procedure != "Run" ||
		frames[1].Module != "FirstProject" || frames[1].Procedure != "Nested" {
		t.Fatalf("first lineage = %+v, want FirstProject.Run -> FirstProject.Nested", frames)
	}
	secondFrames := coordinator.snapshotFor(secondRoot)
	if len(secondFrames) != 1 || secondFrames[0].Module != "SecondProject" {
		t.Fatalf("second lineage includes unrelated frames: %+v", secondFrames)
	}

	coordinator.leave(firstChild)
	coordinator.leave(firstRoot)
	coordinator.leave(secondRoot)
}


func TestHostProjectProcedureBridgePreservesErrorFrameLineage(t *testing.T) {
	caller := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	target := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	var captured []runtime.ErrorFrame

	if err := target.RegisterBuiltinFunction("CaptureFramesAndFail", func([]runtime.Variant) (runtime.Variant, error) {
		captured = target.projectExecution.snapshotFor(target.activeProjectFrame)
		return runtime.Variant{}, errors.New("injected host-bridge target failure")
	}); err != nil {
		t.Fatal(err)
	}
	if err := target.RegisterModule(&ast.Module{Name: "Api", Kind: ast.StandardModule, Declarations: []ast.Declaration{
		procedure("Fail", ast.FunctionProcedure, nil, &ast.TypeReference{Name: "Long"}, "Fail = CaptureFramesAndFail()"),
	}}); err != nil {
		t.Fatal(err)
	}
	if err := caller.RegisterBuiltinFunction("InvokeReferenced", func([]runtime.Variant) (runtime.Variant, error) {
		return caller.InvokeReferencedPublicProcedurePath([]string{"Lib"}, "Api", "Fail", nil)
	}); err != nil {
		t.Fatal(err)
	}
	if err := caller.RegisterModule(&ast.Module{Name: "Client", Kind: ast.StandardModule, Declarations: []ast.Declaration{
		procedure("Run", ast.FunctionProcedure, nil, &ast.TypeReference{Name: "Long"}, "Run = InvokeReferenced()"),
	}}); err != nil {
		t.Fatal(err)
	}
	if err := caller.RegisterProjectReference("Lib", target); err != nil {
		t.Fatal(err)
	}

	if _, err := caller.Evaluate(parseExpressionForContext("Run()")); err == nil {
		t.Fatal("expected referenced public procedure failure")
	}
	if len(captured) != 2 {
		t.Fatalf("captured %d frames, want caller and target lineage: %+v", len(captured), captured)
	}
	if captured[0].Module != "Client" || captured[0].Procedure != "Run" ||
		captured[1].Module != "Api" || captured[1].Procedure != "Fail" {
		t.Fatalf("captured host bridge lineage = %+v, want Client.Run -> Api.Fail", captured)
	}
}


func TestProjectExecutionCoordinatorRejectsStaleParentAndSnapshotTokens(t *testing.T) {
	coordinator := NewProjectExecutionCoordinator()
	parent, err := coordinator.enter(runtime.ErrorFrame{Module: "Caller", Procedure: "Run"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	child, err := coordinator.enter(runtime.ErrorFrame{Module: "Library", Procedure: "Call"}, parent)
	if err != nil {
		t.Fatal(err)
	}
	coordinator.leave(parent)

	if frames := coordinator.snapshotFor(child); len(frames) != 0 {
		t.Fatalf("snapshot with an inactive ancestor = %+v, want no misleading stack", frames)
	}
	if _, err := coordinator.enter(runtime.ErrorFrame{Module: "Other", Procedure: "Call"}, parent); !errors.Is(err, ErrUnknownProcedure) {
		t.Fatalf("entry with stale parent error = %v, want ErrUnknownProcedure", err)
	}
	coordinator.leave(child)
}


func TestVariableReferenceAcquisitionRejectsClosingContext(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.DeclareVariable("localValue", runtime.Long(1)); err != nil {
		t.Fatal(err)
	}
	if err := ctx.RegisterModule(&ast.Module{Name: "Api", Kind: ast.StandardModule, Declarations: []ast.Declaration{
		&ast.VariableDeclaration{Access: ast.PublicAccess, Variables: []*ast.VariableDeclarator{{Name: "moduleValue", Type: &ast.TypeReference{Name: "Long"}}}},
	}}); err != nil {
		t.Fatal(err)
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("close context before stale reference lookup: %v", err)
	}
	if _, err := ctx.ReferenceVariable("localValue"); !errors.Is(err, ErrEvaluationContextClosed) {
		t.Fatalf("ReferenceVariable after Close = %v, want ErrEvaluationContextClosed", err)
	}
	if _, err := ctx.ReferenceModuleVariable("Api", "moduleValue"); !errors.Is(err, ErrEvaluationContextClosed) {
		t.Fatalf("ReferenceModuleVariable after Close = %v, want ErrEvaluationContextClosed", err)
	}
}

func TestVariableReferenceAcquisitionReleasesExternalOperationLease(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.DeclareVariable("localValue", runtime.Long(1)); err != nil {
		t.Fatal(err)
	}
	if err := ctx.RegisterModule(&ast.Module{Name: "Api", Kind: ast.StandardModule, Declarations: []ast.Declaration{
		&ast.VariableDeclaration{Access: ast.PublicAccess, Variables: []*ast.VariableDeclarator{{Name: "moduleValue", Type: &ast.TypeReference{Name: "Long"}}}},
	}}); err != nil {
		t.Fatal(err)
	}
	localReference, err := ctx.ReferenceVariable("localValue")
	if err != nil || localReference == nil {
		t.Fatalf("ReferenceVariable = %v, %v", localReference, err)
	}
	moduleReference, err := ctx.ReferenceModuleVariable("Api", "moduleValue")
	if err != nil || moduleReference == nil {
		t.Fatalf("ReferenceModuleVariable = %v, %v", moduleReference, err)
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("Close after completed reference acquisition: %v", err)
	}
}


func TestReferencedPublicProcedureHoldsBothContextOperationLeases(t *testing.T) {
	caller := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	target := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := caller.DeclareVariable("callerValue", runtime.Long(4)); err != nil {
		t.Fatal(err)
	}
	cell, err := caller.findVisibleVariable("callerValue")
	if err != nil || cell == nil {
		t.Fatalf("find caller variable = %v, %v", cell, err)
	}
	entered := make(chan struct{})
	release := make(chan struct{})
	var enteredOnce, releaseOnce sync.Once
	// A ByRef argument may read the source cell more than once during
	// normalization and write-back. Only the first read blocks; later reads
	// must not re-close the coordination channels.
	cell.readValue = func() (runtime.Variant, error) {
		enteredOnce.Do(func() { close(entered) })
		releaseOnce.Do(func() { <-release })
		return runtime.Long(4), nil
	}
	if err := target.RegisterModule(&ast.Module{Name: "Api", Kind: ast.StandardModule, Declarations: []ast.Declaration{
		procedure("Increment", ast.SubProcedure, []*ast.Parameter{
			{Name: "value", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef},
		}, nil, "value = value + 1"),
	}}); err != nil {
		t.Fatal(err)
	}
	if err := caller.RegisterProjectReference("Lib", target); err != nil {
		t.Fatal(err)
	}
	reference, err := caller.ReferenceVariable("callerValue")
	if err != nil {
		t.Fatal(err)
	}

	invocationDone := make(chan error, 1)
	go func() {
		_, invokeErr := caller.InvokeReferencedPublicProcedure(
			"Lib", "Api", "Increment",
			[]ProjectProcedureArgument{{Reference: reference}},
		)
		invocationDone <- invokeErr
	}()
	<-entered

	if err := caller.Close(); !errors.Is(err, ErrEvaluationContextCloseReentrant) {
		t.Fatalf("caller Close during referenced invocation = %v, want ErrEvaluationContextCloseReentrant", err)
	}
	if err := target.Close(); !errors.Is(err, ErrEvaluationContextCloseReentrant) {
		t.Fatalf("target Close during referenced invocation = %v, want ErrEvaluationContextCloseReentrant", err)
	}

	close(release)
	if err := <-invocationDone; err != nil {
		t.Fatalf("referenced invocation after releasing caller read: %v", err)
	}
	if err := caller.Close(); err != nil {
		t.Fatalf("caller Close after invocation: %v", err)
	}
	if err := target.Close(); err != nil {
		t.Fatalf("target Close after invocation: %v", err)
	}
}


func TestReferencedClassInterfaceConstructionRetainsCallerAndOwnerContexts(t *testing.T) {
	owner := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	entered := make(chan struct{})
	release := make(chan struct{})
	if err := owner.RegisterBuiltinFunction("BlockConstruction", func([]runtime.Variant) (runtime.Variant, error) {
		close(entered)
		<-release
		return runtime.Empty(), nil
	}); err != nil {
		t.Fatal(err)
	}
	exposed := []*ast.Attribute{{Name: "VB_Exposed", Value: &ast.IdentifierExpression{Name: "True"}}}
	contract := &ast.Module{
		Name: "IReader", Kind: ast.ClassModule, Attributes: exposed,
		Declarations: []ast.Declaration{
			procedure("Read", ast.FunctionProcedure, nil, &ast.TypeReference{Name: "Long"}, ""),
		},
	}
	implementation := &ast.Module{
		Name: "Reader", Kind: ast.ClassModule, Attributes: exposed, Implements: []string{"IReader"},
		Declarations: []ast.Declaration{
			procedure("Class_Initialize", ast.SubProcedure, nil, nil, "BlockConstruction()"),
			&ast.ProcedureDeclaration{
				Access: ast.PrivateAccess, Kind: ast.FunctionProcedure, Name: "_IReader_Read",
				ReturnType: &ast.TypeReference{Name: "Long"},
				Body: parseStatementsForContext("_IReader_Read = 7"),
			},
		},
	}
	if err := owner.RegisterClassModules([]*ast.Module{implementation, contract}); err != nil {
		t.Fatalf("register exposed interface and implementation: %v", err)
	}
	caller := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := caller.RegisterProjectReference("Lib", owner); err != nil {
		t.Fatal(err)
	}

	type constructionResult struct {
		value runtime.Variant
		err error
	}
	done := make(chan constructionResult, 1)
	go func() {
		value, err := caller.NewReferencedClassInterface([]string{"Lib"}, "Reader", "IReader")
		done <- constructionResult{value: value, err: err}
	}()
	<-entered

	if err := caller.Close(); !errors.Is(err, ErrEvaluationContextCloseReentrant) {
		t.Fatalf("caller Close during referenced construction = %v, want ErrEvaluationContextCloseReentrant", err)
	}
	if err := owner.Close(); !errors.Is(err, ErrEvaluationContextCloseReentrant) {
		t.Fatalf("owner Close during referenced construction = %v, want ErrEvaluationContextCloseReentrant", err)
	}
	close(release)
	result := <-done
	if result.err != nil {
		t.Fatalf("construct referenced interface after releasing initializer: %v", result.err)
	}
	if result.value.Kind() != runtime.ObjectKind {
		t.Fatalf("constructed interface kind = %s, want Object", result.value.Kind())
	}
	if err := caller.Close(); err != nil {
		t.Fatalf("caller Close after construction: %v", err)
	}
	if err := owner.Close(); err != nil {
		t.Fatalf("owner Close after construction: %v", err)
	}
}


func TestProjectReferenceCallUsesTargetModuleOptionCompareAndRestoresCaller(t *testing.T) {
	booleanType := &ast.TypeReference{Name: "Boolean"}

	library := NewEvaluationContext(semantic.ModuleOptions{Compare: semantic.CompareBinary})
	if err := library.RegisterModule(&ast.Module{
		Name: "TextApi",
		Kind: ast.StandardModule,
		Options: []*ast.OptionStatement{{
			Name: "Compare", Value: &ast.IdentifierExpression{Name: "Text"},
		}},
		Declarations: []ast.Declaration{
			procedure("LikeText", ast.FunctionProcedure, nil, booleanType,
				`LikeText = "Alpha" Like "a*"`),
			procedure("EqualText", ast.FunctionProcedure, nil, booleanType,
				`EqualText = "Alpha" = "alpha"`),
		},
	}); err != nil {
		t.Fatalf("register library module: %v", err)
	}

	consumer := NewEvaluationContext(semantic.ModuleOptions{Compare: semantic.CompareBinary})
	if err := consumer.RegisterProjectReference("Lib", library); err != nil {
		t.Fatalf("register project reference: %v", err)
	}
	if err := consumer.RegisterModule(&ast.Module{
		Name: "Client",
		Kind: ast.StandardModule,
		Options: []*ast.OptionStatement{{
			Name: "Compare", Value: &ast.IdentifierExpression{Name: "Binary"},
		}},
		Declarations: []ast.Declaration{
			procedure("CallTextLike", ast.FunctionProcedure, nil, booleanType,
				"CallTextLike = Lib.TextApi.LikeText()"),
			procedure("CallTextEqual", ast.FunctionProcedure, nil, booleanType,
				"CallTextEqual = Lib.TextApi.EqualText()"),
			procedure("BinaryLike", ast.FunctionProcedure, nil, booleanType,
				`BinaryLike = "Alpha" Like "a*"`),
		},
	}); err != nil {
		t.Fatalf("register consumer module: %v", err)
	}

	for _, tc := range []struct {
		expression string
		want       bool
	}{
		{"Client.CallTextLike()", true},
		{"Client.CallTextEqual()", true},
		{"Client.BinaryLike()", false},
		{"Client.CallTextLike()", true},
		{"Client.BinaryLike()", false},
	} {
		value, err := consumer.Evaluate(parseExpressionForContext(tc.expression))
		if err != nil {
			t.Fatalf("evaluate %s: %v", tc.expression, err)
		}
		got, err := value.Bool()
		if err != nil || got != tc.want {
			t.Fatalf("%s = %v (%v), want %v", tc.expression, got, err, tc.want)
		}
	}

	// A direct expression on the consumer context must use its own default,
	// not the referenced project's module option.
	value, err := consumer.Evaluate(parseExpressionForContext(`"Alpha" Like "a*"`))
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := value.Bool(); got {
		t.Fatal("referenced project's Option Compare Text leaked into consumer context")
	}
	if consumer.Options.Compare != semantic.CompareBinary {
		t.Fatalf("consumer context Compare = %v, want Binary", consumer.Options.Compare)
	}
	if library.Options.Compare != semantic.CompareBinary {
		t.Fatalf("library context default Compare = %v, want Binary", library.Options.Compare)
	}
}

func TestTransitiveProjectReferenceCallsRestoreEachModuleCompareMode(t *testing.T) {
	booleanType := &ast.TypeReference{Name: "Boolean"}
	leaf := NewEvaluationContext(semantic.ModuleOptions{Compare: semantic.CompareBinary})
	if err := leaf.RegisterModule(&ast.Module{
		Name: "LeafApi",
		Kind: ast.StandardModule,
		Options: []*ast.OptionStatement{{
			Name: "Compare", Value: &ast.IdentifierExpression{Name: "Text"},
		}},
		Declarations: []ast.Declaration{
			procedure("TextMatch", ast.FunctionProcedure, nil, booleanType,
				`TextMatch = "Bravo" Like "b*"`),
		},
	}); err != nil {
		t.Fatal(err)
	}

	middle := NewEvaluationContext(semantic.ModuleOptions{Compare: semantic.CompareBinary})
	if err := middle.RegisterProjectReference("Leaf", leaf); err != nil {
		t.Fatal(err)
	}
	if err := middle.RegisterModule(&ast.Module{
		Name: "MiddleApi",
		Kind: ast.StandardModule,
		Options: []*ast.OptionStatement{{
			Name: "Compare", Value: &ast.IdentifierExpression{Name: "Binary"},
		}},
		Declarations: []ast.Declaration{
			procedure("Forward", ast.FunctionProcedure, nil, booleanType,
				"Forward = Leaf.LeafApi.TextMatch()"),
			procedure("LocalBinary", ast.FunctionProcedure, nil, booleanType,
				`LocalBinary = "Bravo" Like "b*"`),
		},
	}); err != nil {
		t.Fatal(err)
	}

	root := NewEvaluationContext(semantic.ModuleOptions{Compare: semantic.CompareBinary})
	if err := root.RegisterProjectReference("Middle", middle); err != nil {
		t.Fatal(err)
	}
	if err := root.RegisterModule(&ast.Module{
		Name: "RootApi",
		Kind: ast.StandardModule,
		Options: []*ast.OptionStatement{{
			Name: "Compare", Value: &ast.IdentifierExpression{Name: "Binary"},
		}},
		Declarations: []ast.Declaration{
			procedure("CallForward", ast.FunctionProcedure, nil, booleanType,
				"CallForward = Middle.MiddleApi.Forward()"),
			procedure("LocalBinary", ast.FunctionProcedure, nil, booleanType,
				`LocalBinary = "Bravo" Like "b*"`),
		},
	}); err != nil {
		t.Fatal(err)
	}

	for _, tc := range []struct {
		expression string
		want       bool
	}{
		{"RootApi.CallForward()", true},
		{"RootApi.LocalBinary()", false},
		{"RootApi.CallForward()", true},
		{"RootApi.LocalBinary()", false},
	} {
		value, err := root.Evaluate(parseExpressionForContext(tc.expression))
		if err != nil {
			t.Fatalf("evaluate %s: %v", tc.expression, err)
		}
		got, err := value.Bool()
		if err != nil || got != tc.want {
			t.Fatalf("%s = %v (%v), want %v", tc.expression, got, err, tc.want)
		}
	}
	if root.Options.Compare != semantic.CompareBinary ||
		middle.Options.Compare != semantic.CompareBinary ||
		leaf.Options.Compare != semantic.CompareBinary {
		t.Fatal("module-scoped comparison mode mutated a project context default")
	}
	if root.projectExecution.depth() != 0 {
		t.Fatalf("shared project execution depth = %d, want 0", root.projectExecution.depth())
	}
}
