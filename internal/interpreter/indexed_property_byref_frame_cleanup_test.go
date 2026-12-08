package interpreter

import (
	"errors"
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

type indexedByRefLeaseState struct {
	clones       int
	lastCloneID  int
	attempts     int
	releases     int
	failCloneID  int
	failedCloneID int
}

type indexedByRefLeaseObject struct {
	state *indexedByRefLeaseState
	id    int
	closed bool
}

func (o *indexedByRefLeaseObject) CloneAutomationObjectReference() (runtime.Object, error) {
	o.state.clones++
	o.state.lastCloneID = o.state.clones
	return &indexedByRefLeaseObject{state: o.state, id: o.state.lastCloneID}, nil
}

func (o *indexedByRefLeaseObject) Close() error {
	if o.closed {
		return nil
	}
	o.state.attempts++
	if o.id == o.state.failCloneID && o.state.failedCloneID == 0 {
		o.state.failedCloneID = o.id
		return errors.New("transient indexed ByRef Release failure")
	}
	o.closed = true
	o.state.releases++
	return nil
}

// The indexed Property Get's object-valued index is retained by the ByRef
// l-value proxy, which is forwarded through an intermediate ByRef activation
// before the deepest callee panics. Unwinding must close every activation and
// release the retained index snapshot without releasing the caller's source
// object slot.
func TestIndexedPropertyByRefSnapshotReleasedWhenCallerFrameUnwinds(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	state := &indexedByRefLeaseState{}
	longType := &ast.TypeReference{Name: "Long"}
	objectType := &ast.TypeReference{Name: "Object", IsObject: true}

	indexed := &ast.Module{
		Name: "OwnedIndexedProperty",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Access: ast.PrivateAccess, Variables: []*ast.VariableDeclarator{{Name: "stored", Type: longType}}},
			&ast.ProcedureDeclaration{
				Access: ast.PublicAccess, Kind: ast.PropertyGetProcedure, Name: "Item",
				Parameters: []*ast.Parameter{{Name: "index", Type: objectType, Passing: ast.ByVal}},
				ReturnType: longType,
				Body: parseStatementsForContext("Item = stored"),
			},
			&ast.ProcedureDeclaration{
				Access: ast.PublicAccess, Kind: ast.PropertyLetProcedure, Name: "Item",
				Parameters: []*ast.Parameter{
					{Name: "index", Type: objectType, Passing: ast.ByVal},
					{Name: "newValue", Type: longType, Passing: ast.ByVal},
				},
				Body: parseStatementsForContext("stored = newValue"),
			},
		},
	}
	service := &ast.Module{
		Name: "IndexedByRefPanicService",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{&ast.ProcedureDeclaration{
			Access: ast.PublicAccess, Kind: ast.SubProcedure, Name: "MutateThenPanic",
			Parameters: []*ast.Parameter{{Name: "target", Type: longType, Passing: ast.ByRef}},
			Body: parseStatementsForContext("target = target + 1\nPanicNow()"),
		}},
	}
	if err := ctx.RegisterClassModule(indexed); err != nil {
		t.Fatalf("register indexed class: %v", err)
	}
	if err := ctx.RegisterClassModule(service); err != nil {
		t.Fatalf("register service class: %v", err)
	}
	if err := ctx.RegisterBuiltinFunction("PanicNow", func([]runtime.Variant) (runtime.Variant, error) {
		// The last acquired object reference at this boundary is the
		// persistent indexed-l-value snapshot retained for the ByRef proxy.
		state.failCloneID = state.lastCloneID
		panic("indexed ByRef frame unwind")
	}); err != nil {
		t.Fatalf("register panic builtin: %v", err)
	}

	box, err := ctx.Evaluate(parseExpressionForContext("New OwnedIndexedProperty"))
	if err != nil {
		t.Fatalf("create indexed property object: %v", err)
	}
	worker, err := ctx.Evaluate(parseExpressionForContext("New IndexedByRefPanicService"))
	if err != nil {
		t.Fatalf("create service object: %v", err)
	}
	if err := ctx.DeclareVariable("box", box); err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("worker", worker); err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("indexObject", runtime.ObjectValue(&indexedByRefLeaseObject{state: state})); err != nil {
		t.Fatalf("declare index object: %v", err)
	}
	if state.clones != 1 || state.releases != 0 {
		t.Fatalf("initial index ownership: clones=%d releases=%d; want 1/0", state.clones, state.releases)
	}

	caller := &ast.Module{
		Name: "IndexedByRefFrameCaller",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Kind: ast.SubProcedure, Name: "ForwardTarget",
				Parameters: []*ast.Parameter{{Name: "target", Type: longType, Passing: ast.ByRef}},
				Body: parseStatementsForContext("worker.MutateThenPanic target"),
			},
			&ast.ProcedureDeclaration{
				Kind: ast.SubProcedure, Name: "Run",
				Body: parseStatementsForContext("ForwardTarget box.Item(indexObject)"),
			},
		},
	}
	if err := ctx.RegisterModule(caller); err != nil {
		t.Fatalf("register caller: %v", err)
	}

	var recovered any
	func() {
		defer func() { recovered = recover() }()
		_ = ctx.Execute(parseStatementsForContext("Run"))
	}()
	if recovered != "indexed ByRef frame unwind" {
		t.Fatalf("recovered panic = %#v, want original panic", recovered)
	}
	if ctx.Variables != ctx.rootVariables {
		t.Fatal("caller environment was not restored after indexed ByRef panic")
	}
	if ctx.callDepth != 0 || ctx.executeDepth != 0 || len(ctx.callStack) != 0 {
		t.Fatalf("interpreter frame leaked: callDepth=%d executeDepth=%d callStack=%d", ctx.callDepth, ctx.executeDepth, len(ctx.callStack))
	}
	if state.clones <= 1 {
		t.Fatalf("indexed Property Get did not retain any object-valued index snapshots: clones=%d", state.clones)
	}
	if state.failedCloneID == 0 || state.failedCloneID != state.failCloneID {
		t.Fatalf("failed clone identity = %d, injected target = %d; want the indexed snapshot selected at the panic boundary", state.failedCloneID, state.failCloneID)
	}
	if state.releases != state.clones-2 {
		t.Fatalf("successful Releases after caller-frame unwind = %d, clones=%d; want one failed snapshot plus source slot retained", state.releases, state.clones)
	}

	if err := ctx.Close(); err == nil {
		t.Fatal("first Context.Close should report the retained indexed snapshot Release failure")
	}
	if state.releases != state.clones-1 {
		t.Fatalf("successful Releases after first Context.Close = %d, clones=%d; want failed snapshot retried while source slot remains", state.releases, state.clones)
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("second Context.Close should complete cleanup: %v", err)
	}
	if state.releases != state.clones {
		t.Fatalf("final releases = %d, clones=%d; want all object references released", state.releases, state.clones)
	}
	if state.attempts != state.clones+1 {
		t.Fatalf("Release attempts = %d, clones=%d; want exactly one retry for the injected failure", state.attempts, state.clones)
	}
}

var errIndexedByRefFrameReturned = errors.New("indexed ByRef frame error")

func TestIndexedPropertyByRefSnapshotReleasedWhenForwardedCallReturnsError(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	state := &indexedByRefLeaseState{}
	longType := &ast.TypeReference{Name: "Long"}
	objectType := &ast.TypeReference{Name: "Object", IsObject: true}

	indexed := &ast.Module{
		Name: "OwnedIndexedProperty",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Access: ast.PrivateAccess, Variables: []*ast.VariableDeclarator{{Name: "stored", Type: longType}}},
			&ast.ProcedureDeclaration{
				Access: ast.PublicAccess, Kind: ast.PropertyGetProcedure, Name: "Item",
				Parameters: []*ast.Parameter{{Name: "index", Type: objectType, Passing: ast.ByVal}},
				ReturnType: longType,
				Body: parseStatementsForContext("Item = stored"),
			},
			&ast.ProcedureDeclaration{
				Access: ast.PublicAccess, Kind: ast.PropertyLetProcedure, Name: "Item",
				Parameters: []*ast.Parameter{
					{Name: "index", Type: objectType, Passing: ast.ByVal},
					{Name: "newValue", Type: longType, Passing: ast.ByVal},
				},
				Body: parseStatementsForContext("stored = newValue"),
			},
		},
	}
	service := &ast.Module{
		Name: "IndexedByRefErrorService",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{&ast.ProcedureDeclaration{
			Access: ast.PublicAccess, Kind: ast.SubProcedure, Name: "MutateThenFail",
			Parameters: []*ast.Parameter{{Name: "target", Type: longType, Passing: ast.ByRef}},
			Body: parseStatementsForContext("target = target + 1\nFailNow()"),
		}},
	}
	if err := ctx.RegisterClassModule(indexed); err != nil {
		t.Fatalf("register indexed class: %v", err)
	}
	if err := ctx.RegisterClassModule(service); err != nil {
		t.Fatalf("register service class: %v", err)
	}
	if err := ctx.RegisterBuiltinFunction("FailNow", func([]runtime.Variant) (runtime.Variant, error) {
		// The last acquired object reference at this boundary is the
		// persistent indexed-l-value snapshot retained for the ByRef proxy.
		state.failCloneID = state.lastCloneID
		return runtime.Variant{}, errIndexedByRefFrameReturned
	}); err != nil {
		t.Fatalf("register error builtin: %v", err)
	}

	box, err := ctx.Evaluate(parseExpressionForContext("New OwnedIndexedProperty"))
	if err != nil {
		t.Fatalf("create indexed property object: %v", err)
	}
	worker, err := ctx.Evaluate(parseExpressionForContext("New IndexedByRefErrorService"))
	if err != nil {
		t.Fatalf("create service object: %v", err)
	}
	if err := ctx.DeclareVariable("box", box); err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("worker", worker); err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("indexObject", runtime.ObjectValue(&indexedByRefLeaseObject{state: state})); err != nil {
		t.Fatalf("declare index object: %v", err)
	}
	if state.clones != 1 || state.releases != 0 {
		t.Fatalf("initial index ownership: clones=%d releases=%d; want 1/0", state.clones, state.releases)
	}

	caller := &ast.Module{
		Name: "IndexedByRefFrameCaller",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Kind: ast.SubProcedure, Name: "ForwardTarget",
				Parameters: []*ast.Parameter{{Name: "target", Type: longType, Passing: ast.ByRef}},
				Body: parseStatementsForContext("worker.MutateThenFail target"),
			},
			&ast.ProcedureDeclaration{
				Kind: ast.SubProcedure, Name: "Run",
				Body: parseStatementsForContext("On Error Resume Next\nForwardTarget box.Item(indexObject)\ncapturedError = Err.Number\ncontinued = 1"),
			},
		},
	}
	if err := ctx.RegisterModule(caller); err != nil {
		t.Fatalf("register caller: %v", err)
	}
	if err := ctx.DeclareVariable("capturedError", runtime.Long(0)); err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("continued", runtime.Long(0)); err != nil {
		t.Fatal(err)
	}

	if err := ctx.Execute(parseStatementsForContext("Run")); err != nil {
		t.Fatalf("caller Resume Next should handle forwarded error: %v", err)
	}
	if value, err := ctx.Resolve("capturedError"); err != nil {
		t.Fatal(err)
	} else if number, numberErr := value.Int64(); numberErr != nil || number == 0 {
		t.Fatalf("captured Err.Number = %v, %v; want non-zero forwarded error", value, numberErr)
	}
	if value, err := ctx.Resolve("continued"); err != nil {
		t.Fatal(err)
	} else if number, numberErr := value.Int64(); numberErr != nil || number != 1 {
		t.Fatalf("continued = %v, %v; want 1 after Resume Next", value, numberErr)
	}
	if ctx.Variables != ctx.rootVariables {
		t.Fatal("caller environment was not restored after indexed ByRef error")
	}
	if ctx.callDepth != 0 || ctx.executeDepth != 0 || len(ctx.callStack) != 0 {
		t.Fatalf("interpreter frame leaked: callDepth=%d executeDepth=%d callStack=%d", ctx.callDepth, ctx.executeDepth, len(ctx.callStack))
	}
	if state.clones <= 1 {
		t.Fatalf("indexed Property Get did not retain any object-valued index snapshots: clones=%d", state.clones)
	}
	if state.failedCloneID == 0 || state.failedCloneID != state.failCloneID {
		t.Fatalf("failed clone identity = %d, injected target = %d; want the indexed snapshot selected at the error boundary", state.failedCloneID, state.failCloneID)
	}
	if state.releases != state.clones-2 {
		t.Fatalf("successful Releases after caller-frame unwind = %d, clones=%d; want one failed snapshot plus source slot retained", state.releases, state.clones)
	}

	closeErr := ctx.Close()
	if closeErr == nil {
		t.Fatal("first Context.Close should report the retained indexed snapshot Release failure")
	}
	if errors.Is(closeErr, errIndexedByRefFrameReturned) {
		t.Fatalf("handled procedure error leaked into independent Context.Close cleanup result: %v", closeErr)
	}
	if state.releases != state.clones-1 {
		t.Fatalf("successful Releases after first Context.Close = %d, clones=%d; want failed snapshot retried while source slot remains", state.releases, state.clones)
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("second Context.Close should complete cleanup: %v", err)
	}
	if state.releases != state.clones {
		t.Fatalf("final releases = %d, clones=%d; want all object references released", state.releases, state.clones)
	}
	if state.attempts != state.clones+1 {
		t.Fatalf("Release attempts = %d, clones=%d; want exactly one retry for the injected failure", state.attempts, state.clones)
	}
}
