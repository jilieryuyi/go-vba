package interpreter

import (
	"errors"
	goruntime "runtime"
	"strings"
	"sync"
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

type withTestObject struct {
	values      map[string]runtime.Variant
	writeValues []int64
}

func (o *withTestObject) ReadMember(name string) (runtime.Variant, error) {
	value, ok := o.values[strings.ToLower(name)]
	if !ok {
		return runtime.Variant{}, ErrUnknownIdentifier
	}
	return value, nil
}

func (o *withTestObject) LetMember(name string, value runtime.Variant) error {
	o.values[strings.ToLower(name)] = value
	if number, err := value.Int64(); err == nil {
		o.writeValues = append(o.writeValues, number)
	}
	return nil
}

func (o *withTestObject) SetMember(name string, value runtime.Variant) error {
	o.values[strings.ToLower(name)] = value
	if number, err := value.Int64(); err == nil {
		o.writeValues = append(o.writeValues, number)
	}
	return nil
}

func (o *withTestObject) InvokeMember(name string, arguments []runtime.Variant) (runtime.Variant, error) {
	if !strings.EqualFold(name, "Touch") || len(arguments) != 1 {
		return runtime.Variant{}, ErrUnknownProcedure
	}
	value, err := arguments[0].Int64()
	if err != nil {
		return runtime.Variant{}, err
	}
	return runtime.Long(int32(value + 1)), nil
}

func TestWithExecutesImplicitMemberReadsAndAssignments(t *testing.T) {
	object := &withTestObject{values: map[string]runtime.Variant{
		"value": runtime.Long(10),
	}}
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.DeclareVariable("target", runtime.ObjectValue(object)); err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("result", runtime.Long(0)); err != nil {
		t.Fatal(err)
	}

	program := parseStatementsForContext(
		"With target\n" +
			"  result = .Value\n" +
			"  .Value = result + 5\n" +
			"End With",
	)
	if err := ctx.Execute(program); err != nil {
		t.Fatalf("execute With block: %v", err)
	}
	result, err := ctx.Resolve("result")
	if err != nil {
		t.Fatal(err)
	}
	if got, valueErr := result.Int64(); valueErr != nil || got != 10 {
		t.Fatalf("result = %v, %v; want 10", result, valueErr)
	}
	value, err := object.ReadMember("value")
	if err != nil {
		t.Fatal(err)
	}
	if got, valueErr := value.Int64(); valueErr != nil || got != 15 {
		t.Fatalf("target.Value = %v, %v; want 15", value, valueErr)
	}
	if len(ctx.withStack) != 0 {
		t.Fatalf("With receiver stack leaked %d entries", len(ctx.withStack))
	}
}

func TestNestedWithRestoresOuterReceiver(t *testing.T) {
	outer := &withTestObject{values: map[string]runtime.Variant{
		"value": runtime.Long(1),
	}}
	inner := &withTestObject{values: map[string]runtime.Variant{
		"value": runtime.Long(2),
	}}
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	for name, value := range map[string]runtime.Variant{
		"outerObject": runtime.ObjectValue(outer),
		"innerObject": runtime.ObjectValue(inner),
		"result": runtime.Long(0),
	} {
		if err := ctx.DeclareVariable(name, value); err != nil {
			t.Fatal(err)
		}
	}

	program := parseStatementsForContext(
		"With outerObject\n" +
			"  With innerObject\n" +
			"    result = .Value\n" +
			"    .Value = 20\n" +
			"  End With\n" +
			"  .Value = .Value + 4\n" +
			"End With",
	)
	if err := ctx.Execute(program); err != nil {
		t.Fatalf("execute nested With blocks: %v", err)
	}
	result, err := ctx.Resolve("result")
	if err != nil {
		t.Fatal(err)
	}
	if got, valueErr := result.Int64(); valueErr != nil || got != 2 {
		t.Fatalf("result = %v, %v; want 2", result, valueErr)
	}
	outerValue, _ := outer.ReadMember("value")
	if got, valueErr := outerValue.Int64(); valueErr != nil || got != 5 {
		t.Fatalf("outer.Value = %v, %v; want 5", outerValue, valueErr)
	}
	innerValue, _ := inner.ReadMember("value")
	if got, valueErr := innerValue.Int64(); valueErr != nil || got != 20 {
		t.Fatalf("inner.Value = %v, %v; want 20", innerValue, valueErr)
	}
	if len(ctx.withStack) != 0 {
		t.Fatalf("With receiver stack leaked %d entries", len(ctx.withStack))
	}
}

func TestWithRestoresReceiverAfterBodyError(t *testing.T) {
	object := &withTestObject{values: map[string]runtime.Variant{"value": runtime.Long(1)}}
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.DeclareVariable("target", runtime.ObjectValue(object)); err != nil {
		t.Fatal(err)
	}
	program := parseStatementsForContext(
		"With target\n" +
			"  missingWithVariable = 1\n" +
			"End With",
	)
	if err := ctx.Execute(program); err == nil {
		t.Fatal("expected unresolved variable error")
	}
	if len(ctx.withStack) != 0 {
		t.Fatalf("With receiver stack leaked %d entries after error", len(ctx.withStack))
	}
}

func TestWithResumeNextRestoresReceiverForRemainingBody(t *testing.T) {
	object := &withTestObject{values: map[string]runtime.Variant{"value": runtime.Long(3)}}
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	for name, value := range map[string]runtime.Variant{
		"target": runtime.ObjectValue(object),
		"after": runtime.Long(0),
	} {
		if err := ctx.DeclareVariable(name, value); err != nil {
			t.Fatal(err)
		}
	}

	program := parseStatementsForContext(
		"On Error GoTo Handler\n" +
			"With target\n" +
			"  missingWithResumeVariable = 1\n" +
			"  .Value = .Value + 4\n" +
			"End With\n" +
			"GoTo Done\n" +
			"Handler:\n" +
			"Resume Next\n" +
			"Done:\n" +
			"after = 9",
	)
	if err := ctx.Execute(program); err != nil {
		t.Fatalf("Resume Next should restore With receiver for remaining body: %v", err)
	}
	value, err := object.ReadMember("value")
	if err != nil {
		t.Fatal(err)
	}
	if got, valueErr := value.Int64(); valueErr != nil || got != 7 {
		t.Fatalf("target.Value = %v, %v; want 7", value, valueErr)
	}
	after, err := ctx.Resolve("after")
	if err != nil {
		t.Fatal(err)
	}
	if got, valueErr := after.Int64(); valueErr != nil || got != 9 {
		t.Fatalf("after = %v, %v; want 9", after, valueErr)
	}
	if len(ctx.withStack) != 0 {
		t.Fatalf("With receiver stack leaked %d entries after Resume Next", len(ctx.withStack))
	}
}

func TestWithInvokesImplicitMemberMethods(t *testing.T) {
	object := &withTestObject{values: map[string]runtime.Variant{}}
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.DeclareVariable("target", runtime.ObjectValue(object)); err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("result", runtime.Long(0)); err != nil {
		t.Fatal(err)
	}
	program := parseStatementsForContext(
		"With target\n" +
			"  result = .Touch(41)\n" +
			"End With",
	)
	if err := ctx.Execute(program); err != nil {
		t.Fatalf("invoke implicit With member: %v", err)
	}
	result, err := ctx.Resolve("result")
	if err != nil {
		t.Fatal(err)
	}
	if got, valueErr := result.Int64(); valueErr != nil || got != 42 {
		t.Fatalf("result = %v, %v; want 42", result, valueErr)
	}
}

func TestWithRepeatedResumeNextFaultRetainsReceiverStack(t *testing.T) {
	object := &withTestObject{values: map[string]runtime.Variant{"value": runtime.Long(1)}}
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	for name, value := range map[string]runtime.Variant{
		"target": runtime.ObjectValue(object),
		"errorsSeen": runtime.Long(0),
	} {
		if err := ctx.DeclareVariable(name, value); err != nil {
			t.Fatal(err)
		}
	}
	program := parseStatementsForContext(
		"On Error GoTo Handler\n" +
			"With target\n" +
			"  missingWithFirstFault = 1\n" +
			"  missingWithSecondFault = 2\n" +
			"  .Value = .Value + 9\n" +
			"End With\n" +
			"GoTo Done\n" +
			"Handler:\n" +
			"errorsSeen = errorsSeen + 1\n" +
			"Resume Next\n" +
			"Done:",
	)
	if err := ctx.Execute(program); err != nil {
		t.Fatalf("repeated Resume Next faults inside With: %v", err)
	}
	value, err := object.ReadMember("value")
	if err != nil {
		t.Fatal(err)
	}
	if got, valueErr := value.Int64(); valueErr != nil || got != 10 {
		t.Fatalf("target.Value = %v, %v; want 10", value, valueErr)
	}
	errorsSeen, err := ctx.Resolve("errorsSeen")
	if err != nil {
		t.Fatal(err)
	}
	if got, valueErr := errorsSeen.Int64(); valueErr != nil || got != 2 {
		t.Fatalf("errorsSeen = %v, %v; want 2", errorsSeen, valueErr)
	}
	if len(ctx.withStack) != 0 {
		t.Fatalf("With receiver stack leaked %d entries after repeated Resume Next", len(ctx.withStack))
	}
}

func TestWithInsideForEachResumeNextPreservesReceiverAndEnumerator(t *testing.T) {
	object := &withTestObject{values: map[string]runtime.Variant{"value": runtime.Long(0)}}
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	collection := &testForEachCollection{values: []runtime.Variant{runtime.Long(1), runtime.Long(2)}}
	for name, value := range map[string]runtime.Variant{
		"target": runtime.ObjectValue(object),
		"items": runtime.ObjectValue(collection),
		"item": runtime.Long(0),
		"count": runtime.Long(0),
		"tailRuns": runtime.Long(0),
	} {
		if err := ctx.DeclareVariable(name, value); err != nil {
			t.Fatal(err)
		}
	}
	program := parseStatementsForContext(
		"On Error GoTo Handler\n" +
			"For Each item In items\n" +
			"  With target\n" +
			"    count = count + 1\n" +
			"    If item = 1 Then\n" +
			"      missingWithLoopVariable = 1\n" +
			"    End If\n" +
			"    .Value = .Value + item\n" +
			"    tailRuns = tailRuns + 1\n" +
			"  End With\n" +
			"Next item\n" +
			"GoTo Done\n" +
			"Handler:\n" +
			"Resume Next\n" +
			"Done:",
	)
	if err := ctx.Execute(program); err != nil {
		t.Fatalf("With inside For Each Resume Next: %v", err)
	}
	count, err := ctx.Resolve("count")
	if err != nil {
		t.Fatal(err)
	}
	if got, valueErr := count.Int64(); valueErr != nil || got != 2 {
		t.Fatalf("count = %v, %v; want 2", count, valueErr)
	}
	tailRuns, err := ctx.Resolve("tailRuns")
	if err != nil {
		t.Fatal(err)
	}
	if got, valueErr := tailRuns.Int64(); valueErr != nil || got != 2 {
		t.Fatalf("tailRuns = %v, %v; want 2", tailRuns, valueErr)
	}
	value, err := object.ReadMember("value")
	if err != nil {
		t.Fatal(err)
	}
	if got, valueErr := value.Int64(); valueErr != nil || got != 3 {
		t.Fatalf("target.Value = %v, %v; want 3 (writes=%v)", value, valueErr, object.writeValues)
	}
	if collection.calls != 1 {
		t.Fatalf("VBAForEach calls = %d, want 1", collection.calls)
	}
	if len(ctx.withStack) != 0 {
		t.Fatalf("With receiver stack leaked %d entries", len(ctx.withStack))
	}
}

func TestWithUDTImplicitFieldAssignmentWritesBackToOriginalVariable(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	for name, value := range map[string]runtime.Variant{
		"observedCount": runtime.Long(0),
		"observedName": runtime.String(""),
	} {
		if err := ctx.DeclareVariable(name, value); err != nil {
			t.Fatal(err)
		}
	}
	module := &ast.Module{
		Name: "WithUDTStorage",
		Declarations: []ast.Declaration{
			&ast.UserTypeDeclaration{
				Name: "RecordType",
				Fields: []*ast.VariableDeclarator{
					{Name: "Count", Type: &ast.TypeReference{Name: "Long"}},
					{Name: "Name", Type: &ast.TypeReference{Name: "String"}},
				},
			},
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{
				{Name: "record", Type: &ast.TypeReference{Name: "RecordType"}},
			}},
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatal(err)
	}
	if err := ctx.ExecuteModule("WithUDTStorage", parseStatementsForContext(
		"record.Count = 4\n" +
			"record.Name = \"before\"\n" +
			"With record\n" +
			"  .Count = .Count + 3\n" +
			"  observedCount = .Count\n" +
			"  .Name = \"after\"\n" +
			"End With\n" +
			"observedCount = record.Count\n" +
			"observedName = record.Name",
	)); err != nil {
		t.Fatalf("execute With over UDT: %v", err)
	}
	observed, err := ctx.Resolve("observedCount")
	if err != nil {
		t.Fatal(err)
	}
	if got, valueErr := observed.Int64(); valueErr != nil || got != 7 {
		t.Fatalf("observedCount = %v, %v; want 7", observed, valueErr)
	}
	name, err := ctx.Resolve("observedName")
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := name.Text(); got != "after" {
		t.Fatalf("observedName = %q, want after", got)
	}
	if len(ctx.withStack) != 0 || len(ctx.withCellStack) != 0 {
		t.Fatalf("With stacks leaked: values=%d cells=%d", len(ctx.withStack), len(ctx.withCellStack))
	}
}

func TestWithUDTResumeNextWritesBackThroughOriginalStorageCell(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	for name, value := range map[string]runtime.Variant{
		"observedCount": runtime.Long(0),
		"after": runtime.Long(0),
	} {
		if err := ctx.DeclareVariable(name, value); err != nil {
			t.Fatal(err)
		}
	}
	module := &ast.Module{
		Name: "WithUDTResume",
		Declarations: []ast.Declaration{
			&ast.UserTypeDeclaration{
				Name: "Record",
				Fields: []*ast.VariableDeclarator{
					{Name: "Count", Type: &ast.TypeReference{Name: "Long"}},
				},
			},
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{
				{Name: "record", Type: &ast.TypeReference{Name: "Record"}},
			}},
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatal(err)
	}
	if err := ctx.ExecuteModule("WithUDTResume", parseStatementsForContext(
		"record.Count = 5\n" +
			"On Error GoTo Handler\n" +
			"With record\n" +
			"  missingWithUDTVariable = 1\n" +
			"  .Count = .Count + 2\n" +
			"End With\n" +
			"GoTo Done\n" +
			"Handler:\n" +
			"Resume Next\n" +
			"Done:\n" +
			"observedCount = record.Count\n" +
			"after = 9",
	)); err != nil {
		t.Fatalf("Resume Next inside With UDT: %v", err)
	}
	value, err := ctx.Resolve("observedCount")
	if err != nil {
		t.Fatal(err)
	}
	if got, valueErr := value.Int64(); valueErr != nil || got != 7 {
		t.Fatalf("record.Count = %v, %v; want 7", value, valueErr)
	}
	after, err := ctx.Resolve("after")
	if err != nil {
		t.Fatal(err)
	}
	if got, valueErr := after.Int64(); valueErr != nil || got != 9 {
		t.Fatalf("after = %v, %v; want 9", after, valueErr)
	}
	if len(ctx.withStack) != 0 || len(ctx.withCellStack) != 0 {
		t.Fatalf("With stacks leaked after Resume: values=%d cells=%d", len(ctx.withStack), len(ctx.withCellStack))
	}
}

func TestWithUDTImplicitArrayFieldElementReadWriteUsesLiveStorage(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	for name, value := range map[string]runtime.Variant{
		"observed": runtime.Long(0),
		"recordValue": runtime.Long(0),
	} {
		if err := ctx.DeclareVariable(name, value); err != nil {
			t.Fatal(err)
		}
	}
	module := &ast.Module{
		Name: "WithUDTArrayField",
		Declarations: []ast.Declaration{
			&ast.UserTypeDeclaration{
				Name: "ArrayRecord",
				Fields: []*ast.VariableDeclarator{
					{Name: "Items", Type: &ast.TypeReference{Name: "Long"}, IsArray: true},
				},
			},
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{
				{Name: "record", Type: &ast.TypeReference{Name: "ArrayRecord"}},
			}},
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}
	source := "ReDim record.Items(0 To 1)\n" +
		"With record\n" +
		"  .Items(0) = 7\n" +
		"  observed = .Items(0)\n" +
		"End With\n" +
		"recordValue = record.Items(0)"
	if err := ctx.ExecuteModule(module.Name, parseStatementsForContext(source)); err != nil {
		t.Fatalf("execute indexed With UDT field: %v", err)
	}
	for expression, want := range map[string]int64{
		"recordValue": 7,
		"observed":        7,
	} {
		value, err := ctx.Resolve(expression)
		if err != nil {
			t.Fatalf("evaluate %s: %v", expression, err)
		}
		if got, valueErr := value.Int64(); valueErr != nil || got != want {
			t.Fatalf("%s = %v, %v; want %d", expression, value, valueErr, want)
		}
	}
	if len(ctx.withStack) != 0 || len(ctx.withCellStack) != 0 {
		t.Fatalf("With stacks leaked: values=%d cells=%d", len(ctx.withStack), len(ctx.withCellStack))
	}
}

func TestWithUDTArrayElementRetainsNestedFieldStorage(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	for name, value := range map[string]runtime.Variant{
		"observed": runtime.Long(0),
		"targetValue": runtime.Long(0),
	} {
		if err := ctx.DeclareVariable(name, value); err != nil {
			t.Fatal(err)
		}
	}
	longType := &ast.TypeReference{Name: "Long"}
	module := &ast.Module{
		Name: "WithUDTArrayElement",
		Declarations: []ast.Declaration{
			&ast.UserTypeDeclaration{Name: "LeafRecord", Fields: []*ast.VariableDeclarator{
				{Name: "Value", Type: longType},
			}},
			&ast.UserTypeDeclaration{Name: "ItemRecord", Fields: []*ast.VariableDeclarator{
				{Name: "Leaf", Type: &ast.TypeReference{Name: "LeafRecord"}},
			}},
			&ast.UserTypeDeclaration{Name: "ContainerRecord", Fields: []*ast.VariableDeclarator{
				{Name: "Items", Type: &ast.TypeReference{Name: "ItemRecord"}, IsArray: true},
			}},
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{
				{Name: "target", Type: &ast.TypeReference{Name: "ContainerRecord"}},
			}},
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}
	source := "ReDim target.Items(0 To 0)\n" +
		"target.Items(0).Leaf.Value = 3\n" +
		"With target.Items(0)\n" +
		"  .Leaf.Value = .Leaf.Value + 4\n" +
		"  observed = .Leaf.Value\n" +
		"End With\n" +
		"targetValue = target.Items(0).Leaf.Value"
	if err := ctx.ExecuteModule(module.Name, parseStatementsForContext(source)); err != nil {
		t.Fatalf("execute With over UDT array element: %v", err)
	}
	for expression, want := range map[string]int64{
		"targetValue": 7,
		"observed":                   7,
	} {
		value, err := ctx.Resolve(expression)
		if err != nil {
			t.Fatalf("evaluate %s: %v", expression, err)
		}
		if got, valueErr := value.Int64(); valueErr != nil || got != want {
			t.Fatalf("%s = %v, %v; want %d", expression, value, valueErr, want)
		}
	}
	if len(ctx.withStack) != 0 || len(ctx.withCellStack) != 0 {
		t.Fatalf("With stacks leaked: values=%d cells=%d", len(ctx.withStack), len(ctx.withCellStack))
	}
}


func TestWithRejectsNullNothingAndScalarReceiversWithoutLeakingScope(t *testing.T) {
	for name, receiver := range map[string]runtime.Variant{
		"Null":    runtime.Null(),
		"Nothing": runtime.Nothing(),
		"Scalar":  runtime.Long(7),
	} {
		t.Run(name, func(t *testing.T) {
			ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
			if err := ctx.DeclareVariable("receiver", receiver); err != nil {
				t.Fatal(err)
			}
			program := parseStatementsForContext(
				"With receiver\n" +
					"  .Value = 1\n" +
					"End With",
			)
			if err := ctx.Execute(program); err == nil {
				t.Fatal("expected invalid With receiver to fail")
			}
			if len(ctx.withStack) != 0 || len(ctx.withCellStack) != 0 {
				t.Fatalf("invalid receiver leaked With scope: values=%d cells=%d", len(ctx.withStack), len(ctx.withCellStack))
			}
		})
	}
}

func TestWithReceiverEvaluationFailureDoesNotEnterScope(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	program := parseStatementsForContext(
		"With missingWithReceiver\n" +
				"  .Value = 1\n" +
			"End With",
	)
	if err := ctx.Execute(program); err == nil {
		t.Fatal("expected unresolved receiver expression to fail")
	}
	if len(ctx.withStack) != 0 || len(ctx.withCellStack) != 0 {
		t.Fatalf("receiver evaluation failure leaked With scope: values=%d cells=%d", len(ctx.withStack), len(ctx.withCellStack))
	}
}


type withReceiverCountingFactory struct {
	target *withTestObject
	reads  int
}

func (f *withReceiverCountingFactory) ReadMember(name string) (runtime.Variant, error) {
	if !strings.EqualFold(name, "Target") {
		return runtime.Variant{}, ErrUnknownIdentifier
	}
	f.reads++
	return runtime.ObjectValue(f.target), nil
}

func (f *withReceiverCountingFactory) LetMember(name string, value runtime.Variant) error {
	return ErrUnsupportedMember
}

func (f *withReceiverCountingFactory) SetMember(name string, value runtime.Variant) error {
	return ErrUnsupportedMember
}

func TestWithReceiverMemberExpressionIsEvaluatedExactlyOnce(t *testing.T) {
	target := &withTestObject{values: map[string]runtime.Variant{"value": runtime.Long(4)}}
	factory := &withReceiverCountingFactory{target: target}
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.DeclareVariable("factory", runtime.ObjectValue(factory)); err != nil {
		t.Fatal(err)
	}
	program := parseStatementsForContext(
		"With factory.Target\n" +
			"  .Value = .Value + 3\n" +
			"End With",
	)
	if err := ctx.Execute(program); err != nil {
		t.Fatalf("execute With with member receiver: %v", err)
	}
	if factory.reads != 1 {
		t.Fatalf("receiver member reads = %d, want exactly 1", factory.reads)
	}
	value, err := target.ReadMember("Value")
	if err != nil {
		t.Fatal(err)
	}
	if got, valueErr := value.Int64(); valueErr != nil || got != 7 {
		t.Fatalf("target.Value = %v, %v; want 7", value, valueErr)
	}
	if len(ctx.withStack) != 0 || len(ctx.withCellStack) != 0 {
		t.Fatalf("With stacks leaked: values=%d cells=%d", len(ctx.withStack), len(ctx.withCellStack))
	}
}


type withFailingReceiverFactory struct {
	reads int
	err   error
}

func (f *withFailingReceiverFactory) ReadMember(name string) (runtime.Variant, error) {
	f.reads++
	return runtime.Variant{}, f.err
}

func (f *withFailingReceiverFactory) LetMember(name string, value runtime.Variant) error {
	return f.err
}

func (f *withFailingReceiverFactory) SetMember(name string, value runtime.Variant) error {
	return f.err
}

func TestWithReceiverMemberFailureDoesNotEnterScope(t *testing.T) {
	expected := errors.New("receiver lookup failed")
	factory := &withFailingReceiverFactory{err: expected}
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.DeclareVariable("factory", runtime.ObjectValue(factory)); err != nil {
		t.Fatal(err)
	}
	program := parseStatementsForContext(
		"With factory.Target\n" +
			"  .Value = 1\n" +
			"End With",
	)
	err := ctx.Execute(program)
	if !errors.Is(err, expected) {
		t.Fatalf("execute error = %v, want wrapped receiver error %v", err, expected)
	}
	if factory.reads != 1 {
		t.Fatalf("receiver member reads = %d, want exactly 1", factory.reads)
	}
	if len(ctx.withStack) != 0 || len(ctx.withCellStack) != 0 {
		t.Fatalf("failed receiver lookup leaked With scope: values=%d cells=%d", len(ctx.withStack), len(ctx.withCellStack))
	}
}


func TestWithIndexedArrayElementReceiverMutatesReferencedObject(t *testing.T) {
	target := &withTestObject{values: map[string]runtime.Variant{"value": runtime.Long(11)}}
	targets, err := runtime.ArrayWithBounds([]runtime.ArrayBound{{Lower: 1, Upper: 2}}, runtime.Nothing())
	if err != nil {
		t.Fatal(err)
	}
	if err := targets.SetArrayAt([]int64{2}, runtime.ObjectValue(target)); err != nil {
		t.Fatal(err)
	}
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.DeclareVariable("targets", targets); err != nil {
		t.Fatal(err)
	}
	program := parseStatementsForContext(
		"With targets(2)\n" +
			"  .Value = .Value + 5\n" +
			"End With",
	)
	if err := ctx.Execute(program); err != nil {
		t.Fatalf("execute With over indexed object array element: %v", err)
	}
	value, err := target.ReadMember("Value")
	if err != nil {
		t.Fatal(err)
	}
	if got, valueErr := value.Int64(); valueErr != nil || got != 16 {
		t.Fatalf("targets(2).Value = %v, %v; want 16", value, valueErr)
	}
	if len(ctx.withStack) != 0 || len(ctx.withCellStack) != 0 {
		t.Fatalf("With stacks leaked: values=%d cells=%d", len(ctx.withStack), len(ctx.withCellStack))
	}
}

func TestWithNestedMemberReceiverUsesLeafObject(t *testing.T) {
	leaf := &withTestObject{values: map[string]runtime.Variant{"value": runtime.Long(6)}}
	parent := &withTestObject{values: map[string]runtime.Variant{"child": runtime.ObjectValue(leaf)}}
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.DeclareVariable("parent", runtime.ObjectValue(parent)); err != nil {
		t.Fatal(err)
	}
	program := parseStatementsForContext(
		"With parent.Child\n" +
			"  .Value = .Value * 2\n" +
			"End With",
	)
	if err := ctx.Execute(program); err != nil {
		t.Fatalf("execute With over nested member receiver: %v", err)
	}
	value, err := leaf.ReadMember("Value")
	if err != nil {
		t.Fatal(err)
	}
	if got, valueErr := value.Int64(); valueErr != nil || got != 12 {
		t.Fatalf("parent.Child.Value = %v, %v; want 12", value, valueErr)
	}
	if len(ctx.withStack) != 0 || len(ctx.withCellStack) != 0 {
		t.Fatalf("With stacks leaked: values=%d cells=%d", len(ctx.withStack), len(ctx.withCellStack))
	}
}


func TestWithCapturesObjectReferenceWhenParentMemberIsReplaced(t *testing.T) {
	original := &withTestObject{values: map[string]runtime.Variant{"value": runtime.Long(3)}}
	replacement := &withTestObject{values: map[string]runtime.Variant{"value": runtime.Long(90)}}
	parent := &withTestObject{values: map[string]runtime.Variant{"child": runtime.ObjectValue(original)}}
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	for name, value := range map[string]runtime.Variant{
		"parent": runtime.ObjectValue(parent),
		"replacement": runtime.ObjectValue(replacement),
	} {
		if err := ctx.DeclareVariable(name, value); err != nil {
			t.Fatal(err)
		}
	}
	program := parseStatementsForContext(
		"With parent.Child\n" +
			"  Set parent.Child = replacement\n" +
			"  .Value = .Value + 4\n" +
			"End With",
	)
	if err := ctx.Execute(program); err != nil {
		t.Fatalf("execute With while replacing parent member: %v", err)
	}
	originalValue, err := original.ReadMember("Value")
	if err != nil {
		t.Fatal(err)
	}
	if got, valueErr := originalValue.Int64(); valueErr != nil || got != 7 {
		t.Fatalf("captured receiver Value = %v, %v; want 7", originalValue, valueErr)
	}
	replacementValue, err := replacement.ReadMember("Value")
	if err != nil {
		t.Fatal(err)
	}
	if got, valueErr := replacementValue.Int64(); valueErr != nil || got != 90 {
		t.Fatalf("replacement Value = %v, %v; want unchanged 90", replacementValue, valueErr)
	}
	currentChild, err := parent.ReadMember("Child")
	if err != nil {
		t.Fatal(err)
	}
	currentObject, err := currentChild.Object()
	if err != nil || currentObject != replacement {
		t.Fatalf("parent.Child = %v, %v; want replacement object", currentObject, err)
	}
	if len(ctx.withStack) != 0 || len(ctx.withCellStack) != 0 {
		t.Fatalf("With stacks leaked: values=%d cells=%d", len(ctx.withStack), len(ctx.withCellStack))
	}
}


func TestWithPropertyGetReceiverKeepsOriginalClassInstanceAfterPropertySet(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	longType := &ast.TypeReference{Name: "Long"}
	objectType := &ast.TypeReference{Name: "Object", IsObject: true}
	childModule := &ast.Module{
		Name: "WithPropertyIdentityChild",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{
				Access: ast.PublicAccess,
				Variables: []*ast.VariableDeclarator{{Name: "Value", Type: longType}},
			},
		},
	}
	holderModule := &ast.Module{
		Name: "WithPropertyIdentityHolder",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{
				Access: ast.PrivateAccess,
				Variables: []*ast.VariableDeclarator{{Name: "mChild", Type: objectType}},
			},
			&ast.ProcedureDeclaration{
				Access: ast.PublicAccess,
				Kind: ast.PropertyGetProcedure,
				Name: "Child",
				ReturnType: objectType,
				Body: parseStatementsForContext("Set Child = mChild"),
			},
			&ast.ProcedureDeclaration{
				Access: ast.PublicAccess,
				Kind: ast.PropertySetProcedure,
				Name: "Child",
				Parameters: []*ast.Parameter{{Name: "value", Type: objectType, Passing: ast.ByVal}},
				Body: parseStatementsForContext("Set mChild = value"),
			},
		},
	}
	if err := ctx.RegisterClassModules([]*ast.Module{childModule, holderModule}); err != nil {
		t.Fatalf("register classes: %v", err)
	}
	newObject := func(className string) runtime.Variant {
		value, err := ctx.Evaluate(parseExpressionForContext("New " + className))
		if err != nil {
			t.Fatalf("create %s: %v", className, err)
		}
		return value
	}
	original := newObject("WithPropertyIdentityChild")
	replacement := newObject("WithPropertyIdentityChild")
	holder := newObject("WithPropertyIdentityHolder")
	if err := ctx.DeclareVariable("original", original); err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("replacement", replacement); err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("holder", holder); err != nil {
		t.Fatal(err)
	}
	if err := ctx.Execute(parseStatementsForContext(
		"original.Value = 13\n" +
			"replacement.Value = 90\n" +
			"Set holder.Child = original",
	)); err != nil {
		t.Fatalf("initialize objects: %v", err)
	}
	program := parseStatementsForContext(
		"With holder.Child\n" +
			"  Set holder.Child = replacement\n" +
			"  .Value = .Value + 4\n" +
			"End With",
	)
	if err := ctx.Execute(program); err != nil {
		t.Fatalf("execute With over Property Get receiver: %v", err)
	}
	for name, tc := range map[string]struct {
		expression string
		want int64
	}{
		"original instance": {"original.Value", 17},
		"replacement instance": {"replacement.Value", 90},
		"holder current child": {"holder.Child.Value", 90},
	} {
		t.Run(name, func(t *testing.T) {
			value, err := ctx.Evaluate(parseExpressionForContext(tc.expression))
			if err != nil {
				t.Fatalf("evaluate %s: %v", tc.expression, err)
			}
			got, err := value.Int64()
			if err != nil || got != tc.want {
				t.Fatalf("%s = %v (%v), want %d", tc.expression, value, err, tc.want)
			}
		})
	}
	if len(ctx.withStack) != 0 || len(ctx.withCellStack) != 0 {
		t.Fatalf("With stacks leaked: values=%d cells=%d", len(ctx.withStack), len(ctx.withCellStack))
	}
	if ctx.executeDepth != 0 || ctx.callDepth != 0 || len(ctx.callStack) != 0 {
		t.Fatalf("execution state leaked: executeDepth=%d callDepth=%d callStack=%#v", ctx.executeDepth, ctx.callDepth, ctx.callStack)
	}
}


func TestWithIndexedPropertyGetReceiverKeepsOriginalInstanceAfterIndexedPropertySet(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	longType := &ast.TypeReference{Name: "Long"}
	objectType := &ast.TypeReference{Name: "Object", IsObject: true}
	childModule := &ast.Module{
		Name: "WithIndexedPropertyIdentityChild",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{
				Access: ast.PublicAccess,
				Variables: []*ast.VariableDeclarator{{Name: "Value", Type: longType}},
			},
		},
	}
	holderModule := &ast.Module{
		Name: "WithIndexedPropertyIdentityHolder",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{
				Access: ast.PrivateAccess,
				Variables: []*ast.VariableDeclarator{{Name: "mChild", Type: objectType}},
			},
			&ast.ProcedureDeclaration{
				Access: ast.PublicAccess,
				Kind: ast.PropertyGetProcedure,
				Name: "Item",
				Parameters: []*ast.Parameter{{Name: "index", Type: longType, Passing: ast.ByVal}},
				ReturnType: objectType,
				Body: parseStatementsForContext("Set Item = mChild"),
			},
			&ast.ProcedureDeclaration{
				Access: ast.PublicAccess,
				Kind: ast.PropertySetProcedure,
				Name: "Item",
				Parameters: []*ast.Parameter{
					{Name: "index", Type: longType, Passing: ast.ByVal},
					{Name: "value", Type: objectType, Passing: ast.ByVal},
				},
				Body: parseStatementsForContext("Set mChild = value"),
			},
		},
	}
	if err := ctx.RegisterClassModules([]*ast.Module{childModule, holderModule}); err != nil {
		t.Fatalf("register classes: %v", err)
	}
	create := func(className string) runtime.Variant {
		value, err := ctx.Evaluate(parseExpressionForContext("New " + className))
		if err != nil {
			t.Fatalf("create %s: %v", className, err)
		}
		return value
	}
	original := create("WithIndexedPropertyIdentityChild")
	replacement := create("WithIndexedPropertyIdentityChild")
	holder := create("WithIndexedPropertyIdentityHolder")
	for name, value := range map[string]runtime.Variant{
		"original": original, "replacement": replacement, "holder": holder,
	} {
		if err := ctx.DeclareVariable(name, value); err != nil {
			t.Fatal(err)
		}
	}
	if err := ctx.Execute(parseStatementsForContext(
		"original.Value = 21\n" +
			"replacement.Value = 88\n" +
			"Set holder.Item(1) = original",
	)); err != nil {
		t.Fatalf("initialize indexed property objects: %v", err)
	}
	if err := ctx.Execute(parseStatementsForContext(
		"With holder.Item(1)\n" +
			"  Set holder.Item(1) = replacement\n" +
			"  .Value = .Value + 6\n" +
			"End With",
	)); err != nil {
		t.Fatalf("execute With over indexed Property Get receiver: %v", err)
	}
	for name, tc := range map[string]struct {
		expression string
		want int64
	}{
		"captured original": {"original.Value", 27},
		"replacement": {"replacement.Value", 88},
		"current indexed property": {"holder.Item(1).Value", 88},
	} {
		t.Run(name, func(t *testing.T) {
			value, err := ctx.Evaluate(parseExpressionForContext(tc.expression))
			if err != nil {
				t.Fatalf("evaluate %s: %v", tc.expression, err)
			}
			got, err := value.Int64()
			if err != nil || got != tc.want {
				t.Fatalf("%s = %v (%v), want %d", tc.expression, value, err, tc.want)
			}
		})
	}
	if len(ctx.withStack) != 0 || len(ctx.withCellStack) != 0 {
		t.Fatalf("With stacks leaked: values=%d cells=%d", len(ctx.withStack), len(ctx.withCellStack))
	}
	if ctx.executeDepth != 0 || ctx.callDepth != 0 || len(ctx.callStack) != 0 {
		t.Fatalf("execution state leaked: executeDepth=%d callDepth=%d callStack=%#v", ctx.executeDepth, ctx.callDepth, ctx.callStack)
	}
}


type withLeaseProbeState struct {
	mu sync.Mutex
	retains int
	releases int
	releaseAttempts int
	releaseFailures int
	releaseStacks []string
	value int64
}

type withLeaseProbeObject struct { state *withLeaseProbeState }
type withLeaseProbe struct { state *withLeaseProbeState }

func (o *withLeaseProbeObject) RetainObjectReference() (runtime.ObjectReferenceLease, error) {
	o.state.mu.Lock()
	o.state.retains++
	o.state.mu.Unlock()
	return &withLeaseProbe{state: o.state}, nil
}

func (l *withLeaseProbe) Close() error {
	l.state.mu.Lock()
	defer l.state.mu.Unlock()
	l.state.releaseAttempts++
	stack := make([]byte, 16*1024)
	stack = stack[:goruntime.Stack(stack, false)]
	l.state.releaseStacks = append(l.state.releaseStacks, string(stack))
	if l.state.releaseFailures > 0 {
		l.state.releaseFailures--
		return errors.New("simulated Host Release failure")
	}
	l.state.releases++
	return nil
}

func (o *withLeaseProbeObject) ReadMember(name string) (runtime.Variant, error) {
	if !strings.EqualFold(name, "Value") {
		return runtime.Variant{}, ErrUnknownIdentifier
	}
	o.state.mu.Lock()
	defer o.state.mu.Unlock()
	return runtime.Long(int32(o.state.value)), nil
}

func (o *withLeaseProbeObject) LetMember(name string, value runtime.Variant) error {
	if !strings.EqualFold(name, "Value") {
		return ErrUnknownIdentifier
	}
	number, err := value.Int64()
	if err != nil {
		return err
	}
	o.state.mu.Lock()
	o.state.value = number
	o.state.mu.Unlock()
	return nil
}

func (o *withLeaseProbeObject) SetMember(name string, value runtime.Variant) error {
	return o.LetMember(name, value)
}

func TestWithPropertyGetReceiverReleasesTemporaryObjectLeaseAfterBody(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	objectType := &ast.TypeReference{Name: "Object", IsObject: true}
	holderModule := &ast.Module{
		Name: "WithLeaseProbeHolder",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{
				Access: ast.PrivateAccess,
				Variables: []*ast.VariableDeclarator{{Name: "mValue", Type: objectType}},
			},
			&ast.ProcedureDeclaration{
				Access: ast.PublicAccess,
				Kind: ast.PropertyGetProcedure,
				Name: "Value",
				ReturnType: objectType,
				Body: parseStatementsForContext("Set Value = mValue"),
			},
			&ast.ProcedureDeclaration{
				Access: ast.PublicAccess,
				Kind: ast.PropertySetProcedure,
				Name: "Value",
				Parameters: []*ast.Parameter{{Name: "newValue", Type: objectType, Passing: ast.ByVal}},
				Body: parseStatementsForContext("Set mValue = newValue"),
			},
		},
	}
	if err := ctx.RegisterClassModule(holderModule); err != nil {
		t.Fatalf("register holder class: %v", err)
	}
	state := &withLeaseProbeState{value: 5}
	probe := runtime.ObjectValue(&withLeaseProbeObject{state: state})
	holder, err := ctx.Evaluate(parseExpressionForContext("New WithLeaseProbeHolder"))
	if err != nil {
		t.Fatalf("create holder: %v", err)
	}
	if err := ctx.DeclareVariable("probe", probe); err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("holder", holder); err != nil {
		t.Fatal(err)
	}
	if err := ctx.Execute(parseStatementsForContext("Set holder.Value = probe")); err != nil {
		t.Fatalf("store probe in holder: %v", err)
	}
	if err := ctx.Execute(parseStatementsForContext(
		"With holder.Value\n" +
			"  .Value = .Value + 7\n" +
			"End With",
	)); err != nil {
		t.Fatalf("execute With over Property Get result: %v", err)
	}
	state.mu.Lock()
	gotValue := state.value
	liveAfterWith := state.retains - state.releases
	retainsAfterWith, releasesAfterWith := state.retains, state.releases
	state.mu.Unlock()
	if gotValue != 12 {
		t.Fatalf("probe.Value = %d, want 12", gotValue)
	}
	// The source variable and holder field own the only references after the
	// With statement. The temporary reference returned by Property Get must
	// be released when the With scope ends.
	if liveAfterWith != 2 {
		t.Fatalf("live references after With = %d (AddRef=%d Release=%d), want 2", liveAfterWith, retainsAfterWith, releasesAfterWith)
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("close context: %v", err)
	}
	state.mu.Lock()
	defer state.mu.Unlock()
	if state.retains != state.releases {
		t.Fatalf("object references unbalanced after context close: AddRef=%d Release=%d", state.retains, state.releases)
	}
}


func TestWithReceiverLeaseReleaseFailureIsRetainedForContextRetry(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	objectType := &ast.TypeReference{Name: "Object", IsObject: true}
	holderModule := &ast.Module{
		Name: "WithLeaseRetryHolder",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Access: ast.PrivateAccess, Variables: []*ast.VariableDeclarator{{Name: "mValue", Type: objectType}}},
			&ast.ProcedureDeclaration{Access: ast.PublicAccess, Kind: ast.PropertyGetProcedure, Name: "Value", ReturnType: objectType, Body: parseStatementsForContext("Set Value = mValue")},
			&ast.ProcedureDeclaration{Access: ast.PublicAccess, Kind: ast.PropertySetProcedure, Name: "Value", Parameters: []*ast.Parameter{{Name: "newValue", Type: objectType, Passing: ast.ByVal}}, Body: parseStatementsForContext("Set mValue = newValue")},
		},
	}
	if err := ctx.RegisterClassModule(holderModule); err != nil {
		t.Fatalf("register holder class: %v", err)
	}
	state := &withLeaseProbeState{value: 2}
	probe := runtime.ObjectValue(&withLeaseProbeObject{state: state})
	holder, err := ctx.Evaluate(parseExpressionForContext("New WithLeaseRetryHolder"))
	if err != nil {
		t.Fatalf("create holder: %v", err)
	}
	if err := ctx.DeclareVariable("probe", probe); err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("holder", holder); err != nil {
		t.Fatal(err)
	}
	if err := ctx.Execute(parseStatementsForContext("Set holder.Value = probe")); err != nil {
		t.Fatalf("store probe: %v", err)
	}
	state.mu.Lock()
	baselineAttempts, baselineReleases := state.releaseAttempts, state.releases
	state.releaseFailures = 1
	state.mu.Unlock()
	err = ctx.Execute(parseStatementsForContext(
		"With holder.Value\n" +
			"  .Value = .Value + 3\n" +
			"End With",
	))
	if err == nil || !strings.Contains(err.Error(), "simulated Host Release failure") {
		t.Fatalf("With should report its failed receiver release, got %v", err)
	}
	if len(ctx.pendingVariantCleanup) != 1 {
		t.Fatalf("pending Variant cleanup entries = %d, want 1", len(ctx.pendingVariantCleanup))
	}
	state.mu.Lock()
	valueAfterWith := state.value
	attemptsAfterWith := state.releaseAttempts
	releasesAfterWith := state.releases
	state.mu.Unlock()
	if valueAfterWith != 5 {
		t.Fatalf("probe.Value after With = %d, want 5", valueAfterWith)
	}
	if attemptsAfterWith-baselineAttempts != 1 || releasesAfterWith-baselineReleases != 0 {
		t.Fatalf("release attempts/successes after With = %d/%d, want 1/0", attemptsAfterWith, releasesAfterWith)
	}
// The source variable, holder field, and failed With receiver are three
	// independent live leases. Context teardown must release all three.
	if err := ctx.Close(); err != nil {
		t.Fatalf("context Close should retry the retained With receiver lease: %v", err)
	}
	state.mu.Lock()
	defer state.mu.Unlock()
	if state.releaseAttempts-baselineAttempts != 4 || state.releases-baselineReleases != 3 {
		t.Fatalf("release attempts/successes after retry = %d/%d, want 4/3 (receiver retry plus source and holder-field teardown)", state.releaseAttempts-baselineAttempts, state.releases-baselineReleases)
	}
	if state.retains != state.releases {
		t.Fatalf("object references unbalanced after retry: AddRef=%d Release=%d", state.retains, state.releases)
	}
}


func TestNestedWithPropertyGetReceiversReleaseAtTheirOwnScopeExit(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	objectType := &ast.TypeReference{Name: "Object", IsObject: true}
	holderModule := &ast.Module{
		Name: "NestedWithLeaseHolder",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Access: ast.PrivateAccess, Variables: []*ast.VariableDeclarator{{Name: "mValue", Type: objectType}}},
			&ast.ProcedureDeclaration{Access: ast.PublicAccess, Kind: ast.PropertyGetProcedure, Name: "Value", ReturnType: objectType, Body: parseStatementsForContext("Set Value = mValue")},
			&ast.ProcedureDeclaration{Access: ast.PublicAccess, Kind: ast.PropertySetProcedure, Name: "Value", Parameters: []*ast.Parameter{{Name: "newValue", Type: objectType, Passing: ast.ByVal}}, Body: parseStatementsForContext("Set mValue = newValue")},
		},
	}
	if err := ctx.RegisterClassModule(holderModule); err != nil {
		t.Fatalf("register holder class: %v", err)
	}
	state := &withLeaseProbeState{value: 1}
	probe := runtime.ObjectValue(&withLeaseProbeObject{state: state})
	holder, err := ctx.Evaluate(parseExpressionForContext("New NestedWithLeaseHolder"))
	if err != nil {
		t.Fatalf("create holder: %v", err)
	}
	if err := ctx.DeclareVariable("probe", probe); err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("holder", holder); err != nil {
		t.Fatal(err)
	}
	if err := ctx.Execute(parseStatementsForContext("Set holder.Value = probe")); err != nil {
		t.Fatalf("store probe: %v", err)
	}
	if err := ctx.Execute(parseStatementsForContext(
		"With holder.Value\n" +
			"  With holder.Value\n" +
			"    .Value = .Value + 1\n" +
			"  End With\n" +
			"  .Value = .Value + 2\n" +
			"End With",
	)); err != nil {
		t.Fatalf("execute nested With over Property Get results: %v", err)
	}
	state.mu.Lock()
	gotValue := state.value
	liveAfterNestedWith := state.retains - state.releases
	retainsAfterNestedWith, releasesAfterNestedWith := state.retains, state.releases
	state.mu.Unlock()
	if gotValue != 4 {
		t.Fatalf("probe.Value = %d, want 4", gotValue)
	}
	if liveAfterNestedWith != 2 {
		t.Fatalf("live references after nested With = %d (AddRef=%d Release=%d), want 2", liveAfterNestedWith, retainsAfterNestedWith, releasesAfterNestedWith)
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("close context: %v", err)
	}
	state.mu.Lock()
	defer state.mu.Unlock()
	if state.retains != state.releases {
		t.Fatalf("object references unbalanced after context close: AddRef=%d Release=%d", state.retains, state.releases)
	}
}


func TestWithPropertyGetReceiverRemainsOwnedAcrossResumeNextContinuation(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	objectType := &ast.TypeReference{Name: "Object", IsObject: true}
	holderModule := &ast.Module{
		Name: "WithResumeLeaseHolder",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Access: ast.PrivateAccess, Variables: []*ast.VariableDeclarator{{Name: "mValue", Type: objectType}}},
			&ast.ProcedureDeclaration{Access: ast.PublicAccess, Kind: ast.PropertyGetProcedure, Name: "Value", ReturnType: objectType, Body: parseStatementsForContext("Set Value = mValue")},
			&ast.ProcedureDeclaration{Access: ast.PublicAccess, Kind: ast.PropertySetProcedure, Name: "Value", Parameters: []*ast.Parameter{{Name: "newValue", Type: objectType, Passing: ast.ByVal}}, Body: parseStatementsForContext("Set mValue = newValue")},
		},
	}
	if err := ctx.RegisterClassModule(holderModule); err != nil {
		t.Fatalf("register holder class: %v", err)
	}
	state := &withLeaseProbeState{value: 5}
	probe := runtime.ObjectValue(&withLeaseProbeObject{state: state})
	holder, err := ctx.Evaluate(parseExpressionForContext("New WithResumeLeaseHolder"))
	if err != nil {
		t.Fatalf("create holder: %v", err)
	}
	for name, value := range map[string]runtime.Variant{"probe": probe, "holder": holder} {
		if err := ctx.DeclareVariable(name, value); err != nil {
			t.Fatalf("declare %s: %v", name, err)
		}
	}
	if err := ctx.Execute(parseStatementsForContext("Set holder.Value = probe")); err != nil {
		t.Fatalf("store probe: %v", err)
	}
	module := &ast.Module{
		Name: "WithResumeLeaseProgram",
		Declarations: []ast.Declaration{
			procedure("RunWithResumeLease", ast.SubProcedure, nil, nil,
				"On Error GoTo Failed\n"+
					"With holder.Value\n"+
					"  Err.Raise 765, \"with.resume.lease\", \"resume inside With\"\n"+
					"  .Value = .Value + 2\n"+
					"End With\n"+
					"GoTo Finished\n"+
					"Failed:\n"+
					"Resume Next\n"+
					"Finished:\n"+
					"completed = 1"),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register program module: %v", err)
	}
	if err := ctx.DeclareVariable("completed", runtime.Long(0)); err != nil {
		t.Fatal(err)
	}
	if err := ctx.Execute(parseStatementsForContext("RunWithResumeLease")); err != nil {
		t.Fatalf("Resume Next should continue inside With: %v", err)
	}
	state.mu.Lock()
	gotValue := state.value
	liveAfterResume := state.retains - state.releases
	state.mu.Unlock()
	if gotValue != 7 {
		t.Fatalf("probe.Value after Resume Next = %d, want 7", gotValue)
	}
	if liveAfterResume < 3 {
		t.Fatalf("live object references after Resume Next = %d, want source, holder field, and suspended With owner", liveAfterResume)
	}
	if len(ctx.pendingVariantCleanup) == 0 {
		t.Fatal("suspended With receiver owner was not retained for context cleanup")
	}
	// The continuation owner is deliberately held until context teardown.
	// Make its first Release fail to verify that teardown preserves the exact
	// cleanup obligation and a subsequent Close retries it rather than losing it.
	state.mu.Lock()
	state.releaseFailures = 1
	state.mu.Unlock()
	if err := ctx.Close(); err == nil || !strings.Contains(err.Error(), "simulated Host Release failure") {
		t.Fatalf("first Close should report the transferred receiver lease failure, got %v", err)
	}
	state.mu.Lock()
	releasesAfterFailure := state.releases
	retainsAfterFailure := state.retains
	state.mu.Unlock()
	if releasesAfterFailure >= retainsAfterFailure {
		t.Fatalf("failed context cleanup unexpectedly balanced all references: AddRef=%d Release=%d",
			retainsAfterFailure, releasesAfterFailure)
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("second Close should retry retained object-reference cleanup: %v", err)
	}
	state.mu.Lock()
	defer state.mu.Unlock()
	if state.retains != state.releases {
		t.Fatalf("object references unbalanced after context cleanup retry: AddRef=%d Release=%d", state.retains, state.releases)
	}
}


func TestWithPropertyGetReceiverRemainsOwnedWhenResumeContinuationIsAbandoned(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	objectType := &ast.TypeReference{Name: "Object", IsObject: true}
	holderModule := &ast.Module{
		Name: "WithAbandonedResumeHolder",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Access: ast.PrivateAccess, Variables: []*ast.VariableDeclarator{{Name: "mValue", Type: objectType}}},
			&ast.ProcedureDeclaration{Access: ast.PublicAccess, Kind: ast.PropertyGetProcedure, Name: "Value", ReturnType: objectType, Body: parseStatementsForContext("Set Value = mValue")},
			&ast.ProcedureDeclaration{Access: ast.PublicAccess, Kind: ast.PropertySetProcedure, Name: "Value", Parameters: []*ast.Parameter{{Name: "newValue", Type: objectType, Passing: ast.ByVal}}, Body: parseStatementsForContext("Set mValue = newValue")},
		},
	}
	if err := ctx.RegisterClassModule(holderModule); err != nil {
		t.Fatalf("register holder class: %v", err)
	}
	state := &withLeaseProbeState{value: 11}
	probe := runtime.ObjectValue(&withLeaseProbeObject{state: state})
	holder, err := ctx.Evaluate(parseExpressionForContext("New WithAbandonedResumeHolder"))
	if err != nil {
		t.Fatalf("create holder: %v", err)
	}
	if err := ctx.DeclareVariable("probe", probe); err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("holder", holder); err != nil {
		t.Fatal(err)
	}
	if err := ctx.Execute(parseStatementsForContext("Set holder.Value = probe")); err != nil {
		t.Fatalf("store probe: %v", err)
	}
	module := &ast.Module{
		Name: "WithAbandonedResumeProgram",
		Declarations: []ast.Declaration{
			procedure("RunWithAbandonedResume", ast.SubProcedure, nil, nil,
				"On Error GoTo Failed\n"+
					"With holder.Value\n"+
					"  Err.Raise 766, \"with.resume.abandoned\", \"abandon continuation\"\n"+
					"  .Value = .Value + 100\n"+
					"End With\n"+
					"GoTo Finished\n"+
					"Failed:\n"+
					"On Error GoTo 0\n"+
					"GoTo Finished\n"+
					"Finished:\n"+
					"completed = 1"),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register program module: %v", err)
	}
	if err := ctx.DeclareVariable("completed", runtime.Long(0)); err != nil {
		t.Fatal(err)
	}
	if err := ctx.Execute(parseStatementsForContext("RunWithAbandonedResume")); err != nil {
		t.Fatalf("error handler should abandon the nested continuation: %v", err)
	}
	state.mu.Lock()
	gotValue := state.value
	liveAfterHandler := state.retains - state.releases
	state.mu.Unlock()
	if gotValue != 11 {
		t.Fatalf("probe.Value after abandoned continuation = %d, want 11", gotValue)
	}
	if liveAfterHandler < 3 {
		t.Fatalf("live object references after abandoning continuation = %d, want source, holder field, and retained With owner", liveAfterHandler)
	}
	if len(ctx.pendingVariantCleanup) == 0 {
		t.Fatal("abandoned continuation receiver owner was not retained for context cleanup")
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("close context: %v", err)
	}
	state.mu.Lock()
	defer state.mu.Unlock()
	if state.retains != state.releases {
		t.Fatalf("object references unbalanced after abandoned continuation cleanup: AddRef=%d Release=%d", state.retains, state.releases)
	}
}


func TestWithIndexedPropertyReceiverEvaluatesIndexAndGetterExactlyOnce(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	indexCalls, getterCalls := 0, 0
	if err := ctx.RegisterBuiltinFunction("NextWithIndex", func([]runtime.Variant) (runtime.Variant, error) {
		indexCalls++
		return runtime.Long(1), nil
	}); err != nil {
		t.Fatalf("register index function: %v", err)
	}
	if err := ctx.RegisterBuiltinFunction("RecordWithGetter", func([]runtime.Variant) (runtime.Variant, error) {
		getterCalls++
		return runtime.Empty(), nil
	}); err != nil {
		t.Fatalf("register getter counter: %v", err)
	}

	longType := &ast.TypeReference{Name: "Long"}
	objectType := &ast.TypeReference{Name: "Object", IsObject: true}
	childModule := &ast.Module{
		Name: "WithSingleEvaluationChild",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Access: ast.PublicAccess, Variables: []*ast.VariableDeclarator{{Name: "Value", Type: longType}}},
		},
	}
	holderModule := &ast.Module{
		Name: "WithSingleEvaluationHolder",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Access: ast.PrivateAccess, Variables: []*ast.VariableDeclarator{{Name: "mChild", Type: objectType}}},
			&ast.ProcedureDeclaration{
				Access: ast.PublicAccess, Kind: ast.PropertyGetProcedure, Name: "Item",
				Parameters: []*ast.Parameter{{Name: "index", Type: longType, Passing: ast.ByVal}},
				ReturnType: objectType,
				Body: parseStatementsForContext("RecordWithGetter()\nSet Item = mChild"),
			},
			&ast.ProcedureDeclaration{
				Access: ast.PublicAccess, Kind: ast.PropertySetProcedure, Name: "Item",
				Parameters: []*ast.Parameter{
					{Name: "index", Type: longType, Passing: ast.ByVal},
					{Name: "value", Type: objectType, Passing: ast.ByVal},
				},
				Body: parseStatementsForContext("Set mChild = value"),
			},
		},
	}
	if err := ctx.RegisterClassModules([]*ast.Module{childModule, holderModule}); err != nil {
		t.Fatalf("register classes: %v", err)
	}
	child, err := ctx.Evaluate(parseExpressionForContext("New WithSingleEvaluationChild"))
	if err != nil {
		t.Fatalf("create child: %v", err)
	}
	holder, err := ctx.Evaluate(parseExpressionForContext("New WithSingleEvaluationHolder"))
	if err != nil {
		t.Fatalf("create holder: %v", err)
	}
	if err := ctx.DeclareVariable("child", child); err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("holder", holder); err != nil {
		t.Fatal(err)
	}
	if err := ctx.Execute(parseStatementsForContext("Set holder.Item(1) = child")); err != nil {
		t.Fatalf("initialize indexed property: %v", err)
	}

	if err := ctx.Execute(parseStatementsForContext(
		"With holder.Item(NextWithIndex())\n" +
			"  .Value = 42\n" +
			"End With",
	)); err != nil {
		t.Fatalf("execute With over indexed Property Get: %v", err)
	}
	if indexCalls != 1 || getterCalls != 1 {
		t.Fatalf("receiver side effects: index=%d getter=%d, want exactly 1/1", indexCalls, getterCalls)
	}
	value, err := ctx.Evaluate(parseExpressionForContext("child.Value"))
	if err != nil {
		t.Fatalf("read child value: %v", err)
	}
	if got, valueErr := value.Int64(); valueErr != nil || got != 42 {
		t.Fatalf("child.Value = %v (%v), want 42", value, valueErr)
	}
	if len(ctx.withStack) != 0 || len(ctx.withCellStack) != 0 || ctx.executeDepth != 0 || ctx.callDepth != 0 {
		t.Fatalf("execution scopes leaked: with=%d cells=%d execute=%d call=%d",
			len(ctx.withStack), len(ctx.withCellStack), ctx.executeDepth, ctx.callDepth)
	}
}


func TestWithIndexedPropertyGetterFailureDoesNotLeakReceiverScope(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	indexCalls, getterCalls := 0, 0
	getterFailure := errors.New("indexed Property Get failed")
	if err := ctx.RegisterBuiltinFunction("NextFailingWithIndex", func([]runtime.Variant) (runtime.Variant, error) {
		indexCalls++
		return runtime.Long(1), nil
	}); err != nil {
		t.Fatalf("register index function: %v", err)
	}
	if err := ctx.RegisterBuiltinFunction("FailWithIndexedGetter", func([]runtime.Variant) (runtime.Variant, error) {
		getterCalls++
		return runtime.Variant{}, getterFailure
	}); err != nil {
		t.Fatalf("register failing getter probe: %v", err)
	}

	objectType := &ast.TypeReference{Name: "Object", IsObject: true}
	longType := &ast.TypeReference{Name: "Long"}
	childModule := &ast.Module{
		Name: "WithFailingIndexedChild",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Access: ast.PublicAccess, Variables: []*ast.VariableDeclarator{{Name: "Value", Type: longType}}},
		},
	}
	holderModule := &ast.Module{
		Name: "WithFailingIndexedHolder",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Access: ast.PrivateAccess, Variables: []*ast.VariableDeclarator{{Name: "mChild", Type: objectType}}},
			&ast.ProcedureDeclaration{
				Access: ast.PublicAccess, Kind: ast.PropertyGetProcedure, Name: "Item",
				Parameters: []*ast.Parameter{{Name: "index", Type: longType, Passing: ast.ByVal}},
				ReturnType: objectType,
				Body: parseStatementsForContext("FailWithIndexedGetter()\nSet Item = mChild"),
			},
			&ast.ProcedureDeclaration{
				Access: ast.PublicAccess, Kind: ast.PropertySetProcedure, Name: "Item",
				Parameters: []*ast.Parameter{
					{Name: "index", Type: longType, Passing: ast.ByVal},
					{Name: "value", Type: objectType, Passing: ast.ByVal},
				},
				Body: parseStatementsForContext("Set mChild = value"),
			},
		},
	}
	if err := ctx.RegisterClassModules([]*ast.Module{childModule, holderModule}); err != nil {
		t.Fatalf("register classes: %v", err)
	}
	child, err := ctx.Evaluate(parseExpressionForContext("New WithFailingIndexedChild"))
	if err != nil {
		t.Fatalf("create child: %v", err)
	}
	holder, err := ctx.Evaluate(parseExpressionForContext("New WithFailingIndexedHolder"))
	if err != nil {
		t.Fatalf("create holder: %v", err)
	}
	if err := ctx.DeclareVariable("child", child); err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("holder", holder); err != nil {
		t.Fatal(err)
	}
	if err := ctx.Execute(parseStatementsForContext("Set holder.Item(1) = child")); err != nil {
		t.Fatalf("initialize indexed property: %v", err)
	}

	err = ctx.Execute(parseStatementsForContext(
		"With holder.Item(NextFailingWithIndex())\n" +
			"  .Value = 42\n" +
			"End With",
	))
	if !errors.Is(err, getterFailure) {
		t.Fatalf("With execution error = %v, want indexed getter failure", err)
	}
	if indexCalls != 1 || getterCalls != 1 {
		t.Fatalf("receiver side effects: index=%d getter=%d, want exactly 1/1", indexCalls, getterCalls)
	}
	if len(ctx.withStack) != 0 || len(ctx.withCellStack) != 0 || ctx.executeDepth != 0 || ctx.callDepth != 0 || len(ctx.callStack) != 0 {
		t.Fatalf("failed receiver evaluation leaked scopes: with=%d cells=%d execute=%d call=%d stack=%#v",
			len(ctx.withStack), len(ctx.withCellStack), ctx.executeDepth, ctx.callDepth, ctx.callStack)
	}
}


func TestWithNestedIndexedPropertyReceiverEvaluatesEachGetterOnce(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	indexCalls, outerGetterCalls, indexedGetterCalls := 0, 0, 0
	for name, counter := range map[string]*int{
		"NextNestedWithIndex": &indexCalls,
		"RecordNestedWithOuterGetter": &outerGetterCalls,
		"RecordNestedWithIndexedGetter": &indexedGetterCalls,
	} {
		counter := counter
		if err := ctx.RegisterBuiltinFunction(name, func([]runtime.Variant) (runtime.Variant, error) {
			*counter++
			if name == "NextNestedWithIndex" {
				return runtime.Long(1), nil
			}
			return runtime.Empty(), nil
		}); err != nil {
			t.Fatalf("register %s: %v", name, err)
		}
	}

	objectType := &ast.TypeReference{Name: "Object", IsObject: true}
	longType := &ast.TypeReference{Name: "Long"}
	leafModule := &ast.Module{
		Name: "WithNestedIndexedLeaf", Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Access: ast.PublicAccess, Variables: []*ast.VariableDeclarator{{Name: "Value", Type: longType}}},
		},
	}
	indexedModule := &ast.Module{
		Name: "WithNestedIndexedCollection", Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Access: ast.PrivateAccess, Variables: []*ast.VariableDeclarator{{Name: "mLeaf", Type: objectType}}},
			&ast.ProcedureDeclaration{
				Access: ast.PublicAccess, Kind: ast.PropertyGetProcedure, Name: "Item",
				Parameters: []*ast.Parameter{{Name: "index", Type: longType, Passing: ast.ByVal}},
				ReturnType: objectType,
				Body: parseStatementsForContext("RecordNestedWithIndexedGetter()\nSet Item = mLeaf"),
			},
			&ast.ProcedureDeclaration{
				Access: ast.PublicAccess, Kind: ast.PropertySetProcedure, Name: "Item",
				Parameters: []*ast.Parameter{{Name: "index", Type: longType, Passing: ast.ByVal}, {Name: "value", Type: objectType, Passing: ast.ByVal}},
				Body: parseStatementsForContext("Set mLeaf = value"),
			},
		},
	}
	rootModule := &ast.Module{
		Name: "WithNestedIndexedRoot", Kind: ast.ClassModule,
		Declarations: []ast.Declaration{&ast.VariableDeclaration{Access: ast.PrivateAccess, Variables: []*ast.VariableDeclarator{{Name: "mCollection", Type: objectType}}}},
	}
	rootModule.Declarations = append(rootModule.Declarations,
		&ast.ProcedureDeclaration{
			Access: ast.PublicAccess, Kind: ast.PropertyGetProcedure, Name: "Child",
			ReturnType: objectType,
			Body: parseStatementsForContext("RecordNestedWithOuterGetter()\nSet Child = mCollection"),
		},
		&ast.ProcedureDeclaration{
			Access: ast.PublicAccess, Kind: ast.PropertySetProcedure, Name: "Child",
			Parameters: []*ast.Parameter{{Name: "value", Type: objectType, Passing: ast.ByVal}},
			Body: parseStatementsForContext("Set mCollection = value"),
		},
	)
	if err := ctx.RegisterClassModules([]*ast.Module{leafModule, indexedModule, rootModule}); err != nil {
		t.Fatalf("register classes: %v", err)
	}
	leaf, err := ctx.Evaluate(parseExpressionForContext("New WithNestedIndexedLeaf"))
	if err != nil { t.Fatalf("create leaf: %v", err) }
	collection, err := ctx.Evaluate(parseExpressionForContext("New WithNestedIndexedCollection"))
	if err != nil { t.Fatalf("create collection: %v", err) }
	root, err := ctx.Evaluate(parseExpressionForContext("New WithNestedIndexedRoot"))
	if err != nil { t.Fatalf("create root: %v", err) }
	for name, value := range map[string]runtime.Variant{"leaf": leaf, "collection": collection, "root": root} {
		if err := ctx.DeclareVariable(name, value); err != nil { t.Fatalf("declare %s: %v", name, err) }
	}
	if err := ctx.Execute(parseStatementsForContext(
		"Set collection.Item(1) = leaf\nSet root.Child = collection",
	)); err != nil {
		t.Fatalf("initialize nested receiver: %v", err)
	}
	if err := ctx.Execute(parseStatementsForContext(
		"With root.Child.Item(NextNestedWithIndex())\n" +
			"  .Value = 73\n" +
			"End With",
	)); err != nil {
		t.Fatalf("execute With over nested indexed Property Get: %v", err)
	}
	if indexCalls != 1 || outerGetterCalls != 1 || indexedGetterCalls != 1 {
		t.Fatalf("nested receiver evaluations: index=%d outerGetter=%d indexedGetter=%d, want 1/1/1",
			indexCalls, outerGetterCalls, indexedGetterCalls)
	}
	value, err := ctx.Evaluate(parseExpressionForContext("leaf.Value"))
	if err != nil { t.Fatalf("read leaf.Value: %v", err) }
	if got, valueErr := value.Int64(); valueErr != nil || got != 73 {
		t.Fatalf("leaf.Value = %v (%v), want 73", value, valueErr)
	}
	if len(ctx.withStack) != 0 || len(ctx.withCellStack) != 0 || ctx.executeDepth != 0 || ctx.callDepth != 0 || len(ctx.callStack) != 0 {
		t.Fatalf("nested With leaked state: with=%d cells=%d execute=%d call=%d stack=%#v",
			len(ctx.withStack), len(ctx.withCellStack), ctx.executeDepth, ctx.callDepth, ctx.callStack)
	}
}


func TestWithNestedIndexedReceiverStopsAfterIntermediateGetterFailure(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	indexCalls, outerGetterCalls, indexedGetterCalls := 0, 0, 0
	outerFailure := errors.New("intermediate Child Property Get failed")
	if err := ctx.RegisterBuiltinFunction("FailNestedWithOuterGetter", func([]runtime.Variant) (runtime.Variant, error) {
		outerGetterCalls++
		return runtime.Variant{}, outerFailure
	}); err != nil {
		t.Fatalf("register failing outer getter: %v", err)
	}
	if err := ctx.RegisterBuiltinFunction("NextAfterNestedWithGetter", func([]runtime.Variant) (runtime.Variant, error) {
		indexCalls++
		return runtime.Long(1), nil
	}); err != nil {
		t.Fatalf("register index function: %v", err)
	}
	if err := ctx.RegisterBuiltinFunction("RecordAfterNestedWithGetter", func([]runtime.Variant) (runtime.Variant, error) {
		indexedGetterCalls++
		return runtime.Empty(), nil
	}); err != nil {
		t.Fatalf("register indexed getter counter: %v", err)
	}

	objectType := &ast.TypeReference{Name: "Object", IsObject: true}
	longType := &ast.TypeReference{Name: "Long"}
	collectionModule := &ast.Module{
		Name: "WithIntermediateFailureCollection", Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Access: ast.PrivateAccess, Variables: []*ast.VariableDeclarator{{Name: "mChild", Type: objectType}}},
			&ast.ProcedureDeclaration{
				Access: ast.PublicAccess, Kind: ast.PropertyGetProcedure, Name: "Item",
				Parameters: []*ast.Parameter{{Name: "index", Type: longType, Passing: ast.ByVal}},
				ReturnType: objectType,
				Body: parseStatementsForContext("RecordAfterNestedWithGetter()\nSet Item = mChild"),
			},
		},
	}
	rootModule := &ast.Module{
		Name: "WithIntermediateFailureRoot", Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Access: ast.PrivateAccess, Variables: []*ast.VariableDeclarator{{Name: "mCollection", Type: objectType}}},
			&ast.ProcedureDeclaration{
				Access: ast.PublicAccess, Kind: ast.PropertyGetProcedure, Name: "Child",
				ReturnType: objectType,
				Body: parseStatementsForContext("FailNestedWithOuterGetter()\nSet Child = mCollection"),
			},
		},
	}
	if err := ctx.RegisterClassModules([]*ast.Module{collectionModule, rootModule}); err != nil {
		t.Fatalf("register classes: %v", err)
	}
	root, err := ctx.Evaluate(parseExpressionForContext("New WithIntermediateFailureRoot"))
	if err != nil {
		t.Fatalf("create root: %v", err)
	}
	if err := ctx.DeclareVariable("root", root); err != nil {
		t.Fatal(err)
	}

	err = ctx.Execute(parseStatementsForContext(
		"With root.Child.Item(NextAfterNestedWithGetter())\n" +
			"  .Value = 99\n" +
			"End With",
	))
	if !errors.Is(err, outerFailure) {
		t.Fatalf("With error = %v, want original intermediate getter error", err)
	}
	if outerGetterCalls != 1 {
		t.Fatalf("intermediate getter calls = %d, want 1", outerGetterCalls)
	}
	if indexCalls != 0 || indexedGetterCalls != 0 {
		t.Fatalf("evaluation continued after intermediate failure: index=%d indexedGetter=%d, want 0/0",
			indexCalls, indexedGetterCalls)
	}
	if len(ctx.withStack) != 0 || len(ctx.withCellStack) != 0 || ctx.executeDepth != 0 || ctx.callDepth != 0 || len(ctx.callStack) != 0 {
		t.Fatalf("intermediate failure leaked state: with=%d cells=%d execute=%d call=%d stack=%#v",
			len(ctx.withStack), len(ctx.withCellStack), ctx.executeDepth, ctx.callDepth, ctx.callStack)
	}
}


func TestWithReceiverFailureUnderResumeNextSkipsBodyAndContinues(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	receiverFailure := errors.New("With receiver evaluation failed")
	receiverCalls, bodyCalls := 0, 0
	if err := ctx.RegisterBuiltinFunction("FailWithReceiverForResumeNext", func([]runtime.Variant) (runtime.Variant, error) {
		receiverCalls++
		return runtime.Variant{}, receiverFailure
	}); err != nil {
		t.Fatalf("register failing receiver: %v", err)
	}
	if err := ctx.RegisterBuiltinFunction("RecordWithBodyExecution", func([]runtime.Variant) (runtime.Variant, error) {
		bodyCalls++
		return runtime.Empty(), nil
	}); err != nil {
		t.Fatalf("register body recorder: %v", err)
	}
	if err := ctx.DeclareVariable("continuedAfterWithFailure", runtime.Long(0)); err != nil {
		t.Fatalf("declare continuation marker: %v", err)
	}

	err := ctx.Execute(parseStatementsForContext(
		"On Error Resume Next\n" +
			"With FailWithReceiverForResumeNext()\n" +
			"  RecordWithBodyExecution()\n" +
			"End With\n" +
			"continuedAfterWithFailure = 1",
	))
	if err != nil {
		t.Fatalf("Resume Next should handle receiver evaluation failure: %v", err)
	}
	if receiverCalls != 1 {
		t.Fatalf("receiver calls = %d, want 1", receiverCalls)
	}
	if bodyCalls != 0 {
		t.Fatalf("With body executed %d times after receiver failure, want 0", bodyCalls)
	}
	value, err := ctx.Resolve("continuedAfterWithFailure")
	if err != nil {
		t.Fatalf("resolve continuation marker: %v", err)
	}
	if got, valueErr := value.Int64(); valueErr != nil || got != 1 {
		t.Fatalf("continuation marker = %v (%v), want 1", value, valueErr)
	}
	if len(ctx.withStack) != 0 || len(ctx.withCellStack) != 0 || ctx.executeDepth != 0 || ctx.callDepth != 0 || len(ctx.callStack) != 0 {
		t.Fatalf("Resume Next after receiver failure leaked state: with=%d cells=%d execute=%d call=%d stack=%#v",
			len(ctx.withStack), len(ctx.withCellStack), ctx.executeDepth, ctx.callDepth, ctx.callStack)
	}
}


func TestWithPropertyGetReceiverReleasesLeaseWhenBodyFailsUnderResumeNext(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	objectType := &ast.TypeReference{Name: "Object", IsObject: true}
	holderModule := &ast.Module{
		Name: "WithLeaseResumeNextHolder", Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Access: ast.PrivateAccess, Variables: []*ast.VariableDeclarator{{Name: "mValue", Type: objectType}}},
			&ast.ProcedureDeclaration{
				Access: ast.PublicAccess, Kind: ast.PropertyGetProcedure, Name: "Value",
				ReturnType: objectType, Body: parseStatementsForContext("Set Value = mValue"),
			},
			&ast.ProcedureDeclaration{
				Access: ast.PublicAccess, Kind: ast.PropertySetProcedure, Name: "Value",
				Parameters: []*ast.Parameter{{Name: "newValue", Type: objectType, Passing: ast.ByVal}},
				Body: parseStatementsForContext("Set mValue = newValue"),
			},
		},
	}
	if err := ctx.RegisterClassModule(holderModule); err != nil {
		t.Fatalf("register holder class: %v", err)
	}
	state := &withLeaseProbeState{value: 5}
	if err := ctx.DeclareVariable("probe", runtime.ObjectValue(&withLeaseProbeObject{state: state})); err != nil {
		t.Fatalf("declare probe: %v", err)
	}
	holder, err := ctx.Evaluate(parseExpressionForContext("New WithLeaseResumeNextHolder"))
	if err != nil {
		t.Fatalf("create holder: %v", err)
	}
	if err := ctx.DeclareVariable("holder", holder); err != nil {
		t.Fatalf("declare holder: %v", err)
	}
	if err := ctx.DeclareVariable("continued", runtime.Long(0)); err != nil {
		t.Fatalf("declare continuation marker: %v", err)
	}
	if err := ctx.Execute(parseStatementsForContext("Set holder.Value = probe")); err != nil {
		t.Fatalf("initialize holder: %v", err)
	}

	if err := ctx.Execute(parseStatementsForContext(
		"On Error Resume Next\n" +
			"With holder.Value\n" +
			"  Err.Raise 781, \"with.body.lease\", \"body failed after receiver acquisition\"\n" +
			"End With\n" +
			"continued = 1",
	)); err != nil {
		t.Fatalf("Resume Next should handle With body failure: %v", err)
	}
	assertErrMetadata(t, ctx, 781, "body failed after receiver acquisition", "with.body.lease")
	if value, err := ctx.Resolve("continued"); err != nil {
		t.Fatalf("resolve continuation marker: %v", err)
	} else if got, valueErr := value.Int64(); valueErr != nil || got != 1 {
		t.Fatalf("continuation marker = %v (%v), want 1", value, valueErr)
	}

	state.mu.Lock()
	live := state.retains - state.releases
	retains, releases := state.retains, state.releases
	state.mu.Unlock()
	if live != 2 {
		t.Fatalf("live receiver references after handled body failure = %d (Retain=%d Release=%d), want source + holder field", live, retains, releases)
	}
	if len(ctx.withStack) != 0 || len(ctx.withCellStack) != 0 || ctx.executeDepth != 0 || ctx.callDepth != 0 || len(ctx.callStack) != 0 {
		t.Fatalf("handled body failure leaked execution state: with=%d cells=%d execute=%d call=%d stack=%#v",
			len(ctx.withStack), len(ctx.withCellStack), ctx.executeDepth, ctx.callDepth, ctx.callStack)
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("close context: %v", err)
	}
	state.mu.Lock()
	defer state.mu.Unlock()
	if state.retains != state.releases {
		t.Fatalf("object references unbalanced after context close: Retain=%d Release=%d", state.retains, state.releases)
	}
}


func TestWithBodyFailurePreservesPrimaryErrorAndRetriesReceiverLeaseCleanup(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	objectType := &ast.TypeReference{Name: "Object", IsObject: true}
	holderModule := &ast.Module{
		Name: "WithBodyAndLeaseFailureHolder", Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Access: ast.PrivateAccess, Variables: []*ast.VariableDeclarator{{Name: "mValue", Type: objectType}}},
			&ast.ProcedureDeclaration{
				Access: ast.PublicAccess, Kind: ast.PropertyGetProcedure, Name: "Value",
				ReturnType: objectType, Body: parseStatementsForContext("Set Value = mValue"),
			},
			&ast.ProcedureDeclaration{
				Access: ast.PublicAccess, Kind: ast.PropertySetProcedure, Name: "Value",
				Parameters: []*ast.Parameter{{Name: "newValue", Type: objectType, Passing: ast.ByVal}},
				Body: parseStatementsForContext("Set mValue = newValue"),
			},
		},
	}
	if err := ctx.RegisterClassModule(holderModule); err != nil {
		t.Fatalf("register holder class: %v", err)
	}
	bodyFailure := errors.New("primary With body failure")
	if err := ctx.RegisterBuiltinFunction("FailWithBodyBeforeLeaseRelease", func([]runtime.Variant) (runtime.Variant, error) {
		return runtime.Variant{}, bodyFailure
	}); err != nil {
		t.Fatalf("register body failure: %v", err)
	}
	state := &withLeaseProbeState{value: 8}
	if err := ctx.DeclareVariable("probe", runtime.ObjectValue(&withLeaseProbeObject{state: state})); err != nil {
		t.Fatalf("declare probe: %v", err)
	}
	holder, err := ctx.Evaluate(parseExpressionForContext("New WithBodyAndLeaseFailureHolder"))
	if err != nil {
		t.Fatalf("create holder: %v", err)
	}
	if err := ctx.DeclareVariable("holder", holder); err != nil {
		t.Fatalf("declare holder: %v", err)
	}
	if err := ctx.Execute(parseStatementsForContext("Set holder.Value = probe")); err != nil {
		t.Fatalf("initialize holder: %v", err)
	}
	state.mu.Lock()
	baselineAttempts, baselineReleases := state.releaseAttempts, state.releases
	baselineStacks := len(state.releaseStacks)
	state.releaseFailures = 1
	state.mu.Unlock()

	err = ctx.Execute(parseStatementsForContext(
		"With holder.Value\n" +
			"  FailWithBodyBeforeLeaseRelease()\n" +
			"End With",
	))
	if !errors.Is(err, bodyFailure) {
		t.Fatalf("With returned error %v; want primary body error to remain discoverable", err)
	}
	if err == nil || !strings.Contains(err.Error(), "simulated Host Release failure") {
		t.Fatalf("With error %v does not report the receiver lease cleanup failure", err)
	}
	if len(ctx.pendingVariantCleanup) != 1 {
		t.Fatalf("pending Variant cleanup entries = %d, want 1 retained retry obligation", len(ctx.pendingVariantCleanup))
	}
	state.mu.Lock()
	attempts, releases := state.releaseAttempts-baselineAttempts, state.releases-baselineReleases
	live := state.retains - state.releases
	stacks := append([]string(nil), state.releaseStacks[baselineStacks:]...)
	state.mu.Unlock()
	if attempts != 1 || releases != 0 {
		t.Fatalf("lease cleanup attempts/successes after failed With = %d/%d, want 1/0; release stacks:\n%s", attempts, releases, strings.Join(stacks, "\n--- subsequent Release ---\n"))
	}
	if live != 3 {
		t.Fatalf("live object references after failed cleanup = %d, want source + holder field + pending With lease", live)
	}
// Three independent references remain live: the source variable, the
	// holder's mValue field, and the failed With receiver lease. Context
	// teardown retries the receiver and releases both owning cells.
	if err := ctx.Close(); err != nil {
		t.Fatalf("context Close should retry the retained receiver lease: %v", err)
	}
	state.mu.Lock()
	defer state.mu.Unlock()
	if state.releaseAttempts-baselineAttempts != 4 || state.releases-baselineReleases != 3 {
		t.Fatalf("lease cleanup attempts/successes after context retry = %d/%d, want 4/3 (one failed receiver attempt followed by three outstanding leases released); Release stacks after With:\n%s",
			state.releaseAttempts-baselineAttempts, state.releases-baselineReleases,
			strings.Join(state.releaseStacks[baselineStacks:], "\n--- subsequent Release ---\n"))
	}
	if state.retains != state.releases {
		t.Fatalf("object references unbalanced after retry: Retain=%d Release=%d", state.retains, state.releases)
	}
}


func TestWithReceiverCleanupFailureUnderResumeNextContinuesAndRetries(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	objectType := &ast.TypeReference{Name: "Object", IsObject: true}
	holderModule := &ast.Module{
		Name: "WithResumeNextCleanupFailureHolder", Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Access: ast.PrivateAccess, Variables: []*ast.VariableDeclarator{{Name: "mValue", Type: objectType}}},
			&ast.ProcedureDeclaration{
				Access: ast.PublicAccess, Kind: ast.PropertyGetProcedure, Name: "Value",
				ReturnType: objectType, Body: parseStatementsForContext("Set Value = mValue"),
			},
			&ast.ProcedureDeclaration{
				Access: ast.PublicAccess, Kind: ast.PropertySetProcedure, Name: "Value",
				Parameters: []*ast.Parameter{{Name: "newValue", Type: objectType, Passing: ast.ByVal}},
				Body: parseStatementsForContext("Set mValue = newValue"),
			},
		},
	}
	if err := ctx.RegisterClassModule(holderModule); err != nil {
		t.Fatalf("register holder class: %v", err)
	}
	state := &withLeaseProbeState{value: 13}
	if err := ctx.DeclareVariable("probe", runtime.ObjectValue(&withLeaseProbeObject{state: state})); err != nil {
		t.Fatalf("declare probe: %v", err)
	}
	holder, err := ctx.Evaluate(parseExpressionForContext("New WithResumeNextCleanupFailureHolder"))
	if err != nil {
		t.Fatalf("create holder: %v", err)
	}
	if err := ctx.DeclareVariable("holder", holder); err != nil {
		t.Fatalf("declare holder: %v", err)
	}
	if err := ctx.DeclareVariable("continuedAfterWithCleanupFailure", runtime.Long(0)); err != nil {
		t.Fatalf("declare continuation marker: %v", err)
	}
	if err := ctx.Execute(parseStatementsForContext("Set holder.Value = probe")); err != nil {
		t.Fatalf("initialize holder: %v", err)
	}

	state.mu.Lock()
	baselineAttempts, baselineReleases := state.releaseAttempts, state.releases
	baselineStacks := len(state.releaseStacks)
	state.releaseFailures = 1
	state.mu.Unlock()
	err = ctx.Execute(parseStatementsForContext(
		"On Error Resume Next\n" +
			"With holder.Value\n" +
			"  .Value = 21\n" +
			"End With\n" +
			"continuedAfterWithCleanupFailure = 1",
	))
	if err != nil {
		t.Fatalf("Resume Next should handle receiver cleanup failure: %v", err)
	}
	value, err := ctx.Resolve("continuedAfterWithCleanupFailure")
	if err != nil {
		t.Fatalf("resolve continuation marker: %v", err)
	}
	if got, valueErr := value.Int64(); valueErr != nil || got != 1 {
		t.Fatalf("continuation marker = %v (%v), want 1", value, valueErr)
	}
	if len(ctx.pendingVariantCleanup) != 1 {
		t.Fatalf("pending Variant cleanup entries = %d, want 1 retained retry obligation", len(ctx.pendingVariantCleanup))
	}
	state.mu.Lock()
	attempts, releases := state.releaseAttempts-baselineAttempts, state.releases-baselineReleases
	live := state.retains - state.releases
	stacks := append([]string(nil), state.releaseStacks[baselineStacks:]...)
	state.mu.Unlock()
	if attempts != 1 || releases != 0 || live != 3 {
		t.Fatalf("receiver lease after Resume Next: attempts=%d releases=%d live=%d, want 1/0/3; release stacks:\n%s", attempts, releases, live, strings.Join(stacks, "\n--- subsequent Release ---\n"))
	}
	if len(ctx.withStack) != 0 || len(ctx.withCellStack) != 0 || ctx.executeDepth != 0 || ctx.callDepth != 0 || len(ctx.callStack) != 0 {
		t.Fatalf("Resume Next after cleanup failure leaked execution state: with=%d cells=%d execute=%d call=%d stack=%#v",
			len(ctx.withStack), len(ctx.withCellStack), ctx.executeDepth, ctx.callDepth, ctx.callStack)
	}
// Three independent references remain live: the source variable, the
	// holder's mValue field, and the failed With receiver lease. Context
	// teardown retries the receiver and releases both owning cells.
	if err := ctx.Close(); err != nil {
		t.Fatalf("context Close should retry the retained receiver lease: %v", err)
	}
	state.mu.Lock()
	defer state.mu.Unlock()
	if state.releaseAttempts-baselineAttempts != 4 || state.releases-baselineReleases != 3 || state.retains != state.releases {
		t.Fatalf("receiver lease after context retry: attempts=%d releases=%d retains=%d, want 4/3/balanced (receiver retry plus source and holder-field teardown); Release stacks after With:\n%s",
			state.releaseAttempts-baselineAttempts, state.releases-baselineReleases, state.retains,
			strings.Join(state.releaseStacks[baselineStacks:], "\n--- subsequent Release ---\n"))
	}
}


func TestNestedWithCleanupFailureUnderResumeNextRestoresOuterReceiver(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	objectType := &ast.TypeReference{Name: "Object", IsObject: true}
	holderModule := &ast.Module{
		Name: "NestedWithCleanupFailureHolder",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Access: ast.PrivateAccess, Variables: []*ast.VariableDeclarator{{Name: "mValue", Type: objectType}}},
			&ast.ProcedureDeclaration{
				Access: ast.PublicAccess, Kind: ast.PropertyGetProcedure, Name: "Value",
				ReturnType: objectType, Body: parseStatementsForContext("Set Value = mValue"),
			},
			&ast.ProcedureDeclaration{
				Access: ast.PublicAccess, Kind: ast.PropertySetProcedure, Name: "Value",
				Parameters: []*ast.Parameter{{Name: "newValue", Type: objectType, Passing: ast.ByVal}},
				Body: parseStatementsForContext("Set mValue = newValue"),
			},
		},
	}
	if err := ctx.RegisterClassModule(holderModule); err != nil {
		t.Fatalf("register holder class: %v", err)
	}
	state := &withLeaseProbeState{value: 13}
	if err := ctx.DeclareVariable("probe", runtime.ObjectValue(&withLeaseProbeObject{state: state})); err != nil {
		t.Fatalf("declare probe: %v", err)
	}
	holder, err := ctx.Evaluate(parseExpressionForContext("New NestedWithCleanupFailureHolder"))
	if err != nil {
		t.Fatalf("create holder: %v", err)
	}
	if err := ctx.DeclareVariable("holder", holder); err != nil {
		t.Fatalf("declare holder: %v", err)
	}
	outer := &withTestObject{values: map[string]runtime.Variant{"value": runtime.Long(2)}}
	if err := ctx.DeclareVariable("outerTarget", runtime.ObjectValue(outer)); err != nil {
		t.Fatalf("declare outer target: %v", err)
	}
	if err := ctx.Execute(parseStatementsForContext("Set holder.Value = probe")); err != nil {
		t.Fatalf("initialize holder: %v", err)
	}

	state.mu.Lock()
	baselineAttempts, baselineReleases := state.releaseAttempts, state.releases
	baselineStacks := len(state.releaseStacks)
	state.releaseFailures = 1
	state.mu.Unlock()
	err = ctx.Execute(parseStatementsForContext(
		"On Error Resume Next\n" +
			"With outerTarget\n" +
			"  With holder.Value\n" +
			"    .Value = 21\n" +
			"  End With\n" +
			"  .Value = .Value + 5\n" +
			"End With",
	))
	if err != nil {
		t.Fatalf("Resume Next should handle inner receiver cleanup failure: %v", err)
	}

	outerValue, err := outer.ReadMember("value")
	if err != nil {
		t.Fatalf("read restored outer receiver: %v", err)
	}
	if got, valueErr := outerValue.Int64(); valueErr != nil || got != 7 {
		t.Fatalf("outerTarget.Value = %v (%v), want 7 after inner cleanup failure", outerValue, valueErr)
	}
	state.mu.Lock()
	innerValue := state.value
	attempts, releases := state.releaseAttempts-baselineAttempts, state.releases-baselineReleases
	live := state.retains - state.releases
	stacks := append([]string(nil), state.releaseStacks[baselineStacks:]...)
	state.mu.Unlock()
	if innerValue != 21 {
		t.Fatalf("inner receiver Value = %d, want 21", innerValue)
	}
	if attempts != 1 || releases != 0 || live != 3 {
		t.Fatalf("inner receiver lease after Resume Next: attempts=%d releases=%d live=%d, want 1/0/3; release stacks:\n%s", attempts, releases, live, strings.Join(stacks, "\n--- subsequent Release ---\n"))
	}
	if len(ctx.pendingVariantCleanup) != 1 {
		t.Fatalf("pending Variant cleanup entries = %d, want 1 retained inner receiver obligation", len(ctx.pendingVariantCleanup))
	}
	if len(ctx.withStack) != 0 || len(ctx.withCellStack) != 0 || ctx.executeDepth != 0 || ctx.callDepth != 0 || len(ctx.callStack) != 0 {
		t.Fatalf("nested Resume Next leaked execution state: with=%d cells=%d execute=%d call=%d stack=%#v",
			len(ctx.withStack), len(ctx.withCellStack), ctx.executeDepth, ctx.callDepth, ctx.callStack)
	}
// The source variable, holder field, and pending inner With receiver
	// are separate live references; teardown releases all three.
	if err := ctx.Close(); err != nil {
		t.Fatalf("context Close should retry inner receiver lease: %v", err)
	}
	state.mu.Lock()
	defer state.mu.Unlock()
	if state.releaseAttempts-baselineAttempts != 4 || state.releases-baselineReleases != 3 || state.retains != state.releases {
		t.Fatalf("inner receiver lease after context retry: attempts=%d releases=%d retains=%d, want 4/3/balanced (receiver retry plus source and holder-field teardown); Release stacks after With:\n%s",
			state.releaseAttempts-baselineAttempts, state.releases-baselineReleases, state.retains,
			strings.Join(state.releaseStacks[baselineStacks:], "\n--- subsequent Release ---\n"))
	}
}


func TestGoToIntoForBodyPreservesNestedWithReceiver(t *testing.T) {
	object := &withTestObject{values: map[string]runtime.Variant{
		"value": runtime.Long(10),
	}}
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.DeclareVariable("target", runtime.ObjectValue(object)); err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("i", runtime.Long(1)); err != nil {
		t.Fatal(err)
	}

	program := parseStatementsForContext(
		"GoTo Inside\n" +
			"For i = 1 To 2\n" +
			"  If False Then\n" +
			"    With target\n" +
			"Inside:\n" +
			"      .Value = .Value + 1\n" +
			"    End With\n" +
			"  End If\n" +
			"Next i\n",
	)
	err := ctx.Execute(program)
	if !errors.Is(err, ErrForLoopNotInitialized) {
		t.Fatalf("Execute error = %v, want ErrForLoopNotInitialized", err)
	}
	value, readErr := object.ReadMember("value")
	if readErr != nil {
		t.Fatal(readErr)
	}
	if got, valueErr := value.Int64(); valueErr != nil || got != 11 {
		t.Fatalf("target.Value = %v, %v; want 11", value, valueErr)
	}
	if len(ctx.withStack) != 0 {
		t.Fatalf("With receiver stack leaked %d entries after error 92", len(ctx.withStack))
	}
	if ctx.executeDepth != 0 {
		t.Fatalf("executeDepth = %d after error 92, want 0", ctx.executeDepth)
	}
}


func TestGoToIntoForBodyPreservesNestedLoopAndWithState(t *testing.T) {
	tests := []struct {
		name      string
		loopStart string
		loopEnd   string
	}{
		{name: "Do While precondition", loopStart: "Do While i = 0\n", loopEnd: "Loop\n"},
		{name: "Do Loop While postcondition", loopStart: "Do\n", loopEnd: "Loop While i = 0\n"},
		{name: "While precondition", loopStart: "While i = 0\n", loopEnd: "Wend\n"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			object := &withTestObject{values: map[string]runtime.Variant{
				"value": runtime.Long(10),
			}}
			ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
			if err := ctx.DeclareVariable("target", runtime.ObjectValue(object)); err != nil {
				t.Fatal(err)
			}
			if err := ctx.DeclareVariable("i", runtime.Long(1)); err != nil {
				t.Fatal(err)
			}

			source := "GoTo Inside\n" +
				"For i = 1 To 2\n" +
				test.loopStart +
				"  With target\n" +
				"Inside:\n" +
				"    .Value = .Value + 1\n" +
				"  End With\n" +
				"  i = 1\n" +
				test.loopEnd +
				"Next i\n"
			err := ctx.Execute(parseStatementsForContext(source))
			if !errors.Is(err, ErrForLoopNotInitialized) {
				t.Fatalf("Execute error = %v, want ErrForLoopNotInitialized", err)
			}
			value, readErr := object.ReadMember("value")
			if readErr != nil {
				t.Fatal(readErr)
			}
			if got, valueErr := value.Int64(); valueErr != nil || got != 11 {
				t.Fatalf("target.Value = %v, %v; want 11", value, valueErr)
			}
			if len(ctx.withStack) != 0 {
				t.Fatalf("With receiver stack leaked %d entries", len(ctx.withStack))
			}
			if ctx.executeDepth != 0 {
				t.Fatalf("executeDepth = %d after error 92, want 0", ctx.executeDepth)
			}
		})
	}
}

func TestGoSubReturnRestoresNestedLoopAndWithExecutionFrame(t *testing.T) {
	object := &withTestObject{values: map[string]runtime.Variant{"value": runtime.Long(0)}}
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.DeclareVariable("target", runtime.ObjectValue(object)); err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("i", runtime.Long(0)); err != nil {
		t.Fatal(err)
	}
	program := parseStatementsForContext(
		"For i = 1 To 1\n" +
			"While i = 1\n" +
			// Change the loop condition before entering the nested With/GoSub
			// continuation. The loop then has one bounded iteration even when
			// the resumed body is re-entered while unwinding its nested frames.
			"i = 2\n" +
			"With target\n" +
			"GoSub Handler\n" +
			".Value = .Value + 1\n" +
			"End With\n" +
			"Wend\n" +
			"Next i\n" +
			"GoTo Done\n" +
			"Handler:\n" +
			"target.Value = target.Value + 10\n" +
			"Return\n" +
			"Done:",
	)
	if err := ctx.Execute(program); err != nil {
		t.Fatalf("GoSub / Return should restore the nested loop and With continuation: %v", err)
	}
	value, err := object.ReadMember("value")
	if err != nil {
		t.Fatal(err)
	}
	if got, valueErr := value.Int64(); valueErr != nil || got != 11 {
		t.Fatalf("target.Value = %v, %v; want 11", value, valueErr)
	}
	loopIndex, err := ctx.Resolve("i")
	if err != nil {
		t.Fatal(err)
	}
	if got, indexErr := loopIndex.Int64(); indexErr != nil || got != 3 {
		t.Fatalf("i = %v, %v; want 3 after the bounded While and outer For", loopIndex, indexErr)
	}
	if len(ctx.withStack) != 0 {
		t.Fatalf("With receiver stack leaked %d entries", len(ctx.withStack))
	}
	if ctx.executeDepth != 0 {
		t.Fatalf("executeDepth = %d after GoSub / Return, want 0", ctx.executeDepth)
	}
}


func TestNestedGoSubReturnRestoresEachReturnAddress(t *testing.T) {
	object := &withTestObject{values: map[string]runtime.Variant{"value": runtime.Long(0)}}
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.DeclareVariable("target", runtime.ObjectValue(object)); err != nil {
		t.Fatal(err)
	}
	program := parseStatementsForContext(
		"GoSub Outer\n" +
			"GoTo Done\n" +
			"Outer:\n" +
			"GoSub Inner\n" +
			"target.Value = target.Value + 1\n" +
			"Return\n" +
			"Inner:\n" +
			"target.Value = target.Value + 10\n" +
			"Return\n" +
			"Done:",
	)
	if err := ctx.Execute(program); err != nil {
		t.Fatalf("nested GoSub / Return: %v", err)
	}
	value, err := object.ReadMember("value")
	if err != nil {
		t.Fatal(err)
	}
	if got, valueErr := value.Int64(); valueErr != nil || got != 11 {
		t.Fatalf("target.Value = %v, %v; want 11", value, valueErr)
	}
	if ctx.executeDepth != 0 {
		t.Fatalf("executeDepth = %d after nested GoSub / Return, want 0", ctx.executeDepth)
	}
}

// TestReturnWithoutGoSubRaisesError3 verifies the VBA Return statement's
// required failure when no GoSub invocation is active.
func TestReturnWithoutGoSubRaisesError3(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	err := ctx.Execute(parseStatementsForContext("Return"))
	if !errors.Is(err, runtime.ErrReturnWithoutGoSub) {
		t.Fatalf("Return without GoSub error = %v, want ErrReturnWithoutGoSub (error 3)", err)
	}
	if ctx.executeDepth != 0 {
		t.Fatalf("executeDepth = %d after Return error, want 0", ctx.executeDepth)
	}
}

func TestGoSubReturnPreservesForEachEnumeratorAndWithReceiver(t *testing.T) {
	object := &withTestObject{values: map[string]runtime.Variant{"value": runtime.Long(0)}}
	collection := &testForEachCollection{values: []runtime.Variant{runtime.Long(1), runtime.Long(2)}}
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	for name, value := range map[string]runtime.Variant{
		"target": runtime.ObjectValue(object),
		"items": runtime.ObjectValue(collection),
		"item": runtime.Long(0),
		"visits": runtime.Long(0),
	} {
		if err := ctx.DeclareVariable(name, value); err != nil {
			t.Fatal(err)
		}
	}
	program := parseStatementsForContext(
		"For Each item In items\n" +
			"  With target\n" +
			"    visits = visits + 1\n" +
			"    GoSub Handler\n" +
			"    .Value = .Value + item\n" +
			"  End With\n" +
			"Next item\n" +
			"GoTo Done\n" +
			"Handler:\n" +
			"target.Value = target.Value + 10\n" +
			"Return\n" +
			"Done:",
	)
	if err := ctx.Execute(program); err != nil {
		t.Fatalf("GoSub / Return should preserve For Each and With continuations: %v", err)
	}
	value, err := object.ReadMember("value")
	if err != nil {
		t.Fatal(err)
	}
	if got, valueErr := value.Int64(); valueErr != nil || got != 23 {
		t.Fatalf("target.Value = %v, %v; want 23", value, valueErr)
	}
	visits, err := ctx.Resolve("visits")
	if err != nil {
		t.Fatal(err)
	}
	if got, valueErr := visits.Int64(); valueErr != nil || got != 2 {
		t.Fatalf("visits = %v, %v; want 2", visits, valueErr)
	}
	if len(ctx.withStack) != 0 {
		t.Fatalf("With receiver stack leaked %d entries after GoSub / Return", len(ctx.withStack))
	}
	if ctx.executeDepth != 0 {
		t.Fatalf("executeDepth = %d after GoSub / Return, want 0", ctx.executeDepth)
	}
}

func TestGoSubReturnStackIsIsolatedAcrossProcedureInvocations(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	for name, value := range map[string]runtime.Variant{
		"insideCallerSub": runtime.Long(0),
		"afterCallerReturn": runtime.Long(0),
	} {
		if err := ctx.DeclareVariable(name, value); err != nil {
			t.Fatal(err)
		}
	}
	module := &ast.Module{Name: "UnmatchedReturnCallee", Declarations: []ast.Declaration{
		procedure("ReturnWithoutLocalGoSub", ast.SubProcedure, nil, nil, "Return"),
	}}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}
	program := parseStatementsForContext(
		"On Error Resume Next\n" +
			"GoSub CallerSub\n" +
			"afterCallerReturn = 1\n" +
			"GoTo Done\n" +
			"CallerSub:\n" +
			"ReturnWithoutLocalGoSub()\n" +
			"insideCallerSub = 2\n" +
			"Return\n" +
			"Done:",
	)
	if err := ctx.Execute(program); err != nil {
		t.Fatalf("caller should resume after callee's unmatched Return: %v", err)
	}
	for name, want := range map[string]int64{
		"insideCallerSub": 2,
		"afterCallerReturn": 1,
	} {
		value, err := ctx.Resolve(name)
		if err != nil {
			t.Fatal(err)
		}
		if got, valueErr := value.Int64(); valueErr != nil || got != want {
			t.Errorf("%s = %v, %v; want %d", name, value, valueErr, want)
		}
	}
	if ctx.callDepth != 0 || ctx.executeDepth != 0 || len(ctx.callStack) != 0 {
		t.Fatalf("interpreter frame leaked: callDepth=%d executeDepth=%d callStack=%+v",
			ctx.callDepth, ctx.executeDepth, ctx.callStack)
	}
}
