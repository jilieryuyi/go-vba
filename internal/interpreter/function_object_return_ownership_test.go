package interpreter

import (
	"errors"
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

// A ByVal object parameter, the Function result cell, and the returned Variant
// each own independent Automation references. Closing the procedure frame must
// release only its parameter/result references, not the value handed to caller.
func TestFunctionObjectReturnTransfersIndependentOwnershipBeforeFrameClose(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	objectType := &ast.TypeReference{Name: "Object", IsObject: true}
	module := &ast.Module{
		Name: "ObjectReturnOwnershipProbe",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Kind: ast.FunctionProcedure,
				Name: "EchoObject",
				Parameters: []*ast.Parameter{
					{Name: "value", Type: objectType, Passing: ast.ByVal},
				},
				ReturnType: objectType,
				Body: parseStatementsForContext("Set EchoObject = value"),
			},
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}

	state := &environmentOwnedObjectState{}
	source := runtime.ObjectValue(&environmentOwnedObject{state: state})
	if err := ctx.DeclareVariable("sourceObject", source); err != nil {
		t.Fatalf("declare source object: %v", err)
	}
	if state.clones != 1 {
		t.Fatalf("source variable AddRef count = %d, want 1", state.clones)
	}

	returned, err := ctx.Evaluate(parseExpressionForContext("EchoObject(sourceObject)"))
	if err != nil {
		t.Fatalf("invoke object-returning Function: %v", err)
	}
	if returned.Kind() != runtime.ObjectKind {
		t.Fatalf("Function result kind = %s, want Object", returned.Kind())
	}
	// Frame cleanup has released the ByVal parameter and Function result cell.
	// Only the source variable and caller-owned returned value remain live.
	if state.clones != 2 {
		t.Fatalf("outstanding references after return = %d, want source + caller result (2)", state.clones)
	}
	// The procedure frame has already closed both its ByVal parameter and
	// Function result cell. The caller's returned reference remains alive.
	if state.releases != 2 {
		t.Fatalf("procedure-frame Release count = %d, want 2", state.releases)
	}
	object, err := returned.Object()
	if err != nil {
		t.Fatalf("read returned object: %v", err)
	}
	if _, ok := object.(*environmentOwnedObject); !ok {
		t.Fatalf("returned object type = %T, want *environmentOwnedObject", object)
	}

	if err := runtime.CloseOwnedObjectReferences(returned); err != nil {
		t.Fatalf("release caller-owned return value: %v", err)
	}
	if state.releases != 3 {
		t.Fatalf("Release count after caller releases result = %d, want 3", state.releases)
	}
	if _, err := ctx.Variables.Get("sourceObject"); err != nil {
		t.Fatalf("source variable was invalidated by Function frame cleanup: %v", err)
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("close evaluation context: %v", err)
	}
	if state.releases != 4 {
		t.Fatalf("final Release count = %d, want 4", state.releases)
	}
}


// Nested Function returns must create a fresh caller-owned reference at each
// activation boundary. The inner frame may close before the outer Function
// assigns and returns its own result; neither frame may invalidate the value
// observed by the final caller.
func TestNestedFunctionObjectReturnTransfersOwnershipAcrossEachFrame(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	objectType := &ast.TypeReference{Name: "Object", IsObject: true}
	module := &ast.Module{
		Name: "NestedObjectReturnOwnershipProbe",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Kind: ast.FunctionProcedure,
				Name: "EchoObject",
				Parameters: []*ast.Parameter{{Name: "value", Type: objectType, Passing: ast.ByVal}},
				ReturnType: objectType,
				Body: parseStatementsForContext("Set EchoObject = value"),
			},
			&ast.ProcedureDeclaration{
				Kind: ast.FunctionProcedure,
				Name: "ForwardObject",
				Parameters: []*ast.Parameter{{Name: "value", Type: objectType, Passing: ast.ByVal}},
				ReturnType: objectType,
				Body: parseStatementsForContext("Set ForwardObject = EchoObject(value)"),
			},
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}

	state := &environmentOwnedObjectState{}
	if err := ctx.DeclareVariable("sourceObject", runtime.ObjectValue(&environmentOwnedObject{state: state})); err != nil {
		t.Fatalf("declare source object: %v", err)
	}

	returned, err := ctx.Evaluate(parseExpressionForContext("ForwardObject(sourceObject)"))
	if err != nil {
		t.Fatalf("invoke nested object-returning Functions: %v", err)
	}
	if returned.Kind() != runtime.ObjectKind {
		t.Fatalf("nested Function result kind = %s, want Object", returned.Kind())
	}
	object, err := returned.Object()
	if err != nil {
		t.Fatalf("read nested Function result: %v", err)
	}
	if _, ok := object.(*environmentOwnedObject); !ok {
		t.Fatalf("nested Function returned %T, want *environmentOwnedObject", object)
	}
	// At this point only the source variable and final caller result should
	// remain alive. Both activation frames and the inner call temporary have
	// already completed their ownership cleanup.
	if live := state.clones; live != 2 {
		t.Fatalf("outstanding references after nested return = %d, want source + caller result (2); cumulative Release=%d", live, state.releases)
	}

	if err := runtime.CloseOwnedObjectReferences(returned); err != nil {
		t.Fatalf("release final caller result: %v", err)
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("close evaluation context: %v", err)
	}
	if state.clones != 0 {
		t.Fatalf("nested Function object references remain live after cleanup: %d (cumulative Release=%d)", state.clones, state.releases)
	}
}


// Variant Function results may contain object references several levels below
// the result slot. Returning the aggregate must retain every nested object
// independently before the activation closes its ByVal parameter and result.
func TestFunctionVariantArrayReturnTransfersNestedObjectOwnership(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	variantType := &ast.TypeReference{Name: "Variant", IsVariant: true}
	module := &ast.Module{
		Name: "FunctionVariantArrayReturnOwnershipProbe",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Kind: ast.FunctionProcedure,
				Name: "EchoValues",
				Parameters: []*ast.Parameter{{Name: "values", Type: variantType, Passing: ast.ByVal}},
				ReturnType: variantType,
				Body: parseStatementsForContext("EchoValues = values"),
			},
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}

	state := &environmentOwnedObjectState{}
	array := runtime.ArrayWithLowerBound([]runtime.Variant{
		runtime.Long(41),
		runtime.ObjectValue(&environmentOwnedObject{state: state}),
	}, 1)
	if err := ctx.DeclareVariable("sourceValues", array); err != nil {
		t.Fatalf("declare source array: %v", err)
	}

	returned, err := ctx.Evaluate(parseExpressionForContext("EchoValues(sourceValues)"))
	if err != nil {
		t.Fatalf("invoke Variant-returning Function: %v", err)
	}
	if !returned.IsArrayAllocated() {
		t.Fatalf("Function result is not an allocated array: kind=%s", returned.Kind())
	}
	marker, err := returned.ArrayAt([]int64{1})
	if err != nil {
		t.Fatalf("read returned array marker: %v", err)
	}
	if value, valueErr := marker.Int64(); valueErr != nil || value != 41 {
		t.Fatalf("returned array marker = %d, err=%v; want 41", value, valueErr)
	}
	objectValue, err := returned.ArrayAt([]int64{2})
	if err != nil {
		t.Fatalf("read returned array object: %v", err)
	}
	if _, err := objectValue.Object(); err != nil {
		t.Fatalf("returned nested object was invalidated by frame cleanup: %v", err)
	}
	if err := runtime.CloseOwnedObjectReferences(objectValue); err != nil {
		t.Fatalf("release returned array object inspection snapshot: %v", err)
	}
	// Source array and final returned array are the only remaining owners.
	if live := state.clones; live != 2 {
		t.Fatalf("outstanding nested object references after return = %d; want source + caller result (2), cumulative Release=%d", live, state.releases)
	}

	if err := runtime.CloseOwnedObjectReferences(returned); err != nil {
		t.Fatalf("release caller-owned array result: %v", err)
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("close evaluation context: %v", err)
	}
	if state.clones != 0 {
		t.Fatalf("Variant array Function return left %d live references after cleanup (cumulative Release=%d)", state.clones, state.releases)
	}
}


type functionReturnCloneFailureState struct {
	cloneCalls map[string]int
	releaseCalls map[int]int
	cloneErr error
	releaseErr error
}

type functionReturnCloneFailureObject struct {
	name string
	generation int
	state *functionReturnCloneFailureState
}

func (o *functionReturnCloneFailureObject) CloneAutomationObjectReference() (runtime.Object, error) {
	o.state.cloneCalls[o.name]++
	generation := o.state.cloneCalls[o.name]
	// The fourth clone is the final Function-return snapshot: source variable,
	// ByVal parameter, and Function result cell have already acquired theirs.
	if o.name == "second" && generation == 4 {
		return nil, o.state.cloneErr
	}
	return &functionReturnCloneFailureObject{name: o.name, generation: generation, state: o.state}, nil
}

func (o *functionReturnCloneFailureObject) Close() error {
	if o.name != "first" || o.generation != 4 {
		return nil
	}
	o.state.releaseCalls[o.generation]++
	if o.state.releaseCalls[o.generation] == 1 {
		return o.state.releaseErr
	}
	return nil
}

// If retaining a Function result partially succeeds and rollback Release also
// fails, the exact acquired reference must remain attached to the context so
// Context.Close can retry it without repeating successful frame cleanup.
func TestFunctionReturnPartialCloneReleaseFailureIsRetriedByContextClose(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	variantType := &ast.TypeReference{Name: "Variant", IsVariant: true}
	cloneErr := errors.New("second return object AddRef failed")
	releaseErr := errors.New("partial return snapshot Release failed")
	state := &functionReturnCloneFailureState{
		cloneCalls: make(map[string]int),
		releaseCalls: make(map[int]int),
		cloneErr: cloneErr,
		releaseErr: releaseErr,
	}
	module := &ast.Module{
		Name: "FunctionReturnPartialCloneFailureProbe",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Kind: ast.FunctionProcedure,
				Name: "EchoValues",
				Parameters: []*ast.Parameter{{Name: "values", Type: variantType, Passing: ast.ByVal}},
				ReturnType: variantType,
				Body: parseStatementsForContext("EchoValues = values"),
			},
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}
	array := runtime.ArrayWithLowerBound([]runtime.Variant{
		runtime.ObjectValue(&functionReturnCloneFailureObject{name: "first", state: state}),
		runtime.ObjectValue(&functionReturnCloneFailureObject{name: "second", state: state}),
	}, 1)
	if err := ctx.DeclareVariable("sourceValues", array); err != nil {
		t.Fatalf("declare source array: %v", err)
	}

	_, err := ctx.Evaluate(parseExpressionForContext("EchoValues(sourceValues)"))
	if !errors.Is(err, cloneErr) {
		t.Fatalf("Function invocation error = %v, want return AddRef error", err)
	}
	// The public error unwraps to the AddRef cause; the rollback Release
	// failure is carried separately by the pending cleanup handle.
	if state.cloneCalls["first"] != 4 || state.cloneCalls["second"] != 4 {
		t.Fatalf("return snapshot clone calls = %#v, want 4 per leaf", state.cloneCalls)
	}
	if state.releaseCalls[4] != 1 {
		t.Fatalf("partial return snapshot Release attempts = %d, want 1 before retry", state.releaseCalls[4])
	}
	if len(ctx.pendingCloneCleanup) != 1 {
		t.Fatalf("pending clone cleanup handles = %d, want 1", len(ctx.pendingCloneCleanup))
	}

	if err := ctx.Close(); err != nil {
		t.Fatalf("Context.Close should retry partial Function-return snapshot cleanup: %v", err)
	}
	if state.releaseCalls[4] != 2 {
		t.Fatalf("partial return snapshot Release attempts after retry = %d, want 2", state.releaseCalls[4])
	}
	if len(ctx.pendingCloneCleanup) != 0 || !ctx.closed {
		t.Fatalf("context final state: pending clone cleanup=%d closed=%v, want 0/true", len(ctx.pendingCloneCleanup), ctx.closed)
	}
}


type functionReturnFrameCleanupState struct {
	cloneCalls map[string]int
	closeCalls map[string]map[int]int
}

type functionReturnFrameCleanupObject struct {
	name string
	generation int
	state *functionReturnFrameCleanupState
	closed bool
}

func (o *functionReturnFrameCleanupObject) CloneAutomationObjectReference() (runtime.Object, error) {
	o.state.cloneCalls[o.name]++
	return &functionReturnFrameCleanupObject{
		name: o.name, generation: o.state.cloneCalls[o.name], state: o.state,
	}, nil
}

func (o *functionReturnFrameCleanupObject) Close() error {
	if o.closed {
		return nil
	}
	if o.state.closeCalls[o.name] == nil {
		o.state.closeCalls[o.name] = make(map[int]int)
	}
	o.state.closeCalls[o.name][o.generation]++
	// Generation three belongs to the Function result cell. Fail its first
	// frame cleanup so the invocation must discard its already-cloned result.
	// Also fail the discarded generation-four result once to exercise the
	// context-level temporary cleanup retry queue.
	if o.name == "first" && (o.generation == 3 || o.generation == 4) &&
		o.state.closeCalls[o.name][o.generation] == 1 {
		return errors.New("Function return-path Release failed once")
	}
	o.closed = true
	return nil
}

func TestFunctionReturnIsReleasedWhenActivationCleanupFails(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	variantType := &ast.TypeReference{Name: "Variant", IsVariant: true}
	module := &ast.Module{
		Name: "FunctionReturnFrameCleanupFailureProbe",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Kind: ast.FunctionProcedure,
				Name: "EchoValues",
				Parameters: []*ast.Parameter{{Name: "values", Type: variantType, Passing: ast.ByVal}},
				ReturnType: variantType,
				Body: parseStatementsForContext("EchoValues = values"),
			},
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}
	state := &functionReturnFrameCleanupState{
		cloneCalls: make(map[string]int),
		closeCalls: make(map[string]map[int]int),
	}
	array := runtime.ArrayWithLowerBound([]runtime.Variant{
		runtime.ObjectValue(&functionReturnFrameCleanupObject{name: "first", state: state}),
		runtime.ObjectValue(&functionReturnFrameCleanupObject{name: "second", state: state}),
	}, 1)
	if err := ctx.DeclareVariable("sourceValues", array); err != nil {
		t.Fatalf("declare source array: %v", err)
	}

	returned, err := ctx.Evaluate(parseExpressionForContext("EchoValues(sourceValues)"))
	if err == nil {
		t.Fatal("Function invocation should report its activation cleanup failure")
	}
	if returned.Kind() == runtime.ObjectKind || returned.IsArrayAllocated() {
		t.Fatalf("failed invocation exposed an unusable return value: kind=%s", returned.Kind())
	}
	if state.cloneCalls["first"] != 4 || state.cloneCalls["second"] != 4 {
		t.Fatalf("clone calls = %#v, want four ownership boundaries per object", state.cloneCalls)
	}
	if got := state.closeCalls["first"][4]; got != 1 {
		t.Fatalf("detached Function return Release attempts = %d, want 1 immediately after failed frame cleanup", got)
	}
	if got := state.closeCalls["first"][3]; got != 1 {
		t.Fatalf("result-cell Release attempts = %d, want one failed attempt before retry", got)
	}
	if len(ctx.pendingFrameCleanup) != 1 {
		t.Fatalf("pending activation frames = %d, want 1 for failed result-cell cleanup", len(ctx.pendingFrameCleanup))
	}
	if len(ctx.pendingVariantCleanup) != 1 {
		t.Fatalf("pending discarded return values = %d, want 1 after its Release fails", len(ctx.pendingVariantCleanup))
	}

	if err := ctx.Close(); err != nil {
		t.Fatalf("Context.Close should retry the failed result-cell cleanup: %v", err)
	}
	if got := state.closeCalls["first"][4]; got != 2 {
		t.Fatalf("discarded return Release attempts after retry = %d, want 2", got)
	}
	if got := state.closeCalls["first"][3]; got != 2 {
		t.Fatalf("result-cell Release attempts after retry = %d, want 2", got)
	}
	if len(ctx.pendingFrameCleanup) != 0 || !ctx.closed {
		t.Fatalf("final context state: pending frames=%d closed=%v, want 0/true", len(ctx.pendingFrameCleanup), ctx.closed)
	}
}


// Property Get shares the Function return ownership boundary. Its result must
// be discarded and retried independently when activation cleanup fails.
func TestPropertyGetReturnIsReleasedWhenActivationCleanupFails(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	variantType := &ast.TypeReference{Name: "Variant", IsVariant: true}
	getter := &ast.ProcedureDeclaration{
		Kind: ast.PropertyGetProcedure,
		Name: "Value",
		Parameters: []*ast.Parameter{{Name: "values", Type: variantType, Passing: ast.ByVal}},
		ReturnType: variantType,
		Body: parseStatementsForContext("Value = values"),
	}
	module := &ast.Module{
		Name: "PropertyGetReturnFrameCleanupFailureProbe",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{getter},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}
	state := &functionReturnFrameCleanupState{
		cloneCalls: make(map[string]int),
		closeCalls: make(map[string]map[int]int),
	}
	array := runtime.ArrayWithLowerBound([]runtime.Variant{
		runtime.ObjectValue(&functionReturnFrameCleanupObject{name: "first", state: state}),
		runtime.ObjectValue(&functionReturnFrameCleanupObject{name: "second", state: state}),
	}, 1)
	if err := ctx.DeclareVariable("sourceValues", array); err != nil {
		t.Fatalf("declare source array: %v", err)
	}
	source, err := ctx.Resolve("sourceValues")
	if err != nil {
		t.Fatalf("resolve source array: %v", err)
	}

	moduleState := ctx.modules[normalizeIdentifier(module.Name)]
	returned, err := ctx.invokeProcedureDeclaration(getter, moduleState, []procedureArgument{{value: source}})
	if err == nil {
		t.Fatal("Property Get should report its activation cleanup failure")
	}
	if returned.Kind() == runtime.ObjectKind || returned.IsArrayAllocated() {
		t.Fatalf("failed Property Get exposed an unusable result: kind=%s", returned.Kind())
	}
	if state.cloneCalls["first"] != 4 || state.cloneCalls["second"] != 4 {
		t.Fatalf("Property Get clone calls = %#v, want four ownership boundaries per object", state.cloneCalls)
	}
	if got := state.closeCalls["first"][4]; got != 1 {
		t.Fatalf("detached Property Get result Release attempts = %d, want 1 before retry", got)
	}
	if got := state.closeCalls["first"][3]; got != 1 {
		t.Fatalf("Property Get result-cell Release attempts = %d, want 1 before retry", got)
	}
	if len(ctx.pendingFrameCleanup) != 1 || len(ctx.pendingVariantCleanup) != 1 {
		t.Fatalf("pending cleanup: frames=%d discarded results=%d, want 1/1", len(ctx.pendingFrameCleanup), len(ctx.pendingVariantCleanup))
	}

	if err := ctx.Close(); err != nil {
		t.Fatalf("close context and retry Property Get cleanup: %v", err)
	}
	if got := state.closeCalls["first"][4]; got != 2 {
		t.Fatalf("detached Property Get result Release attempts after retry = %d, want 2", got)
	}
	if got := state.closeCalls["first"][3]; got != 2 {
		t.Fatalf("Property Get result-cell Release attempts after retry = %d, want 2", got)
	}
	if len(ctx.pendingFrameCleanup) != 0 || len(ctx.pendingVariantCleanup) != 0 || !ctx.closed {
		t.Fatalf("final context state: frames=%d variants=%d closed=%v, want 0/0/true",
			len(ctx.pendingFrameCleanup), len(ctx.pendingVariantCleanup), ctx.closed)
	}
}
