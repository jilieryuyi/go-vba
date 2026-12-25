package interpreter

import (
"errors"
"github.com/jilieryuyi/go-vba/internal/ast"
"github.com/jilieryuyi/go-vba/internal/project"
"github.com/jilieryuyi/go-vba/internal/semantic"
"strings"
"testing"

"github.com/jilieryuyi/go-vba/internal/runtime"
)

func TestNewEvaluationContextFromProjectPreservesIdentityOrderOptionsAndReferences(t *testing.T) {
	library, err := project.New("Library")
	if err != nil {
		t.Fatal(err)
	}
	library.GUID = "{LIBRARY-GUID}"
	if _, err := library.AddModule(&ast.Module{Name: "Api", Kind: ast.StandardModule, Declarations: []ast.Declaration{
		procedure("Answer", ast.FunctionProcedure, nil, &ast.TypeReference{Name: "Long"}, "Answer = 42"),
	}}, "Api.bas"); err != nil {
		t.Fatal(err)
	}
	libraryContext, analysis, err := NewEvaluationContextFromProject(library, nil)
	if err != nil {
		t.Fatalf("bootstrap library project: %v", err)
	}
	if analysis == nil || libraryContext.projectIdentity != library.Identity() {
		t.Fatalf("analysis=%v identity=%q, want %q", analysis != nil, libraryContext.projectIdentity, library.Identity())
	}

	consumer, err := project.New("Consumer")
	if err != nil {
		t.Fatal(err)
	}
	consumer.GUID = "{CONSUMER-GUID}"
	if err := consumer.AddProjectReference("Lib", library); err != nil {
		t.Fatal(err)
	}
	first := &ast.Module{Name: "First", Kind: ast.StandardModule,
		Options: []*ast.OptionStatement{{Name: "Explicit"}},
		Declarations: []ast.Declaration{
			procedure("Run", ast.FunctionProcedure, nil, &ast.TypeReference{Name: "Long"}, "Run = Lib.Api.Answer()"),
		},
	}
	second := &ast.Module{Name: "Second", Kind: ast.StandardModule,
		Options: []*ast.OptionStatement{{Name: "Compare", Value: &ast.IdentifierExpression{Name: "Text"}}},
	}
	if _, err := consumer.AddModule(first, "First.bas"); err != nil {
		t.Fatal(err)
	}
	if _, err := consumer.AddModule(second, "Second.bas"); err != nil {
		t.Fatal(err)
	}

	ctx, analysis, err := NewEvaluationContextFromProject(consumer, map[string]*EvaluationContext{"lib": libraryContext})
	if err != nil {
		t.Fatalf("bootstrap consumer project: %v", err)
	}
	if analysis == nil || ctx.projectIdentity != consumer.Identity() {
		t.Fatalf("analysis=%v identity=%q, want %q", analysis != nil, ctx.projectIdentity, consumer.Identity())
	}
	if len(ctx.modules) != 2 || ctx.modules["first"] == nil || ctx.modules["second"] == nil {
		t.Fatalf("registered module keys = %#v", ctx.modules)
	}
	if ctx.modules["first"].module != first || ctx.modules["second"].module != second {
		t.Fatal("project module order/AST identity was not preserved")
	}
	if !ctx.modules["first"].options.Explicit || ctx.modules["second"].options.Compare != semantic.CompareText {
		t.Fatalf("module options were not preserved: first=%+v second=%+v", ctx.modules["first"].options, ctx.modules["second"].options)
	}
	result, err := ctx.Evaluate(parseExpressionForContext("First.Run()"))
	if err != nil {
		t.Fatalf("execute bootstrapped project reference call: %v", err)
	}
	if got, _ := result.Int64(); got != 42 {
		t.Fatalf("project reference result = %d, want 42", got)
	}
}


func TestBootstrappedTransitiveProjectCallUsesSemanticBindingAndTerminalContext(t *testing.T) {
	third, err := project.New("ThirdProject")
	if err != nil {
		t.Fatal(err)
	}
	third.GUID = "{THIRD-PROJECT}"
	thirdAPI := &ast.Module{Name: "Api", Kind: ast.StandardModule, Declarations: []ast.Declaration{
		&ast.VariableDeclaration{Access: ast.PublicAccess, Variables: []*ast.VariableDeclarator{{Name: "Calls", Type: &ast.TypeReference{Name: "Long"}}}},
		procedure("Answer", ast.FunctionProcedure, nil, &ast.TypeReference{Name: "Long"}, "Calls = Calls + 1\nAnswer = Calls"),
	}}
	if _, err := third.AddModule(thirdAPI, "Api.bas"); err != nil {
		t.Fatal(err)
	}
	thirdContext, _, err := NewEvaluationContextFromProject(third, nil)
	if err != nil {
		t.Fatalf("bootstrap third project: %v", err)
	}

	second, err := project.New("SecondProject")
	if err != nil {
		t.Fatal(err)
	}
	second.GUID = "{SECOND-PROJECT}"
	if err := second.AddProjectReference("ThirdAlias", third); err != nil {
		t.Fatal(err)
	}
	secondContext, _, err := NewEvaluationContextFromProject(second, map[string]*EvaluationContext{
		"ThirdAlias": thirdContext,
	})
	if err != nil {
		t.Fatalf("bootstrap second project: %v", err)
	}

	consumer, err := project.New("ConsumerProject")
	if err != nil {
		t.Fatal(err)
	}
	consumer.GUID = "{CONSUMER-PROJECT}"
	if err := consumer.AddProjectReference("SecondAlias", second); err != nil {
		t.Fatal(err)
	}
	run := procedure("Run", ast.FunctionProcedure, nil, &ast.TypeReference{Name: "Long"},
		"Run = SecondAlias.ThirdAlias.Api.Answer()")
	client := &ast.Module{Name: "Client", Kind: ast.StandardModule, Declarations: []ast.Declaration{run}}
	if _, err := consumer.AddModule(client, "Client.bas"); err != nil {
		t.Fatal(err)
	}
	consumerContext, analysis, err := NewEvaluationContextFromProject(consumer, map[string]*EvaluationContext{
		"SecondAlias": secondContext,
	})
	if err != nil {
		t.Fatalf("bootstrap consumer project: %v", err)
	}
	statement, ok := run.Body[0].(*ast.AssignmentStatement)
	if !ok {
		t.Fatalf("Run body statement = %T, want AssignmentStatement", run.Body[0])
	}
	call, ok := statement.Value.(*ast.CallExpression)
	if !ok {
		t.Fatalf("Run expression = %T, want CallExpression", statement.Value)
	}
	binding, found := analysis.Bindings.Lookup(call.Callee)
	if !found || binding.Kind != semantic.QualifiedMemberBinding {
		t.Fatalf("transitive call binding = %#v, found=%v", binding, found)
	}
	boundProcedure, ok := binding.Symbol.Node.(*ast.ProcedureDeclaration)
	if !ok || boundProcedure != thirdAPI.Declarations[1] {
		t.Fatalf("binding target = %#v, want terminal project's Answer declaration", binding.Symbol.Node)
	}

	result, err := consumerContext.Evaluate(parseExpressionForContext("Run()"))
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := result.Int64(); got != 1 {
		t.Fatalf("Run result = %d, want 1", got)
	}
	calls, err := thirdContext.modules["api"].variables.Get("Calls")
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := calls.Int64(); got != 1 {
		t.Fatalf("terminal project's Calls = %d, want 1", got)
	}
	if consumerContext.semanticBindings != analysis.Bindings {
		t.Fatal("bootstrapped context did not retain its semantic binding table")
	}
}

func TestNewEvaluationContextFromProjectAllowsCompileTimeOnlyReferenceWithoutRuntimeContext(t *testing.T) {
	library, err := project.New("Library")
	if err != nil {
		t.Fatal(err)
	}
	consumer, err := project.New("Consumer")
	if err != nil {
		t.Fatal(err)
	}
	if err := consumer.AddProjectReference("Lib", library); err != nil {
		t.Fatal(err)
	}
	ctx, analysis, err := NewEvaluationContextFromProject(consumer, nil)
	if err != nil || ctx == nil || analysis == nil {
		t.Fatalf("context=%v analysis=%v err=%v; compile-time-only reference must not require a runtime context", ctx, analysis != nil, err)
	}
	if ctx.projectIdentity != consumer.Identity() {
		t.Fatalf("context project identity = %q, want %q", ctx.projectIdentity, consumer.Identity())
	}
}

func TestNewEvaluationContextFromProjectRejectsSemanticErrorsBeforePublishing(t *testing.T) {
	model, _ := project.New("Invalid")
	module := &ast.Module{
		Name: "Main", Kind: ast.StandardModule,
		Options: []*ast.OptionStatement{{Name: "Explicit"}},
		Declarations: []ast.Declaration{
			procedure("Run", ast.SubProcedure, nil, nil, "missingName = 1"),
		},
	}
	if _, err := model.AddModule(module, "Main.bas"); err != nil {
		t.Fatal(err)
	}
	ctx, analysis, err := NewEvaluationContextFromProject(model, nil)
	if ctx != nil || analysis == nil {
		t.Fatalf("context=%v analysis=%v, want no context and retained analysis", ctx, analysis != nil)
	}
	var validation *semantic.ProjectValidationError
	if !errors.As(err, &validation) {
		t.Fatalf("error = %v, want ProjectValidationError", err)
	}
}


func TestNewEvaluationContextFromProjectPreflightsAllReferenceGraphsBeforeJoining(t *testing.T) {
	firstProject, _ := project.New("FirstLibrary")
	secondProject, _ := project.New("SecondLibrary")
	consumer, _ := project.New("Consumer")
	if err := consumer.AddProjectReference("First", firstProject); err != nil {
		t.Fatal(err)
	}
	if err := consumer.AddProjectReference("Second", secondProject); err != nil {
		t.Fatal(err)
	}

	firstContext := NewEvaluationContext(semantic.ModuleOptions{})
	secondContext := NewEvaluationContext(semantic.ModuleOptions{})
	if err := secondContext.RegisterModule(&ast.Module{Name: "Api", Kind: ast.StandardModule,
		Declarations: []ast.Declaration{procedure("Touch", ast.FunctionProcedure, nil, &ast.TypeReference{Name: "Long"}, "Touch = 1")},
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := secondContext.Evaluate(parseExpressionForContext("Api.Touch()")); err != nil {
		t.Fatal(err)
	}
	firstCoordinator := firstContext.projectExecution
	secondCoordinator := secondContext.projectExecution
	ctx, analysis, err := NewEvaluationContextFromProject(consumer, map[string]*EvaluationContext{
		"First": firstContext,
		"Second": secondContext,
	})
	if err == nil || ctx != nil || analysis == nil {
		t.Fatalf("context=%v analysis=%v err=%v; want frozen reference graph failure", ctx, analysis != nil, err)
	}
	if firstContext.projectExecution != firstCoordinator {
		t.Fatal("first referenced context was rebound before later reference preflight failed")
	}
	if secondContext.projectExecution != secondCoordinator {
		t.Fatal("frozen second referenced context coordinator changed")
	}
}


func TestNewEvaluationContextFromProjectRejectsAmbiguousRuntimeAliases(t *testing.T) {
	library, err := project.New("Library")
	if err != nil {
		t.Fatal(err)
	}
	consumer, err := project.New("Consumer")
	if err != nil {
		t.Fatal(err)
	}
	if err := consumer.AddProjectReference("Lib", library); err != nil {
		t.Fatal(err)
	}

	first := NewEvaluationContext(semantic.ModuleOptions{})
	second := NewEvaluationContext(semantic.ModuleOptions{})
	firstCoordinator := first.projectExecution
	secondCoordinator := second.projectExecution

	ctx, analysis, err := NewEvaluationContextFromProject(consumer, map[string]*EvaluationContext{
		"Lib": first,
		"lib": second,
	})
	if err == nil || ctx != nil || analysis == nil {
		t.Fatalf("context=%v analysis=%v err=%v; want ambiguous alias failure", ctx, analysis != nil, err)
	}
	if !strings.Contains(err.Error(), "duplicate case-insensitive alias") {
		t.Fatalf("error = %v, want duplicate case-insensitive alias diagnostic", err)
	}
	if first.projectExecution != firstCoordinator || second.projectExecution != secondCoordinator {
		t.Fatal("ambiguous aliases must be rejected before mutating referenced execution graphs")
	}
}


func TestNewEvaluationContextFromProjectAutomaticallyImportsReferencedUDTGraph(t *testing.T) {
	library, err := project.New("TypesLibrary")
	if err != nil {
		t.Fatal(err)
	}
	library.GUID = "{AUTO-UDT-LIBRARY}"
	if _, err := library.AddModule(&ast.Module{
		Name: "Types", Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			&ast.UserTypeDeclaration{Access: ast.PublicAccess, Name: "Child",
				Fields: []*ast.VariableDeclarator{{Name: "Value", Type: &ast.TypeReference{Name: "Long"}}}},
			&ast.UserTypeDeclaration{Access: ast.PublicAccess, Name: "Parent",
				Fields: []*ast.VariableDeclarator{{Name: "Nested", Type: &ast.TypeReference{Name: "Child"}}}},
			&ast.UserTypeDeclaration{Access: ast.PublicAccess, Name: "Envelope",
				Fields: []*ast.VariableDeclarator{{Name: "Nested", Type: &ast.TypeReference{Name: "Child"}}}},
		},
	}, "Types.bas"); err != nil {
		t.Fatal(err)
	}
	libraryContext, _, err := NewEvaluationContextFromProject(library, nil)
	if err != nil {
		t.Fatalf("bootstrap referenced type library: %v", err)
	}

	consumer, err := project.New("AutoUDTConsumer")
	if err != nil {
		t.Fatal(err)
	}
	if err := consumer.AddProjectReference("TypesLib", library); err != nil {
		t.Fatal(err)
	}
	module := &ast.Module{
		Name: "Main", Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{
				{Name: "item", Type: &ast.TypeReference{Name: "Parent"}},
			}},
			&ast.ProcedureDeclaration{
				Name: "UseEnvelope", Kind: ast.SubProcedure,
				Body: []ast.Statement{
					&ast.LocalDeclarationStatement{Declaration: &ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{
						{Name: "value", Type: &ast.TypeReference{Name: "Envelope"}},
					}}},
				},
			},
		},
	}
	if _, err := consumer.AddModule(module, "Main.bas"); err != nil {
		t.Fatal(err)
	}
	context, _, err := NewEvaluationContextFromProject(consumer, map[string]*EvaluationContext{
		"TypesLib": libraryContext,
	})
	if err != nil {
		t.Fatalf("bootstrap consumer with automatic UDT import: %v", err)
	}
	if context.lookupUserType("Parent") == nil || context.lookupUserType("Child") == nil {
		t.Fatalf("expected root and nested UDTs to be imported: %#v", context.userTypes)
	}
	if context.lookupUserType("Envelope") == nil {
		t.Fatalf("expected UDT referenced by a procedure-local declaration to be imported: %#v", context.userTypes)
	}
	if got, want := context.userTypeIdentities["parent"], library.Identity()+".types.parent"; got != want {
		t.Fatalf("Parent identity = %q, want %q", got, want)
	}
	if got, want := context.userTypeIdentities["child"], library.Identity()+".types.child"; got != want {
		t.Fatalf("Child identity = %q, want %q", got, want)
	}
	if context.modules["main"] == nil {
		t.Fatal("consumer module was not registered after UDT preloading")
	}
}


func TestNewEvaluationContextFromProjectRejectsMismatchedReferencedRuntimeIdentity(t *testing.T) {
	library, err := project.New("ExpectedLibrary")
	if err != nil {
		t.Fatal(err)
	}
	library.GUID = "{EXPECTED-LIBRARY}"
	wrongProject, err := project.New("DifferentLibrary")
	if err != nil {
		t.Fatal(err)
	}
	wrongProject.GUID = "{DIFFERENT-LIBRARY}"

	wrongContext := NewEvaluationContext(semantic.ModuleOptions{})
	if err := wrongContext.SetProjectIdentity(wrongProject.Identity()); err != nil {
		t.Fatal(err)
	}
	consumer, err := project.New("IdentityConsumer")
	if err != nil {
		t.Fatal(err)
	}
	if err := consumer.AddProjectReference("Lib", library); err != nil {
		t.Fatal(err)
	}

	coordinator := wrongContext.projectExecution
	ctx, analysis, err := NewEvaluationContextFromProject(consumer, map[string]*EvaluationContext{
		"Lib": wrongContext,
	})
	if err == nil || ctx != nil || analysis == nil {
		t.Fatalf("context=%v analysis=%v err=%v; want referenced identity mismatch", ctx, analysis != nil, err)
	}
	if !strings.Contains(err.Error(), "runtime context identity mismatch") {
		t.Fatalf("error = %v, want runtime context identity mismatch", err)
	}
	if wrongContext.projectExecution != coordinator {
		t.Fatal("identity mismatch must be rejected before joining or rebinding the referenced execution graph")
	}
}


func TestNewEvaluationContextFromProjectAutomaticallyImportsReferencedEnum(t *testing.T) {
	library, err := project.New("EnumLibrary")
	if err != nil {
		t.Fatal(err)
	}
	library.GUID = "{ENUM-LIBRARY}"
	enumModule := &ast.Module{
		Name: "SharedEnums", Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			&ast.EnumDeclaration{
				Access: ast.PublicAccess, Name: "RunMode",
				Members: []*ast.EnumMember{{Name: "Disabled"}, {Name: "Enabled"}},
			},
		},
	}
	if _, err := library.AddModule(enumModule, "SharedEnums.bas"); err != nil {
		t.Fatal(err)
	}
	libraryContext, _, err := NewEvaluationContextFromProject(library, nil)
	if err != nil {
		t.Fatalf("bootstrap Enum library: %v", err)
	}

	consumer, err := project.New("EnumConsumer")
	if err != nil {
		t.Fatal(err)
	}
	if err := consumer.AddProjectReference("Enums", library); err != nil {
		t.Fatal(err)
	}
	mainModule := &ast.Module{
		Name: "Main", Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{
				{Name: "mode", Type: &ast.TypeReference{Name: "RunMode"}},
				{Name: "modes", Type: &ast.TypeReference{Name: "RunMode"}, IsArray: true},
				{Name: "result", Type: &ast.TypeReference{Name: "Long"}},
			}},
		},
	}
	if _, err := consumer.AddModule(mainModule, "Main.bas"); err != nil {
		t.Fatal(err)
	}

	ctx, _, err := NewEvaluationContextFromProject(consumer, map[string]*EvaluationContext{"Enums": libraryContext})
	if err != nil {
		t.Fatalf("bootstrap consumer with referenced Enum: %v", err)
	}
	cell, err := ctx.modules["main"].variables.findVariable("mode")
	if err != nil {
		t.Fatal(err)
	}
	wantIdentity := library.Identity() + ".sharedenums.runmode"
	if cell.declaredEnumIdentity != wantIdentity {
		t.Fatalf("declared Enum identity = %q, want %q", cell.declaredEnumIdentity, wantIdentity)
	}
	value, handled, err := ctx.evaluateQualifiedEnumMember("RunMode", "Enabled")
	if err != nil || !handled {
		t.Fatalf("resolve imported Enum member: value=%v handled=%v err=%v", value, handled, err)
	}
	if got, _ := value.Int64(); got != 1 {
		t.Fatalf("RunMode.Enabled = %v, want 1", value)
	}
	if err := ctx.ExecuteModule("Main", parseStatementsForContext("mode = RunMode.Enabled: ReDim modes(0 To 1): modes(0) = RunMode.Enabled")); err != nil {
		t.Fatalf("assign imported Enum member and initialize Enum array: %v", err)
	}
	arrayCell, err := ctx.modules["main"].variables.findVariable("modes")
	if err != nil {
		t.Fatal(err)
	}
	arrayValue, err := arrayCell.currentValue()
	if err != nil {
		t.Fatal(err)
	}
	arrayDefault, err := arrayValue.ArrayElementDefault()
	if err != nil {
		t.Fatal(err)
	}
	defaultName, defaultIdentity, defaultTagged := arrayDefault.EnumType()
	if !defaultTagged || !strings.EqualFold(defaultName, "RunMode") || defaultIdentity != wantIdentity {
		t.Fatalf("imported Enum array default metadata = %q, %q, %v; want identity %q", defaultName, defaultIdentity, defaultTagged, wantIdentity)
	}
	arrayElement, err := arrayValue.ArrayAt([]int64{0})
	if err != nil {
		t.Fatal(err)
	}
	elementName, elementIdentity, elementTagged := arrayElement.EnumType()
	if !elementTagged || !strings.EqualFold(elementName, "RunMode") || elementIdentity != wantIdentity {
		t.Fatalf("imported Enum array element metadata = %q, %q, %v; want identity %q", elementName, elementIdentity, elementTagged, wantIdentity)
	}
	stored, err := ctx.modules["main"].variables.Get("mode")
	if err != nil {
		t.Fatal(err)
	}
	name, identity, ok := stored.EnumType()
	if !ok || !strings.EqualFold(name, "RunMode") || identity != wantIdentity {
		t.Fatalf("stored Enum metadata = %q, %q, %v; want identity %q", name, identity, ok, wantIdentity)
	}
}


func TestReferencedEnumAutoloadHonorsProjectReferenceOrder(t *testing.T) {
	makeLibrary := func(name, guid string) (*project.Project, *EvaluationContext) {
		library, err := project.New(name)
		if err != nil {
			t.Fatal(err)
		}
		library.GUID = guid
		module := &ast.Module{
			Name: "Enums", Kind: ast.StandardModule,
			Declarations: []ast.Declaration{
				&ast.EnumDeclaration{Access: ast.PublicAccess, Name: "RunMode", Members: []*ast.EnumMember{{Name: "Off"}, {Name: "On"}}},
			},
		}
		if _, err := library.AddModule(module, "Enums.bas"); err != nil {
			t.Fatal(err)
		}
		ctx, _, err := NewEvaluationContextFromProject(library, nil)
		if err != nil {
			t.Fatal(err)
		}
		return library, ctx
	}
	first, firstContext := makeLibrary("FirstEnumLibrary", "{FIRST-ENUM-LIB}")
	second, secondContext := makeLibrary("SecondEnumLibrary", "{SECOND-ENUM-LIB}")

	consumer, err := project.New("EnumPriorityConsumer")
	if err != nil {
		t.Fatal(err)
	}
	if err := consumer.AddProjectReference("First", first); err != nil {
		t.Fatal(err)
	}
	if err := consumer.AddProjectReference("Second", second); err != nil {
		t.Fatal(err)
	}
	if _, err := consumer.AddModule(&ast.Module{
		Name: "Main", Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{
				{Name: "mode", Type: &ast.TypeReference{Name: "RunMode"}},
			}},
		},
	}, "Main.bas"); err != nil {
		t.Fatal(err)
	}

	ctx, _, err := NewEvaluationContextFromProject(consumer, map[string]*EvaluationContext{
		"First": firstContext, "Second": secondContext,
	})
	if err != nil {
		t.Fatalf("bootstrap consumer with duplicate referenced Enum names: %v", err)
	}
	cell, err := ctx.modules["main"].variables.findVariable("mode")
	if err != nil {
		t.Fatal(err)
	}
	want := first.Identity() + ".enums.runmode"
	if cell.declaredEnumIdentity != want {
		t.Fatalf("selected Enum identity = %q, want first reference %q (second is %q)", cell.declaredEnumIdentity, want, second.Identity()+".enums.runmode")
	}
}


func TestNewEvaluationContextFromProjectAutomaticallyImportsReferencedClass(t *testing.T) {
	library, err := project.New("ClassLibrary")
	if err != nil {
		t.Fatal(err)
	}
	library.GUID = "{CLASS-LIBRARY}"
	classModule := &ast.Module{
		Name: "Customer", Kind: ast.ClassModule,
		Attributes: []*ast.Attribute{{Name: "VB_Exposed", Value: &ast.IdentifierExpression{Name: "True"}}},
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Access: ast.PublicAccess, Kind: ast.FunctionProcedure, Name: "GetID",
				ReturnType: &ast.TypeReference{Name: "Long"},
				Body:       parseStatementsForContext("GetID = 42"),
			},
		},
	}
	if _, err := library.AddModule(classModule, "Customer.cls"); err != nil {
		t.Fatal(err)
	}
	libraryContext, _, err := NewEvaluationContextFromProject(library, nil)
	if err != nil {
		t.Fatalf("bootstrap Class library: %v", err)
	}

	consumer, err := project.New("ClassConsumer")
	if err != nil {
		t.Fatal(err)
	}
	if err := consumer.AddProjectReference("Classes", library); err != nil {
		t.Fatal(err)
	}
	mainModule := &ast.Module{
		Name: "Main", Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{
				{Name: "customer", Type: &ast.TypeReference{Name: "Customer"}},
				{Name: "result", Type: &ast.TypeReference{Name: "Long"}},
			}},
		},
	}
	if _, err := consumer.AddModule(mainModule, "Main.bas"); err != nil {
		t.Fatal(err)
	}
	ctx, _, err := NewEvaluationContextFromProject(consumer, map[string]*EvaluationContext{"Classes": libraryContext})
	if err != nil {
		t.Fatalf("bootstrap consumer with referenced Class: %v", err)
	}
	definition := ctx.classes["customer"]
	if definition == nil {
		t.Fatal("referenced Class was not registered")
	}
	if definition.projectIdentity != library.Identity() {
		t.Fatalf("Class project identity = %q, want %q", definition.projectIdentity, library.Identity())
	}
	if err := ctx.ExecuteModule("Main", parseStatementsForContext("Set customer = New Customer\nresult = customer.GetID()")); err != nil {
		t.Fatalf("execute referenced Class instance call: %v", err)
	}
	value, err := ctx.modules["main"].variables.Get("result")
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := value.Int64(); got != 42 {
		t.Fatalf("customer.GetID() = %v, want 42", value)
	}
}


func TestReferencedClassAutoloadIncludesImplementsContract(t *testing.T) {
	library, err := project.New("WorkerLibrary")
	if err != nil {
		t.Fatal(err)
	}
	library.GUID = "{WORKER-LIBRARY}"
	longType := &ast.TypeReference{Name: "Long"}
	contract := &ast.Module{
		Name: "IWorker", Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{Access: ast.PublicAccess, Kind: ast.FunctionProcedure, Name: "Run", ReturnType: longType},
		},
	}
	implementation := &ast.Module{
		Name: "Worker", Kind: ast.ClassModule, Implements: []string{"IWorker"},
		Attributes: []*ast.Attribute{{Name: "VB_Exposed", Value: &ast.IdentifierExpression{Name: "True"}}},
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Access: ast.PrivateAccess, Kind: ast.FunctionProcedure, Name: "_IWorker_Run",
				ReturnType: longType, Body: parseStatementsForContext("_IWorker_Run = 7"),
			},
		},
	}
	if _, err := library.AddModule(contract, "IWorker.cls"); err != nil {
		t.Fatal(err)
	}
	if _, err := library.AddModule(implementation, "Worker.cls"); err != nil {
		t.Fatal(err)
	}
	libraryContext, _, err := NewEvaluationContextFromProject(library, nil)
	if err != nil {
		t.Fatalf("bootstrap Worker library: %v", err)
	}
	consumer, err := project.New("WorkerConsumer")
	if err != nil {
		t.Fatal(err)
	}
	if err := consumer.AddProjectReference("Workers", library); err != nil {
		t.Fatal(err)
	}
	if _, err := consumer.AddModule(&ast.Module{
		Name: "Main", Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{
				{Name: "worker", Type: &ast.TypeReference{Name: "Worker"}},
			}},
		},
	}, "Main.bas"); err != nil {
		t.Fatal(err)
	}
	ctx, _, err := NewEvaluationContextFromProject(consumer, map[string]*EvaluationContext{"Workers": libraryContext})
	if err != nil {
		t.Fatalf("bootstrap consumer with Implements dependency: %v", err)
	}
	worker := ctx.classes["worker"]
	if worker == nil {
		t.Fatal("referenced Worker class was not registered")
	}
	if ctx.classes["iworker"] == nil {
		t.Fatal("referenced Implements contract was not registered")
	}
	if len(worker.implements) != 1 || !strings.EqualFold(worker.implements[0], "IWorker") {
		t.Fatalf("Worker Implements = %#v, want IWorker", worker.implements)
	}
}


func TestReferencedClassAutoloadImportsItsReferencedEnumSignature(t *testing.T) {
	enumProject, err := project.New("ModeLibrary")
	if err != nil {
		t.Fatal(err)
	}
	enumProject.GUID = "{MODE-LIBRARY}"
	if _, err := enumProject.AddModule(&ast.Module{
		Name: "Modes", Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			&ast.EnumDeclaration{Access: ast.PublicAccess, Name: "RunMode", Members: []*ast.EnumMember{{Name: "Normal"}, {Name: "Safe"}}},
			&ast.UserTypeDeclaration{Access: ast.PublicAccess, Name: "Payload", Fields: []*ast.VariableDeclarator{{Name: "ID", Type: &ast.TypeReference{Name: "Long"}}}},
		},
	}, "Modes.bas"); err != nil {
		t.Fatal(err)
	}
	enumContext, _, err := NewEvaluationContextFromProject(enumProject, nil)
	if err != nil {
		t.Fatalf("bootstrap Mode library: %v", err)
	}

	classProject, err := project.New("WorkerLibrary")
	if err != nil {
		t.Fatal(err)
	}
	classProject.GUID = "{WORKER-LIBRARY}"
	if err := classProject.AddProjectReference("Modes", enumProject); err != nil {
		t.Fatal(err)
	}
	if _, err := classProject.AddModule(&ast.Module{
		Name: "Worker", Kind: ast.ClassModule,
		Attributes: []*ast.Attribute{{Name: "VB_Exposed", Value: &ast.IdentifierExpression{Name: "True"}}},
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Access: ast.PublicAccess, Kind: ast.FunctionProcedure, Name: "Run",
				Parameters: []*ast.Parameter{
					{Name: "mode", Type: &ast.TypeReference{Name: "RunMode"}, Passing: ast.ByVal},
					{Name: "payload", Type: &ast.TypeReference{Name: "Payload"}, Passing: ast.ByVal},
				},
				ReturnType: &ast.TypeReference{Name: "Long"},
				Body:       parseStatementsForContext("Run = mode"),
			},
		},
	}, "Worker.cls"); err != nil {
		t.Fatal(err)
	}
	classContext, _, err := NewEvaluationContextFromProject(classProject, map[string]*EvaluationContext{"Modes": enumContext})
	if err != nil {
		t.Fatalf("bootstrap Worker library: %v", err)
	}

	consumer, err := project.New("WorkerConsumer")
	if err != nil {
		t.Fatal(err)
	}
	if err := consumer.AddProjectReference("Workers", classProject); err != nil {
		t.Fatal(err)
	}
	if _, err := consumer.AddModule(&ast.Module{
		Name: "Main", Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{
				{Name: "worker", Type: &ast.TypeReference{Name: "Worker"}},
			}},
		},
	}, "Main.bas"); err != nil {
		t.Fatal(err)
	}
	ctx, _, err := NewEvaluationContextFromProject(consumer, map[string]*EvaluationContext{"Workers": classContext})
	if err != nil {
		t.Fatalf("bootstrap Consumer with transitive Class Enum dependency: %v", err)
	}
	if len(ctx.referencedEnums) != 1 {
		t.Fatalf("referenced Enum declarations = %d, want 1", len(ctx.referencedEnums))
	}
	if got, want := ctx.referencedEnums[0].projectIdentity, enumProject.Identity(); got != want {
		t.Fatalf("transitive Enum project identity = %q, want %q", got, want)
	}
	if got, want := ctx.userTypeIdentities["payload"], enumProject.Identity()+".modes.payload"; got != want {
		t.Fatalf("transitive UDT identity = %q, want %q", got, want)
	}
}


func TestReferencedClassAutoloadResolvesImplementsAcrossProjects(t *testing.T) {
	contractProject, err := project.New("RemoteContractLibrary")
	if err != nil {
		t.Fatal(err)
	}
	contractProject.GUID = "{REMOTE-CONTRACT}"
	if _, err := contractProject.AddModule(&ast.Module{
		Name: "IRemote", Kind: ast.ClassModule,
		Attributes: []*ast.Attribute{{Name: "VB_Exposed", Value: &ast.IdentifierExpression{Name: "True"}}},
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Access: ast.PublicAccess, Kind: ast.FunctionProcedure, Name: "Ping",
				ReturnType: &ast.TypeReference{Name: "Long"},
			},
		},
	}, "IRemote.cls"); err != nil {
		t.Fatal(err)
	}
	contractContext, _, err := NewEvaluationContextFromProject(contractProject, nil)
	if err != nil {
		t.Fatalf("bootstrap contract project: %v", err)
	}

	implementationProject, err := project.New("RemoteImplementationLibrary")
	if err != nil {
		t.Fatal(err)
	}
	implementationProject.GUID = "{REMOTE-IMPLEMENTATION}"
	if err := implementationProject.AddProjectReference("Contracts", contractProject); err != nil {
		t.Fatal(err)
	}
	if _, err := implementationProject.AddModule(&ast.Module{
		Name: "RemoteClient", Kind: ast.ClassModule, Implements: []string{"IRemote"},
		Attributes: []*ast.Attribute{{Name: "VB_Exposed", Value: &ast.IdentifierExpression{Name: "True"}}},
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Access: ast.PrivateAccess, Kind: ast.FunctionProcedure, Name: "_IRemote_Ping",
				ReturnType: &ast.TypeReference{Name: "Long"},
				Body:       parseStatementsForContext("_IRemote_Ping = 9"),
			},
		},
	}, "RemoteClient.cls"); err != nil {
		t.Fatal(err)
	}
	implementationContext, _, err := NewEvaluationContextFromProject(
		implementationProject,
		map[string]*EvaluationContext{"Contracts": contractContext},
	)
	if err != nil {
		t.Fatalf("bootstrap implementation project: %v", err)
	}

	consumer, err := project.New("RemoteConsumer")
	if err != nil {
		t.Fatal(err)
	}
	if err := consumer.AddProjectReference("Implementations", implementationProject); err != nil {
		t.Fatal(err)
	}
	if _, err := consumer.AddModule(&ast.Module{
		Name: "Main", Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{
				{Name: "client", Type: &ast.TypeReference{Name: "RemoteClient"}},
			}},
		},
	}, "Main.bas"); err != nil {
		t.Fatal(err)
	}
	ctx, _, err := NewEvaluationContextFromProject(
		consumer,
		map[string]*EvaluationContext{"Implementations": implementationContext},
	)
	if err != nil {
		t.Fatalf("bootstrap consumer with transitive cross-project Implements: %v", err)
	}
	if got, want := ctx.classes["iremote"].projectIdentity, contractProject.Identity(); got != want {
		t.Fatalf("contract class identity = %q, want %q", got, want)
	}
	if got, want := ctx.classes["remoteclient"].projectIdentity, implementationProject.Identity(); got != want {
		t.Fatalf("implementation class identity = %q, want %q", got, want)
	}
	if len(ctx.classes["remoteclient"].implements) != 1 || !strings.EqualFold(ctx.classes["remoteclient"].implements[0], "IRemote") {
		t.Fatalf("RemoteClient Implements = %#v, want IRemote", ctx.classes["remoteclient"].implements)
	}
}

func TestProjectBootstrapImportsMultiHopQualifiedUDTDeclaration(t *testing.T) {
	owner, err := project.New("QualifiedTypeOwner")
	if err != nil {
		t.Fatal(err)
	}
	owner.GUID = "{QUALIFIED-TYPE-OWNER}"
	if _, err := owner.AddModule(&ast.Module{
		Name: "Types", Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			&ast.UserTypeDeclaration{
				Access: ast.PublicAccess, Name: "Customer",
				Fields: []*ast.VariableDeclarator{{Name: "ID", Type: &ast.TypeReference{Name: "Long"}}},
			},
			},
	}, "Types.bas"); err != nil {
		t.Fatal(err)
	}
	bridge, err := project.New("QualifiedTypeBridge")
	if err != nil {
		t.Fatal(err)
	}
	if err := bridge.AddProjectReference("OwnerAlias", owner); err != nil {
		t.Fatal(err)
	}
	consumer, err := project.New("QualifiedTypeConsumer")
	if err != nil {
		t.Fatal(err)
	}
	if err := consumer.AddProjectReference("BridgeAlias", bridge); err != nil {
		t.Fatal(err)
	}
	if _, err := consumer.AddModule(&ast.Module{
		Name: "Main", Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{{
				Name: "customer",
				Type: &ast.TypeReference{
					Name: "Customer", ModuleName: "Types",
					ProjectAliases: []string{"BridgeAlias", "OwnerAlias"},
				},
			}}},
		},
	}, "Main.bas"); err != nil {
		t.Fatal(err)
	}
	ctx, _, err := NewEvaluationContextFromProject(consumer, nil)
	if err != nil {
		t.Fatalf("bootstrap consumer with qualified multi-hop UDT: %v", err)
	}
	wantIdentity := owner.Identity() + ".types.customer"
	if got := ctx.userTypeIdentities["customer"]; got != wantIdentity {
		t.Fatalf("imported UDT identity = %q, want %q", got, wantIdentity)
	}
	value, err := ctx.modules["main"].variables.Get("customer")
	if err != nil {
		t.Fatal(err)
	}
	if value.Kind() != runtime.UserDefinedKind {
		t.Fatalf("customer runtime kind = %s, want UDT", value.Kind())
	}
	if got, err := value.UserDefinedTypeIdentity(); err != nil || got != wantIdentity {
		t.Fatalf("customer runtime identity = %q, err=%v; want %q", got, err, wantIdentity)
	}
}

func TestProjectBootstrapDiscoversQualifiedNewClassDependencies(t *testing.T) {
	owner, err := project.New("NewClassOwner")
	if err != nil {
		t.Fatal(err)
	}
	owner.GUID = "{NEW-CLASS-OWNER}"
	if _, err := owner.AddModule(&ast.Module{
		Name: "Widget", Kind: ast.ClassModule,
		Attributes: []*ast.Attribute{{Name: "VB_Exposed", Value: &ast.IdentifierExpression{Name: "True"}}},
		Declarations: []ast.Declaration{
			procedure("ProjectID", ast.FunctionProcedure, nil, &ast.TypeReference{Name: "String"}, "ProjectID = \"owner\""),
		},
	}, "Widget.cls"); err != nil {
		t.Fatal(err)
	}
	bridge, err := project.New("NewClassBridge")
	if err != nil {
		t.Fatal(err)
	}
	if err := bridge.AddProjectReference("OwnerAlias", owner); err != nil {
		t.Fatal(err)
	}
	consumer, err := project.New("NewClassConsumer")
	if err != nil {
		t.Fatal(err)
	}
	if err := consumer.AddProjectReference("BridgeAlias", bridge); err != nil {
		t.Fatal(err)
	}
	qualifiedWidgetType := &ast.TypeReference{
		Name: "Widget", ModuleName: "Widget",
		ProjectAliases: []string{"BridgeAlias", "OwnerAlias"},
	}
	localQualifiedWidgetType := &ast.TypeReference{
		Name: "Widget", ModuleName: "Widget",
		ProjectAliases: []string{"BridgeAlias", "OwnerAlias"},
	}
	parameterWidgetType := &ast.TypeReference{
		Name: "Widget", ModuleName: "Widget",
		ProjectAliases: []string{"BridgeAlias", "OwnerAlias"},
	}
	returnWidgetType := &ast.TypeReference{
		Name: "Widget", ModuleName: "Widget",
		ProjectAliases: []string{"BridgeAlias", "OwnerAlias"},
	}
	mainModule := &ast.Module{
		Name: "Main", Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{{
				Name: "widget", Type: &ast.TypeReference{Name: "Variant", IsVariant: true},
			}, {
				Name: "typedWidget", Type: qualifiedWidgetType,
			}}},
			&ast.ProcedureDeclaration{
				Name: "EchoWidget", Kind: ast.FunctionProcedure,
				ReturnType: returnWidgetType,
				Parameters: []*ast.Parameter{{Name: "value", Type: parameterWidgetType, Passing: ast.ByVal}},
			},
			&ast.ProcedureDeclaration{
				Name: "CreateWidget", Kind: ast.SubProcedure,
				Body: append([]ast.Statement{
					&ast.LocalDeclarationStatement{Declaration: &ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{{
						Name: "localWidget", Type: localQualifiedWidgetType,
					}}}},
				}, parseStatementsForContext("Set widget = New BridgeAlias.OwnerAlias.Widget\nSet localWidget = New BridgeAlias.OwnerAlias.Widget")...),
			},
		},
	}
	if _, err := consumer.AddModule(mainModule, "Main.bas"); err != nil {
		t.Fatal(err)
	}
	ctx, analysis, err := NewEvaluationContextFromProject(consumer, nil)
	if err != nil {
		t.Fatalf("bootstrap consumer with New-only class dependency: %v", err)
	}
	if analysis == nil {
		t.Fatal("project bootstrap returned no semantic analysis")
	}
	binding, ok := analysis.Bindings.LookupType(qualifiedWidgetType)
	if !ok {
		t.Fatal("qualified Class declaration has no semantic type binding")
	}
	if got, want := binding.Resolved.ProjectIdentity, owner.Identity(); got != want {
		t.Fatalf("qualified Class semantic project identity = %q, want %q", got, want)
	}
	if got, want := binding.Resolved.Name, "Widget"; got != want {
		t.Fatalf("qualified Class semantic type name = %q, want %q", got, want)
	}
	if got, want := binding.Resolved.Kind, semantic.ClassInstanceType; got != want {
		t.Fatalf("qualified Class semantic type kind = %v, want %v", got, want)
	}
	if got, want := binding.Resolved.ModuleName, "Widget"; got != want {
		t.Fatalf("qualified Class semantic module = %q, want %q", got, want)
	}
	localBinding, ok := analysis.Bindings.LookupType(localQualifiedWidgetType)
	if !ok {
		t.Fatal("qualified local Class declaration has no semantic type binding")
	}
	if got, want := localBinding.Resolved.ProjectIdentity, owner.Identity(); got != want {
		t.Fatalf("qualified local Class project identity = %q, want %q", got, want)
	}
	for label, reference := range map[string]*ast.TypeReference{
		"Function parameter": parameterWidgetType,
		"Function return": returnWidgetType,
	} {
		bound, found := analysis.Bindings.LookupType(reference)
		if !found {
			t.Fatalf("%s has no semantic type binding", label)
		}
		if got, want := bound.Resolved.ProjectIdentity, owner.Identity(); got != want {
			t.Fatalf("%s project identity = %q, want %q", label, got, want)
		}
	}
	if err := ctx.Execute(mainModule.Declarations[2].(*ast.ProcedureDeclaration).Body); err != nil {
		t.Fatalf("execute project-qualified New statement: %v", err)
	}
	created, err := ctx.Evaluate(parseExpressionForContext("widget"))
	if err != nil {
		t.Fatal(err)
	}
	object, err := created.Object()
	if err != nil {
		t.Fatalf("read constructed object: %v", err)
	}
	provider, ok := object.(interface{ VBAProjectIdentity() string })
	if !ok {
		t.Fatalf("constructed object %T does not expose VBA project identity", object)
	}
	if got, want := provider.VBAProjectIdentity(), owner.Identity(); got != want {
		t.Fatalf("constructed class project identity = %q, want %q", got, want)
	}
	instance, ok := object.(*classInstance)
	if !ok || instance.context == nil || instance.context.projectIdentity != owner.Identity() {
		t.Fatalf("class instance was not created in owner context: %#v", object)
	}
	result, err := instance.InvokeMember("ProjectID", nil)
	if err != nil {
		t.Fatalf("invoke owner class method: %v", err)
	}
	if got, _ := result.Text(); got != "owner" {
		t.Fatalf("owner method result = %q, want owner", got)
	}
	ownerContext := ctx.ownedProjectReferenceContexts[owner.Identity()]
	if ownerContext == nil || ownerContext == ctx {
		t.Fatal("compile-time-only reference did not retain an independent owner context")
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("close consumer and its lazily owned project context: %v", err)
	}
	if !ownerContext.closedState.Load() {
		t.Fatal("consumer close did not close its lazily owned project context")
	}
}

