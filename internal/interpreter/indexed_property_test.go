package interpreter

import (
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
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
func TestPropertyAccessorOptionalAndParamArrayRules(t *testing.T) {
	longType := &ast.TypeReference{Name: "Long"}
	variantType := &ast.TypeReference{Name: "Variant", IsVariant: true}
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
			name: "Property Get ParamArray is valid",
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
					{Name: "indexes", Type: variantType, ParamArray: true},
					{Name: "value", Type: longType, Passing: ast.ByVal},
				},
				Body: parseStatementsForContext(""),
			}}, wantError: true,
		},
		{
			name: "Property Set Optional value is invalid",
			declarations: []*ast.ProcedureDeclaration{{
				Kind: ast.PropertySetProcedure, Name: "Item",
				Parameters: []*ast.Parameter{{Name: "value", Type: &ast.TypeReference{Name: "Object", IsObject: true}, Optional: true}},
				Body: parseStatementsForContext(""),
			}}, wantError: true,
		},
		{
			name: "Property Set ParamArray value is invalid",
			declarations: []*ast.ProcedureDeclaration{{
				Kind: ast.PropertySetProcedure, Name: "Item",
				Parameters: []*ast.Parameter{{Name: "values", Type: variantType, ParamArray: true}},
				Body: parseStatementsForContext(""),
			}}, wantError: true,
		},
		{
			name: "matching Optional Get and Let index is valid",
			declarations: []*ast.ProcedureDeclaration{
				{
					Kind: ast.PropertyGetProcedure, Name: "Item",
					Parameters: []*ast.Parameter{{Name: "index", Type: longType, Passing: ast.ByVal, Optional: true, Default: parseExpressionForContext("0")}},
					ReturnType: longType, Body: parseStatementsForContext("Item = 0"),
				},
				{
					Kind: ast.PropertyLetProcedure, Name: "Item",
					Parameters: []*ast.Parameter{
						{Name: "index", Type: longType, Passing: ast.ByVal, Optional: true, Default: parseExpressionForContext("0")},
						{Name: "value", Type: longType, Passing: ast.ByVal},
					},
					Body: parseStatementsForContext(""),
				},
			},
		},
		{
			name: "Optional Get and required Let index mismatch is invalid",
			declarations: []*ast.ProcedureDeclaration{
				{
					Kind: ast.PropertyGetProcedure, Name: "Item",
					Parameters: []*ast.Parameter{{Name: "index", Type: longType, Passing: ast.ByVal, Optional: true, Default: parseExpressionForContext("0")}},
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
			}, wantError: true,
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
				t.Fatalf("valid property argument signature rejected: %v", err)
			}
		})
	}
}

// TestIndexedPropertyOptionalIndexCanBeOmitted exercises Optional index
// binding through both Property Get and Property Let invocation paths.
func TestIndexedPropertyOptionalIndexCanBeOmitted(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	longType := &ast.TypeReference{Name: "Long"}
	optionalIndex := func() *ast.Parameter {
		return &ast.Parameter{
			Name: "index", Type: longType, Passing: ast.ByVal,
			Optional: true, Default: parseExpressionForContext("0"),
		}
	}
	classModule := &ast.Module{
		Name: "OptionalIndexedProperty",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{{Name: "mValue", Type: longType}}},
			&ast.ProcedureDeclaration{
				Kind: ast.PropertyGetProcedure, Name: "Item",
				Parameters: []*ast.Parameter{optionalIndex()},
				ReturnType: longType, Body: parseStatementsForContext("Item = mValue"),
			},
			&ast.ProcedureDeclaration{
				Kind: ast.PropertyLetProcedure, Name: "Item",
				Parameters: []*ast.Parameter{
					optionalIndex(),
					{Name: "value", Type: longType, Passing: ast.ByVal},
				},
				Body: parseStatementsForContext("mValue = value"),
			},
		},
	}
	if err := ctx.RegisterClassModule(classModule); err != nil {
		t.Fatalf("register Optional indexed property: %v", err)
	}
	instance, err := ctx.Evaluate(parseExpressionForContext("New OptionalIndexedProperty"))
	if err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("item", instance); err != nil {
		t.Fatal(err)
	}
	if err := ctx.Execute(parseStatementsForContext("item.Item = 41")); err != nil {
		t.Fatalf("assign property while omitting Optional index: %v", err)
	}
	got, err := ctx.Evaluate(parseExpressionForContext("item.Item"))
	if err != nil {
		t.Fatalf("read property while omitting Optional index: %v", err)
	}
	if value, _ := got.Int64(); value != 41 {
		t.Fatalf("item.Item = %d, want 41", value)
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
			name: "parameter name differs",
			getterIndex: &ast.Parameter{Name: "row", Type: longType, Passing: ast.ByRef},
			setterIndex: &ast.Parameter{Name: "column", Type: longType, Passing: ast.ByRef},
			setterAccess: ast.PublicAccess, wantError: true,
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
