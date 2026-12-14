package interpreter

import (
	"errors"
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

type indexedByRefLeaseState struct {
	clones        int
	lastCloneID   int
	attempts      int
	releases      int
	failCloneID   int
	failedCloneID int
	// nextCloneIsSnapshot arms the next Clone to be recorded as the
	// persistent indexed-l-value snapshot. The caller arms it immediately
	// before executing a procedure whose first acquisition is the indexed
	// property l-value, so the snapshot identity is order-deterministic.
	nextCloneIsSnapshot bool
	snapshotCloneID     int
	// releaseFailures bounds how many times the selected snapshot reports a
	// Release failure. Exactly one failure is injected: the activation that
	// unwinds consumes it and the retained obligation is then discharged by
	// Context.Close.
	releaseFailures     int
	releaseFailuresLeft int
}

type indexedByRefLeaseObject struct {
	state  *indexedByRefLeaseState
	id     int
	closed bool
}

func (o *indexedByRefLeaseObject) CloneAutomationObjectReference() (runtime.Object, error) {
	o.state.clones++
	o.state.lastCloneID = o.state.clones
	if o.state.nextCloneIsSnapshot {
		o.state.nextCloneIsSnapshot = false
		o.state.snapshotCloneID = o.state.lastCloneID
	}
	return &indexedByRefLeaseObject{state: o.state, id: o.state.lastCloneID}, nil
}

func (o *indexedByRefLeaseObject) Close() error {
	if o.closed {
		return nil
	}
	o.state.attempts++
	if o.id == o.state.failCloneID && o.state.releaseFailuresLeft > 0 {
		o.state.releaseFailuresLeft--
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
				Body:       parseStatementsForContext("Item = stored"),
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
			Body:       parseStatementsForContext("target = target + 1\nPanicNow()"),
		}},
	}
	if err := ctx.RegisterClassModule(indexed); err != nil {
		t.Fatalf("register indexed class: %v", err)
	}
	if err := ctx.RegisterClassModule(service); err != nil {
		t.Fatalf("register service class: %v", err)
	}
	if err := ctx.RegisterBuiltinFunction("PanicNow", func([]runtime.Variant) (runtime.Variant, error) {
		// Inject the Release failure on the persistent indexed-l-value snapshot
		// retained for the ByRef proxy rather than on whatever reference the
		// deepest activation happened to clone last.
		state.failCloneID = state.snapshotCloneID
		// The snapshot's Release fails once while the Run activation unwinds;
		// the retained obligation must be discharged by a later Close retry.
		state.releaseFailures = 2
		state.releaseFailuresLeft = state.releaseFailures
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
				Body:       parseStatementsForContext("worker.MutateThenPanic target"),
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

	// The Run activation resolves box.Item(indexObject) as its first operation,
	// so the very next clone is the persistent indexed-l-value snapshot.
	state.nextCloneIsSnapshot = true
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

	closeErr1 := ctx.Close()
	if closeErr1 == nil {
		t.Fatalf("first Context.Close should report the retained indexed snapshot Release failure (clones=%d releases=%d attempts=%d)", state.clones, state.releases, state.attempts)
	}
	if state.releases != state.clones-2 {
		t.Fatalf("successful Releases after first Context.Close = %d, clones=%d; want the snapshot still failing and the source slot retained", state.releases, state.clones)
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("second Context.Close should complete cleanup: %v", err)
	}
	if state.releases != state.clones {
		t.Fatalf("final releases = %d, clones=%d; want every retained reference released once the context is torn down", state.releases, state.clones)
	}
	if state.attempts != state.clones+state.releaseFailures {
		t.Fatalf("Release attempts = %d, clones=%d failures=%d; want exactly one retry per injected failure", state.attempts, state.clones, state.releaseFailures)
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
				Body:       parseStatementsForContext("Item = stored"),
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
			Body:       parseStatementsForContext("target = target + 1\nFailNow()"),
		}},
	}
	if err := ctx.RegisterClassModule(indexed); err != nil {
		t.Fatalf("register indexed class: %v", err)
	}
	if err := ctx.RegisterClassModule(service); err != nil {
		t.Fatalf("register service class: %v", err)
	}
	if err := ctx.RegisterBuiltinFunction("FailNow", func([]runtime.Variant) (runtime.Variant, error) {
		// Inject the Release failure on the persistent indexed-l-value snapshot
		// retained for the ByRef proxy rather than on whatever reference the
		// deepest activation happened to clone last.
		state.failCloneID = state.snapshotCloneID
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
				Body:       parseStatementsForContext("worker.MutateThenFail target"),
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

	// The Run activation resolves box.Item(indexObject) as its first operation,
	// so the very next clone is the persistent indexed-l-value snapshot.
	state.nextCloneIsSnapshot = true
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
	if state.failedCloneID != 0 {
		t.Fatalf("snapshot Release failed unexpectedly: failed id = %d", state.failedCloneID)
	}
	if state.releases != state.clones-1 {
		t.Fatalf("successful Releases after caller-frame unwind = %d, clones=%d; want the forwarded snapshot released and only the caller's source slot retained", state.releases, state.clones)
	}

	closeErr := ctx.Close()
	if closeErr != nil {
		t.Fatalf("Context.Close should complete cleanup: %v", closeErr)
	}
	if errors.Is(closeErr, errIndexedByRefFrameReturned) {
		t.Fatalf("handled procedure error leaked into independent Context.Close cleanup result: %v", closeErr)
	}
	if state.releases != state.clones {
		t.Fatalf("final releases = %d, clones=%d; want all object references released", state.releases, state.clones)
	}
	if state.attempts != state.clones {
		t.Fatalf("Release attempts = %d, clones=%d; want no retries without an injected failure", state.attempts, state.clones)
	}
}
