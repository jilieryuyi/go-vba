package interpreter

import (
"errors"
"github.com/jilieryuyi/go-vba/internal/ast"
"github.com/jilieryuyi/go-vba/internal/runtime"
"github.com/jilieryuyi/go-vba/internal/semantic"
"github.com/jilieryuyi/go-vba/internal/token"
"testing"
)

func TestImplementsInterfaceViewDispatchAndIdentity(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	longType := &ast.TypeReference{Name: "Long"}
	for _, name := range []string{"IReader", "IWriter"} {
		contract := &ast.Module{
			Name: name, Kind: ast.ClassModule,
			Declarations: []ast.Declaration{&ast.ProcedureDeclaration{
				Access: ast.PublicAccess, Kind: ast.FunctionProcedure, Name: "Read",
				ReturnType: longType,
				Parameters: []*ast.Parameter{{Name: "offset", Type: longType, Passing: ast.ByVal}},
			}},
		}
		if err := ctx.RegisterClassModule(contract); err != nil {
			t.Fatal(err)
		}
	}
	implementation := &ast.Module{
		Name: "MultiReader", Kind: ast.ClassModule,
		Implements: []string{"IReader", "IWriter"},
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Access: ast.PrivateAccess, Kind: ast.FunctionProcedure, Name: "_IReader_Read",
				ReturnType: longType, Parameters: []*ast.Parameter{{Name: "offset", Type: longType, Passing: ast.ByVal}},
				Body: parseStatementsForContext("_IReader_Read = offset + 1"),
			},
			&ast.ProcedureDeclaration{
				Access: ast.PrivateAccess, Kind: ast.FunctionProcedure, Name: "_IWriter_Read",
				ReturnType: longType, Parameters: []*ast.Parameter{{Name: "offset", Type: longType, Passing: ast.ByVal}},
				Body: parseStatementsForContext("_IWriter_Read = offset + 100"),
			},
		},
	}
	if err := ctx.RegisterClassModule(implementation); err != nil {
		t.Fatal(err)
	}
	source := "Dim concrete As MultiReader\nDim reader As IReader\nDim writer As IWriter\nSet concrete = New MultiReader\nSet reader = concrete\nSet writer = concrete"
	if err := ctx.Execute(parseStatementsForContext(source)); err != nil {
		t.Fatal(err)
	}
	readerValue, err := ctx.Evaluate(parseExpressionForContext("reader.Read(2)"))
	if err != nil {
		t.Fatalf("IReader dispatch: %v", err)
	}
	if got, _ := readerValue.Int64(); got != 3 {
		t.Fatalf("reader.Read(2) = %d, want 3", got)
	}
	writerValue, err := ctx.Evaluate(parseExpressionForContext("writer.Read(2)"))
	if err != nil {
		t.Fatalf("IWriter dispatch: %v", err)
	}
	if got, _ := writerValue.Int64(); got != 102 {
		t.Fatalf("writer.Read(2) = %d, want 102", got)
	}
	identity, err := ctx.Evaluate(parseExpressionForContext("concrete Is reader"))
	if err != nil {
		t.Fatalf("interface view identity: %v", err)
	}
	if got, _ := identity.Bool(); !got {
		t.Fatal("concrete Is reader = False, want True")
	}
	if err := ctx.Execute(parseStatementsForContext("Set concrete = reader")); err != nil {
		t.Fatalf("assign interface view back to concrete type: %v", err)
	}
	concreteValue, err := ctx.Variables.Get("concrete")
	if err != nil {
		t.Fatal(err)
	}
	concreteObject, err := concreteValue.Object()
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := concreteObject.(*classInstance); !ok {
		t.Fatalf("concrete typed variable stores %T, want *classInstance", concreteObject)
	}

	// Recasting one interface view to another must preserve the concrete
	// instance while changing the statically selected interface contract.
	if err := ctx.Execute(parseStatementsForContext("Set writer = reader")); err != nil {
		t.Fatalf("assign IReader view to IWriter: %v", err)
	}
	writerValue, err = ctx.Evaluate(parseExpressionForContext("writer.Read(2)"))
	if err != nil {
		t.Fatalf("dispatch after interface-to-interface conversion: %v", err)
	}
	if got, _ := writerValue.Int64(); got != 102 {
		t.Fatalf("writer.Read(2) after conversion = %d, want 102", got)
	}
	identity, err = ctx.Evaluate(parseExpressionForContext("reader Is writer"))
	if err != nil {
		t.Fatalf("identity after interface conversion: %v", err)
	}
	if got, _ := identity.Bool(); !got {
		t.Fatal("reader Is writer = False after interface conversion, want True")
	}
}

func TestImplementsInterfaceViewPropertyGetAndLet(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	longType := &ast.TypeReference{Name: "Long"}
	contract := &ast.Module{
		Name: "IValue", Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{Access: ast.PublicAccess, Kind: ast.PropertyGetProcedure, Name: "Value", ReturnType: longType},
			&ast.ProcedureDeclaration{
				Access: ast.PublicAccess, Kind: ast.PropertyLetProcedure, Name: "Value",
				Parameters: []*ast.Parameter{{Name: "newValue", Type: longType, Passing: ast.ByVal}},
			},
		},
	}
	if err := ctx.RegisterClassModule(contract); err != nil {
		t.Fatal(err)
	}
	implementation := &ast.Module{
		Name: "ValueStore", Kind: ast.ClassModule, Implements: []string{"IValue"},
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{{Name: "mValue", Type: longType}}},
			&ast.ProcedureDeclaration{
				Access: ast.PrivateAccess, Kind: ast.PropertyGetProcedure, Name: "_IValue_Value", ReturnType: longType,
				Body: parseStatementsForContext("_IValue_Value = mValue"),
			},
			&ast.ProcedureDeclaration{
				Access: ast.PrivateAccess, Kind: ast.PropertyLetProcedure, Name: "_IValue_Value",
				Parameters: []*ast.Parameter{{Name: "newValue", Type: longType, Passing: ast.ByVal}},
				Body:       parseStatementsForContext("mValue = newValue"),
			},
		},
	}
	if err := ctx.RegisterClassModule(implementation); err != nil {
		t.Fatal(err)
	}
	source := "Dim item As IValue\nSet item = New ValueStore\nitem.Value = 37"
	if err := ctx.Execute(parseStatementsForContext(source)); err != nil {
		t.Fatal(err)
	}
	value, err := ctx.Evaluate(parseExpressionForContext("item.Value"))
	if err != nil {
		t.Fatalf("interface Property Get: %v", err)
	}
	if got, _ := value.Int64(); got != 37 {
		t.Fatalf("item.Value = %d, want 37", got)
	}
}

func TestImplementsInterfaceViewPreservesNamedByRefArguments(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	longType := &ast.TypeReference{Name: "Long"}
	contract := &ast.Module{
		Name: "IAdjuster", Kind: ast.ClassModule,
		Declarations: []ast.Declaration{&ast.ProcedureDeclaration{
			Access: ast.PublicAccess, Kind: ast.SubProcedure, Name: "Adjust",
			Parameters: []*ast.Parameter{{Name: "amount", Type: longType, Passing: ast.ByRef}},
		}},
	}
	if err := ctx.RegisterClassModule(contract); err != nil {
		t.Fatal(err)
	}
	implementation := &ast.Module{
		Name: "Adjuster", Kind: ast.ClassModule, Implements: []string{"IAdjuster"},
		Declarations: []ast.Declaration{&ast.ProcedureDeclaration{
			Access: ast.PrivateAccess, Kind: ast.SubProcedure, Name: "_IAdjuster_Adjust",
			Parameters: []*ast.Parameter{{Name: "current", Type: longType, Passing: ast.ByRef}},
			Body:       parseStatementsForContext("current = current + 5"),
		}},
	}
	if err := ctx.RegisterClassModule(implementation); err != nil {
		t.Fatal(err)
	}
	source := "Dim item As IAdjuster\nDim number As Long\nSet item = New Adjuster\nnumber = 10\nitem.Adjust amount:=number"
	if err := ctx.Execute(parseStatementsForContext(source)); err != nil {
		t.Fatal(err)
	}
	value, err := ctx.Variables.Get("number")
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := value.Int64(); got != 15 {
		t.Fatalf("ByRef named argument = %d, want 15", got)
	}
}

func TestImplementsInterfaceViewIndexedPropertyLetAndGet(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	longType := &ast.TypeReference{Name: "Long"}
	contract := &ast.Module{
		Name: "IIndexed", Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Access: ast.PublicAccess, Kind: ast.PropertyGetProcedure, Name: "Item", ReturnType: longType,
				Parameters: []*ast.Parameter{{Name: "index", Type: longType, Passing: ast.ByVal}},
			},
			&ast.ProcedureDeclaration{
				Access: ast.PublicAccess, Kind: ast.PropertyLetProcedure, Name: "Item",
				Parameters: []*ast.Parameter{
					{Name: "index", Type: longType, Passing: ast.ByVal},
					{Name: "newValue", Type: longType, Passing: ast.ByVal},
				},
			},
		},
	}
	if err := ctx.RegisterClassModule(contract); err != nil {
		t.Fatal(err)
	}
	implementation := &ast.Module{
		Name: "IndexedStore", Kind: ast.ClassModule, Implements: []string{"IIndexed"},
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{{Name: "mValue", Type: longType}}},
			&ast.ProcedureDeclaration{
				Access: ast.PrivateAccess, Kind: ast.PropertyGetProcedure, Name: "_IIndexed_Item", ReturnType: longType,
				Parameters: []*ast.Parameter{{Name: "position", Type: longType, Passing: ast.ByVal}},
				Body:       parseStatementsForContext("_IIndexed_Item = mValue"),
			},
			&ast.ProcedureDeclaration{
				Access: ast.PrivateAccess, Kind: ast.PropertyLetProcedure, Name: "_IIndexed_Item",
				Parameters: []*ast.Parameter{
					{Name: "position", Type: longType, Passing: ast.ByVal},
					{Name: "stored", Type: longType, Passing: ast.ByVal},
				},
				Body: parseStatementsForContext("mValue = stored"),
			},
		},
	}
	if err := ctx.RegisterClassModule(implementation); err != nil {
		t.Fatal(err)
	}
	source := "Dim item As IIndexed\nSet item = New IndexedStore\nitem.Item(index:=2) = 64"
	if err := ctx.Execute(parseStatementsForContext(source)); err != nil {
		t.Fatal(err)
	}
	value, err := ctx.Evaluate(parseExpressionForContext("item.Item(index:=2)"))
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := value.Int64(); got != 64 {
		t.Fatalf("indexed interface property = %d, want 64", got)
	}
}

func TestImplementsInterfaceViewDefaultIndexedMember(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	longType := &ast.TypeReference{Name: "Long"}
	contract := &ast.Module{
		Name: "IIndexedDefault", Kind: ast.ClassModule,
		Attributes: []*ast.Attribute{{Name: "Item.VB_UserMemId", Value: parseExpressionForContext("0")}},
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Access: ast.PublicAccess, Kind: ast.PropertyGetProcedure, Name: "Item", ReturnType: longType,
				Parameters: []*ast.Parameter{{Name: "index", Type: longType, Passing: ast.ByVal}},
			},
			&ast.ProcedureDeclaration{
				Access: ast.PublicAccess, Kind: ast.PropertyLetProcedure, Name: "Item",
				Parameters: []*ast.Parameter{
					{Name: "index", Type: longType, Passing: ast.ByVal},
					{Name: "newValue", Type: longType, Passing: ast.ByVal},
				},
			},
		},
	}
	if err := ctx.RegisterClassModule(contract); err != nil {
		t.Fatal(err)
	}
	implementation := &ast.Module{
		Name: "DefaultIndexedStore", Kind: ast.ClassModule, Implements: []string{"IIndexedDefault"},
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{{Name: "mValue", Type: longType}}},
			&ast.ProcedureDeclaration{
				Access: ast.PrivateAccess, Kind: ast.PropertyGetProcedure, Name: "_IIndexedDefault_Item", ReturnType: longType,
				Parameters: []*ast.Parameter{{Name: "position", Type: longType, Passing: ast.ByVal}},
				Body:       parseStatementsForContext("_IIndexedDefault_Item = mValue + position"),
			},
			&ast.ProcedureDeclaration{
				Access: ast.PrivateAccess, Kind: ast.PropertyLetProcedure, Name: "_IIndexedDefault_Item",
				Parameters: []*ast.Parameter{
					{Name: "position", Type: longType, Passing: ast.ByVal},
					{Name: "stored", Type: longType, Passing: ast.ByVal},
				},
				Body: parseStatementsForContext("mValue = stored - position"),
			},
		},
	}
	if err := ctx.RegisterClassModule(implementation); err != nil {
		t.Fatal(err)
	}
	source := "Dim item As IIndexedDefault\nSet item = New DefaultIndexedStore\nitem(3) = 40"
	if err := ctx.Execute(parseStatementsForContext(source)); err != nil {
		t.Fatal(err)
	}
	value, err := ctx.Evaluate(parseExpressionForContext("item(3)"))
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := value.Int64(); got != 40 {
		t.Fatalf("default interface member item(3) = %d, want 40", got)
	}
}

func TestImplementsInterfaceViewByValParameterKeepsStaticDispatch(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	longType := &ast.TypeReference{Name: "Long"}
	readerContract := &ast.Module{
		Name: "IReader", Kind: ast.ClassModule,
		Declarations: []ast.Declaration{&ast.ProcedureDeclaration{
			Access: ast.PublicAccess, Kind: ast.FunctionProcedure, Name: "Read",
			ReturnType: longType,
			Parameters: []*ast.Parameter{{Name: "offset", Type: longType, Passing: ast.ByVal}},
		}},
	}
	if err := ctx.RegisterClassModule(readerContract); err != nil {
		t.Fatal(err)
	}
	consumerContract := &ast.Module{
		Name: "IConsumer", Kind: ast.ClassModule,
		Declarations: []ast.Declaration{&ast.ProcedureDeclaration{
			Access: ast.PublicAccess, Kind: ast.FunctionProcedure, Name: "Consume",
			ReturnType: longType,
			Parameters: []*ast.Parameter{{Name: "reader", Type: &ast.TypeReference{Name: "IReader"}, Passing: ast.ByVal}},
		}},
	}
	if err := ctx.RegisterClassModule(consumerContract); err != nil {
		t.Fatal(err)
	}
	implementation := &ast.Module{
		Name: "ReaderConsumer", Kind: ast.ClassModule,
		Implements: []string{"IConsumer"},
		Declarations: []ast.Declaration{&ast.ProcedureDeclaration{
			Access: ast.PrivateAccess, Kind: ast.FunctionProcedure, Name: "_IConsumer_Consume",
			ReturnType: longType,
			Parameters: []*ast.Parameter{{Name: "source", Type: &ast.TypeReference{Name: "IReader"}, Passing: ast.ByVal}},
			Body:       parseStatementsForContext("_IConsumer_Consume = source.Read(4)"),
		}},
	}
	if err := ctx.RegisterClassModule(implementation); err != nil {
		t.Fatal(err)
	}
	readerImplementation := &ast.Module{
		Name: "ConcreteReader", Kind: ast.ClassModule,
		Implements: []string{"IReader"},
		Declarations: []ast.Declaration{&ast.ProcedureDeclaration{
			Access: ast.PrivateAccess, Kind: ast.FunctionProcedure, Name: "_IReader_Read",
			ReturnType: longType,
			Parameters: []*ast.Parameter{{Name: "position", Type: longType, Passing: ast.ByVal}},
			Body:       parseStatementsForContext("_IReader_Read = position + 20"),
		}},
	}
	if err := ctx.RegisterClassModule(readerImplementation); err != nil {
		t.Fatal(err)
	}
	source := "Dim reader As ConcreteReader\nDim consumer As IConsumer\nSet reader = New ConcreteReader\nSet consumer = New ReaderConsumer"
	if err := ctx.Execute(parseStatementsForContext(source)); err != nil {
		t.Fatal(err)
	}
	value, err := ctx.Evaluate(parseExpressionForContext("consumer.Consume(reader)"))
	if err != nil {
		t.Fatalf("interface ByVal parameter dispatch: %v", err)
	}
	if got, _ := value.Int64(); got != 24 {
		t.Fatalf("consumer.Consume(reader) = %d, want 24", got)
	}
}

func TestImplementsInterfaceFunctionReturnKeepsDeclaredView(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	longType := &ast.TypeReference{Name: "Long"}
	readerContract := &ast.Module{
		Name: "IReader", Kind: ast.ClassModule,
		Declarations: []ast.Declaration{&ast.ProcedureDeclaration{
			Access: ast.PublicAccess, Kind: ast.FunctionProcedure, Name: "Read",
			ReturnType: longType,
			Parameters: []*ast.Parameter{{Name: "offset", Type: longType, Passing: ast.ByVal}},
		}},
	}
	if err := ctx.RegisterClassModule(readerContract); err != nil {
		t.Fatal(err)
	}
	factoryContract := &ast.Module{
		Name: "IReaderFactory", Kind: ast.ClassModule,
		Declarations: []ast.Declaration{&ast.ProcedureDeclaration{
			Access: ast.PublicAccess, Kind: ast.FunctionProcedure, Name: "Create",
			ReturnType: &ast.TypeReference{Name: "IReader"},
		}},
	}
	if err := ctx.RegisterClassModule(factoryContract); err != nil {
		t.Fatal(err)
	}
	readerImplementation := &ast.Module{
		Name: "ConcreteReader", Kind: ast.ClassModule,
		Implements: []string{"IReader"},
		Declarations: []ast.Declaration{&ast.ProcedureDeclaration{
			Access: ast.PrivateAccess, Kind: ast.FunctionProcedure, Name: "_IReader_Read",
			ReturnType: longType,
			Parameters: []*ast.Parameter{{Name: "position", Type: longType, Passing: ast.ByVal}},
			Body:       parseStatementsForContext("_IReader_Read = position + 30"),
		}},
	}
	if err := ctx.RegisterClassModule(readerImplementation); err != nil {
		t.Fatal(err)
	}
	factoryImplementation := &ast.Module{
		Name: "ReaderFactory", Kind: ast.ClassModule,
		Implements: []string{"IReaderFactory"},
		Declarations: []ast.Declaration{&ast.ProcedureDeclaration{
			Access: ast.PrivateAccess, Kind: ast.FunctionProcedure, Name: "_IReaderFactory_Create",
			ReturnType: &ast.TypeReference{Name: "IReader"},
			Body:       parseStatementsForContext("Set _IReaderFactory_Create = New ConcreteReader"),
		}},
	}
	if err := ctx.RegisterClassModule(factoryImplementation); err != nil {
		t.Fatal(err)
	}
	source := "Dim factory As IReaderFactory\nDim reader As IReader\nSet factory = New ReaderFactory\nSet reader = factory.Create()"
	if err := ctx.Execute(parseStatementsForContext(source)); err != nil {
		t.Fatal(err)
	}
	value, err := ctx.Evaluate(parseExpressionForContext("reader.Read(2)"))
	if err != nil {
		t.Fatalf("interface Function return dispatch: %v", err)
	}
	if got, _ := value.Int64(); got != 32 {
		t.Fatalf("reader.Read(2) = %d, want 32", got)
	}
}

func TestSameProcedureSignatureIncludesFixedLengthStringWidth(t *testing.T) {
	makeProcedure := func(width string) *ast.ProcedureDeclaration {
		return &ast.ProcedureDeclaration{
			Kind: ast.SubProcedure,
			Name: "Write",
			Parameters: []*ast.Parameter{{
				Name: "value",
				Type: &ast.TypeReference{Name: "String", FixedLength: parseExpressionForContext(width)},
				Passing: ast.ByRef,
			}},
		}
	}
	if sameProcedureSignature(makeProcedure("3"), makeProcedure("4")) {
		t.Fatal("String * 3 and String * 4 must not satisfy the same interface signature")
	}
	if !sameProcedureSignature(makeProcedure("3"), makeProcedure("3")) {
		t.Fatal("identical fixed-length String declarations should match")
	}
}

func TestSameProcedureSignatureIncludesArrayShape(t *testing.T) {
	makeProcedure := func(dimensions int) *ast.ProcedureDeclaration {
		parameter := &ast.Parameter{
			Name: "values",
			Type: &ast.TypeReference{Name: "Long"},
			Passing: ast.ByRef,
			IsArray: true,
		}
		for i := 0; i < dimensions; i++ {
			parameter.Dimensions = append(parameter.Dimensions, &ast.ArrayBound{
				Lower: parseExpressionForContext("0"),
				Upper: parseExpressionForContext("10"),
			})
		}
		return &ast.ProcedureDeclaration{Kind: ast.SubProcedure, Name: "Process", Parameters: []*ast.Parameter{parameter}}
	}
	if sameProcedureSignature(makeProcedure(1), makeProcedure(2)) {
		t.Fatal("one-dimensional and two-dimensional array parameters must not match")
	}
	if !sameProcedureSignature(makeProcedure(1), makeProcedure(1)) {
		t.Fatal("identical array parameter shapes should match")
	}
}

func TestSameProcedureSignatureIncludesOptionalDefault(t *testing.T) {
	makeProcedure := func(defaultValue string) *ast.ProcedureDeclaration {
		return &ast.ProcedureDeclaration{
			Kind: ast.SubProcedure,
			Name: "Configure",
			Parameters: []*ast.Parameter{{
				Name: "mode",
				Type: &ast.TypeReference{Name: "Long"},
				Passing: ast.ByVal,
				Optional: true,
				Default: parseExpressionForContext(defaultValue),
			}},
		}
	}
	if sameProcedureSignature(makeProcedure("1"), makeProcedure("2")) {
		t.Fatal("Optional parameters with different defaults must not match")
	}
	if !sameProcedureSignature(makeProcedure("1"), makeProcedure("1")) {
		t.Fatal("identical Optional defaults should match")
	}
}

func TestSameProcedureSignatureKeepsStringLiteralDefaultCaseSensitive(t *testing.T) {
	makeProcedure := func(defaultValue string) *ast.ProcedureDeclaration {
		return &ast.ProcedureDeclaration{
			Kind: ast.SubProcedure,
			Name: "Configure",
			Parameters: []*ast.Parameter{{
				Name: "label",
				Type: &ast.TypeReference{Name: "String"},
				Passing: ast.ByVal,
				Optional: true,
				Default: parseExpressionForContext(defaultValue),
			}},
		}
	}
	if sameProcedureSignature(makeProcedure("\"Alpha\""), makeProcedure("\"alpha\"")) {
		t.Fatal("string literal defaults with different casing must not match")
	}
	if !sameProcedureSignature(makeProcedure("\"Alpha\""), makeProcedure("\"Alpha\"")) {
		t.Fatal("identical string literal defaults should match")
	}
}

func TestSameProcedureSignatureKeepsKeywordDefaultCaseInsensitive(t *testing.T) {
	makeProcedure := func(defaultValue string) *ast.ProcedureDeclaration {
		return &ast.ProcedureDeclaration{
			Kind: ast.SubProcedure,
			Name: "Configure",
			Parameters: []*ast.Parameter{{
				Name: "enabled",
				Type: &ast.TypeReference{Name: "Boolean"},
				Passing: ast.ByVal,
				Optional: true,
				Default: parseExpressionForContext(defaultValue),
			}},
		}
	}
	if !sameProcedureSignature(makeProcedure("True"), makeProcedure("TRUE")) {
		t.Fatal("VBA keyword defaults should compare case-insensitively")
	}
}

func TestSameExpressionCoversCompositeVBAExpressions(t *testing.T) {
	identifier := func(name string) ast.Expression {
		return &ast.IdentifierExpression{Name: name}
	}
	literal := func(value string) ast.Expression {
		return &ast.LiteralExpression{Token: token.Token{Kind: token.IntegerLiteral, Lexeme: value}}
	}
	tests := []struct {
		name string
		left ast.Expression
		right ast.Expression
		want bool
	}{
		{
			name: "call with named argument",
			left: &ast.CallExpression{Callee: identifier("Build"), Arguments: []*ast.Argument{{Name: "Count", Value: literal("3")}}},
			right: &ast.CallExpression{Callee: identifier("build"), Arguments: []*ast.Argument{{Name: "count", Value: literal("3")}}},
			want: true,
		},
		{
			name: "call argument value differs",
			left: &ast.CallExpression{Callee: identifier("Build"), Arguments: []*ast.Argument{{Name: "Count", Value: literal("3")}}},
			right: &ast.CallExpression{Callee: identifier("Build"), Arguments: []*ast.Argument{{Name: "Count", Value: literal("4")}}},
			want: false,
		},
		{
			name: "member access",
			left: &ast.MemberExpression{Receiver: identifier("item"), Name: "Value"},
			right: &ast.MemberExpression{Receiver: identifier("ITEM"), Name: "value"},
			want: true,
		},
		{
			name: "indexed expression",
			left: &ast.IndexExpression{Target: identifier("items"), Indices: []ast.Expression{literal("1"), literal("2")}},
			right: &ast.IndexExpression{Target: identifier("ITEMS"), Indices: []ast.Expression{literal("1"), literal("2")}},
			want: true,
		},
		{
			name: "new expression",
			left: &ast.NewExpression{TypeName: "Widget"},
			right: &ast.NewExpression{TypeName: "widget"},
			want: true,
		},
		{
			name: "missing expression",
			left: &ast.MissingExpression{},
			right: &ast.MissingExpression{},
			want: true,
		},
		{
			name: "case range",
			left: &ast.CaseTestExpression{Kind: ast.CaseRange, Value: literal("1"), Upper: literal("5")},
			right: &ast.CaseTestExpression{Kind: ast.CaseRange, Value: literal("1"), Upper: literal("5")},
			want: true,
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if got := sameExpression(test.left, test.right); got != test.want {
				t.Fatalf("sameExpression() = %v, want %v", got, test.want)
			}
		})
	}
}

func TestInterfaceViewSupportsNamedHostArgumentsAndByRefWriteBack(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	longType := &ast.TypeReference{Name: "Long"}
	contract := &ast.Module{
		Name: "IHostAdjuster", Kind: ast.ClassModule,
		Declarations: []ast.Declaration{&ast.ProcedureDeclaration{
			Access: ast.PublicAccess, Kind: ast.SubProcedure, Name: "Adjust",
			Parameters: []*ast.Parameter{
				{Name: "amount", Type: longType, Passing: ast.ByRef},
				{Name: "increment", Type: longType, Passing: ast.ByVal, Optional: true, Default: parseExpressionForContext("3")},
			},
		}},
	}
	if err := ctx.RegisterClassModule(contract); err != nil {
		t.Fatal(err)
	}
	implementation := &ast.Module{
		Name: "HostAdjuster", Kind: ast.ClassModule, Implements: []string{"IHostAdjuster"},
		Declarations: []ast.Declaration{&ast.ProcedureDeclaration{
			Access: ast.PrivateAccess, Kind: ast.SubProcedure, Name: "_IHostAdjuster_Adjust",
			Parameters: []*ast.Parameter{
				{Name: "target", Type: longType, Passing: ast.ByRef},
				{Name: "increment", Type: longType, Passing: ast.ByVal, Optional: true, Default: parseExpressionForContext("3")},
			},
			Body: parseStatementsForContext("target = target + increment"),
		}},
	}
	if err := ctx.RegisterClassModule(implementation); err != nil {
		t.Fatal(err)
	}
	if err := ctx.Execute(parseStatementsForContext("Dim item As IHostAdjuster\nSet item = New HostAdjuster")); err != nil {
		t.Fatal(err)
	}
	value, err := ctx.Variables.Get("item")
	if err != nil {
		t.Fatal(err)
	}
	object, err := value.Object()
	if err != nil {
		t.Fatal(err)
	}
	view, ok := object.(*classInterfaceView)
	if !ok {
		t.Fatalf("interface value type = %T, want *classInterfaceView", object)
	}

	input := []HostCallArgument{{Name: "amount", Value: runtime.Long(10)}}
	_, updated, err := view.InvokeMemberWithNamedArguments("Adjust", input)
	if err != nil {
		t.Fatalf("interface host invocation: %v", err)
	}
	if got, _ := updated[0].Value.Int64(); got != 13 {
		t.Fatalf("ByRef write-back = %d, want 13", got)
	}
	if got, _ := input[0].Value.Int64(); got != 10 {
		t.Fatalf("host input was mutated to %d, want original 10", got)
	}
	if _, _, err := view.InvokeMemberWithNamedArguments("Adjust", []HostCallArgument{
		{Name: "unknown", Value: runtime.Long(1)},
	}); err == nil {
		t.Fatal("unknown named interface method argument should be rejected")
	}
}

func TestInterfaceViewSupportsNamedHostPropertyLetArguments(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	longType := &ast.TypeReference{Name: "Long"}
	contract := &ast.Module{
		Name: "IHostIndexed", Kind: ast.ClassModule,
		Attributes: []*ast.Attribute{{Name: "Item.VB_UserMemId", Value: parseExpressionForContext("0")}},
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Access: ast.PublicAccess, Kind: ast.PropertyGetProcedure, Name: "Item",
				Parameters: []*ast.Parameter{{Name: "index", Type: longType, Passing: ast.ByRef, Optional: true, Default: parseExpressionForContext("1")}},
				ReturnType: longType,
			},
			&ast.ProcedureDeclaration{
				Access: ast.PublicAccess, Kind: ast.PropertyLetProcedure, Name: "Item",
				Parameters: []*ast.Parameter{
					{Name: "index", Type: longType, Passing: ast.ByRef, Optional: true, Default: parseExpressionForContext("1")},
					{Name: "newValue", Type: longType, Passing: ast.ByVal},
				},
			},
			&ast.ProcedureDeclaration{
				Access: ast.PublicAccess, Kind: ast.PropertyGetProcedure, Name: "Value",
				ReturnType: longType,
			},
		},
	}
	if err := ctx.RegisterClassModule(contract); err != nil {
		t.Fatal(err)
	}
	implementation := &ast.Module{
		Name: "HostIndexedStore", Kind: ast.ClassModule, Implements: []string{"IHostIndexed"},
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{{Name: "mValue", Type: longType}}},
			&ast.ProcedureDeclaration{
				Access: ast.PrivateAccess, Kind: ast.PropertyGetProcedure, Name: "_IHostIndexed_Item",
				Parameters: []*ast.Parameter{{Name: "slot", Type: longType, Passing: ast.ByRef, Optional: true, Default: parseExpressionForContext("1")}},
				ReturnType: longType, Body: parseStatementsForContext("_IHostIndexed_Item = mValue + slot"),
			},
			&ast.ProcedureDeclaration{
				Access: ast.PrivateAccess, Kind: ast.PropertyLetProcedure, Name: "_IHostIndexed_Item",
				Parameters: []*ast.Parameter{
					{Name: "slot", Type: longType, Passing: ast.ByRef, Optional: true, Default: parseExpressionForContext("1")},
					{Name: "stored", Type: longType, Passing: ast.ByVal},
				},
				Body: parseStatementsForContext("slot = slot + 1\nmValue = stored + slot"),
			},
			&ast.ProcedureDeclaration{
				Access: ast.PrivateAccess, Kind: ast.PropertyGetProcedure, Name: "_IHostIndexed_Value",
				ReturnType: longType, Body: parseStatementsForContext("_IHostIndexed_Value = mValue"),
			},
		},
	}
	if err := ctx.RegisterClassModule(implementation); err != nil {
		t.Fatal(err)
	}
	if err := ctx.Execute(parseStatementsForContext("Dim item As IHostIndexed\nSet item = New HostIndexedStore")); err != nil {
		t.Fatal(err)
	}
	value, err := ctx.Variables.Get("item")
	if err != nil {
		t.Fatal(err)
	}
	object, err := value.Object()
	if err != nil {
		t.Fatal(err)
	}
	view, ok := object.(*classInterfaceView)
	if !ok {
		t.Fatalf("interface value type = %T", object)
	}
	hostObject, err := HostObjectFromVariant(value)
	if err != nil {
		t.Fatalf("obtain HostObject contract: %v", err)
	}
	if hostObject.VBATypeName() != "HostIndexedStore" {
		t.Fatalf("HostObject VBA type = %q", hostObject.VBATypeName())
	}
	updated, err := hostObject.AssignDefaultPropertyWithNamedArguments([]HostCallArgument{
		{Name: "newValue", Value: runtime.Long(40)},
		{Name: "index", Value: runtime.Long(2)},
	}, ast.LetAssignment)
	if err != nil {
		t.Fatalf("named interface default Property Let: %v", err)
	}
	if number, _ := updated[1].Value.Int64(); number != 3 {
		t.Fatalf("ByRef index write-back = %d, want 3", number)
	}
	got, err := view.ReadMember("Value")
	if err != nil {
		t.Fatal(err)
	}
	if number, _ := got.Int64(); number != 43 {
		t.Fatalf("stored property value = %d, want 43", number)
	}
	if _, err := hostObject.AssignPropertyWithNamedArguments("Item", []HostCallArgument{
		{Name: "newValue", Value: runtime.Long(50)},
	}, ast.LetAssignment); err != nil {
		t.Fatalf("named interface Property Let with omitted Optional index: %v", err)
	}
	got, err = hostObject.ReadMember("Value")
	if err != nil {
		t.Fatal(err)
	}
	if number, _ := got.Int64(); number != 52 {
		t.Fatalf("stored property value with Optional default = %d, want 52", number)
	}
	if name, err := hostObject.DefaultMemberName(); err != nil || name != "Item" {
		t.Fatalf("interface default member = %q, err = %v; want Item", name, err)
	}
	defaultResult, _, err := hostObject.InvokeDefaultMemberWithNamedArguments([]HostCallArgument{
		{Name: "index", Value: runtime.Long(2)},
	})
	if err != nil {
		t.Fatalf("invoke interface default member: %v", err)
	}
	if number, _ := defaultResult.Int64(); number != 54 {
		t.Fatalf("interface default member result = %d, want 54", number)
	}
}

func TestImplementsInterfaceViewHostByRefAliasesShareOneCallerLocation(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	longType := &ast.TypeReference{Name: "Long"}
	contract := &ast.Module{
		Name: "IAliasMutator", Kind: ast.ClassModule,
		Declarations: []ast.Declaration{&ast.ProcedureDeclaration{
			Access: ast.PublicAccess, Kind: ast.SubProcedure, Name: "Mutate",
			Parameters: []*ast.Parameter{
				{Name: "leftValue", Type: longType, Passing: ast.ByRef},
				{Name: "rightValue", Type: longType, Passing: ast.ByRef},
			},
		}},
	}
	if err := ctx.RegisterClassModule(contract); err != nil {
		t.Fatal(err)
	}
	implementation := &ast.Module{
		Name: "AliasMutator", Kind: ast.ClassModule, Implements: []string{"IAliasMutator"},
		Declarations: []ast.Declaration{&ast.ProcedureDeclaration{
			Access: ast.PrivateAccess, Kind: ast.SubProcedure, Name: "_IAliasMutator_Mutate",
			Parameters: []*ast.Parameter{
				{Name: "first", Type: longType, Passing: ast.ByRef},
				{Name: "second", Type: longType, Passing: ast.ByRef},
			},
			Body: parseStatementsForContext("first = first + 1: second = second + 1"),
		}},
	}
	if err := ctx.RegisterClassModule(implementation); err != nil {
		t.Fatal(err)
	}
	if err := ctx.Execute(parseStatementsForContext("Dim item As IAliasMutator\nSet item = New AliasMutator")); err != nil {
		t.Fatalf("create interface view: %v", err)
	}
	value, err := ctx.Variables.Get("item")
	if err != nil {
		t.Fatal(err)
	}
	hostObject, err := HostObjectFromVariant(value)
	if err != nil {
		t.Fatalf("unwrap interface HostObject: %v", err)
	}
	reference := &identityTestArgumentReference{identity: "interface-caller-cell", value: runtime.Long(10)}
	_, updated, err := hostObject.InvokeMemberWithNamedArguments("Mutate", []HostCallArgument{
		{Name: "rightValue", Value: runtime.Empty(), Reference: reference},
		{Name: "leftValue", Value: runtime.Empty(), Reference: reference},
	})
	if err != nil {
		t.Fatalf("invoke interface member with aliased Host ByRef arguments: %v", err)
	}
	if got, _ := reference.value.Int64(); got != 12 {
		t.Fatalf("shared caller value = %d, want 12", got)
	}
	if reference.reads != 1 || reference.writes != 1 {
		t.Fatalf("Host reference reads/writes = %d/%d, want 1/1", reference.reads, reference.writes)
	}
	for i := range updated {
		if got, _ := updated[i].Value.Int64(); got != 12 {
			t.Fatalf("updated argument %d = %d, want shared value 12", i+1, got)
		}
	}
}


func TestHostObjectNamedPropertyGetThroughInterfaceView(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	longType := &ast.TypeReference{Name: "Long"}
	contract := &ast.Module{
		Name: "INamedReader", Kind: ast.ClassModule,
		Declarations: []ast.Declaration{&ast.ProcedureDeclaration{
			Access: ast.PublicAccess, Kind: ast.PropertyGetProcedure, Name: "Item",
			ReturnType: longType,
			Parameters: []*ast.Parameter{{Name: "index", Type: longType, Passing: ast.ByRef}},
		}},
	}
	if err := ctx.RegisterClassModule(contract); err != nil {
		t.Fatal(err)
	}
	implementation := &ast.Module{
		Name: "NamedReader", Kind: ast.ClassModule, Implements: []string{"INamedReader"},
		Declarations: []ast.Declaration{&ast.ProcedureDeclaration{
			Access: ast.PrivateAccess, Kind: ast.PropertyGetProcedure, Name: "_INamedReader_Item",
			ReturnType: longType,
			Parameters: []*ast.Parameter{{Name: "position", Type: longType, Passing: ast.ByRef}},
			Body: parseStatementsForContext("position = position + 1\n_INamedReader_Item = position * 2"),
		}},
	}
	if err := ctx.RegisterClassModule(implementation); err != nil {
		t.Fatal(err)
	}
	if err := ctx.Execute(parseStatementsForContext("Dim item As INamedReader\nSet item = New NamedReader")); err != nil {
		t.Fatal(err)
	}
	value, err := ctx.Variables.Get("item")
	if err != nil {
		t.Fatal(err)
	}
	hostObject, err := HostObjectFromVariant(value)
	if err != nil {
		t.Fatal(err)
	}
	got, updated, err := hostObject.ReadMemberWithNamedArguments("Item", []runtime.NamedArgument{
		{Name: "index", Value: runtime.Long(7)},
	})
	if err != nil {
		t.Fatalf("named interface Property Get: %v", err)
	}
	if number, _ := got.Int64(); number != 16 {
		t.Fatalf("Item(index:=7) = %d, want 16", number)
	}
	if len(updated) != 1 || updated[0].Name != "index" {
		t.Fatalf("updated named arguments = %#v; want original contract name index", updated)
	}
	if number, _ := updated[0].Value.Int64(); number != 8 {
		t.Fatalf("updated index = %d, want 8", number)
	}
	if _, _, err := hostObject.ReadMemberWithNamedArguments("Item", []runtime.NamedArgument{
		{Name: "unknown", Value: runtime.Long(7)},
	}); err == nil {
		t.Fatal("unknown interface parameter name should be rejected")
	}
}


func TestRemapHostInterfaceArgumentsValidatesAndPreservesArguments(t *testing.T) {
	required := &ast.ProcedureDeclaration{Parameters: []*ast.Parameter{
		{Name: "index"},
		{Name: "newValue"},
	}}
	actual := &ast.ProcedureDeclaration{Parameters: []*ast.Parameter{
		{Name: "slot"},
		{Name: "stored"},
	}}
	input := []HostCallArgument{
		{Name: "newValue", Value: runtime.Long(42)},
		{Name: "index", Value: runtime.Long(3)},
		{Name: "", Value: runtime.Long(9)},
	}
	got, err := remapHostInterfaceArguments(input, required, actual)
	if err != nil {
		t.Fatalf("remap interface arguments: %v", err)
	}
	if got[0].Name != "stored" || got[1].Name != "slot" || got[2].Name != "" {
		t.Fatalf("mapped argument names = [%q %q %q]", got[0].Name, got[1].Name, got[2].Name)
	}
	if input[0].Name != "newValue" || input[1].Name != "index" {
		t.Fatalf("caller arguments mutated: %#v", input)
	}
	if value, _ := got[0].Value.Int64(); value != 42 {
		t.Fatalf("mapped value = %d, want 42", value)
	}

	if _, err := remapHostInterfaceArguments([]HostCallArgument{
		{Name: "missing", Value: runtime.Long(1)},
	}, required, actual); err == nil {
		t.Fatal("unknown interface argument should be rejected")
	}
	if _, err := remapHostInterfaceArguments(input, required, &ast.ProcedureDeclaration{
		Parameters: []*ast.Parameter{{Name: "slot"}},
	}); err == nil {
		t.Fatal("incompatible implementation parameter list should be rejected")
	}
}


func TestHostObjectNamedPropertySetThroughInterfaceView(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	objectType := &ast.TypeReference{Name: "Object"}
	contract := &ast.Module{
		Name: "IObjectSlot", Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Access: ast.PublicAccess, Kind: ast.PropertyGetProcedure, Name: "Value",
				ReturnType: objectType,
			},
			&ast.ProcedureDeclaration{
				Access: ast.PublicAccess, Kind: ast.PropertySetProcedure, Name: "Value",
				Parameters: []*ast.Parameter{{Name: "stored", Type: objectType, Passing: ast.ByVal}},
			},
		},
	}
	if err := ctx.RegisterClassModule(contract); err != nil {
		t.Fatal(err)
	}
	payload := &ast.Module{Name: "Payload", Kind: ast.ClassModule}
	if err := ctx.RegisterClassModule(payload); err != nil {
		t.Fatal(err)
	}
	implementation := &ast.Module{
		Name: "ObjectSlot", Kind: ast.ClassModule, Implements: []string{"IObjectSlot"},
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{{Name: "mValue", Type: objectType}}},
			&ast.ProcedureDeclaration{
				Access: ast.PrivateAccess, Kind: ast.PropertyGetProcedure, Name: "_IObjectSlot_Value",
				ReturnType: objectType,
				Body: parseStatementsForContext("Set _IObjectSlot_Value = mValue"),
			},
			&ast.ProcedureDeclaration{
				Access: ast.PrivateAccess, Kind: ast.PropertySetProcedure, Name: "_IObjectSlot_Value",
				Parameters: []*ast.Parameter{{Name: "replacement", Type: objectType, Passing: ast.ByVal}},
				Body: parseStatementsForContext("Set mValue = replacement"),
			},
		},
	}
	if err := ctx.RegisterClassModule(implementation); err != nil {
		t.Fatal(err)
	}
	if err := ctx.Execute(parseStatementsForContext("Dim slot As IObjectSlot\nSet slot = New ObjectSlot\nDim payloadObject As Object\nSet payloadObject = New Payload")); err != nil {
		t.Fatalf("create interface and payload objects: %v", err)
	}
	slotValue, err := ctx.Variables.Get("slot")
	if err != nil {
		t.Fatal(err)
	}
	hostObject, err := HostObjectFromVariant(slotValue)
	if err != nil {
		t.Fatalf("obtain interface HostObject: %v", err)
	}
	payloadValue, err := ctx.Variables.Get("payloadObject")
	if err != nil {
		t.Fatal(err)
	}
	updated, err := hostObject.AssignPropertyWithNamedArguments("Value", []HostCallArgument{
		{Name: "stored", Value: payloadValue},
	}, ast.SetAssignment)
	if err != nil {
		t.Fatalf("named interface Property Set: %v", err)
	}
	if len(updated) != 1 || updated[0].Name != "stored" {
		t.Fatalf("Property Set updated arguments = %#v", updated)
	}
	got, err := hostObject.ReadMember("Value")
	if err != nil {
		t.Fatalf("read object Property Get: %v", err)
	}
	gotObject, err := got.Object()
	if err != nil {
		t.Fatalf("read stored object: %v", err)
	}
	wantObject, err := payloadValue.Object()
	if err != nil {
		t.Fatal(err)
	}
	if gotObject != wantObject {
		t.Fatalf("Property Set stored object %T, want original object %T", gotObject, wantObject)
	}
}


func TestRemapInterfaceASTArgumentsRejectsUnknownNames(t *testing.T) {
	required := &ast.ProcedureDeclaration{Parameters: []*ast.Parameter{{Name: "publicName"}}}
	actual := &ast.ProcedureDeclaration{Parameters: []*ast.Parameter{{Name: "privateName"}}}
	mapped, err := remapInterfaceArgumentNames([]*ast.Argument{
		{Name: "PUBLICNAME", Value: &ast.LiteralExpression{}},
	}, required, actual)
	if err != nil {
		t.Fatalf("map case-insensitive interface argument: %v", err)
	}
	if len(mapped) != 1 || mapped[0].Name != "privateName" {
		t.Fatalf("mapped AST arguments = %#v", mapped)
	}
	if _, err := remapInterfaceArgumentNames([]*ast.Argument{
		{Name: "implementationOnly", Value: &ast.LiteralExpression{}},
	}, required, actual); err == nil {
		t.Fatal("unknown implementation-only name must not bypass interface contract")
	}
	if _, err := remapInterfaceArgumentNames([]*ast.Argument{
		{Name: "publicName", Value: &ast.LiteralExpression{}},
	}, required, &ast.ProcedureDeclaration{}); err == nil {
		t.Fatal("missing implementation parameter must be rejected")
	}
}

func TestInterfaceViewPropertySetThroughVBAAssignmentSyntax(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	objectType := &ast.TypeReference{Name: "Object"}
	contract := &ast.Module{
		Name: "IASTObjectSlot", Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{Access: ast.PublicAccess, Kind: ast.PropertyGetProcedure, Name: "Value", ReturnType: objectType},
			&ast.ProcedureDeclaration{Access: ast.PublicAccess, Kind: ast.PropertySetProcedure, Name: "Value",
				Parameters: []*ast.Parameter{{Name: "stored", Type: objectType, Passing: ast.ByVal}}},
		},
	}
	if err := ctx.RegisterClassModule(contract); err != nil {
		t.Fatal(err)
	}
	if err := ctx.RegisterClassModule(&ast.Module{Name: "ASTPayload", Kind: ast.ClassModule}); err != nil {
		t.Fatal(err)
	}
	implementation := &ast.Module{
		Name: "ASTObjectSlot", Kind: ast.ClassModule, Implements: []string{"IASTObjectSlot"},
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{{Name: "mValue", Type: objectType}}},
			&ast.ProcedureDeclaration{Access: ast.PrivateAccess, Kind: ast.PropertyGetProcedure, Name: "_IASTObjectSlot_Value",
				ReturnType: objectType, Body: parseStatementsForContext("Set _IASTObjectSlot_Value = mValue")},
			&ast.ProcedureDeclaration{Access: ast.PrivateAccess, Kind: ast.PropertySetProcedure, Name: "_IASTObjectSlot_Value",
				Parameters: []*ast.Parameter{{Name: "replacement", Type: objectType, Passing: ast.ByVal}},
				Body: parseStatementsForContext("Set mValue = replacement")},
		},
	}
	if err := ctx.RegisterClassModule(implementation); err != nil {
		t.Fatal(err)
	}
	source := "Dim slot As IASTObjectSlot\nSet slot = New ASTObjectSlot\nDim payload As Object\nSet payload = New ASTPayload\nSet slot.Value = payload\nDim result As Object\nSet result = slot.Value"
	if err := ctx.Execute(parseStatementsForContext(source)); err != nil {
		t.Fatalf("execute interface Property Set through VBA syntax: %v", err)
	}
	result, err := ctx.Variables.Get("result")
	if err != nil {
		t.Fatal(err)
	}
	payload, err := ctx.Variables.Get("payload")
	if err != nil {
		t.Fatal(err)
	}
	resultObject, err := result.Object()
	if err != nil {
		t.Fatalf("result object: %v", err)
	}
	payloadObject, err := payload.Object()
	if err != nil {
		t.Fatalf("payload object: %v", err)
	}
	if resultObject != payloadObject {
		t.Fatalf("VBA Property Set returned object %T, want original %T", resultObject, payloadObject)
	}
}


func TestInterfaceViewDefaultIndexedPropertySetPreservesObjectIdentity(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	longType := &ast.TypeReference{Name: "Long"}
	objectType := &ast.TypeReference{Name: "Object"}
	contract := &ast.Module{
		Name: "IDefaultObjectCollection", Kind: ast.ClassModule,
		Attributes: []*ast.Attribute{{Name: "Item.VB_UserMemId", Value: parseExpressionForContext("0")}},
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Access: ast.PublicAccess, Kind: ast.PropertyGetProcedure, Name: "Item",
				Parameters: []*ast.Parameter{{Name: "index", Type: longType, Passing: ast.ByRef}},
				ReturnType: objectType,
			},
			&ast.ProcedureDeclaration{
				Access: ast.PublicAccess, Kind: ast.PropertySetProcedure, Name: "Item",
				Parameters: []*ast.Parameter{
					{Name: "index", Type: longType, Passing: ast.ByRef},
					{Name: "stored", Type: objectType, Passing: ast.ByVal},
				},
			},
		},
	}
	if err := ctx.RegisterClassModule(contract); err != nil {
		t.Fatal(err)
	}
	if err := ctx.RegisterClassModule(&ast.Module{Name: "DefaultPayload", Kind: ast.ClassModule}); err != nil {
		t.Fatal(err)
	}
	implementation := &ast.Module{
		Name: "DefaultObjectCollection", Kind: ast.ClassModule, Implements: []string{"IDefaultObjectCollection"},
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{{Name: "mValue", Type: objectType}}},
			&ast.ProcedureDeclaration{
				Access: ast.PrivateAccess, Kind: ast.PropertyGetProcedure, Name: "_IDefaultObjectCollection_Item",
				Parameters: []*ast.Parameter{{Name: "position", Type: longType, Passing: ast.ByRef}},
				ReturnType: objectType, Body: parseStatementsForContext("Set _IDefaultObjectCollection_Item = mValue"),
			},
			&ast.ProcedureDeclaration{
				Access: ast.PrivateAccess, Kind: ast.PropertySetProcedure, Name: "_IDefaultObjectCollection_Item",
				Parameters: []*ast.Parameter{
					{Name: "position", Type: longType, Passing: ast.ByRef},
					{Name: "replacement", Type: objectType, Passing: ast.ByVal},
				},
				Body: parseStatementsForContext("position = position + 1\nSet mValue = replacement"),
			},
		},
	}
	if err := ctx.RegisterClassModule(implementation); err != nil {
		t.Fatal(err)
	}
	source := "Dim slot As IDefaultObjectCollection\nSet slot = New DefaultObjectCollection\nDim payload As Object\nSet payload = New DefaultPayload\nDim row As Long\nrow = 1\nSet slot(index:=row) = payload\nDim result As Object\nSet result = slot(index:=row)"
	if err := ctx.Execute(parseStatementsForContext(source)); err != nil {
		t.Fatalf("execute default indexed interface Property Set: %v", err)
	}
	row, err := ctx.Variables.Get("row")
	if err != nil {
		t.Fatal(err)
	}
	rowValue, err := row.Int64()
	if err != nil || rowValue != 2 {
		t.Fatalf("ByRef index after Property Set = %v, %v; want 2", row, err)
	}
	result, err := ctx.Variables.Get("result")
	if err != nil {
		t.Fatal(err)
	}
	payload, err := ctx.Variables.Get("payload")
	if err != nil {
		t.Fatal(err)
	}
	resultObject, err := result.Object()
	if err != nil {
		t.Fatalf("result object: %v", err)
	}
	payloadObject, err := payload.Object()
	if err != nil {
		t.Fatalf("payload object: %v", err)
	}
	if resultObject != payloadObject {
		t.Fatalf("default indexed Property Get returned %T, want original %T", resultObject, payloadObject)
	}
}


func TestInterfaceViewDefaultMemberRejectsUnknownNamedIndexInVBA(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	longType := &ast.TypeReference{Name: "Long"}
	contract := &ast.Module{
		Name: "IUnknownNamedDefaultIndex", Kind: ast.ClassModule,
		Attributes: []*ast.Attribute{{Name: "Item.VB_UserMemId", Value: parseExpressionForContext("0")}},
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Access: ast.PublicAccess, Kind: ast.PropertyGetProcedure, Name: "Item",
				Parameters: []*ast.Parameter{{Name: "index", Type: longType, Passing: ast.ByVal}},
				ReturnType: longType,
			},
		},
	}
	if err := ctx.RegisterClassModule(contract); err != nil {
		t.Fatal(err)
	}
	implementation := &ast.Module{
		Name: "UnknownNamedDefaultIndex", Kind: ast.ClassModule, Implements: []string{"IUnknownNamedDefaultIndex"},
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Access: ast.PrivateAccess, Kind: ast.PropertyGetProcedure, Name: "_IUnknownNamedDefaultIndex_Item",
				Parameters: []*ast.Parameter{{Name: "position", Type: longType, Passing: ast.ByVal}},
				ReturnType: longType, Body: parseStatementsForContext("_IUnknownNamedDefaultIndex_Item = position"),
			},
		},
	}
	if err := ctx.RegisterClassModule(implementation); err != nil {
		t.Fatal(err)
	}
	source := "Dim slot As IUnknownNamedDefaultIndex\nSet slot = New UnknownNamedDefaultIndex\nDim result As Long\nresult = slot(unknownIndex:=1)"
	err := ctx.Execute(parseStatementsForContext(source))
	if err == nil {
		t.Fatal("unknown named default-member index must be rejected")
	}
	if !errors.Is(err, ErrUnsupportedArgument) {
		t.Fatalf("unknown named default-member index error = %v, want ErrUnsupportedArgument", err)
	}
}


func TestInterfaceViewOptionalPropertyIndexDefaultIsApplied(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	longType := &ast.TypeReference{Name: "Long"}
	makeOptionalIndex := func(name string) *ast.Parameter {
		return &ast.Parameter{
			Name: name, Type: longType, Passing: ast.ByVal,
			Optional: true, Default: parseExpressionForContext("5"),
		}
	}
	contract := &ast.Module{
		Name: "IOptionalIndexedValue", Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Access: ast.PublicAccess, Kind: ast.PropertyGetProcedure, Name: "Value",
				Parameters: []*ast.Parameter{makeOptionalIndex("index")},
				ReturnType: longType,
			},
			&ast.ProcedureDeclaration{
				Access: ast.PublicAccess, Kind: ast.PropertyLetProcedure, Name: "Value",
				Parameters: []*ast.Parameter{
					makeOptionalIndex("index"),
					{Name: "newValue", Type: longType, Passing: ast.ByVal},
				},
			},
		},
	}
	if err := ctx.RegisterClassModule(contract); err != nil {
		t.Fatalf("register Optional interface: %v", err)
	}
	implementation := &ast.Module{
		Name: "OptionalIndexedValue", Kind: ast.ClassModule, Implements: []string{"IOptionalIndexedValue"},
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{{Name: "stored", Type: longType}}},
			&ast.ProcedureDeclaration{
				Access: ast.PrivateAccess, Kind: ast.PropertyGetProcedure, Name: "_IOptionalIndexedValue_Value",
				Parameters: []*ast.Parameter{makeOptionalIndex("position")},
				ReturnType: longType,
				Body: parseStatementsForContext("_IOptionalIndexedValue_Value = stored + position"),
			},
			&ast.ProcedureDeclaration{
				Access: ast.PrivateAccess, Kind: ast.PropertyLetProcedure, Name: "_IOptionalIndexedValue_Value",
				Parameters: []*ast.Parameter{
					makeOptionalIndex("position"),
					{Name: "replacement", Type: longType, Passing: ast.ByVal},
				},
				Body: parseStatementsForContext("stored = replacement + position"),
			},
		},
	}
	if err := ctx.RegisterClassModule(implementation); err != nil {
		t.Fatalf("register Optional interface implementation: %v", err)
	}
	source := "Dim slot As IOptionalIndexedValue\nSet slot = New OptionalIndexedValue\nslot.Value = 10\nDim result As Long\nresult = slot.Value()"
	if err := ctx.Execute(parseStatementsForContext(source)); err != nil {
		t.Fatalf("execute Optional interface property access: %v", err)
	}
	result, err := ctx.Variables.Get("result")
	if err != nil {
		t.Fatal(err)
	}
	if got, convErr := result.Int64(); convErr != nil || got != 20 {
		t.Fatalf("Optional interface property result = %v, %v; want 20 (setter and getter each apply default 5)", result, convErr)
	}
}


func TestClassInterfaceViewRetainsConcreteInstanceForOwnedVariantClones(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	longType := &ast.TypeReference{Name: "Long"}
	contract := &ast.Module{
		Name: "ILeaseReader", Kind: ast.ClassModule,
		Declarations: []ast.Declaration{&ast.ProcedureDeclaration{
			Access: ast.PublicAccess, Kind: ast.FunctionProcedure, Name: "Read",
			ReturnType: longType,
		}},
	}
	implementation := &ast.Module{
		Name: "LeaseReader", Kind: ast.ClassModule, Implements: []string{"ILeaseReader"},
		Declarations: []ast.Declaration{&ast.ProcedureDeclaration{
			Access: ast.PrivateAccess, Kind: ast.FunctionProcedure, Name: "_ILeaseReader_Read",
			ReturnType: longType,
			Body: parseStatementsForContext("_ILeaseReader_Read = 23"),
		}},
	}
	if err := ctx.RegisterClassModules([]*ast.Module{implementation, contract}); err != nil {
		t.Fatalf("register class and interface: %v", err)
	}
	created, err := ctx.Evaluate(parseExpressionForContext("New LeaseReader"))
	if err != nil {
		t.Fatalf("construct class: %v", err)
	}
	object, err := created.Object()
	if err != nil {
		t.Fatal(err)
	}
	instance, ok := object.(*classInstance)
	if !ok {
		t.Fatalf("created object = %T, want *classInstance", object)
	}
	projected, err := interfaceViewValue(created, "ILeaseReader")
	if err != nil {
		t.Fatalf("project interface: %v", err)
	}
	viewObject, err := projected.Object()
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := viewObject.(*classInterfaceView); !ok {
		t.Fatalf("projected object = %T, want *classInterfaceView", viewObject)
	}

	owned, err := runtime.CloneOwnedObjectReferences(projected)
	if err != nil {
		t.Fatalf("clone interface view ownership: %v", err)
	}
	instance.referenceMu.Lock()
	gotReferences := instance.references
	instance.referenceMu.Unlock()
	if gotReferences != 1 {
		t.Fatalf("instance references after cloning interface view = %d, want 1", gotReferences)
	}
	view := viewObject.(*classInterfaceView)
	result, err := view.InvokeMember("Read", nil)
	if err != nil {
		t.Fatalf("invoke interface member while its reference is owned: %v", err)
	}
	if got, _ := result.Int64(); got != 23 {
		t.Fatalf("Read() = %d, want 23", got)
	}
	if err := runtime.CloseOwnedObjectReferences(owned); err != nil {
		t.Fatalf("release cloned interface view: %v", err)
	}
	instance.referenceMu.Lock()
	gotReferences = instance.references
	disposing := instance.referenceDisposing
	instance.referenceMu.Unlock()
	if gotReferences != 0 || !disposing || !instance.isDisposed() {
		t.Fatalf("instance state after interface view release: references=%d referenceDisposing=%v disposed=%v, want 0/true/true",
			gotReferences, disposing, instance.isDisposed())
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("close EvaluationContext: %v", err)
	}
}
