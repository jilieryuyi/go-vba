package interpreter

import (
	"errors"
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

var (
	_ runtime.NamedIndexedMemberLetWriter = (*classInstance)(nil)
	_ runtime.NamedIndexedMemberSetWriter = (*classInstance)(nil)
	_ runtime.NamedMemberReader            = (*classInstance)(nil)
)

func TestIndexedPropertyLetByRefFixedLengthStringValueParameter(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	longType := &ast.TypeReference{Name: "Long"}
	stringType := &ast.TypeReference{Name: "String"}
	fixedStringType := &ast.TypeReference{Name: "String", FixedLength: parseExpressionForContext("3")}
	classModule := &ast.Module{
		Name: "FixedStringIndexedProperty",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{{Name: "mValue", Type: stringType}}},
			&ast.ProcedureDeclaration{
				Kind: ast.PropertyGetProcedure,
				Name: "Item",
				Parameters: []*ast.Parameter{{Name: "index", Type: longType, Passing: ast.ByVal}},
				ReturnType: stringType,
				Body: parseStatementsForContext("Item = mValue"),
			},
			&ast.ProcedureDeclaration{
				Kind: ast.PropertyLetProcedure,
				Name: "Item",
				Parameters: []*ast.Parameter{
					{Name: "index", Type: longType, Passing: ast.ByVal},
					{Name: "newValue", Type: fixedStringType, Passing: ast.ByRef},
				},
				Body: parseStatementsForContext("mValue = newValue"),
			},
		},
	}
	if err := ctx.RegisterClassModule(classModule); err != nil {
		t.Fatal(err)
	}
	instance, err := ctx.Evaluate(parseExpressionForContext("New FixedStringIndexedProperty"))
	if err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("item", instance); err != nil {
		t.Fatal(err)
	}
	if err := ctx.Execute(parseStatementsForContext(`item.Item(1) = "ABCDE"`)); err != nil {
		t.Fatalf("assign indexed fixed-length Property Let value: %v", err)
	}
	got, err := ctx.Evaluate(parseExpressionForContext("item.Item(1)"))
	if err != nil {
		t.Fatal(err)
	}
	actual, err := got.Text()
	if err != nil || actual != "ABC" {
		t.Fatalf("item.Item(1) = %q, %v; want %q", actual, err, "ABC")
	}
}

func TestClassModuleIndexedPropertyLetAndGet(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	longType := &ast.TypeReference{Name: "Long"}
	classModule := &ast.Module{
		Name: "IndexedBox",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{{Name: "mValue", Type: longType}}},
			&ast.ProcedureDeclaration{
				Kind:       ast.PropertyGetProcedure,
				Name:       "Item",
				Parameters: []*ast.Parameter{{Name: "index", Type: longType, Passing: ast.ByVal}},
				ReturnType: longType,
				Body:       parseStatementsForContext("Item = mValue"),
			},
			&ast.ProcedureDeclaration{
				Kind: ast.PropertyLetProcedure,
				Name: "Item",
				Parameters: []*ast.Parameter{
					{Name: "index", Type: longType, Passing: ast.ByVal},
					{Name: "newValue", Type: longType, Passing: ast.ByVal},
				},
				Body: parseStatementsForContext("mValue = newValue"),
			},
		},
	}
	if err := ctx.RegisterClassModule(classModule); err != nil {
		t.Fatal(err)
	}
	box, err := ctx.Evaluate(parseExpressionForContext("New IndexedBox"))
	if err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("box", box); err != nil {
		t.Fatal(err)
	}
	if err := ctx.Execute(parseStatementsForContext("box.Item(2) = 73")); err != nil {
		t.Fatal(err)
	}
	value, err := ctx.Evaluate(parseExpressionForContext("box.Item(2)"))
	if err != nil {
		t.Fatal(err)
	}
	if number, _ := value.Int64(); number != 73 {
		t.Fatalf("box.Item(2) = %d, want 73", number)
	}
}

func TestClassIndexedReadOnlyPropertyAssignmentMapsTo451(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	classModule := &ast.Module{
		Name: "IndexedReadOnly",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Kind:       ast.PropertyGetProcedure,
				Name:       "Item",
				Parameters: []*ast.Parameter{{Name: "index", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByVal}},
				ReturnType: &ast.TypeReference{Name: "Long"},
				Body:       parseStatementsForContext("Item = 10"),
			},
		},
	}
	if err := ctx.RegisterClassModule(classModule); err != nil {
		t.Fatal(err)
	}
	item, err := ctx.Evaluate(parseExpressionForContext("New IndexedReadOnly"))
	if err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("item", item); err != nil {
		t.Fatal(err)
	}
	err = ctx.Execute(parseStatementsForContext("item.Item(1) = 20"))
	if got := runtime.MapError(err).Number; got != 451 {
		t.Fatalf("indexed read-only assignment error = %d, want 451; err=%v", got, err)
	}
}

func TestClassIndexedPropertyLetArgumentFailuresMapToVBAErrors(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	longType := &ast.TypeReference{Name: "Long"}
	classModule := &ast.Module{
		Name: "IndexedArgumentErrors",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Kind:       ast.PropertyGetProcedure,
				Name:       "Item",
				Parameters: []*ast.Parameter{{Name: "index", Type: longType, Passing: ast.ByVal}},
				ReturnType: longType,
				Body:       parseStatementsForContext("Item = 0"),
			},
			&ast.ProcedureDeclaration{
				Kind: ast.PropertyLetProcedure,
				Name: "Item",
				Parameters: []*ast.Parameter{
					{Name: "index", Type: longType, Passing: ast.ByVal},
					{Name: "value", Type: longType, Passing: ast.ByVal},
				},
				Body: parseStatementsForContext(""),
			},
		},
	}
	if err := ctx.RegisterClassModule(classModule); err != nil {
		t.Fatal(err)
	}
	item, err := ctx.Evaluate(parseExpressionForContext("New IndexedArgumentErrors"))
	if err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("item", item); err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		statement string
		want      int
	}{
		{"item.Item = 5", runtime.ErrNumberArgumentNotOptional},
		{"item.Item(1, 2, 3) = 5", runtime.ErrNumberWrongNumberOfArguments},
	}
	for _, tc := range cases {
		t.Run(tc.statement, func(t *testing.T) {
			err := ctx.Execute(parseStatementsForContext(tc.statement))
			if got := runtime.MapError(err).Number; got != tc.want {
				t.Fatalf("VBA error number = %d, want %d; err=%v", got, tc.want, err)
			}
		})
	}
}

func TestClassReadOnlyScalarPropertySetAssignmentMapsTo451(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	classModule := &ast.Module{
		Name: "ReadOnlySetValue",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Kind:       ast.PropertyGetProcedure,
				Name:       "Value",
				ReturnType: &ast.TypeReference{Name: "Long"},
				Body:       parseStatementsForContext("Value = 10"),
			},
		},
	}
	if err := ctx.RegisterClassModule(classModule); err != nil {
		t.Fatal(err)
	}
	item, err := ctx.Evaluate(parseExpressionForContext("New ReadOnlySetValue"))
	if err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("item", item); err != nil {
		t.Fatal(err)
	}
	err = ctx.Execute(parseStatementsForContext("Set item.Value = Nothing"))
	if got := runtime.MapError(err).Number; got != 451 {
		t.Fatalf("Set assignment error = %d, want 451; err=%v", got, err)
	}
}


func TestClassIndexedPropertySetAndGetPreservesObjectIdentityEndToEnd(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	longType := &ast.TypeReference{Name: "Long"}
	objectType := &ast.TypeReference{Name: "Object"}
	classModule := &ast.Module{
		Name: "IndexedObjectBox",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{{Name: "mValue", Type: objectType}}},
			&ast.ProcedureDeclaration{
				Kind: ast.PropertyGetProcedure,
				Name: "Item",
				Parameters: []*ast.Parameter{{Name: "index", Type: longType, Passing: ast.ByVal}},
				ReturnType: objectType,
				Body: parseStatementsForContext("Set Item = mValue"),
			},
			&ast.ProcedureDeclaration{
				Kind: ast.PropertySetProcedure,
				Name: "Item",
				Parameters: []*ast.Parameter{
					{Name: "index", Type: longType, Passing: ast.ByVal},
					{Name: "newValue", Type: objectType, Passing: ast.ByVal},
				},
				Body: parseStatementsForContext("Set mValue = newValue"),
			},
		},
	}
	if err := ctx.RegisterClassModule(classModule); err != nil {
		t.Fatal(err)
	}
	box, err := ctx.Evaluate(parseExpressionForContext("New IndexedObjectBox"))
	if err != nil {
		t.Fatal(err)
	}
	child := &testHostObject{members: map[string]runtime.Variant{"name": runtime.String("child")}}
	if err := ctx.DeclareVariable("box", box); err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("child", runtime.ObjectValue(child)); err != nil {
		t.Fatal(err)
	}

	if err := ctx.Execute(parseStatementsForContext("Set box.Item(1) = child")); err != nil {
		t.Fatalf("Set indexed object property: %v", err)
	}
	got, err := ctx.Evaluate(parseExpressionForContext("box.Item(1)"))
	if err != nil {
		t.Fatalf("read indexed object property: %v", err)
	}
	object, err := got.Object()
	if err != nil {
		t.Fatal(err)
	}
	if object != child {
		t.Fatalf("indexed Property Get returned %p, want original object %p", object, child)
	}
}

func TestHostIndexedPropertySetterByRefIndexPreservesFixedStringMetadata(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	stringType := &ast.TypeReference{Name: "String"}
	fixedStringType := &ast.TypeReference{Name: "String", FixedLength: parseExpressionForContext("2")}
	longType := &ast.TypeReference{Name: "Long"}
	classModule := &ast.Module{
		Name: "HostIndexedByRefIndex",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{{Name: "mIndex", Type: stringType}}},
			&ast.ProcedureDeclaration{
				Kind: ast.PropertyLetProcedure,
				Name: "Item",
				Parameters: []*ast.Parameter{
					{Name: "index", Type: fixedStringType, Passing: ast.ByRef},
					{Name: "newValue", Type: longType, Passing: ast.ByVal},
				},
				Body: parseStatementsForContext("mIndex = index"),
			},
			&ast.ProcedureDeclaration{
				Kind: ast.PropertyGetProcedure,
				Name: "IndexValue",
				ReturnType: stringType,
				Body: parseStatementsForContext("IndexValue = mIndex"),
			},
		},
	}
	if err := ctx.RegisterClassModule(classModule); err != nil {
		t.Fatal(err)
	}
	value, err := ctx.Evaluate(parseExpressionForContext("New HostIndexedByRefIndex"))
	if err != nil {
		t.Fatal(err)
	}
	object, err := value.Object()
	if err != nil {
		t.Fatal(err)
	}
	instance, ok := object.(*classInstance)
	if !ok {
		t.Fatalf("class instance type = %T", object)
	}
	if err := instance.SetMemberWithArguments("Item", []runtime.Variant{runtime.String("ABCDE")}, runtime.Long(7)); err != nil {
		t.Fatalf("host indexed Property Let: %v", err)
	}
	got, err := instance.ReadMember("IndexValue")
	if err != nil {
		t.Fatal(err)
	}
	text, err := got.Text()
	if err != nil {
		t.Fatal(err)
	}
	if text != "AB" {
		t.Fatalf("ByRef indexed property index = %q, want %q", text, "AB")
	}
}

// TestIndexedPropertySetDoesNotFallBackToLet verifies that assignment kind is
// part of indexed property dispatch: Set must never invoke a Property Let
// accessor merely because the matching Property Set accessor is absent.
func TestIndexedPropertySetDoesNotFallBackToLet(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	longType := &ast.TypeReference{Name: "Long"}
	classModule := &ast.Module{
		Name: "IndexedLetOnly",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{
				{Name: "mCalls", Type: longType},
			}},
			&ast.ProcedureDeclaration{
				Kind:       ast.PropertyGetProcedure,
				Name:       "Item",
				Parameters: []*ast.Parameter{{Name: "index", Type: longType, Passing: ast.ByVal}},
				ReturnType: longType,
				Body:       parseStatementsForContext("Item = 0"),
			},
			&ast.ProcedureDeclaration{
				Kind: ast.PropertyLetProcedure,
				Name: "Item",
				Parameters: []*ast.Parameter{
					{Name: "index", Type: longType, Passing: ast.ByVal},
					{Name: "newValue", Type: longType, Passing: ast.ByVal},
				},
				Body: parseStatementsForContext("mCalls = mCalls + 1"),
			},
			&ast.ProcedureDeclaration{
				Kind:       ast.PropertyGetProcedure,
				Name:       "SetterCalls",
				ReturnType: longType,
				Body:       parseStatementsForContext("SetterCalls = mCalls"),
			},
		},
	}
	if err := ctx.RegisterClassModule(classModule); err != nil {
		t.Fatal(err)
	}
	item, err := ctx.Evaluate(parseExpressionForContext("New IndexedLetOnly"))
	if err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("item", item); err != nil {
		t.Fatal(err)
	}

	err = ctx.Execute(parseStatementsForContext("Set item.Item(1) = Nothing"))
	if got := runtime.MapError(err).Number; got != 451 {
		t.Fatalf("Set to Let-only indexed property error = %d, want 451; err=%v", got, err)
	}
	calls, err := ctx.Evaluate(parseExpressionForContext("item.SetterCalls"))
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := calls.Int64(); got != 0 {
		t.Fatalf("Property Let was invoked by Set assignment %d times, want 0", got)
	}
}


// TestIndexedPropertyLetDoesNotFallBackToSet verifies that ordinary value
// assignment selects Property Let exclusively and never invokes Property Set.
func TestIndexedPropertyLetDoesNotFallBackToSet(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	longType := &ast.TypeReference{Name: "Long"}
	objectType := &ast.TypeReference{Name: "Object"}
	classModule := &ast.Module{
		Name: "IndexedSetOnly",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{
				{Name: "mCalls", Type: longType},
			}},
			&ast.ProcedureDeclaration{
				Kind:       ast.PropertyGetProcedure,
				Name:       "Item",
				Parameters: []*ast.Parameter{{Name: "index", Type: longType, Passing: ast.ByVal}},
				ReturnType: objectType,
				Body:       parseStatementsForContext("Set Item = Nothing"),
			},
			&ast.ProcedureDeclaration{
				Kind: ast.PropertySetProcedure,
				Name: "Item",
				Parameters: []*ast.Parameter{
					{Name: "index", Type: longType, Passing: ast.ByVal},
					{Name: "newValue", Type: objectType, Passing: ast.ByVal},
				},
				Body: parseStatementsForContext("mCalls = mCalls + 1"),
			},
			&ast.ProcedureDeclaration{
				Kind:       ast.PropertyGetProcedure,
				Name:       "SetterCalls",
				ReturnType: longType,
				Body:       parseStatementsForContext("SetterCalls = mCalls"),
			},
		},
	}
	if err := ctx.RegisterClassModule(classModule); err != nil {
		t.Fatal(err)
	}
	item, err := ctx.Evaluate(parseExpressionForContext("New IndexedSetOnly"))
	if err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("item", item); err != nil {
		t.Fatal(err)
	}

	err = ctx.Execute(parseStatementsForContext("item.Item(1) = 7"))
	if got := runtime.MapError(err).Number; got != 451 {
		t.Fatalf("Let to Set-only indexed property error = %d, want 451; err=%v", got, err)
	}
	calls, err := ctx.Evaluate(parseExpressionForContext("item.SetterCalls"))
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := calls.Int64(); got != 0 {
		t.Fatalf("Property Set was invoked by ordinary Let assignment %d times, want 0", got)
	}
}


// TestReadOnlyIndexedObjectPropertyRejectsLetAndSet verifies that an indexed
// Property Get returning an object reference remains read-only for both
// assignment kinds. Missing Property Let/Set must not fall through to an
// unrelated array-field write path.
func TestReadOnlyIndexedObjectPropertyRejectsLetAndSet(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	classModule := &ast.Module{
		Name: "IndexedReadOnlyObject",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Kind: ast.PropertyGetProcedure,
				Name: "Item",
				Parameters: []*ast.Parameter{{Name: "index", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByVal}},
				ReturnType: &ast.TypeReference{Name: "Object", IsObject: true},
				Body: parseStatementsForContext("Set Item = Nothing"),
			},
		},
	}
	if err := ctx.RegisterClassModule(classModule); err != nil {
		t.Fatal(err)
	}
	item, err := ctx.Evaluate(parseExpressionForContext("New IndexedReadOnlyObject"))
	if err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("item", item); err != nil {
		t.Fatal(err)
	}

	for _, statement := range []string{
		"item.Item(1) = 7",
		"Set item.Item(1) = Nothing",
	} {
		t.Run(statement, func(t *testing.T) {
			err := ctx.Execute(parseStatementsForContext(statement))
			if got := runtime.MapError(err).Number; got != 451 {
				t.Fatalf("read-only indexed object property error = %d, want 451; err=%v", got, err)
			}
		})
	}
}


// TestWriteOnlyPropertySetStillValidatesReferenceValueType verifies that
// Property Set's final parameter remains object-compatible even when there
// is no Property Get accessor to compare against.
func TestWriteOnlyPropertySetStillValidatesReferenceValueType(t *testing.T) {
	tests := []struct {
		name      string
		procedure *ast.ProcedureDeclaration
		wantError bool
	}{
		{
			name: "write-only Property Set Object",
			procedure: &ast.ProcedureDeclaration{
				Kind: ast.PropertySetProcedure, Name: "Sink",
				Parameters: []*ast.Parameter{{Name: "value", Type: &ast.TypeReference{Name: "Object"}, Passing: ast.ByVal}},
				Body: parseStatementsForContext(""),
			},
		},
		{
			name: "write-only Property Set Variant",
			procedure: &ast.ProcedureDeclaration{
				Kind: ast.PropertySetProcedure, Name: "Sink",
				Parameters: []*ast.Parameter{{Name: "value", Type: &ast.TypeReference{Name: "Variant", IsVariant: true}, Passing: ast.ByVal}},
				Body: parseStatementsForContext(""),
			},
		},
		{
			name: "write-only Property Set scalar",
			procedure: &ast.ProcedureDeclaration{
				Kind: ast.PropertySetProcedure, Name: "Sink",
				Parameters: []*ast.Parameter{{Name: "value", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByVal}},
				Body: parseStatementsForContext(""),
			},
			wantError: true,
		},
		{
			name: "write-only Property Let scalar",
			procedure: &ast.ProcedureDeclaration{
				Kind: ast.PropertyLetProcedure, Name: "Sink",
				Parameters: []*ast.Parameter{{Name: "value", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByVal}},
				Body: parseStatementsForContext(""),
			},
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
			classModule := &ast.Module{
				Name: "WriteOnlyPropertySetValidation",
				Kind: ast.ClassModule,
				Declarations: []ast.Declaration{test.procedure},
			}
			err := ctx.RegisterClassModule(classModule)
			if test.wantError && err == nil {
				t.Fatal("expected invalid write-only Property Set declaration to be rejected")
			}
			if !test.wantError && err != nil {
				t.Fatalf("valid write-only property declaration rejected: %v", err)
			}
		})
	}
}


// TestPrivatePropertySetValidatesReferenceValueType ensures that the
// registration-time type contract applies to Private setters as well as
// public accessors.
func TestPrivatePropertySetValidatesReferenceValueType(t *testing.T) {
	tests := []struct {
		name      string
		kind      ast.ProcedureKind
		valueType *ast.TypeReference
		wantError bool
	}{
		{name: "private Property Set Object", kind: ast.PropertySetProcedure, valueType: &ast.TypeReference{Name: "Object", IsObject: true}},
		{name: "private Property Set Variant", kind: ast.PropertySetProcedure, valueType: &ast.TypeReference{Name: "Variant", IsVariant: true}},
		{name: "private Property Set scalar", kind: ast.PropertySetProcedure, valueType: &ast.TypeReference{Name: "Long"}, wantError: true},
		{name: "private Property Let scalar", kind: ast.PropertyLetProcedure, valueType: &ast.TypeReference{Name: "Long"}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
			classModule := &ast.Module{
				Name: "PrivatePropertySetValidation",
				Kind: ast.ClassModule,
				Declarations: []ast.Declaration{
					&ast.ProcedureDeclaration{
						Kind: test.kind,
						Name: "Sink",
						Access: ast.PrivateAccess,
						Parameters: []*ast.Parameter{{Name: "value", Type: test.valueType, Passing: ast.ByVal}},
						Body: parseStatementsForContext(""),
					},
				},
			}
			err := ctx.RegisterClassModule(classModule)
			if test.wantError && err == nil {
				t.Fatal("expected invalid Private Property Set declaration to be rejected")
			}
			if !test.wantError && err != nil {
				t.Fatalf("valid Private property declaration rejected: %v", err)
			}
		})
	}
}


// TestPropertyAccessorOptionalAndParamArrayRules verifies that Optional
// index parameters are allowed, while setter value parameters remain required
// and ParamArray cannot occupy a setter's index/value parameter list.
func TestPropertyAccessorRejectsOptionalAndParamArray(t *testing.T) {
	longType := &ast.TypeReference{Name: "Long"}
	variantType := &ast.TypeReference{Name: "Variant", IsVariant: true}
	objectType := &ast.TypeReference{Name: "Object", IsObject: true}
	cases := []struct {
		name         string
		declarations []*ast.ProcedureDeclaration
		wantError    bool
	}{
		{
			name: "Property Get Optional index is valid",
			declarations: []*ast.ProcedureDeclaration{{
				Kind: ast.PropertyGetProcedure, Name: "Item",
				Parameters: []*ast.Parameter{{Name: "index", Type: longType, Passing: ast.ByVal, Optional: true, Default: parseExpressionForContext("0")}},
				ReturnType: longType, Body: parseStatementsForContext("Item = 0"),
			}},
		},
		{
			name: "Property Get trailing ParamArray is valid",
			declarations: []*ast.ProcedureDeclaration{{
				Kind: ast.PropertyGetProcedure, Name: "Item",
				Parameters: []*ast.Parameter{{Name: "indexes", Type: variantType, Passing: ast.ByVal, ParamArray: true}},
				ReturnType: longType, Body: parseStatementsForContext("Item = 0"),
			}},
		},
		{
			name: "Property Let Optional index is valid",
			declarations: []*ast.ProcedureDeclaration{{
				Kind: ast.PropertyLetProcedure, Name: "Item",
				Parameters: []*ast.Parameter{
					{Name: "index", Type: longType, Passing: ast.ByVal, Optional: true, Default: parseExpressionForContext("0")},
					{Name: "value", Type: longType, Passing: ast.ByVal},
				},
				Body: parseStatementsForContext(""),
			}},
		},
		{
			name: "Property Let ParamArray index is invalid",
			declarations: []*ast.ProcedureDeclaration{{
				Kind: ast.PropertyLetProcedure, Name: "Item",
				Parameters: []*ast.Parameter{
					{Name: "indexes", Type: variantType, Passing: ast.ByVal, ParamArray: true},
					{Name: "value", Type: longType, Passing: ast.ByVal},
				},
				Body: parseStatementsForContext(""),
			}}, wantError: true,
		},
		{
			name: "Property Set Optional value is invalid",
			declarations: []*ast.ProcedureDeclaration{{
				Kind: ast.PropertySetProcedure, Name: "Item",
				Parameters: []*ast.Parameter{{Name: "value", Type: objectType, Optional: true}},
				Body: parseStatementsForContext(""),
			}}, wantError: true,
		},
		{
			name: "Property Set ParamArray is invalid",
			declarations: []*ast.ProcedureDeclaration{{
				Kind: ast.PropertySetProcedure, Name: "Item",
				Parameters: []*ast.Parameter{{Name: "values", Type: variantType, Passing: ast.ByVal, ParamArray: true}},
				Body: parseStatementsForContext(""),
			}}, wantError: true,
		},
		{
			name: "ordinary required Property Get and Let are valid",
			declarations: []*ast.ProcedureDeclaration{
				{
					Kind: ast.PropertyGetProcedure, Name: "Item",
					Parameters: []*ast.Parameter{{Name: "index", Type: longType, Passing: ast.ByVal}},
					ReturnType: longType, Body: parseStatementsForContext("Item = 0"),
				},
				{
					Kind: ast.PropertyLetProcedure, Name: "Item",
					Parameters: []*ast.Parameter{
						{Name: "index", Type: longType, Passing: ast.ByVal},
						{Name: "value", Type: longType, Passing: ast.ByVal},
					},
					Body: parseStatementsForContext(""),
				},
			},
		},
	}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
			declarations := make([]ast.Declaration, 0, len(test.declarations))
			for _, procedure := range test.declarations {
				declarations = append(declarations, procedure)
			}
			classModule := &ast.Module{Name: "PropertyArgumentRules", Kind: ast.ClassModule, Declarations: declarations}
			err := ctx.RegisterClassModule(classModule)
			if test.wantError && err == nil {
				t.Fatal("expected invalid property argument signature to be rejected")
			}
			if !test.wantError && err != nil {
				t.Fatalf("valid required property arguments rejected: %v", err)
			}
		})
	}
}

// TestPropertyAccessorRequiredArgumentsRemainValid guards against rejecting
// ordinary required index parameters and required assignment values.
func TestPropertyAccessorRequiredArgumentsRemainValid(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	longType := &ast.TypeReference{Name: "Long"}
	classModule := &ast.Module{
		Name: "RequiredPropertyArguments",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Kind: ast.PropertyGetProcedure, Name: "Item",
				Parameters: []*ast.Parameter{{Name: "index", Type: longType, Passing: ast.ByVal}},
				ReturnType: longType, Body: parseStatementsForContext("Item = 0"),
			},
			&ast.ProcedureDeclaration{
				Kind: ast.PropertyLetProcedure, Name: "Item",
				Parameters: []*ast.Parameter{
					{Name: "index", Type: longType, Passing: ast.ByVal},
					{Name: "value", Type: longType, Passing: ast.ByVal},
				},
				Body: parseStatementsForContext(""),
			},
		},
	}
	if err := ctx.RegisterClassModule(classModule); err != nil {
		t.Fatalf("valid required property arguments rejected: %v", err)
	}
}


// TestPrivatePropertyAccessorsShareTheSameSignatureContract verifies that
// accessor visibility does not bypass the VBA same-property signature rules.
func TestPrivatePropertyAccessorsShareTheSameSignatureContract(t *testing.T) {
	longType := &ast.TypeReference{Name: "Long"}
	stringType := &ast.TypeReference{Name: "String"}
	cases := []struct {
		name       string
		getterType *ast.TypeReference
		letType    *ast.TypeReference
		letAccess  ast.AccessModifier
		wantError  bool
	}{
		{name: "private getter and public let matching", getterType: longType, letType: longType, letAccess: ast.PublicAccess},
		{name: "private getter and public let mismatched value type", getterType: longType, letType: stringType, letAccess: ast.PublicAccess, wantError: true},
		{name: "public getter and private let mismatched value type", getterType: longType, letType: stringType, letAccess: ast.PrivateAccess, wantError: true},
	}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
			classModule := &ast.Module{
				Name: "MixedVisibilityProperty",
				Kind: ast.ClassModule,
				Declarations: []ast.Declaration{
					&ast.ProcedureDeclaration{
						Kind: ast.PropertyGetProcedure, Name: "Value", Access: ast.PrivateAccess,
						ReturnType: test.getterType,
						Body: parseStatementsForContext("Value = 1"),
					},
					&ast.ProcedureDeclaration{
						Kind: ast.PropertyLetProcedure, Name: "Value", Access: test.letAccess,
						Parameters: []*ast.Parameter{{Name: "value", Type: test.letType, Passing: ast.ByVal}},
						Body: parseStatementsForContext(""),
					},
				},
			}
			err := ctx.RegisterClassModule(classModule)
			if test.wantError && err == nil {
				t.Fatal("expected mismatched property accessor signature to be rejected")
			}
			if !test.wantError && err != nil {
				t.Fatalf("matching property accessor signatures rejected: %v", err)
			}
		})
	}
}


// TestPrivatePropertyAccessorIndexSignatureMustMatch verifies name, type, and
// passing-mode consistency for indexed arguments across mixed-visibility
// Property Get/Let declarations.
func TestPrivatePropertyAccessorIndexSignatureMustMatch(t *testing.T) {
	longType := &ast.TypeReference{Name: "Long"}
	stringType := &ast.TypeReference{Name: "String"}
	cases := []struct {
		name          string
		getterIndex   *ast.Parameter
		setterIndex   *ast.Parameter
		setterAccess  ast.AccessModifier
		wantError     bool
	}{
		{
			name: "matching private getter and public let",
			getterIndex: &ast.Parameter{Name: "row", Type: longType, Passing: ast.ByRef},
			setterIndex: &ast.Parameter{Name: "row", Type: longType, Passing: ast.ByRef},
			setterAccess: ast.PublicAccess,
		},
		{
			// Registration binds index arguments by position, so a declared
			// name difference does not make the accessors describe different
			// storage. The mismatch surfaces from the assignment preflight
			// (validateIndexedPropertyAccessorSignatures) instead.
			name: "parameter name differs is bound positionally",
			getterIndex: &ast.Parameter{Name: "row", Type: longType, Passing: ast.ByRef},
			setterIndex: &ast.Parameter{Name: "column", Type: longType, Passing: ast.ByRef},
			setterAccess: ast.PublicAccess,
		},
		{
			name: "parameter type differs",
			getterIndex: &ast.Parameter{Name: "row", Type: longType, Passing: ast.ByRef},
			setterIndex: &ast.Parameter{Name: "row", Type: stringType, Passing: ast.ByRef},
			setterAccess: ast.PublicAccess, wantError: true,
		},
		{
			name: "passing mode differs",
			getterIndex: &ast.Parameter{Name: "row", Type: longType, Passing: ast.ByRef},
			setterIndex: &ast.Parameter{Name: "row", Type: longType, Passing: ast.ByVal},
			setterAccess: ast.PrivateAccess, wantError: true,
		},
	}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
			classModule := &ast.Module{
				Name: "PrivateIndexedPropertySignature",
				Kind: ast.ClassModule,
				Declarations: []ast.Declaration{
					&ast.ProcedureDeclaration{
						Kind: ast.PropertyGetProcedure, Name: "Item", Access: ast.PrivateAccess,
						Parameters: []*ast.Parameter{test.getterIndex},
						ReturnType: longType, Body: parseStatementsForContext("Item = 0"),
					},
					&ast.ProcedureDeclaration{
						Kind: ast.PropertyLetProcedure, Name: "Item", Access: test.setterAccess,
						Parameters: []*ast.Parameter{
							test.setterIndex,
							{Name: "value", Type: longType, Passing: ast.ByVal},
						},
						Body: parseStatementsForContext(""),
					},
				},
			}
			err := ctx.RegisterClassModule(classModule)
			if test.wantError && err == nil {
				t.Fatal("expected mismatched property index signature to be rejected")
			}
			if !test.wantError && err != nil {
				t.Fatalf("matching property index signature rejected: %v", err)
			}
		})
	}
}


func TestIndexedPropertyNamedByRefIndexAndValueWriteBack(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	longType := &ast.TypeReference{Name: "Long"}
	module := &ast.Module{
		Name: "NamedByRefIndexedProperty",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{{Name: "stored", Type: longType}}},
			&ast.ProcedureDeclaration{
				Kind: ast.PropertyGetProcedure,
				Name: "Item",
				Parameters: []*ast.Parameter{{Name: "index", Type: longType, Passing: ast.ByRef}},
				ReturnType: longType,
				Body: parseStatementsForContext("Item = stored"),
			},
			&ast.ProcedureDeclaration{
				Kind: ast.PropertyLetProcedure,
				Name: "Item",
				Parameters: []*ast.Parameter{
					{Name: "index", Type: longType, Passing: ast.ByRef},
					{Name: "newValue", Type: longType, Passing: ast.ByRef},
				},
				Body: parseStatementsForContext("index = index + 1\nnewValue = newValue + 2\nstored = newValue"),
			},
		},
	}
	if err := ctx.RegisterClassModule(module); err != nil {
		t.Fatalf("register named ByRef indexed property: %v", err)
	}
	instance, err := ctx.Evaluate(parseExpressionForContext("New NamedByRefIndexedProperty"))
	if err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("item", instance); err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("row", runtime.Long(4)); err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("sourceValue", runtime.Long(10)); err != nil {
		t.Fatal(err)
	}
	if err := ctx.Execute(parseStatementsForContext("item.Item(index:=row) = sourceValue")); err != nil {
		t.Fatalf("assign named indexed Property Let: %v", err)
	}
	for _, check := range []struct {
		name string
		want int64
	}{{"row", 5}, {"sourceValue", 12}} {
		value, evalErr := ctx.Evaluate(parseExpressionForContext(check.name))
		if evalErr != nil {
			t.Fatal(evalErr)
		}
		got, intErr := value.Int64()
		if intErr != nil || got != check.want {
			t.Fatalf("%s = %v, %v; want %d", check.name, value, intErr, check.want)
		}
	}
	stored, err := ctx.Evaluate(parseExpressionForContext("item.Item(row)"))
	if err != nil {
		t.Fatal(err)
	}
	if got, intErr := stored.Int64(); intErr != nil || got != 12 {
		t.Fatalf("item.Item(row) = %v, %v; want 12", stored, intErr)
	}
}


func TestHostIndexedPropertySetterUsesSharedOptionalVariantBinding(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	variantType := &ast.TypeReference{Name: "Variant"}
	longType := &ast.TypeReference{Name: "Long"}
	module := &ast.Module{
		Name: "HostOptionalVariantSetter",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{
				{Name: "storedIndex", Type: variantType},
				{Name: "storedValue", Type: longType},
			}},
			&ast.ProcedureDeclaration{
				Kind: ast.PropertyLetProcedure,
				Name: "Item",
				Parameters: []*ast.Parameter{
					{Name: "index", Type: variantType, Passing: ast.ByVal, Optional: true},
					{Name: "newValue", Type: longType, Passing: ast.ByVal},
				},
				Body: parseStatementsForContext("storedIndex = index\nstoredValue = newValue"),
			},
		},
	}
	if err := ctx.RegisterClassModule(module); err != nil {
		t.Fatalf("register class module: %v", err)
	}
	value, err := ctx.Evaluate(parseExpressionForContext("New HostOptionalVariantSetter"))
	if err != nil {
		t.Fatal(err)
	}
	object, err := value.Object()
	if err != nil {
		t.Fatal(err)
	}
	instance, ok := object.(*classInstance)
	if !ok {
		t.Fatalf("class instance type = %T", object)
	}

	// The host API supplies no index values, so the optional Variant index
	// must be bound as Missing using the same binder as source-level assignment.
	if err := instance.SetMemberWithArguments("Item", nil, runtime.Long(23)); err != nil {
		t.Fatalf("host indexed Property Let with omitted Optional Variant index: %v", err)
	}
	index, err := instance.ReadMember("storedIndex")
	if err != nil {
		t.Fatal(err)
	}
	if index.Kind() != runtime.MissingKind {
		t.Fatalf("stored optional index kind = %s, want Missing", index.Kind())
	}
	stored, err := instance.ReadMember("storedValue")
	if err != nil {
		t.Fatal(err)
	}
	if got, intErr := stored.Int64(); intErr != nil || got != 23 {
		t.Fatalf("stored value = %v, %v; want 23", stored, intErr)
	}
}


func TestHostIndexedPropertySetSupportsNamedIndexArguments(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	longType := &ast.TypeReference{Name: "Long"}
	objectType := &ast.TypeReference{Name: "Object"}
	classModule := &ast.Module{
		Name: "NamedHostIndexedProperty",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{
				{Name: "storedRow", Type: longType},
				{Name: "storedColumn", Type: longType},
				{Name: "storedValue", Type: objectType},
			}},
			&ast.ProcedureDeclaration{
				Kind: ast.PropertySetProcedure,
				Name: "Cell",
				Parameters: []*ast.Parameter{
					{Name: "row", Type: longType, Passing: ast.ByVal},
					{Name: "column", Type: longType, Passing: ast.ByVal},
					{Name: "newValue", Type: objectType, Passing: ast.ByVal},
				},
				Body: parseStatementsForContext("storedRow = row\nstoredColumn = column\nSet storedValue = newValue"),
			},
		},
	}
	if err := ctx.RegisterClassModule(classModule); err != nil {
		t.Fatal(err)
	}
	value, err := ctx.Evaluate(parseExpressionForContext("New NamedHostIndexedProperty"))
	if err != nil {
		t.Fatal(err)
	}
	object, err := value.Object()
	if err != nil {
		t.Fatal(err)
	}
	instance, ok := object.(*classInstance)
	if !ok {
		t.Fatalf("class instance type = %T", object)
	}
	child := runtime.ObjectValue(&testHostObject{})
	if err := instance.SetMemberWithNamedArguments("Cell", []runtime.NamedArgument{
		{Name: "COLUMN", Value: runtime.Long(8)},
		{Name: "Row", Value: runtime.Long(3)},
	}, child); err != nil {
		t.Fatalf("host Property Set with named indexes: %v", err)
	}
	row, err := instance.ReadMember("storedRow")
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := row.Int64(); got != 3 {
		t.Fatalf("stored row = %d, want 3", got)
	}
	column, err := instance.ReadMember("storedColumn")
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := column.Int64(); got != 8 {
		t.Fatalf("stored column = %d, want 8", got)
	}
	stored, err := instance.ReadMember("storedValue")
	if err != nil {
		t.Fatal(err)
	}
	storedObject, err := stored.Object()
	if err != nil {
		t.Fatal(err)
	}
	childObject, err := child.Object()
	if err != nil {
		t.Fatal(err)
	}
	if storedObject != childObject {
		t.Fatalf("stored object identity = %p, want %p", storedObject, childObject)
	}
}

func TestHostIndexedPropertySetPreflightsNamedIndexArguments(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	longType := &ast.TypeReference{Name: "Long"}
	objectType := &ast.TypeReference{Name: "Object"}
	classModule := &ast.Module{
		Name: "NamedHostIndexedPropertyPreflight",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Kind: ast.PropertySetProcedure,
				Name: "Cell",
				Parameters: []*ast.Parameter{
					{Name: "row", Type: longType, Passing: ast.ByVal},
					{Name: "column", Type: longType, Passing: ast.ByVal},
					{Name: "newValue", Type: objectType, Passing: ast.ByVal},
				},
				Body: parseStatementsForContext(""),
			},
		},
	}
	if err := ctx.RegisterClassModule(classModule); err != nil {
		t.Fatal(err)
	}
	value, err := ctx.Evaluate(parseExpressionForContext("New NamedHostIndexedPropertyPreflight"))
	if err != nil {
		t.Fatal(err)
	}
	object, err := value.Object()
	if err != nil {
		t.Fatal(err)
	}
	instance := object.(*classInstance)
	cases := []struct {
		name string
		args []runtime.NamedArgument
		want error
	}{
		{
			name: "unknown name",
			args: []runtime.NamedArgument{{Name: "missing", Value: runtime.Long(1)}},
			want: runtime.ErrNamedArgumentNotFound,
		},
		{
			name: "duplicate name case insensitive",
			args: []runtime.NamedArgument{{Name: "row", Value: runtime.Long(1)}, {Name: "ROW", Value: runtime.Long(2)}, {Name: "column", Value: runtime.Long(3)}},
			want: runtime.ErrWrongNumberOfArguments,
		},
		{
			name: "positional after named",
			args: []runtime.NamedArgument{{Name: "row", Value: runtime.Long(1)}, {Value: runtime.Long(2)}},
			want: runtime.ErrWrongNumberOfArguments,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := instance.SetMemberWithNamedArguments("Cell", tc.args, runtime.ObjectValue(&testHostObject{}))
			if !errors.Is(err, tc.want) {
				t.Fatalf("error = %v, want %v", err, tc.want)
			}
		})
	}
}


func TestHostIndexedPropertyLetSupportsNamedIndexArguments(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	longType := &ast.TypeReference{Name: "Long"}
	module := &ast.Module{
		Name: "NamedHostIndexedPropertyLet",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{
				{Name: "storedRow", Type: longType},
				{Name: "storedColumn", Type: longType},
				{Name: "storedValue", Type: longType},
			}},
			&ast.ProcedureDeclaration{
				Kind: ast.PropertyLetProcedure,
				Name: "Cell",
				Parameters: []*ast.Parameter{
					{Name: "row", Type: longType, Passing: ast.ByVal},
					{Name: "column", Type: longType, Passing: ast.ByVal},
					{Name: "newValue", Type: longType, Passing: ast.ByVal},
				},
				Body: parseStatementsForContext("storedRow = row\nstoredColumn = column\nstoredValue = newValue"),
			},
		},
	}
	if err := ctx.RegisterClassModule(module); err != nil {
		t.Fatal(err)
	}
	value, err := ctx.Evaluate(parseExpressionForContext("New NamedHostIndexedPropertyLet"))
	if err != nil {
		t.Fatal(err)
	}
	object, err := value.Object()
	if err != nil {
		t.Fatal(err)
	}
	instance := object.(*classInstance)
	if err := instance.LetMemberWithNamedArguments("Cell", []runtime.NamedArgument{
		{Name: "COLUMN", Value: runtime.Long(8)},
		{Name: "Row", Value: runtime.Long(3)},
	}, runtime.Long(91)); err != nil {
		t.Fatalf("host Property Let with named indexes: %v", err)
	}
	for _, check := range []struct {
		name string
		want int64
	}{{"storedRow", 3}, {"storedColumn", 8}, {"storedValue", 91}} {
		got, readErr := instance.ReadMember(check.name)
		if readErr != nil {
			t.Fatal(readErr)
		}
		if number, _ := got.Int64(); number != check.want {
			t.Fatalf("%s = %d, want %d", check.name, number, check.want)
		}
	}
}

func TestHostIndexedPropertyLetPreflightsNamedIndexArguments(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	longType := &ast.TypeReference{Name: "Long"}
	module := &ast.Module{
		Name: "NamedHostIndexedPropertyLetPreflight",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Kind: ast.PropertyLetProcedure,
				Name: "Cell",
				Parameters: []*ast.Parameter{
					{Name: "row", Type: longType, Passing: ast.ByVal},
					{Name: "column", Type: longType, Passing: ast.ByVal},
					{Name: "newValue", Type: longType, Passing: ast.ByVal},
				},
				Body: parseStatementsForContext(""),
			},
		},
	}
	if err := ctx.RegisterClassModule(module); err != nil {
		t.Fatal(err)
	}
	value, err := ctx.Evaluate(parseExpressionForContext("New NamedHostIndexedPropertyLetPreflight"))
	if err != nil {
		t.Fatal(err)
	}
	object, err := value.Object()
	if err != nil {
		t.Fatal(err)
	}
	instance := object.(*classInstance)
	cases := []struct {
		name string
		args []runtime.NamedArgument
		want error
	}{
		{name: "unknown name", args: []runtime.NamedArgument{{Name: "missing", Value: runtime.Long(1)}}, want: runtime.ErrNamedArgumentNotFound},
		{name: "duplicate case insensitive", args: []runtime.NamedArgument{{Name: "row", Value: runtime.Long(1)}, {Name: "ROW", Value: runtime.Long(2)}, {Name: "column", Value: runtime.Long(3)}}, want: runtime.ErrWrongNumberOfArguments},
		{name: "positional after named", args: []runtime.NamedArgument{{Name: "row", Value: runtime.Long(1)}, {Value: runtime.Long(2)}}, want: runtime.ErrWrongNumberOfArguments},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := instance.LetMemberWithNamedArguments("Cell", tc.args, runtime.Long(9))
			if !errors.Is(err, tc.want) {
				t.Fatalf("error = %v, want %v", err, tc.want)
			}
		})
	}
}


type testHostArgumentReference struct {
	value    runtime.Variant
	reads    int
	writes   int
	readErr  error
	writeErr error
}

func (r *testHostArgumentReference) Read() (runtime.Variant, error) {
	r.reads++
	if r.readErr != nil {
		return runtime.Variant{}, r.readErr
	}
	return r.value.Clone(), nil
}

func (r *testHostArgumentReference) Write(value runtime.Variant) error {
	if r.writeErr != nil {
		return r.writeErr
	}
	r.value = value.Clone()
	r.writes++
	return nil
}

func hostTestClassInstance(t *testing.T, value runtime.Variant) *classInstance {
	t.Helper()
	object, err := value.Object()
	if err != nil { t.Fatal(err) }
	instance, ok := object.(*classInstance)
	if !ok { t.Fatalf("class object = %T, want *classInstance", object) }
	return instance
}

func TestHostPropertyLetByRefIndexWritesBackToCallerReference(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	longType := &ast.TypeReference{Name: "Long"}
	module := &ast.Module{
		Name: "HostByRefLetIndex", Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{{Name: "storedRow", Type: longType}}},
			&ast.ProcedureDeclaration{Kind: ast.PropertyLetProcedure, Name: "Cell",
				Parameters: []*ast.Parameter{
					{Name: "row", Type: longType, Passing: ast.ByRef},
					{Name: "newValue", Type: longType, Passing: ast.ByVal},
				},
				Body: parseStatementsForContext("row = row + 1\nstoredRow = row"),
			},
		},
	}
	if err := ctx.RegisterClassModule(module); err != nil { t.Fatal(err) }
	value, err := ctx.Evaluate(parseExpressionForContext("New HostByRefLetIndex"))
	if err != nil { t.Fatal(err) }
	instance := hostTestClassInstance(t, value)
	ref := &testHostArgumentReference{value: runtime.Long(10)}
	if err := instance.LetMemberWithNamedArguments("Cell", []runtime.NamedArgument{
		{Name: "row", Value: runtime.Long(10), Reference: ref},
	}, runtime.Long(77)); err != nil { t.Fatalf("Property Let with ByRef index: %v", err) }
	if got, _ := ref.value.Int64(); got != 11 || ref.writes != 1 {
		t.Fatalf("caller reference = %d after %d writes, want 11 after one write", got, ref.writes)
	}
	stored, err := instance.ReadMember("storedRow")
	if err != nil { t.Fatal(err) }
	if got, _ := stored.Int64(); got != 11 { t.Fatalf("storedRow = %d, want 11", got) }
}

func TestHostPropertySetByRefIndexWritesBackToCallerReference(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	longType := &ast.TypeReference{Name: "Long"}
	objectType := &ast.TypeReference{Name: "Object"}
	module := &ast.Module{
		Name: "HostByRefSetIndex", Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{
				{Name: "storedRow", Type: longType}, {Name: "storedObject", Type: objectType},
			}},
			&ast.ProcedureDeclaration{Kind: ast.PropertySetProcedure, Name: "Cell",
				Parameters: []*ast.Parameter{
					{Name: "row", Type: longType, Passing: ast.ByRef},
					{Name: "newValue", Type: objectType, Passing: ast.ByVal},
				},
				Body: parseStatementsForContext("row = row + 1\nstoredRow = row\nSet storedObject = newValue"),
			},
		},
	}
	if err := ctx.RegisterClassModule(module); err != nil { t.Fatal(err) }
	value, err := ctx.Evaluate(parseExpressionForContext("New HostByRefSetIndex"))
	if err != nil { t.Fatal(err) }
	instance := hostTestClassInstance(t, value)
	ref := &testHostArgumentReference{value: runtime.Long(4)}
	child := runtime.ObjectValue(&testHostObject{})
	if err := instance.SetMemberWithNamedArguments("Cell", []runtime.NamedArgument{
		{Name: "row", Value: runtime.Long(4), Reference: ref},
	}, child); err != nil { t.Fatalf("Property Set with ByRef index: %v", err) }
	if got, _ := ref.value.Int64(); got != 5 || ref.writes != 1 {
		t.Fatalf("caller reference = %d after %d writes, want 5 after one write", got, ref.writes)
	}
	stored, err := instance.ReadMember("storedRow")
	if err != nil { t.Fatal(err) }
	if got, _ := stored.Int64(); got != 5 { t.Fatalf("storedRow = %d, want 5", got) }
	storedObject, err := instance.ReadMember("storedObject")
	if err != nil { t.Fatal(err) }
	gotObject, err := storedObject.Object()
	if err != nil { t.Fatal(err) }
	wantObject, _ := child.Object()
	if gotObject != wantObject { t.Fatal("Property Set value object identity was not preserved") }
}

func TestHostPropertyByValIndexDoesNotWriteCallerReference(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	longType := &ast.TypeReference{Name: "Long"}
	module := &ast.Module{
		Name: "HostByValIndex", Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{{Name: "storedRow", Type: longType}}},
			&ast.ProcedureDeclaration{Kind: ast.PropertyLetProcedure, Name: "Cell",
				Parameters: []*ast.Parameter{
					{Name: "row", Type: longType, Passing: ast.ByVal},
					{Name: "newValue", Type: longType, Passing: ast.ByVal},
				},
				Body: parseStatementsForContext("row = row + 1\nstoredRow = row"),
			},
		},
	}
	if err := ctx.RegisterClassModule(module); err != nil { t.Fatal(err) }
	value, err := ctx.Evaluate(parseExpressionForContext("New HostByValIndex"))
	if err != nil { t.Fatal(err) }
	instance := hostTestClassInstance(t, value)
	ref := &testHostArgumentReference{value: runtime.Long(6)}
	if err := instance.LetMemberWithNamedArguments("Cell", []runtime.NamedArgument{
		{Name: "row", Value: runtime.Long(6), Reference: ref},
	}, runtime.Long(0)); err != nil { t.Fatalf("Property Let with ByVal index: %v", err) }
	if got, _ := ref.value.Int64(); got != 6 || ref.writes != 0 || ref.reads != 0 {
		t.Fatalf("ByVal caller reference = %d after %d reads and %d writes, want 6 and no reference access", got, ref.reads, ref.writes)
	}
}


func TestHostPropertyGetSupportsNamedByRefIndexArguments(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	longType := &ast.TypeReference{Name: "Long"}
	module := &ast.Module{
		Name: "HostNamedByRefGetter", Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Kind: ast.PropertyGetProcedure, Name: "Cell", ReturnType: longType,
				Parameters: []*ast.Parameter{
					{Name: "row", Type: longType, Passing: ast.ByRef},
					{Name: "column", Type: longType, Passing: ast.ByVal},
				},
				Body: parseStatementsForContext("row = row + column\nCell = row"),
			},
		},
	}
	if err := ctx.RegisterClassModule(module); err != nil { t.Fatal(err) }
	value, err := ctx.Evaluate(parseExpressionForContext("New HostNamedByRefGetter"))
	if err != nil { t.Fatal(err) }
	instance := hostTestClassInstance(t, value)
	ref := &testHostArgumentReference{value: runtime.Long(10)}
	got, updated, err := instance.ReadMemberWithNamedArguments("Cell", []runtime.NamedArgument{
		{Name: "COLUMN", Value: runtime.Long(3)},
		{Name: "Row", Value: runtime.Long(10), Reference: ref},
	})
	if err != nil { t.Fatalf("named Property Get: %v", err) }
	if number, _ := got.Int64(); number != 13 { t.Fatalf("getter result = %d, want 13", number) }
	if ref.reads != 1 { t.Fatalf("ByRef reference read %d times, want exactly once", ref.reads) }
	if number, _ := ref.value.Int64(); number != 13 || ref.writes != 1 {
		t.Fatalf("ByRef reference = %d after %d writes, want 13 after one write", number, ref.writes)
	}
	if len(updated) != 2 { t.Fatalf("updated arguments = %d, want 2", len(updated)) }
	if number, _ := updated[1].Value.Int64(); number != 13 {
		t.Fatalf("updated ByRef argument = %d, want 13", number)
	}
}


func TestHostPropertyGetByRefWriteFailureRollsBackEarlierReferences(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	longType := &ast.TypeReference{Name: "Long"}
	module := &ast.Module{
		Name: "HostByRefRollbackGetter", Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{Kind: ast.PropertyGetProcedure, Name: "Cell", ReturnType: longType,
				Parameters: []*ast.Parameter{
					{Name: "row", Type: longType, Passing: ast.ByRef},
					{Name: "column", Type: longType, Passing: ast.ByRef},
				},
				Body: parseStatementsForContext("row = row + 1\ncolumn = column + 1\nCell = row + column"),
			},
		},
	}
	if err := ctx.RegisterClassModule(module); err != nil { t.Fatal(err) }
	value, err := ctx.Evaluate(parseExpressionForContext("New HostByRefRollbackGetter"))
	if err != nil { t.Fatal(err) }
	instance := hostTestClassInstance(t, value)
	first := &testHostArgumentReference{value: runtime.Long(10)}
	second := &testHostArgumentReference{value: runtime.Long(20), writeErr: errors.New("host storage unavailable")}
	_, _, err = instance.ReadMemberWithNamedArguments("Cell", []runtime.NamedArgument{
		{Name: "row", Value: runtime.Long(10), Reference: first},
		{Name: "column", Value: runtime.Long(20), Reference: second},
	})
	if err == nil { t.Fatal("expected ByRef commit failure") }
	if got, _ := first.value.Int64(); got != 10 || first.writes != 2 {
		t.Fatalf("first reference = %d after %d writes, want restored value 10 after commit and rollback", got, first.writes)
	}
	if got, _ := second.value.Int64(); got != 20 {
		t.Fatalf("failing reference changed to %d, want 20", got)
	}
}


func TestHostPropertyGetByRefReadFailureDoesNotInvokeProcedure(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	longType := &ast.TypeReference{Name: "Long"}
	module := &ast.Module{
		Name: "HostByRefReadFailure", Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{{Name: "calls", Type: longType}}},
			&ast.ProcedureDeclaration{Kind: ast.PropertyGetProcedure, Name: "Cell", ReturnType: longType,
				Parameters: []*ast.Parameter{{Name: "row", Type: longType, Passing: ast.ByRef}},
				Body: parseStatementsForContext("calls = calls + 1\nrow = row + 1\nCell = row"),
			},
		},
	}
	if err := ctx.RegisterClassModule(module); err != nil { t.Fatal(err) }
	value, err := ctx.Evaluate(parseExpressionForContext("New HostByRefReadFailure"))
	if err != nil { t.Fatal(err) }
	instance := hostTestClassInstance(t, value)
	ref := &testHostArgumentReference{value: runtime.Long(8), readErr: errors.New("reference is no longer valid")}
	_, _, err = instance.ReadMemberWithNamedArguments("Cell", []runtime.NamedArgument{
		{Name: "row", Value: runtime.Long(8), Reference: ref},
	})
	if err == nil { t.Fatal("expected reference read failure") }
	if ref.reads != 1 || ref.writes != 0 { t.Fatalf("reference accessed %d times for read and %d writes", ref.reads, ref.writes) }
	calls, err := instance.ReadMember("calls")
	if err != nil { t.Fatal(err) }
	if got, _ := calls.Int64(); got != 0 { t.Fatalf("procedure ran %d times after failed reference read", got) }
}


func TestHostPropertyGetByRefUsesLiveReferenceBeforeArgumentBinding(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	longType := &ast.TypeReference{Name: "Long"}
	module := &ast.Module{
		Name: "HostByRefLiveSnapshot", Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{Kind: ast.PropertyGetProcedure, Name: "Cell", ReturnType: longType,
				Parameters: []*ast.Parameter{{Name: "row", Type: longType, Passing: ast.ByRef}},
				Body: parseStatementsForContext("row = row + 2\nCell = row"),
			},
		},
	}
	if err := ctx.RegisterClassModule(module); err != nil { t.Fatal(err) }
	value, err := ctx.Evaluate(parseExpressionForContext("New HostByRefLiveSnapshot"))
	if err != nil { t.Fatal(err) }
	instance := hostTestClassInstance(t, value)
	ref := &testHostArgumentReference{value: runtime.Long(9)}
	got, _, err := instance.ReadMemberWithNamedArguments("Cell", []runtime.NamedArgument{
		{Name: "row", Value: runtime.String("stale adapter snapshot"), Reference: ref},
	})
	if err != nil { t.Fatalf("Property Get with live ByRef value: %v", err) }
	if number, _ := got.Int64(); number != 11 { t.Fatalf("getter result = %d, want 11", number) }
	if number, _ := ref.value.Int64(); number != 11 || ref.reads != 1 || ref.writes != 1 {
		t.Fatalf("reference = %d after %d reads and %d writes, want 11 after one read and one write", number, ref.reads, ref.writes)
	}
}
