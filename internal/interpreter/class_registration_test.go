package interpreter

import (
"errors"
"github.com/jilieryuyi/go-vba/internal/ast"
"github.com/jilieryuyi/go-vba/internal/semantic"
"strings"
"testing"
)

func TestRegisterClassModulesResolvesImplementsDependencies(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	longType := &ast.TypeReference{Name: "Long"}
	implementation := &ast.Module{
		Name: "ConcreteReader", Kind: ast.ClassModule, Implements: []string{"IReader"},
		Declarations: []ast.Declaration{&ast.ProcedureDeclaration{
			Access: ast.PrivateAccess, Kind: ast.FunctionProcedure, Name: "_IReader_Read",
			ReturnType: longType,
			Parameters: []*ast.Parameter{{Name: "position", Type: longType, Passing: ast.ByVal}},
			Body:       parseStatementsForContext("_IReader_Read = position + 1"),
		}},
	}
	contract := &ast.Module{
		Name: "IReader", Kind: ast.ClassModule,
		Declarations: []ast.Declaration{&ast.ProcedureDeclaration{
			Access: ast.PublicAccess, Kind: ast.FunctionProcedure, Name: "Read",
			ReturnType: longType,
			Parameters: []*ast.Parameter{{Name: "offset", Type: longType, Passing: ast.ByVal}},
		}},
	}

	// Deliberately put the implementation before its interface contract.
	if err := ctx.RegisterClassModules([]*ast.Module{implementation, contract}); err != nil {
		t.Fatalf("RegisterClassModules: %v", err)
	}
	if err := ctx.Execute(parseStatementsForContext(`Dim reader As IReader
Set reader = New ConcreteReader`)); err != nil {
		t.Fatalf("assign implementation through interface: %v", err)
	}
	value, err := ctx.Evaluate(parseExpressionForContext("reader.Read(4)"))
	if err != nil {
		t.Fatalf("interface dispatch: %v", err)
	}
	if got, _ := value.Int64(); got != 5 {
		t.Fatalf("reader.Read(4) = %d, want 5", got)
	}
}

func TestRegisterClassModulesRejectsCyclesWithoutPartialRegistration(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	left := &ast.Module{Name: "Left", Kind: ast.ClassModule, Implements: []string{"Right"}}
	right := &ast.Module{Name: "Right", Kind: ast.ClassModule, Implements: []string{"Left"}}

	err := ctx.RegisterClassModules([]*ast.Module{left, right})
	if err == nil || !strings.Contains(err.Error(), "cyclic Implements dependency") {
		t.Fatalf("expected cyclic Implements error, got %v", err)
	}
	if len(ctx.classes) != 0 {
		t.Fatalf("failed batch left %d classes registered", len(ctx.classes))
	}
}

func TestRegisterClassModulesRejectsMissingDependencyBeforeMutation(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	implementation := &ast.Module{Name: "Concrete", Kind: ast.ClassModule, Implements: []string{"IMissing"}}

	err := ctx.RegisterClassModules([]*ast.Module{implementation})
	if err == nil {
		t.Fatal("expected missing Implements dependency error")
	}
	if len(ctx.classes) != 0 {
		t.Fatalf("failed batch left %d classes registered", len(ctx.classes))
	}
}

func TestRegisterClassModuleRequiresPrivateImplementsMembers(t *testing.T) {
	accessCases := []struct {
		name   string
		access ast.AccessModifier
	}{
		{name: "public", access: ast.PublicAccess},
		{name: "default", access: ast.DefaultAccess},
		{name: "friend", access: ast.FriendAccess},
		{name: "global", access: ast.GlobalAccess},
	}
	for _, test := range accessCases {
		t.Run(test.name, func(t *testing.T) {
			ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
			longType := &ast.TypeReference{Name: "Long"}
			contract := &ast.Module{
				Name: "IReader",
				Kind: ast.ClassModule,
				Declarations: []ast.Declaration{&ast.ProcedureDeclaration{
					Access: ast.PublicAccess, Kind: ast.FunctionProcedure, Name: "Read",
					ReturnType: longType,
					Parameters: []*ast.Parameter{{Name: "offset", Type: longType, Passing: ast.ByVal}},
				}},
			}
			if err := ctx.RegisterClassModule(contract); err != nil {
				t.Fatal(err)
			}
			implementation := &ast.Module{
				Name: "ConcreteReader", Kind: ast.ClassModule, Implements: []string{"IReader"},
				Declarations: []ast.Declaration{&ast.ProcedureDeclaration{
					Access: test.access, Kind: ast.FunctionProcedure, Name: "_IReader_Read",
					ReturnType: longType,
					Parameters: []*ast.Parameter{{Name: "position", Type: longType, Passing: ast.ByVal}},
				}},
			}
			if err := ctx.RegisterClassModule(implementation); err == nil {
				t.Fatalf("RegisterClassModule accepted %s Implements member; want Private-only validation", test.name)
			}
			if _, exists := ctx.classes["concretereader"]; exists {
				t.Fatal("failed class registration mutated the class registry")
			}
		})
	}
}

func TestRegisterClassModuleAcceptsPrivateImplementsMembers(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	longType := &ast.TypeReference{Name: "Long"}
	contract := &ast.Module{
		Name: "IReader", Kind: ast.ClassModule,
		Declarations: []ast.Declaration{&ast.ProcedureDeclaration{
			Access: ast.PublicAccess, Kind: ast.FunctionProcedure, Name: "Read",
			ReturnType: longType,
			Parameters: []*ast.Parameter{{Name: "offset", Type: longType, Passing: ast.ByVal}},
		}},
	}
	if err := ctx.RegisterClassModule(contract); err != nil {
		t.Fatal(err)
	}
	implementation := &ast.Module{
		Name: "ConcreteReader", Kind: ast.ClassModule, Implements: []string{"IReader"},
		Declarations: []ast.Declaration{&ast.ProcedureDeclaration{
			Access: ast.PrivateAccess, Kind: ast.FunctionProcedure, Name: "_IReader_Read",
			ReturnType: longType,
			Parameters: []*ast.Parameter{{Name: "position", Type: longType, Passing: ast.ByVal}},
		}},
	}
	if err := ctx.RegisterClassModule(implementation); err != nil {
		t.Fatalf("RegisterClassModule rejected Private Implements member: %v", err)
	}
}

func TestRegisterClassModuleRejectsIncoherentInterfacePropertyAccessors(t *testing.T) {
	longType := &ast.TypeReference{Name: "Long"}
	stringType := &ast.TypeReference{Name: "String"}
	tests := []struct {
		name string
		getter *ast.ProcedureDeclaration
		setter *ast.ProcedureDeclaration
	}{
		{
			name: "getter return and setter value types differ",
			getter: &ast.ProcedureDeclaration{Access: ast.PublicAccess, Kind: ast.PropertyGetProcedure, Name: "Item", ReturnType: longType},
			setter: &ast.ProcedureDeclaration{Access: ast.PublicAccess, Kind: ast.PropertyLetProcedure, Name: "Item", Parameters: []*ast.Parameter{{Name: "value", Type: stringType, Passing: ast.ByVal}}},
		},
		{
			name: "getter and setter index types differ",
			getter: &ast.ProcedureDeclaration{Access: ast.PublicAccess, Kind: ast.PropertyGetProcedure, Name: "Item", ReturnType: longType, Parameters: []*ast.Parameter{{Name: "index", Type: longType, Passing: ast.ByVal}}},
			setter: &ast.ProcedureDeclaration{Access: ast.PublicAccess, Kind: ast.PropertyLetProcedure, Name: "Item", Parameters: []*ast.Parameter{{Name: "index", Type: stringType, Passing: ast.ByVal}, {Name: "value", Type: longType, Passing: ast.ByVal}}},
		},
		{
			name: "setter has no value parameter",
			getter: &ast.ProcedureDeclaration{Access: ast.PublicAccess, Kind: ast.PropertyGetProcedure, Name: "Item", ReturnType: longType},
			setter: &ast.ProcedureDeclaration{Access: ast.PublicAccess, Kind: ast.PropertyLetProcedure, Name: "Item"},
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
			contract := &ast.Module{
				Name: "IStore", Kind: ast.ClassModule,
				Declarations: []ast.Declaration{test.getter, test.setter},
			}
			if err := ctx.RegisterClassModule(contract); err == nil {
				t.Fatal("accepted incoherent Property Get/Let declaration")
			}
			if _, exists := ctx.classes["istore"]; exists {
				t.Fatal("failed contract registration mutated class registry")
			}
		})
	}
}

func TestRegisterClassModuleAcceptsMatchingIndexedInterfaceProperty(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	longType := &ast.TypeReference{Name: "Long"}
	contract := &ast.Module{
		Name: "IStore", Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{Access: ast.PublicAccess, Kind: ast.PropertyGetProcedure, Name: "Item", ReturnType: longType, Parameters: []*ast.Parameter{{Name: "index", Type: longType, Passing: ast.ByVal}}},
			&ast.ProcedureDeclaration{Access: ast.PublicAccess, Kind: ast.PropertyLetProcedure, Name: "Item", Parameters: []*ast.Parameter{{Name: "index", Type: longType, Passing: ast.ByVal}, {Name: "value", Type: longType, Passing: ast.ByVal}}},
		},
	}
	if err := ctx.RegisterClassModule(contract); err != nil {
		t.Fatal(err)
	}
	implementation := &ast.Module{
		Name: "Store", Kind: ast.ClassModule, Implements: []string{"IStore"},
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{Access: ast.PrivateAccess, Kind: ast.PropertyGetProcedure, Name: "_IStore_Item", ReturnType: longType, Parameters: []*ast.Parameter{{Name: "key", Type: longType, Passing: ast.ByVal}}},
			&ast.ProcedureDeclaration{Access: ast.PrivateAccess, Kind: ast.PropertyLetProcedure, Name: "_IStore_Item", Parameters: []*ast.Parameter{{Name: "key", Type: longType, Passing: ast.ByVal}, {Name: "newValue", Type: longType, Passing: ast.ByVal}}},
		},
	}
	if err := ctx.RegisterClassModule(implementation); err != nil {
		t.Fatalf("RegisterClassModule rejected coherent indexed property: %v", err)
	}
}


func TestRegisterClassModuleValidatesReservedLifecycleProcedures(t *testing.T) {
	longType := &ast.TypeReference{Name: "Long"}
	tests := []struct {
		name      string
		procedure *ast.ProcedureDeclaration
	}{
		{
			name: "initialize function",
			procedure: &ast.ProcedureDeclaration{
				Kind: ast.FunctionProcedure, Name: "Class_Initialize", ReturnType: longType,
			},
		},
		{
			name: "terminate property getter",
			procedure: &ast.ProcedureDeclaration{
				Kind: ast.PropertyGetProcedure, Name: "Class_Terminate", ReturnType: longType,
			},
		},
		{
			name: "initialize with parameters",
			procedure: &ast.ProcedureDeclaration{
				Kind: ast.SubProcedure, Name: "Class_Initialize",
				Parameters: []*ast.Parameter{{Name: "value", Type: longType, Passing: ast.ByVal}},
			},
		},
		{
			name: "terminate with parameters",
			procedure: &ast.ProcedureDeclaration{
				Kind: ast.SubProcedure, Name: "Class_Terminate",
				Parameters: []*ast.Parameter{{Name: "value", Type: longType, Passing: ast.ByVal}},
			},
		},
		{
			name: "initialize with return type",
			procedure: &ast.ProcedureDeclaration{
				Kind: ast.SubProcedure, Name: "Class_Initialize", ReturnType: longType,
			},
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
			module := &ast.Module{
				Name: "InvalidLifecycle", Kind: ast.ClassModule,
				Declarations: []ast.Declaration{test.procedure},
			}
			if err := ctx.RegisterClassModule(module); err == nil {
				t.Fatal("RegisterClassModule accepted an invalid reserved lifecycle declaration")
			}
			if _, exists := ctx.classes["invalidlifecycle"]; exists {
				t.Fatal("failed lifecycle validation mutated the class registry")
			}
		})
	}
}

func TestRegisterClassModuleAcceptsParameterlessLifecycleSubs(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "ValidLifecycle", Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{Kind: ast.SubProcedure, Name: "Class_Initialize"},
			&ast.ProcedureDeclaration{Kind: ast.SubProcedure, Name: "Class_Terminate"},
		},
	}
	if err := ctx.RegisterClassModule(module); err != nil {
		t.Fatalf("RegisterClassModule rejected valid lifecycle Subs: %v", err)
	}
}


func TestRegisterClassModuleRejectsUnsupportedPropertySetterParameters(t *testing.T) {
	longType := &ast.TypeReference{Name: "Long"}
	tests := []struct {
		name       string
		parameters []*ast.Parameter
	}{
		{
			name: "ParamArray index",
			parameters: []*ast.Parameter{
				{Name: "indices", Type: longType, Passing: ast.ByVal, ParamArray: true, IsArray: true},
				{Name: "value", Type: longType, Passing: ast.ByVal},
			},
		},
		{
			name: "ParamArray value",
			parameters: []*ast.Parameter{
				{Name: "value", Type: longType, Passing: ast.ByVal, ParamArray: true, IsArray: true},
			},
		},
		{
			name: "Optional value",
			parameters: []*ast.Parameter{
				{Name: "value", Type: longType, Passing: ast.ByVal, Optional: true, Default: parseExpressionForContext("0")},
			},
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
			module := &ast.Module{
				Name: "InvalidPropertySetter",
				Kind: ast.ClassModule,
				Declarations: []ast.Declaration{
					&ast.ProcedureDeclaration{
						Access: ast.PublicAccess,
						Kind: ast.PropertyLetProcedure,
						Name: "Item",
						Parameters: test.parameters,
					},
				},
			}
			if err := ctx.RegisterClassModule(module); err == nil {
				t.Fatal("RegisterClassModule accepted an unsupported Property Let signature")
			}
			if _, exists := ctx.classes["invalidpropertysetter"]; exists {
				t.Fatal("failed property validation mutated class registry")
			}
		})
	}
}


func TestRegisterClassModuleValidatesPrivatePropertySetters(t *testing.T) {
	longType := &ast.TypeReference{Name: "Long"}
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "PrivateInvalidSetter",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Access: ast.PrivateAccess,
				Kind: ast.PropertySetProcedure,
				Name: "Item",
				Parameters: []*ast.Parameter{
					{Name: "value", Type: longType, Passing: ast.ByVal, Optional: true, Default: parseExpressionForContext("0")},
				},
			},
		},
	}
	if err := ctx.RegisterClassModule(module); err == nil {
		t.Fatal("RegisterClassModule accepted an invalid Private Property Set signature")
	}
	if _, exists := ctx.classes["privateinvalidsetter"]; exists {
		t.Fatal("failed private property validation mutated class registry")
	}
}

func TestRegisterClassModuleRejectsMismatchedLetSetIndexSignatures(t *testing.T) {
	longType := &ast.TypeReference{Name: "Long"}
	stringType := &ast.TypeReference{Name: "String"}
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "MismatchedLetSet",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Access: ast.PublicAccess,
				Kind: ast.PropertyLetProcedure,
				Name: "Item",
				Parameters: []*ast.Parameter{
					{Name: "index", Type: longType, Passing: ast.ByVal},
					{Name: "value", Type: longType, Passing: ast.ByVal},
				},
			},
			&ast.ProcedureDeclaration{
				Access: ast.PublicAccess,
				Kind: ast.PropertySetProcedure,
				Name: "Item",
				Parameters: []*ast.Parameter{
					{Name: "index", Type: stringType, Passing: ast.ByVal},
					{Name: "value", Type: longType, Passing: ast.ByVal},
				},
			},
		},
	}
	if err := ctx.RegisterClassModule(module); err == nil {
		t.Fatal("RegisterClassModule accepted mismatched Property Let/Set index signatures")
	}
	if _, exists := ctx.classes["mismatchedletset"]; exists {
		t.Fatal("failed Let/Set validation mutated class registry")
	}
}


func TestRegisterClassModuleAcceptsVariantGetWithLetAndObjectSet(t *testing.T) {
	variantType := &ast.TypeReference{Name: "Variant", IsVariant: true}
	objectType := &ast.TypeReference{Name: "Object", IsObject: true}
	module := &ast.Module{
		Name: "VariantProperty",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Access: ast.PublicAccess, Kind: ast.PropertyGetProcedure, Name: "Value",
				ReturnType: variantType,
			},
			&ast.ProcedureDeclaration{
				Access: ast.PublicAccess, Kind: ast.PropertyLetProcedure, Name: "Value",
				Parameters: []*ast.Parameter{{Name: "newValue", Type: variantType, Passing: ast.ByVal}},
			},
			&ast.ProcedureDeclaration{
				Access: ast.PublicAccess, Kind: ast.PropertySetProcedure, Name: "Value",
				Parameters: []*ast.Parameter{{Name: "newObject", Type: objectType, Passing: ast.ByVal}},
			},
		},
	}
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.RegisterClassModule(module); err != nil {
		t.Fatalf("RegisterClassModule rejected valid Variant Get/Let/Set group: %v", err)
	}
}

func TestRegisterClassModuleRejectsScalarPropertySetValueType(t *testing.T) {
	longType := &ast.TypeReference{Name: "Long"}
	module := &ast.Module{
		Name: "InvalidScalarSet",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Access: ast.PublicAccess, Kind: ast.PropertyGetProcedure, Name: "Value",
				ReturnType: &ast.TypeReference{Name: "Variant", IsVariant: true},
			},
			&ast.ProcedureDeclaration{
				Access: ast.PublicAccess, Kind: ast.PropertySetProcedure, Name: "Value",
				Parameters: []*ast.Parameter{{Name: "newValue", Type: longType, Passing: ast.ByVal}},
			},
		},
	}
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.RegisterClassModule(module); err == nil {
		t.Fatal("RegisterClassModule accepted a scalar Property Set value parameter")
	}
}

// VBA binds the arguments of a public indexed property by position, so the
// declared index names of the Get and Let accessors are allowed to differ; the
// difference is reported by the indexed-assignment preflight instead.
func TestRegisterClassModuleAcceptsMismatchedPropertyIndexParameterNames(t *testing.T) {
	longType := &ast.TypeReference{Name: "Long"}
	module := &ast.Module{
		Name: "MismatchedIndexName",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Access: ast.PublicAccess, Kind: ast.PropertyGetProcedure, Name: "Item",
				ReturnType: longType,
				Parameters: []*ast.Parameter{{Name: "index", Type: longType, Passing: ast.ByVal}},
			},
			&ast.ProcedureDeclaration{
				Access: ast.PublicAccess, Kind: ast.PropertyLetProcedure, Name: "Item",
				Parameters: []*ast.Parameter{
					{Name: "position", Type: longType, Passing: ast.ByVal},
					{Name: "newValue", Type: longType, Passing: ast.ByVal},
				},
			},
		},
	}
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.RegisterClassModule(module); err != nil {
		t.Fatalf("RegisterClassModule rejected a valid positional indexed property: %v", err)
	}
}

func TestRegisterClassModuleRejectsMismatchedPropertyIndexParameterTypes(t *testing.T) {
	longType := &ast.TypeReference{Name: "Long"}
	stringType := &ast.TypeReference{Name: "String"}
	module := &ast.Module{
		Name: "MismatchedIndexType",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Access: ast.PublicAccess, Kind: ast.PropertyGetProcedure, Name: "Item",
				ReturnType: longType,
				Parameters: []*ast.Parameter{{Name: "index", Type: longType, Passing: ast.ByVal}},
			},
			&ast.ProcedureDeclaration{
				Access: ast.PublicAccess, Kind: ast.PropertyLetProcedure, Name: "Item",
				Parameters: []*ast.Parameter{
					{Name: "index", Type: stringType, Passing: ast.ByVal},
					{Name: "newValue", Type: longType, Passing: ast.ByVal},
				},
			},
		},
	}
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.RegisterClassModule(module); err == nil {
		t.Fatal("RegisterClassModule accepted different Property Get/Let index parameter types")
	}
}


func TestRegisterClassModuleRejectsUDTAndEnumPropertySetValues(t *testing.T) {
	longType := &ast.TypeReference{Name: "Long"}
	tests := []struct {
		name string
		typeName string
		declaration ast.Declaration
	}{
		{
			name: "UDT",
			typeName: "Point",
			declaration: &ast.UserTypeDeclaration{
				Name: "Point",
				Fields: []*ast.VariableDeclarator{{Name: "X", Type: longType}, {Name: "Y", Type: longType}},
			},
		},
		{
			name: "Enum",
			typeName: "Color",
			declaration: &ast.EnumDeclaration{
				Name: "Color",
				Members: []*ast.EnumMember{{Name: "Red"}},
			},
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			module := &ast.Module{
				Name: "InvalidSet" + test.name,
				Kind: ast.ClassModule,
				Declarations: []ast.Declaration{
					test.declaration,
					&ast.ProcedureDeclaration{
						Access: ast.PublicAccess,
						Kind: ast.PropertySetProcedure,
						Name: "Value",
						Parameters: []*ast.Parameter{{Name: "newValue", Type: &ast.TypeReference{Name: test.typeName}, Passing: ast.ByVal}},
					},
				},
			}
			ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
			if err := ctx.RegisterClassModule(module); err == nil {
				t.Fatalf("RegisterClassModule accepted %s as a Property Set value type", test.typeName)
			}
			if _, exists := ctx.classes[normalizeIdentifier(module.Name)]; exists {
				t.Fatal("failed Property Set type validation mutated class registry")
			}
		})
	}
}


func TestRegisterClassModuleRejectsProjectUDTAndEnumPropertySetValues(t *testing.T) {
	longType := &ast.TypeReference{Name: "Long"}
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	types := &ast.Module{
		Name: "SharedTypes",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			&ast.UserTypeDeclaration{
				Access: ast.PublicAccess, Name: "PublicPoint",
				Fields: []*ast.VariableDeclarator{{Name: "X", Type: longType}},
			},
			&ast.EnumDeclaration{
				Access: ast.PublicAccess, Name: "PublicColor",
				Members: []*ast.EnumMember{{Name: "Red"}},
			},
		},
	}
	if err := ctx.RegisterModule(types); err != nil {
		t.Fatalf("register shared type module: %v", err)
	}
	for _, typeName := range []string{"PublicPoint", "PublicColor"} {
		t.Run(typeName, func(t *testing.T) {
			module := &ast.Module{
				Name: "Set" + typeName,
				Kind: ast.ClassModule,
				Declarations: []ast.Declaration{
					&ast.ProcedureDeclaration{
						Access: ast.PublicAccess,
						Kind: ast.PropertySetProcedure,
						Name: "Value",
						Parameters: []*ast.Parameter{{Name: "newValue", Type: &ast.TypeReference{Name: typeName}, Passing: ast.ByVal}},
					},
				},
			}
			if err := ctx.RegisterClassModule(module); err == nil {
				t.Fatalf("RegisterClassModule accepted project-level %s as Property Set value type", typeName)
			}
			if _, exists := ctx.classes[normalizeIdentifier(module.Name)]; exists {
				t.Fatal("failed Property Set type validation mutated class registry")
			}
		})
	}
}

func TestRegisterClassModuleRequiresResolvedClassPropertySetType(t *testing.T) {
	module := &ast.Module{
		Name: "UnknownSetType",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Access: ast.PublicAccess,
				Kind: ast.PropertySetProcedure,
				Name: "Value",
				Parameters: []*ast.Parameter{{Name: "newValue", Type: &ast.TypeReference{Name: "MisspelledClass"}, Passing: ast.ByVal}},
			},
		},
	}
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.RegisterClassModule(module); err == nil {
		t.Fatal("RegisterClassModule accepted an unresolved class name as a Property Set value type")
	}
}

func TestRegisterClassModuleAcceptsRegisteredClassPropertySetType(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	objectClass := &ast.Module{Name: "Widget", Kind: ast.ClassModule}
	if err := ctx.RegisterClassModule(objectClass); err != nil {
		t.Fatalf("register Widget class: %v", err)
	}
	consumer := &ast.Module{
		Name: "WidgetHolder",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Access: ast.PublicAccess,
				Kind: ast.PropertySetProcedure,
				Name: "Value",
				Parameters: []*ast.Parameter{{Name: "newValue", Type: &ast.TypeReference{Name: "Widget"}, Passing: ast.ByVal}},
			},
		},
	}
	if err := ctx.RegisterClassModule(consumer); err != nil {
		t.Fatalf("RegisterClassModule rejected registered class type: %v", err)
	}
}


func TestRegisterClassModuleRejectsReferencedProjectPublicEnumPropertySetValue(t *testing.T) {
	referenced := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	enumModule := &ast.Module{
		Name: "PublicEnums",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			&ast.EnumDeclaration{
				Access: ast.PublicAccess,
				Name: "RemoteColor",
				Members: []*ast.EnumMember{{Name: "Red"}},
			},
		},
	}
	if err := referenced.RegisterModule(enumModule); err != nil {
		t.Fatalf("register referenced enum module: %v", err)
	}
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.RegisterProjectReference("remote", referenced); err != nil {
		t.Fatalf("register project reference: %v", err)
	}
	module := &ast.Module{
		Name: "RemoteEnumSet",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Access: ast.PublicAccess,
				Kind: ast.PropertySetProcedure,
				Name: "Value",
				Parameters: []*ast.Parameter{{Name: "newValue", Type: &ast.TypeReference{Name: "RemoteColor"}, Passing: ast.ByVal}},
			},
		},
	}
	if err := ctx.RegisterClassModule(module); err == nil {
		t.Fatal("RegisterClassModule accepted a referenced project's Public Enum as a Property Set value type")
	}
	if _, exists := ctx.classes[normalizeIdentifier(module.Name)]; exists {
		t.Fatal("failed Property Set validation mutated class registry")
	}
}

func TestRegisterClassModuleDoesNotTreatForeignPrivateEnumAsVisibleType(t *testing.T) {
	foreign := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	privateEnumModule := &ast.Module{
		Name: "PrivateEnums",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			&ast.EnumDeclaration{
				Access: ast.PrivateAccess,
				Name: "LocalOnlyColor",
				Members: []*ast.EnumMember{{Name: "Red"}},
			},
		},
	}
	if err := foreign.RegisterModule(privateEnumModule); err != nil {
		t.Fatalf("register private enum module: %v", err)
	}
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.RegisterProjectReference("foreign", foreign); err != nil {
		t.Fatalf("register project reference: %v", err)
	}
	// A same-named class in the consuming project remains a valid object type;
	// the inaccessible Private Enum must not shadow it across the project edge.
	if err := ctx.RegisterClassModule(&ast.Module{Name: "LocalOnlyColor", Kind: ast.ClassModule}); err != nil {
		t.Fatalf("register local class: %v", err)
	}
	consumer := &ast.Module{
		Name: "PrivateEnumCollision",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Access: ast.PublicAccess,
				Kind: ast.PropertySetProcedure,
				Name: "Value",
				Parameters: []*ast.Parameter{{Name: "newValue", Type: &ast.TypeReference{Name: "LocalOnlyColor"}, Passing: ast.ByVal}},
			},
		},
	}
	if err := ctx.RegisterClassModule(consumer); err != nil {
		t.Fatalf("inaccessible foreign Private Enum shadowed a local class type: %v", err)
	}
}


func TestResolveVBATypeKindClassifiesDeclaredAndUnresolvedTypes(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.RegisterClassModule(&ast.Module{Name: "Widget", Kind: ast.ClassModule}); err != nil {
		t.Fatal(err)
	}
	ctx.userTypes["sharedrecord"] = &ast.UserTypeDeclaration{Name: "SharedRecord"}
	module := &ast.Module{
		Name: "TypeOwner",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			&ast.UserTypeDeclaration{Access: ast.PrivateAccess, Name: "LocalRecord"},
			&ast.EnumDeclaration{Access: ast.PrivateAccess, Name: "LocalColor"},
		},
	}
	tests := []struct {
		name string
		want resolvedVBATypeKind
	}{
		{name: "Long", want: vbaTypeIntrinsic},
		{name: "Variant", want: vbaTypeIntrinsic},
		{name: "Object", want: vbaTypeObject},
		{name: "Widget", want: vbaTypeClass},
		{name: "TypeOwner", want: vbaTypeClass},
		{name: "SharedRecord", want: vbaTypeUDT},
		{name: "LocalRecord", want: vbaTypeUDT},
		{name: "LocalColor", want: vbaTypeEnum},
		{name: "MisspelledWidget", want: vbaTypeUnknown},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			got := resolveVBATypeKind(&ast.TypeReference{Name: test.name}, ctx, module)
			if got != test.want {
				t.Fatalf("resolveVBATypeKind(%q) = %v, want %v", test.name, got, test.want)
			}
		})
	}
}

func TestResolveVBATypeKindUsesCaseInsensitiveClassAndUDTNames(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.RegisterClassModule(&ast.Module{Name: "DataNode", Kind: ast.ClassModule}); err != nil {
		t.Fatal(err)
	}
	ctx.userTypes["customrecord"] = &ast.UserTypeDeclaration{Name: "CustomRecord"}
	for _, test := range []struct {
		name string
		want resolvedVBATypeKind
	}{
		{name: "dAtAnOdE", want: vbaTypeClass},
		{name: "CUSTOMRECORD", want: vbaTypeUDT},
	} {
		if got := resolveVBATypeKind(&ast.TypeReference{Name: test.name}, ctx, nil); got != test.want {
			t.Errorf("resolveVBATypeKind(%q) = %v, want %v", test.name, got, test.want)
		}
	}
}


func TestResolveVBATypeKindPrefersCurrentModuleTypeOverProjectUDT(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	ctx.userTypes["localshape"] = &ast.UserTypeDeclaration{Name: "LocalShape", Access: ast.PublicAccess}

	tests := []struct {
		name string
		decl ast.Declaration
		want resolvedVBATypeKind
	}{
		{
			name: "private UDT shadows project UDT",
			decl: &ast.UserTypeDeclaration{Access: ast.PrivateAccess, Name: "LocalShape"},
			want: vbaTypeUDT,
		},
		{
			name: "private Enum shadows project UDT",
			decl: &ast.EnumDeclaration{Access: ast.PrivateAccess, Name: "LocalShape"},
			want: vbaTypeEnum,
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			module := &ast.Module{Name: "Consumer", Kind: ast.StandardModule, Declarations: []ast.Declaration{test.decl}}
			got := resolveVBATypeKind(&ast.TypeReference{Name: "LOCALSHAPE"}, ctx, module)
			if got != test.want {
				t.Fatalf("resolveVBATypeKind(LOCALSHAPE) = %v, want %v", got, test.want)
			}
		})
	}
}


func TestRegisterClassModulesOrdersDependenciesAcrossProjectIdentities(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	longType := &ast.TypeReference{Name: "Long"}
	implementation := &ast.Module{
		Name: "RemoteClient", Kind: ast.ClassModule, Implements: []string{"IRemote"},
		Declarations: []ast.Declaration{&ast.ProcedureDeclaration{
			Access: ast.PrivateAccess, Kind: ast.FunctionProcedure, Name: "_IRemote_Ping",
			ReturnType: longType,
			Body:       parseStatementsForContext("_IRemote_Ping = 1"),
		}},
	}
	contract := &ast.Module{
		Name: "IRemote", Kind: ast.ClassModule,
		Declarations: []ast.Declaration{&ast.ProcedureDeclaration{
			Access: ast.PublicAccess, Kind: ast.FunctionProcedure, Name: "Ping",
			ReturnType: longType,
		}},
	}
	identities := map[*ast.Module]string{
		implementation: "project.remote-client",
		contract:       "project.remote-contract",
	}
	if err := ctx.registerClassModulesWithIdentities([]*ast.Module{implementation, contract}, identities); err != nil {
		t.Fatalf("register cross-project class graph: %v", err)
	}
	if got, want := ctx.classes["iremote"].projectIdentity, identities[contract]; got != want {
		t.Fatalf("contract Project Identity = %q, want %q", got, want)
	}
	if got, want := ctx.classes["remoteclient"].projectIdentity, identities[implementation]; got != want {
		t.Fatalf("implementation Project Identity = %q, want %q", got, want)
	}
	if len(ctx.classes["remoteclient"].implements) != 1 || !strings.EqualFold(ctx.classes["remoteclient"].implements[0], "IRemote") {
		t.Fatalf("RemoteClient Implements = %#v, want IRemote", ctx.classes["remoteclient"].implements)
	}
}


func TestClassRegistrySupportsExactProjectIdentityLookup(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	first := &ast.Module{Name: "Customer", Kind: ast.ClassModule}
	if err := ctx.RegisterClassModuleWithIdentity("project.crm", first); err != nil {
		t.Fatalf("register first Customer: %v", err)
	}
	if got, ok := ctx.ClassDefinitionByIdentity("project.crm", "CUSTOMER"); !ok || got != first {
		t.Fatalf("identity lookup = (%p, %v), want (%p, true)", got, ok, first)
	}
	if _, ok := ctx.ClassDefinitionByIdentity("project.billing", "Customer"); ok {
		t.Fatal("identity lookup unexpectedly resolved Customer from another project")
	}
	if _, err := ctx.NewClassInstanceByIdentity("project.crm", "Customer"); err != nil {
		t.Fatalf("construct Customer by exact project identity: %v", err)
	}
	second := &ast.Module{Name: "Customer", Kind: ast.ClassModule}
	if err := ctx.RegisterClassModuleWithIdentity("project.billing", second); err != nil {
		t.Fatalf("register same-name Customer in another project: %v", err)
	}
	if got, ok := ctx.ClassDefinitionByIdentity("project.crm", "Customer"); !ok || got != first {
		t.Fatalf("CRM identity lookup after billing registration = (%p, %v), want first definition (%p, true)", got, ok, first)
	}
	if got, ok := ctx.ClassDefinitionByIdentity("project.billing", "Customer"); !ok || got != second {
		t.Fatalf("billing identity lookup = (%p, %v), want second definition (%p, true)", got, ok, second)
	}
	if _, err := ctx.NewClassInstanceByIdentity("project.crm", "Customer"); err != nil {
		t.Fatalf("construct CRM Customer after same-name registration: %v", err)
	}
	if _, err := ctx.NewClassInstanceByIdentity("project.billing", "Customer"); err != nil {
		t.Fatalf("construct billing Customer: %v", err)
	}
	// The legacy name-only lookup remains deterministic and keeps the first
	// definition; callers needing project isolation must use the identity API.
	if got := ctx.classes[normalizeIdentifier("Customer")]; got == nil || got.module != first {
		t.Fatalf("legacy name index = %v, want first registered Customer", got)
	}
}


func TestRegisterClassModuleRejectsDuplicatePropertyAccessorParameterNames(t *testing.T) {
	longType := &ast.TypeReference{Name: "Long"}
	tests := []struct {
		name string
		declarations []ast.Declaration
	}{
		{
			name: "getter duplicate names",
			declarations: []ast.Declaration{
				&ast.ProcedureDeclaration{
					Access: ast.PublicAccess, Kind: ast.PropertyGetProcedure, Name: "Item",
					ReturnType: longType,
					Parameters: []*ast.Parameter{
						{Name: "index", Type: longType, Passing: ast.ByVal},
						{Name: "INDEX", Type: longType, Passing: ast.ByVal},
					},
				},
			},
		},
		{
			name: "setter index and value duplicate names",
			declarations: []ast.Declaration{
				&ast.ProcedureDeclaration{
					Access: ast.PublicAccess, Kind: ast.PropertyLetProcedure, Name: "Item",
					Parameters: []*ast.Parameter{
						{Name: "index", Type: longType, Passing: ast.ByVal},
						{Name: "INDEX", Type: longType, Passing: ast.ByVal},
					},
				},
			},
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
			module := &ast.Module{Name: "InvalidPropertySignature", Kind: ast.ClassModule, Declarations: tc.declarations}
			if err := ctx.RegisterClassModule(module); err == nil {
				t.Fatal("accepted duplicate Property accessor parameter names")
			}
			if _, exists := ctx.classes["invalidpropertysignature"]; exists {
				t.Fatal("failed registration mutated the class registry")
			}
		})
	}
}


func TestRegisterClassModuleRejectsIncompatibleImplementsParameterMetadata(t *testing.T) {
	longType := &ast.TypeReference{Name: "Long"}
	tests := []struct {
		name     string
		required *ast.Parameter
		actual   *ast.Parameter
	}{
		{
			name: "ByRef contract implemented as ByVal",
			required: &ast.Parameter{Name: "value", Type: longType, Passing: ast.ByRef},
			actual:   &ast.Parameter{Name: "renamed", Type: longType, Passing: ast.ByVal},
		},
		{
			name: "ByVal contract implemented as ByRef",
			required: &ast.Parameter{Name: "value", Type: longType, Passing: ast.ByVal},
			actual:   &ast.Parameter{Name: "renamed", Type: longType, Passing: ast.ByRef},
		},
		{
			name: "ParamArray contract omitted by implementation",
			required: &ast.Parameter{Name: "values", Type: &ast.TypeReference{Name: "Variant", IsVariant: true}, Passing: ast.ByVal, ParamArray: true, IsArray: true},
			actual:   &ast.Parameter{Name: "items", Type: &ast.TypeReference{Name: "Variant", IsVariant: true}, Passing: ast.ByVal},
		},
		{
			name: "ordinary parameter implemented as ParamArray",
			required: &ast.Parameter{Name: "value", Type: &ast.TypeReference{Name: "Variant", IsVariant: true}, Passing: ast.ByVal},
			actual:   &ast.Parameter{Name: "items", Type: &ast.TypeReference{Name: "Variant", IsVariant: true}, Passing: ast.ByVal, ParamArray: true, IsArray: true},
		},
		{
			name: "Optional contract implemented as required",
			required: &ast.Parameter{Name: "value", Type: longType, Passing: ast.ByVal, Optional: true, Default: parseExpressionForContext("5")},
			actual:   &ast.Parameter{Name: "renamed", Type: longType, Passing: ast.ByVal},
		},
		{
			name: "different Optional default",
			required: &ast.Parameter{Name: "value", Type: longType, Passing: ast.ByVal, Optional: true, Default: parseExpressionForContext("5")},
			actual:   &ast.Parameter{Name: "renamed", Type: longType, Passing: ast.ByVal, Optional: true, Default: parseExpressionForContext("6")},
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
			contract := &ast.Module{
				Name: "IArgumentContract",
				Kind: ast.ClassModule,
				Declarations: []ast.Declaration{&ast.ProcedureDeclaration{
					Access: ast.PublicAccess, Kind: ast.SubProcedure, Name: "Apply",
					Parameters: []*ast.Parameter{test.required},
				}},
			}
			if err := ctx.RegisterClassModule(contract); err != nil {
				t.Fatalf("register contract: %v", err)
			}

			implementation := &ast.Module{
				Name: "IncompatibleArgumentService",
				Kind: ast.ClassModule,
				Implements: []string{"IArgumentContract"},
				Declarations: []ast.Declaration{&ast.ProcedureDeclaration{
					Access: ast.PrivateAccess, Kind: ast.SubProcedure, Name: "_IArgumentContract_Apply",
					Parameters: []*ast.Parameter{test.actual},
				}},
			}
			if err := ctx.RegisterClassModule(implementation); err == nil {
				t.Fatal("RegisterClassModule accepted incompatible Implements parameter metadata")
			}
			if _, exists := ctx.classes["incompatibleargumentservice"]; exists {
				t.Fatal("failed interface validation mutated the class registry")
			}
		})
	}
}

func TestRegisterClassModuleImplementsSignatureIgnoresParameterNames(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	longType := &ast.TypeReference{Name: "Long"}
	contract := &ast.Module{
		Name: "IArgumentContract",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{&ast.ProcedureDeclaration{
			Access: ast.PublicAccess, Kind: ast.SubProcedure, Name: "Apply",
			Parameters: []*ast.Parameter{{
				Name: "value", Type: longType, Passing: ast.ByRef,
				Optional: true, Default: parseExpressionForContext("5"),
			}},
		}},
	}
	if err := ctx.RegisterClassModule(contract); err != nil {
		t.Fatal(err)
	}
	implementation := &ast.Module{
		Name: "CompatibleArgumentService",
		Kind: ast.ClassModule,
		Implements: []string{"IArgumentContract"},
		Declarations: []ast.Declaration{&ast.ProcedureDeclaration{
			Access: ast.PrivateAccess, Kind: ast.SubProcedure, Name: "_IArgumentContract_Apply",
			Parameters: []*ast.Parameter{{
				Name: "renamedValue", Type: longType, Passing: ast.ByRef,
				Optional: true, Default: parseExpressionForContext("5"),
			}},
		}},
	}
	if err := ctx.RegisterClassModule(implementation); err != nil {
		t.Fatalf("RegisterClassModule rejected compatible signature with renamed implementation parameter: %v", err)
	}
}


func TestRegisterClassModuleAcceptsMatchingParamArrayAndOptionalImplementsSignature(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	longType := &ast.TypeReference{Name: "Long"}
	variantType := &ast.TypeReference{Name: "Variant", IsVariant: true}
	contract := &ast.Module{
		Name: "IArgumentContract",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{&ast.ProcedureDeclaration{
			Access: ast.PublicAccess,
			Kind:   ast.SubProcedure,
			Name:   "Apply",
			Parameters: []*ast.Parameter{
				{Name: "target", Type: longType, Passing: ast.ByRef},
				{Name: "mode", Type: longType, Passing: ast.ByVal, Optional: true, Default: parseExpressionForContext("5")},
				{Name: "values", Type: variantType, Passing: ast.ByVal, ParamArray: true, IsArray: true},
			},
		}},
	}
	if err := ctx.RegisterClassModule(contract); err != nil {
		t.Fatalf("register contract: %v", err)
	}

	implementation := &ast.Module{
		Name:      "ArgumentService",
		Kind:      ast.ClassModule,
		Implements: []string{"IArgumentContract"},
		Declarations: []ast.Declaration{&ast.ProcedureDeclaration{
			Access: ast.PrivateAccess,
			Kind:   ast.SubProcedure,
			Name:   "_IArgumentContract_Apply",
			Parameters: []*ast.Parameter{
				{Name: "destination", Type: longType, Passing: ast.ByRef},
				{Name: "optionValue", Type: longType, Passing: ast.ByVal, Optional: true, Default: parseExpressionForContext("5")},
				{Name: "items", Type: variantType, Passing: ast.ByVal, ParamArray: true, IsArray: true},
			},
		}},
	}
	if err := ctx.RegisterClassModule(implementation); err != nil {
		t.Fatalf("RegisterClassModule rejected matching ByRef/Optional/ParamArray signature with renamed parameters: %v", err)
	}
}


func TestInterfaceDispatchPreservesByRefOptionalAndParamArrayArguments(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	longType := &ast.TypeReference{Name: "Long"}
	variantType := &ast.TypeReference{Name: "Variant", IsVariant: true}
	contract := &ast.Module{
		Name: "IArgumentContract",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{&ast.ProcedureDeclaration{
			Access: ast.PublicAccess,
			Kind: ast.SubProcedure,
			Name: "Apply",
			Parameters: []*ast.Parameter{
				{Name: "target", Type: longType, Passing: ast.ByRef},
				{Name: "mode", Type: longType, Passing: ast.ByVal, Optional: true, Default: parseExpressionForContext("5")},
				{Name: "values", Type: variantType, Passing: ast.ByVal, ParamArray: true, IsArray: true},
			},
		}},
	}
	implementation := &ast.Module{
		Name: "ArgumentService",
		Kind: ast.ClassModule,
		Implements: []string{"IArgumentContract"},
		Declarations: []ast.Declaration{&ast.ProcedureDeclaration{
			Access: ast.PrivateAccess,
			Kind: ast.SubProcedure,
			Name: "_IArgumentContract_Apply",
			Parameters: []*ast.Parameter{
				{Name: "destination", Type: longType, Passing: ast.ByRef},
				{Name: "optionValue", Type: longType, Passing: ast.ByVal, Optional: true, Default: parseExpressionForContext("5")},
				{Name: "items", Type: variantType, Passing: ast.ByVal, ParamArray: true, IsArray: true},
			},
			Body: parseStatementsForContext("destination = destination + optionValue + items(0) + items(1)"),
		}},
	}
	if err := ctx.RegisterClassModules([]*ast.Module{implementation, contract}); err != nil {
		t.Fatalf("register interface and implementation: %v", err)
	}
	if err := ctx.Execute(parseStatementsForContext(`
Dim service As IArgumentContract
Dim counter As Long
Set service = New ArgumentService
counter = 10
service.Apply counter, , 3, 4
`)); err != nil {
		t.Fatalf("execute interface call: %v", err)
	}
	value, err := ctx.Evaluate(parseExpressionForContext("counter"))
	if err != nil {
		t.Fatalf("read caller ByRef value: %v", err)
	}
	if got, _ := value.Int64(); got != 22 {
		t.Fatalf("counter after interface call = %d, want 22 (10 + default 5 + ParamArray 3 + 4)", got)
	}
}


func TestInterfaceDispatchMapsNamedArgumentsUsingContractParameterNames(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	longType := &ast.TypeReference{Name: "Long"}
	contract := &ast.Module{
		Name: "INamedArgumentContract",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{&ast.ProcedureDeclaration{
			Access: ast.PublicAccess,
			Kind: ast.SubProcedure,
			Name: "Apply",
			Parameters: []*ast.Parameter{
				{Name: "target", Type: longType, Passing: ast.ByRef},
				{Name: "amount", Type: longType, Passing: ast.ByVal, Optional: true, Default: parseExpressionForContext("5")},
			},
		}},
	}
	implementation := &ast.Module{
		Name: "NamedArgumentService",
		Kind: ast.ClassModule,
		Implements: []string{"INamedArgumentContract"},
		Declarations: []ast.Declaration{&ast.ProcedureDeclaration{
			Access: ast.PrivateAccess,
			Kind: ast.SubProcedure,
			Name: "_INamedArgumentContract_Apply",
			Parameters: []*ast.Parameter{
				{Name: "destination", Type: longType, Passing: ast.ByRef},
				{Name: "increment", Type: longType, Passing: ast.ByVal, Optional: true, Default: parseExpressionForContext("5")},
			},
			Body: parseStatementsForContext("destination = destination + increment"),
		}},
	}
	if err := ctx.RegisterClassModules([]*ast.Module{implementation, contract}); err != nil {
		t.Fatalf("register interface and implementation: %v", err)
	}
	if err := ctx.Execute(parseStatementsForContext(`
Dim service As INamedArgumentContract
Dim counter As Long
Set service = New NamedArgumentService
counter = 10
service.Apply(amount:=7, target:=counter)
`)); err != nil {
		t.Fatalf("execute named interface call: %v", err)
	}
	value, err := ctx.Evaluate(parseExpressionForContext("counter"))
	if err != nil {
		t.Fatalf("read caller ByRef value: %v", err)
	}
	if got, _ := value.Int64(); got != 17 {
		t.Fatalf("counter after named interface call = %d, want 17", got)
	}
}


func TestInterfaceDispatchRejectsInvalidNamedArgumentsBeforeByRefMutation(t *testing.T) {
	cases := []struct {
		name string
		call string
	}{
		{name: "unknown contract parameter", call: "service.Apply(unknown:=1, target:=counter)"},
		{name: "duplicate contract parameter", call: "service.Apply(target:=counter, target:=counter)"},
		{name: "positional argument after named argument", call: "service.Apply(amount:=7, counter)"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
			longType := &ast.TypeReference{Name: "Long"}
			contract := &ast.Module{
				Name: "INamedArgumentContract",
				Kind: ast.ClassModule,
				Declarations: []ast.Declaration{&ast.ProcedureDeclaration{
					Access: ast.PublicAccess,
					Kind: ast.SubProcedure,
					Name: "Apply",
					Parameters: []*ast.Parameter{
						{Name: "target", Type: longType, Passing: ast.ByRef},
						{Name: "amount", Type: longType, Passing: ast.ByVal, Optional: true, Default: parseExpressionForContext("5")},
					},
				}},
			}
			implementation := &ast.Module{
				Name: "NamedArgumentService",
				Kind: ast.ClassModule,
				Implements: []string{"INamedArgumentContract"},
				Declarations: []ast.Declaration{&ast.ProcedureDeclaration{
					Access: ast.PrivateAccess,
					Kind: ast.SubProcedure,
					Name: "_INamedArgumentContract_Apply",
					Parameters: []*ast.Parameter{
						{Name: "destination", Type: longType, Passing: ast.ByRef},
						{Name: "increment", Type: longType, Passing: ast.ByVal, Optional: true, Default: parseExpressionForContext("5")},
					},
					Body: parseStatementsForContext("destination = destination + increment"),
				}},
			}
			if err := ctx.RegisterClassModules([]*ast.Module{implementation, contract}); err != nil {
				t.Fatalf("register interface and implementation: %v", err)
			}
			if err := ctx.Execute(parseStatementsForContext(`
Dim service As INamedArgumentContract
Dim counter As Long
Set service = New NamedArgumentService
counter = 10
`)); err != nil {
				t.Fatalf("initialize interface call fixture: %v", err)
			}
			if err := ctx.Execute(parseStatementsForContext(tc.call)); err == nil {
				t.Fatal("invalid named-argument call unexpectedly succeeded")
			}
			value, err := ctx.Evaluate(parseExpressionForContext("counter"))
			if err != nil {
				t.Fatalf("read caller ByRef value: %v", err)
			}
			if got, _ := value.Int64(); got != 10 {
				t.Fatalf("invalid call mutated ByRef target to %d; want unchanged value 10", got)
			}
		})
	}
}


func TestRegisterClassModuleRejectsScalarGetterPairedWithPropertySet(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "ScalarGetterObjectSetter",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Access: ast.PublicAccess, Kind: ast.PropertyGetProcedure, Name: "Value",
				ReturnType: &ast.TypeReference{Name: "Long"},
			},
			&ast.ProcedureDeclaration{
				Access: ast.PublicAccess, Kind: ast.PropertySetProcedure, Name: "Value",
				Parameters: []*ast.Parameter{{
					Name: "newValue", Type: &ast.TypeReference{Name: "Object", IsObject: true}, Passing: ast.ByVal,
				}},
			},
		},
	}
	if err := ctx.RegisterClassModule(module); err == nil {
		t.Fatal("RegisterClassModule accepted a scalar Property Get paired with an object Property Set")
	}
	if _, exists := ctx.classes["scalargetterobjectsetter"]; exists {
		t.Fatal("failed Property Get/Set compatibility validation mutated the class registry")
	}
}

func TestRegisterClassModuleRejectsMismatchedObjectGetterAndPropertySetTypes(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.RegisterClassModules([]*ast.Module{
		{Name: "FirstObject", Kind: ast.ClassModule},
		{Name: "SecondObject", Kind: ast.ClassModule},
	}); err != nil {
		t.Fatalf("register object types: %v", err)
	}
	module := &ast.Module{
		Name: "MismatchedObjectGetterSetter",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Access: ast.PublicAccess, Kind: ast.PropertyGetProcedure, Name: "Value",
				ReturnType: &ast.TypeReference{Name: "FirstObject", IsObject: true},
			},
			&ast.ProcedureDeclaration{
				Access: ast.PublicAccess, Kind: ast.PropertySetProcedure, Name: "Value",
				Parameters: []*ast.Parameter{{
					Name: "newValue", Type: &ast.TypeReference{Name: "SecondObject", IsObject: true}, Passing: ast.ByVal,
				}},
			},
		},
	}
	if err := ctx.RegisterClassModule(module); err == nil {
		t.Fatal("RegisterClassModule accepted different object types for Property Get and Property Set")
	}
	if _, exists := ctx.classes["mismatchedobjectgettersetter"]; exists {
		t.Fatal("failed Property Get/Set compatibility validation mutated the class registry")
	}
}


func TestRegisterClassModuleRejectsIncompatibleImplementsPropertySignatures(t *testing.T) {
	longType := &ast.TypeReference{Name: "Long"}
	stringType := &ast.TypeReference{Name: "String"}
	tests := []struct {
		name             string
		contractAccessor *ast.ProcedureDeclaration
		actualAccessor   *ast.ProcedureDeclaration
	}{
		{
			name: "Property Get return type",
			contractAccessor: &ast.ProcedureDeclaration{
				Access: ast.PublicAccess, Kind: ast.PropertyGetProcedure, Name: "Value",
				ReturnType: longType,
			},
			actualAccessor: &ast.ProcedureDeclaration{
				Access: ast.PrivateAccess, Kind: ast.PropertyGetProcedure, Name: "_IPropertyContract_Value",
				ReturnType: stringType,
			},
		},
		{
			name: "indexed Property Get parameter type",
			contractAccessor: &ast.ProcedureDeclaration{
				Access: ast.PublicAccess, Kind: ast.PropertyGetProcedure, Name: "Item",
				ReturnType: longType,
				Parameters: []*ast.Parameter{{Name: "index", Type: longType, Passing: ast.ByVal}},
			},
			actualAccessor: &ast.ProcedureDeclaration{
				Access: ast.PrivateAccess, Kind: ast.PropertyGetProcedure, Name: "_IPropertyContract_Item",
				ReturnType: longType,
				Parameters: []*ast.Parameter{{Name: "slot", Type: stringType, Passing: ast.ByVal}},
			},
		},
		{
			name: "Property Let assigned value type",
			contractAccessor: &ast.ProcedureDeclaration{
				Access: ast.PublicAccess, Kind: ast.PropertyLetProcedure, Name: "Value",
				Parameters: []*ast.Parameter{{Name: "newValue", Type: longType, Passing: ast.ByVal}},
			},
			actualAccessor: &ast.ProcedureDeclaration{
				Access: ast.PrivateAccess, Kind: ast.PropertyLetProcedure, Name: "_IPropertyContract_Value",
				Parameters: []*ast.Parameter{{Name: "replacement", Type: stringType, Passing: ast.ByVal}},
			},
		},
		{
			name: "indexed Property Let assigned value type",
			contractAccessor: &ast.ProcedureDeclaration{
				Access: ast.PublicAccess, Kind: ast.PropertyLetProcedure, Name: "Item",
				Parameters: []*ast.Parameter{
					{Name: "index", Type: longType, Passing: ast.ByVal},
					{Name: "newValue", Type: longType, Passing: ast.ByVal},
				},
			},
			actualAccessor: &ast.ProcedureDeclaration{
				Access: ast.PrivateAccess, Kind: ast.PropertyLetProcedure, Name: "_IPropertyContract_Item",
				Parameters: []*ast.Parameter{
					{Name: "slot", Type: longType, Passing: ast.ByVal},
					{Name: "replacement", Type: stringType, Passing: ast.ByVal},
				},
			},
		},

	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
			contract := &ast.Module{
				Name: "IPropertyContract",
				Kind: ast.ClassModule,
				Declarations: []ast.Declaration{test.contractAccessor},
			}
			if err := ctx.RegisterClassModule(contract); err != nil {
				t.Fatalf("register interface contract: %v", err)
			}
			implementation := &ast.Module{
				Name: "IncompatiblePropertyService",
				Kind: ast.ClassModule,
				Implements: []string{"IPropertyContract"},
				Declarations: []ast.Declaration{test.actualAccessor},
			}
			if err := ctx.RegisterClassModule(implementation); err == nil {
				t.Fatal("RegisterClassModule accepted an incompatible Implements property signature")
			}
			if _, exists := ctx.classes["incompatiblepropertyservice"]; exists {
				t.Fatal("failed interface property validation mutated the class registry")
			}
		})
	}
}

func TestRegisterClassModuleAcceptsImplementsPropertySignatureWithRenamedParameters(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	longType := &ast.TypeReference{Name: "Long"}
	contract := &ast.Module{
		Name: "IPropertyContract",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Access: ast.PublicAccess, Kind: ast.PropertyGetProcedure, Name: "Item",
				ReturnType: longType,
				Parameters: []*ast.Parameter{{Name: "index", Type: longType, Passing: ast.ByVal}},
			},
			&ast.ProcedureDeclaration{
				Access: ast.PublicAccess, Kind: ast.PropertyLetProcedure, Name: "Item",
				Parameters: []*ast.Parameter{
					{Name: "index", Type: longType, Passing: ast.ByVal},
					{Name: "value", Type: longType, Passing: ast.ByVal},
				},
			},
		},
	}
	if err := ctx.RegisterClassModule(contract); err != nil {
		t.Fatalf("register interface contract: %v", err)
	}
	implementation := &ast.Module{
		Name: "CompatiblePropertyService",
		Kind: ast.ClassModule,
		Implements: []string{"IPropertyContract"},
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Access: ast.PrivateAccess, Kind: ast.PropertyGetProcedure, Name: "_IPropertyContract_Item",
				ReturnType: longType,
				Parameters: []*ast.Parameter{{Name: "slot", Type: longType, Passing: ast.ByVal}},
			},
			&ast.ProcedureDeclaration{
				Access: ast.PrivateAccess, Kind: ast.PropertyLetProcedure, Name: "_IPropertyContract_Item",
				Parameters: []*ast.Parameter{
					{Name: "position", Type: longType, Passing: ast.ByVal},
					{Name: "replacement", Type: longType, Passing: ast.ByVal},
				},
			},
		},
	}
	if err := ctx.RegisterClassModule(implementation); err != nil {
		t.Fatalf("RegisterClassModule rejected compatible property signatures with renamed parameters: %v", err)
	}
}


func TestRegisterClassModuleRejectsImplementsPropertySetValueTypeMismatch(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	firstObject := &ast.TypeReference{Name: "FirstObject", IsObject: true}
	secondObject := &ast.TypeReference{Name: "SecondObject", IsObject: true}
	if err := ctx.RegisterClassModules([]*ast.Module{
		{Name: "FirstObject", Kind: ast.ClassModule},
		{Name: "SecondObject", Kind: ast.ClassModule},
	}); err != nil {
		t.Fatalf("register object types: %v", err)
	}
	contract := &ast.Module{
		Name: "IPropertySetContract",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{Access: ast.PublicAccess, Kind: ast.PropertyGetProcedure, Name: "Child", ReturnType: firstObject},
			&ast.ProcedureDeclaration{Access: ast.PublicAccess, Kind: ast.PropertySetProcedure, Name: "Child", Parameters: []*ast.Parameter{{Name: "value", Type: firstObject, Passing: ast.ByVal}}},
		},
	}
	if err := ctx.RegisterClassModule(contract); err != nil {
		t.Fatalf("register interface contract: %v", err)
	}
	implementation := &ast.Module{
		Name: "IncompatiblePropertySetService",
		Kind: ast.ClassModule,
		Implements: []string{"IPropertySetContract"},
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{Access: ast.PrivateAccess, Kind: ast.PropertyGetProcedure, Name: "_IPropertySetContract_Child", ReturnType: firstObject},
			&ast.ProcedureDeclaration{Access: ast.PrivateAccess, Kind: ast.PropertySetProcedure, Name: "_IPropertySetContract_Child", Parameters: []*ast.Parameter{{Name: "replacement", Type: secondObject, Passing: ast.ByVal}}},
		},
	}
	if err := ctx.RegisterClassModule(implementation); err == nil {
		t.Fatal("RegisterClassModule accepted incompatible Implements Property Set value type")
	}
	if _, exists := ctx.classes["incompatiblepropertysetservice"]; exists {
		t.Fatal("failed interface Property Set validation mutated the class registry")
	}
}

func TestRegisterClassModuleRejectsInvalidOrdinaryProcedureSignature(t *testing.T) {
	tests := []struct {
		name       string
		parameters []*ast.Parameter
	}{
		{
			name: "duplicate names ignoring case",
			parameters: []*ast.Parameter{
				{Name: "value", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByVal},
				{Name: "VALUE", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef},
			},
		},
		{
			name: "required parameter after optional",
			parameters: []*ast.Parameter{
				{Name: "first", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByVal, Optional: true, Default: parseExpressionForContext("1")},
				{Name: "second", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByVal},
			},
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
			module := &ast.Module{
				Name: "InvalidClassSignature",
				Kind: ast.ClassModule,
				Declarations: []ast.Declaration{
					&ast.ProcedureDeclaration{
						Access: ast.PublicAccess, Kind: ast.SubProcedure,
						Name: "Run", Parameters: tc.parameters,
					},
				},
			}
			if err := ctx.RegisterClassModule(module); !errors.Is(err, ErrUnsupportedArgument) {
				t.Fatalf("RegisterClassModule error = %v, want ErrUnsupportedArgument", err)
			}
			if _, exists := ctx.classes["invalidclasssignature"]; exists {
				t.Fatal("rejected class signature mutated the class registry")
			}
		})
	}
}


func TestRegisterClassModulesRollsBackEarlierClassesAfterLateValidationFailure(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	seed := &ast.Module{Name: "ExistingStableClass", Kind: ast.ClassModule}
	if err := ctx.RegisterClassModule(seed); err != nil {
		t.Fatalf("register pre-existing class: %v", err)
	}
	longType := &ast.TypeReference{Name: "Long"}
	contract := &ast.Module{
		Name: "IRollbackContract",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{&ast.ProcedureDeclaration{
			Access: ast.PublicAccess,
			Kind: ast.FunctionProcedure,
			Name: "Read",
			ReturnType: longType,
		}},
	}
	// This class depends on the contract, so the batch must publish the
	// contract first and then fail while validating the implementation.
	implementation := &ast.Module{
		Name: "BrokenRollbackImplementation",
		Kind: ast.ClassModule,
		Implements: []string{"IRollbackContract"},
		Declarations: []ast.Declaration{&ast.ProcedureDeclaration{
			Access: ast.PrivateAccess,
			Kind: ast.FunctionProcedure,
			Name: "_IRollbackContract_Write",
			ReturnType: longType,
		}},
	}
	if err := ctx.RegisterClassModules([]*ast.Module{implementation, contract}); err == nil {
		t.Fatal("RegisterClassModules accepted an implementation with a missing interface member")
	}
	if len(ctx.classes) != 1 || ctx.classes[normalizeIdentifier(seed.Name)] == nil ||
		ctx.classes[normalizeIdentifier(seed.Name)].module != seed {
		t.Fatalf("failed batch did not preserve the pre-existing class registration")
	}
	if len(ctx.classesByIdentity) != 1 {
		t.Fatalf("failed class batch left %d identity entries; want only the pre-existing entry", len(ctx.classesByIdentity))
	}
	// A subsequent valid registration must not see stale entries from the
	// rolled-back batch.
	if err := ctx.RegisterClassModule(contract); err != nil {
		t.Fatalf("register contract after batch rollback: %v", err)
	}
	if len(ctx.classes) != 2 || len(ctx.classesByIdentity) != 2 {
		t.Fatalf("registry sizes after recovery: names=%d identities=%d; want 2 each", len(ctx.classes), len(ctx.classesByIdentity))
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("close context after class batch rollback: %v", err)
	}
}

func TestRegisterClassModuleAcceptsByValArrayProcedureParameter(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "ByValArrayClass",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{&ast.ProcedureDeclaration{
			Access: ast.PublicAccess,
			Kind: ast.SubProcedure,
			Name: "Run",
			Parameters: []*ast.Parameter{{
				Name: "values", Type: &ast.TypeReference{Name: "Long"},
				Passing: ast.ByVal, IsArray: true,
			}},
		}},
	}
	if err := ctx.RegisterClassModule(module); err != nil {
		t.Fatalf("RegisterClassModule rejected valid ByVal array parameter: %v", err)
	}
	if ctx.classes[normalizeIdentifier(module.Name)] == nil {
		t.Fatal("valid ByVal array class was not registered")
	}
}

