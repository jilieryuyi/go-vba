package interpreter

import (
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

// constructionRecoveryReference models a Host callback that re-enters the
// interpreter and constructs a real VBA class while Context recovery is active.
type constructionRecoveryReference struct {
	value   runtime.Variant
	onWrite func()
	writes  int
}

func (r *constructionRecoveryReference) Read() (runtime.Variant, error) {
	return r.value.Clone(), nil
}

func (r *constructionRecoveryReference) Write(value runtime.Variant) error {
	r.writes++
	r.value = value.Clone()
	if r.onWrite != nil {
		r.onWrite()
	}
	return nil
}

func enqueueConstructionRecovery(instance *classInstance, reference runtime.ArgumentReference, original int64) {
	instance.byRefRecoveryMu.Lock()
	id := instance.nextHostByRefRecoveryIDLocked()
	instance.pendingByRefRecovery = append(instance.pendingByRefRecovery, &hostByRefRecovery{
		id: id, argumentIndex: int(id), reference: reference,
		original: runtime.Long(original), status: HostByRefCompensationPending,
	})
	instance.byRefRecoveryMu.Unlock()
}

func TestContextByRefRecoveryDefersRealClassConstructionUntilNextPass(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.RegisterClassModule(&ast.Module{
		Name: "RecoveryConstructedChild",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{{
				Name: "initialized", Type: &ast.TypeReference{Name: "Long"},
			}}},
			&ast.ProcedureDeclaration{
				Kind: ast.SubProcedure, Name: "Class_Initialize",
				Body: parseStatementsForContext("initialized = 1"),
			},
		},
	}); err != nil {
		t.Fatalf("register child class: %v", err)
	}

	publisher := &classInstance{
		context: ctx,
		class: &classDefinition{module: &ast.Module{Name: "RecoveryConstructionPublisher"}},
	}
	ctx.registerClassInstance(publisher)

	hostRef := &constructionRecoveryReference{value: runtime.Long(90)}
	childHostRef := &crossInstanceRecoveryReference{value: runtime.Long(80)}
	var child *classInstance
	var constructionErr error
	hostRef.onWrite = func() {
		value, err := ctx.newClassInstance("RecoveryConstructedChild")
		if err != nil {
			constructionErr = err
			return
		}
		object, err := value.Object()
		if err != nil {
			constructionErr = err
			return
		}
		var ok bool
		child, ok = object.(*classInstance)
		if !ok {
			constructionErr = ErrUnsupportedStatement
			return
		}
		initialized, err := child.fields.Get("initialized")
		if err != nil {
			constructionErr = err
			return
		}
		if n, _ := initialized.Int64(); n != 1 {
			constructionErr = ErrClassInitializeFailed
			return
		}
		enqueueConstructionRecovery(child, childHostRef, 20)
	}
	enqueueConstructionRecovery(publisher, hostRef, 10)

	if err := ctx.RetryHostByRefCompensations(); err != nil {
		t.Fatalf("first Context recovery pass: %v", err)
	}
	if constructionErr != nil {
		t.Fatalf("construct child from Host callback: %v", constructionErr)
	}
	if child == nil {
		t.Fatal("Host callback did not construct a real class instance")
	}
	if hostRef.writes != 1 || childHostRef.writes != 0 {
		t.Fatalf("first-pass Host writes = publisher %d/child %d, want 1/0", hostRef.writes, childHostRef.writes)
	}
	if child.PendingHostByRefCompensations() != 1 {
		t.Fatalf("new child pending recovery = %d, want 1", child.PendingHostByRefCompensations())
	}
	stats := ctx.HostByRefRecoveryStats()
	if stats.RegisteredInstances != 2 || stats.InstancesWithPendingRecovery != 1 || stats.Queue.Total != 1 {
		t.Fatalf("first-pass Context stats = %+v, want real child registered with one retained task", stats)
	}

	if err := ctx.RetryHostByRefCompensations(); err != nil {
		t.Fatalf("second Context recovery pass: %v", err)
	}
	if childHostRef.writes != 1 {
		t.Fatalf("child Host writes after second pass = %d, want 1", childHostRef.writes)
	}
	if got, _ := childHostRef.value.Int64(); got != 20 {
		t.Fatalf("child Host value = %d, want 20", got)
	}
	if child.PendingHostByRefCompensations() != 0 {
		t.Fatalf("child pending recovery after second pass = %d, want 0", child.PendingHostByRefCompensations())
	}
	stats = ctx.HostByRefRecoveryStats()
	if stats.RegisteredInstances != 2 || stats.InstancesWithPendingRecovery != 0 || stats.Queue.Total != 0 {
		t.Fatalf("second-pass Context stats = %+v, want both instances retained and queues empty", stats)
	}
}
