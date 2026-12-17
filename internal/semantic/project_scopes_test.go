package semantic

import (
	"errors"
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/project"
)

func TestBuildProjectScopesIndexesModuleDeclarations(t *testing.T) {
	model, _ := project.New("Sample")
	procedure := &ast.ProcedureDeclaration{
		Name: "Calculate",
		Kind: ast.FunctionProcedure,
		Parameters: []*ast.Parameter{
			{Name: "factor"},
		},
	}
	module, err := model.AddModule(&ast.Module{
		Name: "Core",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{{Name: "total"}}},
			&ast.ConstantDeclaration{Name: "Limit"},
			procedure,
			&ast.EnumDeclaration{Name: "Mode", Members: []*ast.EnumMember{{Name: "Fast"}}},
			&ast.UserTypeDeclaration{Name: "Record", Fields: []*ast.VariableDeclarator{{Name: "Code"}}},
			&ast.EventDeclaration{Name: "Changed"},
			&ast.ExternalDeclaration{Name: "Sleep"},
		},
	}, "Core.bas")
	if err != nil {
		t.Fatal(err)
	}
	_ = module

	scopes, err := BuildProjectScopes(model)
	if err != nil {
		t.Fatal(err)
	}
	moduleScope, ok := scopes.ModuleScope("cOrE")
	if !ok {
		t.Fatal("module scope lookup failed")
	}
	for _, name := range []string{"total", "limit", "calculate", "mode", "fast", "record", "changed", "sleep"} {
		if _, ok := moduleScope.Lookup(name); !ok {
			t.Errorf("module scope cannot resolve %q", name)
		}
	}
	procedureScope, ok := scopes.ProcedureScope(procedure)
	if !ok {
		t.Fatal("procedure scope missing")
	}
	if symbol, ok := procedureScope.Lookup("FACTOR"); !ok || symbol.Kind != ParameterSymbol {
		t.Fatalf("parameter lookup = %#v, %v", symbol, ok)
	}
	if symbol, ok := procedureScope.Lookup("TOTAL"); !ok || symbol.Kind != VariableSymbol {
		t.Fatalf("parent module lookup = %#v, %v", symbol, ok)
	}
	typeScope := scopes.Types[model.Modules[0].Syntax.Declarations[4].(*ast.UserTypeDeclaration)]
	if symbol, ok := typeScope.LookupLocal("code"); !ok || symbol.Kind != VariableSymbol {
		t.Fatalf("user type field lookup = %#v, %v", symbol, ok)
	}
}

func TestBuildProjectScopesCreatesClassSymbol(t *testing.T) {
	model, _ := project.New("Sample")
	_, err := model.AddModule(&ast.Module{Name: "Customer", Kind: ast.ClassModule}, "Customer.cls")
	if err != nil {
		t.Fatal(err)
	}
	scopes, err := BuildProjectScopes(model)
	if err != nil {
		t.Fatal(err)
	}
	symbol, ok := scopes.Project.Lookup("customer")
	if !ok || symbol.Kind != ClassSymbol {
		t.Fatalf("class module symbol = %#v, %v", symbol, ok)
	}
}

func TestBuildProjectScopesRejectsDuplicateDeclarations(t *testing.T) {
	model, _ := project.New("Sample")
	_, err := model.AddModule(&ast.Module{
		Name: "Broken",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{{Name: "Value"}}},
			&ast.ConstantDeclaration{Name: "value"},
		},
	}, "")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := BuildProjectScopes(model); !errors.Is(err, ErrDuplicateSymbol) {
		t.Fatalf("duplicate declaration error = %v", err)
	}
}

func TestBuildProjectScopesRejectsNilProject(t *testing.T) {
	if _, err := BuildProjectScopes(nil); !errors.Is(err, ErrNilProject) {
		t.Fatalf("nil project error = %v", err)
	}
}

func TestQualifiedModuleMemberLookupPreservesPropertyAccessors(t *testing.T) {
	model, _ := project.New("Sample")
	_, err := model.AddModule(&ast.Module{
		Name: "Customer",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{Name: "Value", Kind: ast.PropertyGetProcedure},
			&ast.ProcedureDeclaration{Name: "Value", Kind: ast.PropertyLetProcedure},
		},
	}, "Customer.cls")
	if err != nil {
		t.Fatal(err)
	}
	scopes, err := BuildProjectScopes(model)
	if err != nil {
		t.Fatal(err)
	}
	members, ok := scopes.ModuleMember("customer", "VALUE")
	if !ok || len(members) != 2 {
		t.Fatalf("qualified property members = %#v, %v", members, ok)
	}
	if members[0].Kind != ProcedureSymbol || members[1].Kind != ProcedureSymbol {
		t.Fatalf("unexpected member kinds: %#v", members)
	}
	if _, ok := scopes.ModuleMember("customer", "missing"); ok {
		t.Fatal("missing qualified member unexpectedly resolved")
	}
}

func TestClassModuleUsesClassScope(t *testing.T) {
	model, _ := project.New("Sample")
	_, err := model.AddModule(&ast.Module{Name: "Customer", Kind: ast.ClassModule}, "Customer.cls")
	if err != nil {
		t.Fatal(err)
	}
	scopes, err := BuildProjectScopes(model)
	if err != nil {
		t.Fatal(err)
	}
	scope, ok := scopes.ModuleScope("Customer")
	if !ok || scope.Kind != ClassScope {
		t.Fatalf("class module scope = %#v", scope)
	}
}

func TestBuildProjectScopesIndexesProcedureLocalDeclarations(t *testing.T) {
	model, _ := project.New("Sample")
	procedure := &ast.ProcedureDeclaration{
		Name:       "Work",
		Parameters: []*ast.Parameter{{Name: "input"}},
		Body: []ast.Statement{
			&ast.LocalDeclarationStatement{Declaration: &ast.VariableDeclaration{
				Variables: []*ast.VariableDeclarator{{Name: "count"}, {Name: "buffer"}},
			}},
			&ast.IfStatement{Branches: []*ast.IfBranch{{Body: []ast.Statement{
				&ast.LocalDeclarationStatement{Declaration: &ast.VariableDeclaration{
					IsStatic: true, Variables: []*ast.VariableDeclarator{{Name: "cached"}},
				}},
			}}}},
			&ast.LocalDeclarationStatement{Declaration: &ast.ConstantDeclaration{Name: "Limit"}},
		},
	}
	_, err := model.AddModule(&ast.Module{Name: "Core", Kind: ast.StandardModule, Declarations: []ast.Declaration{procedure}}, "")
	if err != nil {
		t.Fatal(err)
	}
	scopes, err := BuildProjectScopes(model)
	if err != nil {
		t.Fatal(err)
	}
	scope, ok := scopes.ProcedureScope(procedure)
	if !ok {
		t.Fatal("procedure scope missing")
	}
	for _, name := range []string{"input", "count", "buffer", "cached", "Limit"} {
		if _, ok := scope.LookupLocal(name); !ok {
			t.Errorf("procedure-local name %q not indexed", name)
		}
	}
	if symbol, _ := scope.LookupLocal("Limit"); symbol.Kind != ConstantSymbol {
		t.Fatalf("Limit kind = %v", symbol.Kind)
	}
	if symbol, _ := scope.LookupLocal("cached"); symbol.Kind != VariableSymbol || !symbol.IsStatic {
		t.Fatalf("cached symbol = %#v, want static variable", symbol)
	}
}

func TestBuildProjectScopesRejectsLocalParameterNameCollision(t *testing.T) {
	model, _ := project.New("Sample")
	procedure := &ast.ProcedureDeclaration{
		Name:       "Work",
		Parameters: []*ast.Parameter{{Name: "value"}},
		Body: []ast.Statement{&ast.LocalDeclarationStatement{
			Declaration: &ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{{Name: "VALUE"}}},
		}},
	}
	_, err := model.AddModule(&ast.Module{Name: "Core", Declarations: []ast.Declaration{procedure}}, "")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := BuildProjectScopes(model); !errors.Is(err, ErrDuplicateSymbol) {
		t.Fatalf("parameter/local collision error = %v", err)
	}
}

func TestResolveUnqualifiedHonorsModuleVisibility(t *testing.T) {
	model, _ := project.New("Sample")
	_, _ = model.AddModule(&ast.Module{Name: "PublicAPI", Kind: ast.StandardModule, Declarations: []ast.Declaration{
		&ast.VariableDeclaration{Access: ast.PublicAccess, Variables: []*ast.VariableDeclarator{{Name: "SharedValue"}}},
		&ast.ProcedureDeclaration{Access: ast.PublicAccess, Name: "Run", Kind: ast.SubProcedure},
		&ast.VariableDeclaration{Access: ast.PrivateAccess, Variables: []*ast.VariableDeclarator{{Name: "HiddenValue"}}},
	}}, "")
	_, _ = model.AddModule(&ast.Module{Name: "Consumer", Kind: ast.StandardModule}, "")
	scopes, err := BuildProjectScopes(model)
	if err != nil {
		t.Fatal(err)
	}

	got, err := scopes.ResolveUnqualified("Consumer", "sharedvalue")
	if err != nil || got == nil || got.ModuleName != "PublicAPI" {
		t.Fatalf("public lookup = %#v, %v", got, err)
	}
	got, err = scopes.ResolveUnqualified("Consumer", "hiddenvalue")
	if err != nil || got != nil {
		t.Fatalf("private lookup = %#v, %v; want unresolved", got, err)
	}
	got, err = scopes.ResolveUnqualified("PublicAPI", "hiddenvalue")
	if err != nil || got == nil || got.Access != ast.PrivateAccess {
		t.Fatalf("same-module private lookup = %#v, %v", got, err)
	}
}

func TestResolveUnqualifiedDetectsAmbiguousPublicMembers(t *testing.T) {
	model, _ := project.New("Sample")
	for _, moduleName := range []string{"First", "Second"} {
		_, _ = model.AddModule(&ast.Module{Name: moduleName, Kind: ast.StandardModule, Declarations: []ast.Declaration{
			&ast.ConstantDeclaration{Access: ast.PublicAccess, Name: "Mode"},
		}}, "")
	}
	_, _ = model.AddModule(&ast.Module{Name: "Consumer", Kind: ast.StandardModule}, "")
	scopes, err := BuildProjectScopes(model)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := scopes.ResolveUnqualified("Consumer", "mode"); !errors.Is(err, ErrAmbiguousName) {
		t.Fatalf("ambiguous lookup error = %v", err)
	}
}

func TestResolveQualifiedModuleMemberEnforcesVisibility(t *testing.T) {
	model, _ := project.New("Sample")
	_, _ = model.AddModule(&ast.Module{Name: "Library", Kind: ast.StandardModule, Declarations: []ast.Declaration{
		&ast.ProcedureDeclaration{Access: ast.PublicAccess, Name: "Open"},
		&ast.ProcedureDeclaration{Access: ast.PrivateAccess, Name: "Internal"},
	}}, "")
	_, _ = model.AddModule(&ast.Module{Name: "Client", Kind: ast.StandardModule}, "")
	_, _ = model.AddModule(&ast.Module{Name: "Customer", Kind: ast.ClassModule, Declarations: []ast.Declaration{
		&ast.ProcedureDeclaration{Access: ast.PublicAccess, Name: "Save"},
	}}, "")
	scopes, err := BuildProjectScopes(model)
	if err != nil {
		t.Fatal(err)
	}
	if symbol, ok := scopes.ResolveQualifiedModuleMember("Client", "Library", "Open"); !ok || symbol.Name != "Open" {
		t.Fatalf("public qualified lookup = %#v, %v", symbol, ok)
	}
	if _, ok := scopes.ResolveQualifiedModuleMember("Client", "Library", "Internal"); ok {
		t.Fatal("private member unexpectedly visible to another module")
	}
	if symbol, ok := scopes.ResolveQualifiedModuleMember("Library", "Library", "Internal"); !ok || symbol.Name != "Internal" {
		t.Fatalf("same-module private lookup = %#v, %v", symbol, ok)
	}
	if _, ok := scopes.ResolveQualifiedModuleMember("Client", "Customer", "Save"); ok {
		t.Fatal("class member incorrectly resolved as a standard module member")
	}
}

func TestResolveClassInstanceMemberHonorsPublicFriendAndPrivate(t *testing.T) {
	model, _ := project.New("Sample")
	_, _ = model.AddModule(&ast.Module{Name: "Customer", Kind: ast.ClassModule, Declarations: []ast.Declaration{
		&ast.ProcedureDeclaration{Access: ast.PublicAccess, Name: "Save", Kind: ast.SubProcedure},
		&ast.ProcedureDeclaration{Access: ast.FriendAccess, Name: "InternalAPI", Kind: ast.SubProcedure},
		&ast.ProcedureDeclaration{Access: ast.PrivateAccess, Name: "Reset", Kind: ast.SubProcedure},
		&ast.ProcedureDeclaration{Access: ast.DefaultAccess, Name: "Unspecified", Kind: ast.SubProcedure},
	}}, "")
	_, _ = model.AddModule(&ast.Module{Name: "Client", Kind: ast.StandardModule}, "")
	scopes, err := BuildProjectScopes(model)
	if err != nil {
		t.Fatal(err)
	}

	for _, name := range []string{"save", "INTERNALAPI", "Unspecified"} {
		if symbol, ok := scopes.ResolveClassInstanceMember("client", "customer", name); !ok || symbol == nil {
			t.Errorf("external class instance lookup for %q = %#v, %v", name, symbol, ok)
		}
	}
	for _, name := range []string{"Reset"} {
		if symbol, ok := scopes.ResolveClassInstanceMember("Client", "Customer", name); ok {
			t.Errorf("non-public class member %q unexpectedly visible: %#v", name, symbol)
		}
	}
	if symbol, ok := scopes.ResolveClassInstanceMember("CUSTOMER", "customer", "Reset"); !ok || symbol.Access != ast.PrivateAccess {
		t.Fatalf("same-class private lookup = %#v, %v", symbol, ok)
	}
}

func TestResolveClassInstanceMemberRejectsNonClassAndInvalidFriendSymbol(t *testing.T) {
	model, _ := project.New("Sample")
	_, _ = model.AddModule(&ast.Module{Name: "Customer", Kind: ast.ClassModule, Declarations: []ast.Declaration{
		&ast.VariableDeclaration{Access: ast.FriendAccess, Variables: []*ast.VariableDeclarator{{Name: "FriendField"}}},
	}}, "")
	_, _ = model.AddModule(&ast.Module{Name: "Utilities", Kind: ast.StandardModule, Declarations: []ast.Declaration{
		&ast.ProcedureDeclaration{Access: ast.PublicAccess, Name: "Run"},
	}}, "")
	_, _ = model.AddModule(&ast.Module{Name: "Client", Kind: ast.StandardModule}, "")
	scopes, err := BuildProjectScopes(model)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := scopes.ResolveClassInstanceMember("Client", "Utilities", "Run"); ok {
		t.Fatal("standard module was accepted as a class instance target")
	}
	if _, ok := scopes.ResolveClassInstanceMember("Client", "Customer", "FriendField"); ok {
		t.Fatal("Friend field was exposed; Friend visibility is limited to procedures")
	}
}

func TestProcedureParametersAndLocalsInheritProjectAndModuleIdentity(t *testing.T) {
	model, _ := project.New("IdentityProject")
	procedure := &ast.ProcedureDeclaration{
		Name:       "Work",
		Parameters: []*ast.Parameter{{Name: "customer"}},
		Body: []ast.Statement{
			&ast.IfStatement{Branches: []*ast.IfBranch{{Body: []ast.Statement{
				&ast.LocalDeclarationStatement{Declaration: &ast.VariableDeclaration{
					Variables: []*ast.VariableDeclarator{{Name: "cached"}},
				}},
			}}}},
		},
	}
	_, err := model.AddModule(&ast.Module{
		Name: "Orders", Kind: ast.StandardModule,
		Declarations: []ast.Declaration{procedure},
	}, "Orders.bas")
	if err != nil {
		t.Fatal(err)
	}
	scopes, err := BuildProjectScopes(model)
	if err != nil {
		t.Fatal(err)
	}
	scope, ok := scopes.ProcedureScope(procedure)
	if !ok {
		t.Fatal("procedure scope missing")
	}
	for _, name := range []string{"customer", "cached"} {
		symbol, found := scope.LookupLocal(name)
		if !found {
			t.Fatalf("symbol %q missing", name)
		}
		if symbol.ProjectIdentity != scopes.ProjectIdentity {
			t.Errorf("%s project identity = %q, want %q", name, symbol.ProjectIdentity, scopes.ProjectIdentity)
		}
		if symbol.ModuleName != "Orders" {
			t.Errorf("%s module name = %q, want Orders", name, symbol.ModuleName)
		}
		if symbol.DeclarationScope != scope {
			t.Errorf("%s declaration scope = %p, want procedure scope %p", name, symbol.DeclarationScope, scope)
		}
	}
}

func TestBuildProjectScopesBindsDeclaredClassTypes(t *testing.T) {
	model, _ := project.New("TypeBinding")
	_, err := model.AddModule(&ast.Module{Name: "Customer", Kind: ast.ClassModule}, "Customer.cls")
	if err != nil {
		t.Fatal(err)
	}
	customerType := func() *ast.TypeReference { return &ast.TypeReference{Name: "Customer", IsObject: true} }
	procedure := &ast.ProcedureDeclaration{
		Name: "Load",
		Kind: ast.FunctionProcedure,
		ReturnType: customerType(),
		Parameters: []*ast.Parameter{{Name: "input", Type: customerType()}},
		Body: []ast.Statement{
			&ast.LocalDeclarationStatement{Declaration: &ast.VariableDeclaration{
				Variables: []*ast.VariableDeclarator{{Name: "cached", Type: customerType()}},
			}},
		},
	}
	_, err = model.AddModule(&ast.Module{
		Name: "Orders", Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{{Name: "current", Type: customerType()}}},
			procedure,
		},
	}, "Orders.bas")
	if err != nil {
		t.Fatal(err)
	}
	scopes, err := BuildProjectScopes(model)
	if err != nil {
		t.Fatal(err)
	}
	classSymbol, ok := scopes.Project.Lookup("Customer")
	if !ok || classSymbol.Kind != ClassSymbol {
		t.Fatal("Customer class symbol missing")
	}
	moduleScope, _ := scopes.ModuleScope("Orders")
	current, _ := moduleScope.LookupLocal("current")
	procedureSymbol, _ := moduleScope.LookupLocal("Load")
	procedureScope, _ := scopes.ProcedureScope(procedure)
	input, _ := procedureScope.LookupLocal("input")
	cached, _ := procedureScope.LookupLocal("cached")
	for name, symbol := range map[string]*Symbol{
		"module variable": current,
		"parameter": input,
		"local variable": cached,
	} {
		if symbol == nil || symbol.DeclaredType == nil {
			t.Errorf("%s has no resolved declared type", name)
			continue
		}
		if symbol.DeclaredType.Kind != ClassInstanceType {
			t.Errorf("%s type kind = %v, want ClassInstanceType", name, symbol.DeclaredType.Kind)
		}
		if symbol.DeclaredType.Symbol != classSymbol {
			t.Errorf("%s resolved to wrong class symbol: %#v", name, symbol.DeclaredType.Symbol)
		}
		if symbol.DeclaredType.ProjectIdentity != scopes.ProjectIdentity {
			t.Errorf("%s project identity = %q, want %q", name, symbol.DeclaredType.ProjectIdentity, scopes.ProjectIdentity)
		}
	}
	if procedureSymbol == nil || procedureSymbol.ReturnType == nil {
		t.Fatal("function return type was not bound")
	}
	if procedureSymbol.ReturnType.Symbol != classSymbol || procedureSymbol.ReturnType.ProjectIdentity != scopes.ProjectIdentity {
		t.Fatalf("function return type binding = %#v", procedureSymbol.ReturnType)
	}
}

func TestBuildProjectScopesRebuildsIndependentTypeRegistrySnapshot(t *testing.T) {
	model, err := project.New("RegistryRefresh")
	if err != nil {
		t.Fatal(err)
	}
	declaration := &ast.UserTypeDeclaration{
		Access: ast.PublicAccess,
		Name: "Record",
		Fields: []*ast.VariableDeclarator{{Name: "Original", Type: &ast.TypeReference{Name: "String"}}},
	}
	if _, err := model.AddModule(&ast.Module{
		Name: "Types", Kind: ast.StandardModule,
		Declarations: []ast.Declaration{declaration},
	}, "Types.bas"); err != nil {
		t.Fatal(err)
	}

	first, err := BuildProjectScopes(model)
	if err != nil {
		t.Fatal(err)
	}
	initialDescriptors := first.LookupTypesByName("Record")
	if len(initialDescriptors) != 1 {
		t.Fatalf("initial descriptors = %#v, want exactly one", initialDescriptors)
	}
	firstDescriptor := initialDescriptors[0]
	if len(firstDescriptor.Fields) != 1 || firstDescriptor.Fields[0].Name != "Original" {
		t.Fatalf("initial type descriptor = %#v", firstDescriptor)
	}

	// Model edits are observed only by a newly built semantic snapshot.
	declaration.Fields[0].Name = "Updated"
	second, err := BuildProjectScopes(model)
	if err != nil {
		t.Fatal(err)
	}
	if first.TypeRegistry == second.TypeRegistry {
		t.Fatal("rebuilding project scopes reused the previous type registry")
	}
	oldSnapshot, ok := first.LookupType(firstDescriptor.Identity)
	if !ok || oldSnapshot.Fields[0].Name != "Original" {
		t.Fatalf("previous semantic snapshot changed after rebuild: %#v", oldSnapshot.Fields)
	}
	newDescriptors := second.LookupTypesByName("Record")
	if len(newDescriptors) != 1 || newDescriptors[0].Fields[0].Name != "Updated" {
		t.Fatalf("rebuilt type descriptor = %#v", newDescriptors)
	}
}


func TestBuildProjectScopesRetainsPropertyNameConflictForDiagnostics(t *testing.T) {
	model, err := project.New("PropertyNameConflict")
	if err != nil { t.Fatal(err) }
	_, err = model.AddModule(&ast.Module{
		Name: "Module1", Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{{Name: "Item"}}},
			&ast.ProcedureDeclaration{Name: "item", Kind: ast.PropertyGetProcedure},
		},
	}, "Module1.bas")
	if err != nil { t.Fatal(err) }
	scopes, err := BuildProjectScopes(model)
	if err != nil { t.Fatalf("scope construction should retain conflict for semantic diagnosis: %v", err) }
	moduleScope, ok := scopes.ModuleScope("Module1")
	if !ok || len(moduleScope.LookupAll("item")) != 2 {
		t.Fatalf("property conflict symbols = %#v, want both declarations retained", moduleScope.LookupAll("item"))
	}
}
