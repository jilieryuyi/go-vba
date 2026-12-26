package interpreter

import (
	"errors"
	"fmt"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

// cyclicClassReleaseState models a Host resource whose Close fails. By default
// it fails its first attempt only, so the original "fail once, then recover on
// the next pass" scenarios keep working. Tests that need a durable failure set
// alwaysFail and clear it when they want the retry to succeed.
type cyclicClassReleaseState struct {
	closes     atomic.Int32
	alwaysFail atomic.Bool
}

// cyclingStaticReleaseObject is a module Static resource that always closes
// successfully; it only records how many release attempts it saw.
type cyclingStaticReleaseState struct {
	closes atomic.Int32
}

type cyclingStaticReleaseObject struct {
	state *cyclingStaticReleaseState
}

func (o *cyclingStaticReleaseObject) CloneAutomationObjectReference() (runtime.Object, error) {
	return &cyclingStaticReleaseObject{state: o.state}, nil
}

func (o *cyclingStaticReleaseObject) Close() error {
	o.state.closes.Add(1)
	return nil
}

type cyclicClassReleaseObject struct {
	state *cyclicClassReleaseState
}

func (o *cyclicClassReleaseObject) CloneAutomationObjectReference() (runtime.Object, error) {
	return &cyclicClassReleaseObject{state: o.state}, nil
}

func (o *cyclicClassReleaseObject) Close() error {
	attempt := o.state.closes.Add(1)
	if o.state.alwaysFail.Load() || attempt == 1 {
		return errors.New("injected cyclic peer cleanup failure")
	}
	return nil
}

func TestMutuallyOwnedClassInstancesUnwindCycleAndRetryFailedSide(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	var terminateA, terminateB atomic.Int32
	if err := ctx.RegisterBuiltinFunction("RecordCycleTerminateA", func([]runtime.Variant) (runtime.Variant, error) {
		terminateA.Add(1)
		return runtime.Empty(), nil
	}); err != nil {
		t.Fatal(err)
	}
	if err := ctx.RegisterBuiltinFunction("RecordCycleTerminateB", func([]runtime.Variant) (runtime.Variant, error) {
		terminateB.Add(1)
		return runtime.Empty(), nil
	}); err != nil {
		t.Fatal(err)
	}
	obj := &ast.TypeReference{Name: "Object", IsObject: true}
	moduleA := &ast.Module{Name: "CycleNodeA", Kind: ast.ClassModule, Declarations: []ast.Declaration{
		&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{{Name: "mPeer", Type: obj}, {Name: "mResource", Type: obj}}},
		&ast.ProcedureDeclaration{Kind: ast.SubProcedure, Name: "Class_Terminate", Body: parseStatementsForContext("RecordCycleTerminateA()")},
	}}
	moduleB := &ast.Module{Name: "CycleNodeB", Kind: ast.ClassModule, Declarations: []ast.Declaration{
		&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{{Name: "mPeer", Type: obj}}},
		&ast.ProcedureDeclaration{Kind: ast.SubProcedure, Name: "Class_Terminate", Body: parseStatementsForContext("RecordCycleTerminateB()")},
	}}
	if err := ctx.RegisterClassModule(moduleA); err != nil {
		t.Fatal(err)
	}
	if err := ctx.RegisterClassModule(moduleB); err != nil {
		t.Fatal(err)
	}
	valueA, err := ctx.Evaluate(parseExpressionForContext("New CycleNodeA"))
	if err != nil {
		t.Fatal(err)
	}
	valueB, err := ctx.Evaluate(parseExpressionForContext("New CycleNodeB"))
	if err != nil {
		t.Fatal(err)
	}
	rawA, err := valueA.Object()
	if err != nil {
		t.Fatal(err)
	}
	rawB, err := valueB.Object()
	if err != nil {
		t.Fatal(err)
	}
	instanceA := rawA.(*classInstance)
	instanceB := rawB.(*classInstance)
	if err := instanceA.fields.Assign("mPeer", runtime.ObjectValue(instanceB), ast.SetAssignment); err != nil {
		t.Fatalf("A retains B: %v", err)
	}
	if err := instanceB.fields.Assign("mPeer", runtime.ObjectValue(instanceA), ast.SetAssignment); err != nil {
		t.Fatalf("B retains A: %v", err)
	}
	state := &cyclicClassReleaseState{}
	if err := instanceA.fields.Assign("mResource", runtime.ObjectValue(&cyclicClassReleaseObject{state: state}), ast.SetAssignment); err != nil {
		t.Fatalf("assign failing resource: %v", err)
	}

	firstErr := ctx.ReleaseObject(valueA)
	if firstErr == nil {
		t.Fatal("first A disposal succeeded despite injected resource failure")
	}
	if !instanceB.isDisposed() {
		t.Fatal("peer B did not finish disposal while A was already disposing")
	}
	if instanceA.isDisposed() {
		t.Fatal("A was marked disposed while its resource cleanup remained pending")
	}
	if got := terminateA.Load(); got != 1 {
		t.Fatalf("A Class_Terminate calls after first disposal = %d, want 1", got)
	}
	if got := terminateB.Load(); got != 1 {
		t.Fatalf("B Class_Terminate calls during cycle unwind = %d, want 1", got)
	}
	if got := state.closes.Load(); got != 1 {
		t.Fatalf("failing resource Close attempts = %d, want 1", got)
	}

	if err := ctx.ReleaseObject(valueA); err != nil {
		t.Fatalf("retry A disposal: %v", err)
	}
	if !instanceA.isDisposed() {
		t.Fatal("A did not finish disposal after resource retry")
	}
	if !instanceB.isDisposed() {
		t.Fatal("B lost disposed state after A retry")
	}
	if got := terminateA.Load(); got != 1 {
		t.Fatalf("A Class_Terminate reran on retry: %d", got)
	}
	if got := terminateB.Load(); got != 1 {
		t.Fatalf("B Class_Terminate reran during A retry: %d", got)
	}
	if got := state.closes.Load(); got != 2 {
		t.Fatalf("resource Close attempts after retry = %d, want 2", got)
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("close EvaluationContext: %v", err)
	}
}

func TestThreeMutuallyOwnedClassInstancesUnwindAcrossMultipleRoots(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	var terminate [3]atomic.Int32
	for i := range terminate {
		name := fmt.Sprintf("RecordCycleNode%d", i)
		counter := &terminate[i]
		if err := ctx.RegisterBuiltinFunction(name, func([]runtime.Variant) (runtime.Variant, error) {
			counter.Add(1)
			return runtime.Empty(), nil
		}); err != nil {
			t.Fatalf("register %s: %v", name, err)
		}
	}

	objectType := &ast.TypeReference{Name: "Object", IsObject: true}
	values := make([]runtime.Variant, 3)
	instances := make([]*classInstance, 3)
	for i := range instances {
		name := fmt.Sprintf("CycleNode%d", i)
		module := &ast.Module{
			Name: name,
			Kind: ast.ClassModule,
			Declarations: []ast.Declaration{
				&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{{Name: "mNext", Type: objectType}}},
				&ast.ProcedureDeclaration{
					Kind: ast.SubProcedure,
					Name: "Class_Terminate",
					Body: parseStatementsForContext(fmt.Sprintf("RecordCycleNode%d()", i)),
				},
			},
		}
		if err := ctx.RegisterClassModule(module); err != nil {
			t.Fatalf("register %s: %v", name, err)
		}
		value, err := ctx.Evaluate(parseExpressionForContext("New " + name))
		if err != nil {
			t.Fatalf("construct %s: %v", name, err)
		}
		values[i] = value
		object, err := value.Object()
		if err != nil {
			t.Fatalf("read %s object: %v", name, err)
		}
		instances[i] = object.(*classInstance)
	}
	for i := range instances {
		next := (i + 1) % len(instances)
		if err := instances[i].fields.Assign("mNext", runtime.ObjectValue(instances[next]), ast.SetAssignment); err != nil {
			t.Fatalf("link CycleNode%d to CycleNode%d: %v", i, next, err)
		}
	}

	// EvaluationContext lifecycle entry points are serialized APIs. Release each
	// root in sequence; the first release unwinds the mutually-owned cycle, and
	// subsequent roots verify that already-disposed peers remain safely releasable.
	for _, index := range []int{0, 1, 2} {
		if err := ctx.ReleaseObject(values[index]); err != nil {
			t.Fatalf("release cycle root %d: %v", index, err)
		}
	}
	for i, instance := range instances {
		if !instance.isDisposed() {
			t.Errorf("CycleNode%d remained undisposed", i)
		}
		if got := terminate[i].Load(); got != 1 {
			t.Errorf("CycleNode%d Class_Terminate calls = %d, want 1", i, got)
		}
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("close EvaluationContext: %v", err)
	}
}

func TestThreeNodeCycleRetainsMultipleFailedCleanupNodesForRetry(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	var terminate [3]atomic.Int32
	states := [3]*cyclicClassReleaseState{{}, {}, {}}
	values := make([]runtime.Variant, 3)
	instances := make([]*classInstance, 3)
	objectType := &ast.TypeReference{Name: "Object", IsObject: true}

	for i := range instances {
		name := fmt.Sprintf("RetryCycleNode%d", i)
		counter := &terminate[i]
		if err := ctx.RegisterBuiltinFunction(fmt.Sprintf("RecordRetryCycleNode%d", i), func([]runtime.Variant) (runtime.Variant, error) {
			counter.Add(1)
			return runtime.Empty(), nil
		}); err != nil {
			t.Fatalf("register terminate callback %d: %v", i, err)
		}
		module := &ast.Module{
			Name: name,
			Kind: ast.ClassModule,
			Declarations: []ast.Declaration{
				&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{{Name: "mNext", Type: objectType}, {Name: "mResource", Type: objectType}}},
				&ast.ProcedureDeclaration{Kind: ast.SubProcedure, Name: "Class_Terminate", Body: parseStatementsForContext(fmt.Sprintf("RecordRetryCycleNode%d()", i))},
			},
		}
		if err := ctx.RegisterClassModule(module); err != nil {
			t.Fatalf("register %s: %v", name, err)
		}
		value, err := ctx.Evaluate(parseExpressionForContext("New " + name))
		if err != nil {
			t.Fatalf("construct %s: %v", name, err)
		}
		values[i] = value
		object, err := value.Object()
		if err != nil {
			t.Fatalf("read %s: %v", name, err)
		}
		instances[i] = object.(*classInstance)
		if err := instances[i].fields.Assign("mResource", runtime.ObjectValue(&cyclicClassReleaseObject{state: states[i]}), ast.SetAssignment); err != nil {
			t.Fatalf("assign resource %d: %v", i, err)
		}
	}

	for i := range instances {
		if err := instances[i].fields.Assign("mNext", runtime.ObjectValue(instances[(i+1)%len(instances)]), ast.SetAssignment); err != nil {
			t.Fatalf("link cycle node %d: %v", i, err)
		}
	}

	if err := ctx.ReleaseObject(values[0]); err == nil {
		t.Fatal("cycle disposal succeeded despite injected failures in multiple nodes")
	}
	registered := make(map[*classInstance]bool, len(ctx.classInstances))
	for _, instance := range ctx.classInstances {
		if instance != nil {
			registered[instance] = true
		}
	}
	for i, instance := range instances {
		if instance.isDisposed() && registered[instance] {
			t.Errorf("disposed node %d remained in the context registry", i)
		}
		if !instance.isDisposed() && !registered[instance] {
			t.Errorf("node %d with pending cleanup was lost from the context registry", i)
		}
	}
	for i, instance := range instances {
		if got := terminate[i].Load(); got != 1 {
			t.Errorf("node %d Class_Terminate calls after initial unwind = %d, want 1", i, got)
		}
		if got := states[i].closes.Load(); got < 1 {
			t.Errorf("node %d resource was not attempted during initial unwind", i)
		}
		if instance.isDisposed() && states[i].closes.Load() == 1 {
			t.Errorf("node %d marked disposed after its first resource close failed", i)
		}
	}

	// Retry from each still-live root. A node may already have completed as a
	// nested peer, so only retry instances whose cleanup remains pending.
	for i, instance := range instances {
		if instance.isDisposed() {
			continue
		}
		if err := ctx.ReleaseObject(values[i]); err != nil {
			t.Errorf("retry node %d: %v", i, err)
		}
	}
	for i, instance := range instances {
		if !instance.isDisposed() {
			t.Errorf("node %d remained undisposed after retry pass", i)
		}
		if got := terminate[i].Load(); got != 1 {
			t.Errorf("node %d Class_Terminate reran during retry: %d", i, got)
		}
		if got := states[i].closes.Load(); got < 2 {
			t.Errorf("node %d resource close attempts = %d, want at least 2", i, got)
		}
	}
	if got := len(ctx.classInstances); got != 0 {
		t.Fatalf("context registry retained %d class instances after successful retries, want 0", got)
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("close EvaluationContext after cycle retries: %v", err)
	}
}
