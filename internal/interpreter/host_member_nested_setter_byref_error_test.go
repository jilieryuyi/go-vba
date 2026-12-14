package interpreter

import (
	"errors"
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
	"github.com/jilieryuyi/go-vba/internal/typelib"
)

type failingSetterByRefDispatchHost struct {
	mutateTo runtime.Variant
	failure error
	requests []runtime.DispatchRequest
}

func (*failingSetterByRefDispatchHost) VBATypeName() string { return "IFailingSetterHost" }

func (host *failingSetterByRefDispatchHost) InvokeDispatch(request runtime.DispatchRequest) (runtime.Variant, error) {
	host.requests = append(host.requests, request)
	if len(request.Arguments) == 0 || request.Arguments[0].Reference == nil {
		return runtime.Variant{}, errors.New("setter callback expected a live ByRef argument")
	}
	if err := request.Arguments[0].Reference.Write(host.mutateTo.Clone()); err != nil {
		return runtime.Variant{}, err
	}
	return runtime.Variant{}, host.failure
}

func TestNestedHostPropertyLetByRefFailureReachesOuterGoToHandler(t *testing.T) {
	cause := errors.New("Property Let callback failed after index mutation")
	failure := runtime.NewHostError(4606, "Property write rejected", "Office.Range.Value", "office-help.chm", 89, cause)
	host := &failingSetterByRefDispatchHost{mutateTo: runtime.Long(41), failure: failure}
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	symbol := propertySymbol(typelib.InvokePropertyPut,
		typelib.Parameter{Name: "index", Type: "Long", Direction: typelib.DirectionInOut, ByReference: true},
		typelib.Parameter{Name: "rhs", Type: "String", Direction: typelib.DirectionIn},
	)
	if err := ctx.RegisterExternalMemberBinding(symbol); err != nil { t.Fatal(err) }
	module := &ast.Module{Name: "NestedPropertyLetFailure", Declarations: []ast.Declaration{
		&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{
			{Name: "number", Type: &ast.TypeReference{Name: "Long"}},
			{Name: "description", Type: &ast.TypeReference{Name: "String"}},
			{Name: "source", Type: &ast.TypeReference{Name: "String"}},
			{Name: "helpFile", Type: &ast.TypeReference{Name: "String"}},
			{Name: "helpContext", Type: &ast.TypeReference{Name: "Long"}},
		}},
		&ast.ProcedureDeclaration{Kind: ast.SubProcedure, Name: "WriteCell", Parameters: []*ast.Parameter{{Name: "index", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef}}, Body: parseStatementsForContext("obj.Item(index) = \"changed\"")},
	}}
	if err := ctx.RegisterModule(module); err != nil { t.Fatal(err) }
	if err := ctx.DeclareVariable("obj", runtime.ObjectValue(host)); err != nil { t.Fatal(err) }
	if err := ctx.DeclareVariable("indexValue", runtime.Long(7)); err != nil { t.Fatal(err) }
	err := ctx.Execute(parseStatementsForContext(
		"On Error GoTo Handler\nWriteCell indexValue\nindexValue = indexValue + 1\nGoTo Done\n" +
			"Handler:\nnumber = Err.Number\ndescription = Err.Description\nsource = Err.Source\nhelpFile = Err.HelpFile\nhelpContext = Err.HelpContext\nResume Next\nDone:",
	))
	if err != nil { t.Fatalf("outer handler did not recover Property Let failure: %v", err) }
	for name, want := range map[string]int64{"indexValue":42, "number":4606, "helpContext":89} {
		value, resolveErr := ctx.Resolve(name); if resolveErr != nil { t.Fatal(resolveErr) }
		if got, valueErr := value.Int64(); valueErr != nil || got != want { t.Errorf("%s = %v (%v), want %d", name, value, valueErr, want) }
	}
	for name, want := range map[string]string{"description":"Property write rejected", "source":"Office.Range.Value", "helpFile":"office-help.chm"} {
		value, resolveErr := ctx.Resolve(name); if resolveErr != nil { t.Fatal(resolveErr) }
		if got, valueErr := value.Text(); valueErr != nil || got != want { t.Errorf("%s = %q (%v), want %q", name, got, valueErr, want) }
	}
	if len(host.requests) != 1 || host.requests[0].InvokeKind != runtime.DispatchInvokePropertyPut { t.Fatalf("Property Let dispatches = %+v", host.requests) }
	if ctx.resumeState.handlerActive { t.Fatalf("handler remains active: %+v", ctx.resumeState) }
	if err := ctx.Close(); err != nil { t.Fatal(err) }
}

func TestNestedHostPropertySetByRefFailureReachesOuterGoToHandler(t *testing.T) {
	cause := errors.New("Property Set callback failed after object mutation")
	failure := runtime.NewHostError(4607, "Object assignment rejected", "Office.Node.Child", "office-help.chm", 90, cause)
	host := &failingSetterByRefDispatchHost{mutateTo: runtime.Nothing(), failure: failure}
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	symbol := propertySymbol(typelib.InvokePropertyPutRef,
		typelib.Parameter{Name: "rhs", Type: "Object", Direction: typelib.DirectionInOut, ByReference: true},
	)
	if err := ctx.RegisterExternalMemberBinding(symbol); err != nil { t.Fatal(err) }
	module := &ast.Module{Name: "NestedPropertySetFailure", Declarations: []ast.Declaration{
		&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{
			{Name: "number", Type: &ast.TypeReference{Name: "Long"}},
			{Name: "description", Type: &ast.TypeReference{Name: "String"}},
			{Name: "source", Type: &ast.TypeReference{Name: "String"}},
		}},
		&ast.ProcedureDeclaration{Kind: ast.SubProcedure, Name: "Attach", Parameters: []*ast.Parameter{{Name: "target", Type: &ast.TypeReference{Name: "Object", IsObject: true}, Passing: ast.ByRef}}, Body: parseStatementsForContext("Set obj.Item = target")},
	}}
	if err := ctx.RegisterModule(module); err != nil { t.Fatal(err) }
	if err := ctx.DeclareVariable("obj", runtime.ObjectValue(host)); err != nil { t.Fatal(err) }
	if err := ctx.DeclareVariable("child", runtime.ObjectValue(&testHostObject{})); err != nil { t.Fatal(err) }
	err := ctx.Execute(parseStatementsForContext(
		"On Error GoTo Handler\nAttach child\nGoTo Done\nHandler:\nnumber = Err.Number\ndescription = Err.Description\nsource = Err.Source\nResume Next\nDone:",
	))
	if err != nil { t.Fatalf("outer handler did not recover Property Set failure: %v", err) }
	value, resolveErr := ctx.Resolve("child"); if resolveErr != nil { t.Fatal(resolveErr) }
	if value.Kind() != runtime.NothingKind { t.Fatalf("ByRef object after partial Property Set callback = %v, want Nothing", value) }
	for name, want := range map[string]int64{"number":4607} {
		value, resolveErr := ctx.Resolve(name); if resolveErr != nil { t.Fatal(resolveErr) }
		if got, valueErr := value.Int64(); valueErr != nil || got != want { t.Errorf("%s = %v (%v), want %d", name, value, valueErr, want) }
	}
	for name, want := range map[string]string{"description":"Object assignment rejected", "source":"Office.Node.Child"} {
		value, resolveErr := ctx.Resolve(name); if resolveErr != nil { t.Fatal(resolveErr) }
		if got, valueErr := value.Text(); valueErr != nil || got != want { t.Errorf("%s = %q (%v), want %q", name, got, valueErr, want) }
	}
	if len(host.requests) != 1 || host.requests[0].InvokeKind != runtime.DispatchInvokePropertyPutRef { t.Fatalf("Property Set dispatches = %+v", host.requests) }
	if ctx.resumeState.handlerActive { t.Fatalf("handler remains active: %+v", ctx.resumeState) }
	if err := ctx.Close(); err != nil { t.Fatal(err) }
}
