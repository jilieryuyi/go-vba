package interpreter

import (
	"errors"
	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// Source: internal/interpreter/class_terminate_exactly_once_concurrency_test.go
func TestConcurrentReleaseRunsClassTerminateExactlyOnce(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	entered := make(chan struct{})
	resume := make(chan struct{})
	var calls atomic.Int32

	if err := ctx.RegisterBuiltinFunction("BlockTerminate", func([]runtime.Variant) (runtime.Variant, error) {
		if calls.Add(1) == 1 {
			close(entered)
			<-resume
		}
		return runtime.Empty(), nil
	}); err != nil {
		t.Fatal(err)
	}
	if err := ctx.RegisterClassModule(&ast.Module{
		Name: "ExactlyOnceTerminateProbe",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Kind: ast.SubProcedure,
				Name: "Class_Terminate",
				Body: parseStatementsForContext("BlockTerminate()"),
			},
		},
	}); err != nil {
		t.Fatal(err)
	}

	value, err := ctx.Evaluate(parseExpressionForContext("New ExactlyOnceTerminateProbe"))
	if err != nil {
		t.Fatal(err)
	}

	firstResult := make(chan error, 1)
	go func() {
		firstResult <- ctx.ReleaseObject(value)
	}()

	select {
	case <-entered:
	case <-time.After(2 * time.Second):
		t.Fatal("Class_Terminate did not enter its blocking callback")
	}

	secondErr := ctx.ReleaseObject(value)
	if !errors.Is(secondErr, ErrClassInstanceDisposalInProgress) {
		close(resume)
		t.Fatalf("concurrent ReleaseObject error = %v, want ErrClassInstanceDisposalInProgress", secondErr)
	}
	if got := calls.Load(); got != 1 {
		close(resume)
		t.Fatalf("Class_Terminate calls while first release is blocked = %d, want 1", got)
	}

	close(resume)
	select {
	case firstErr := <-firstResult:
		if firstErr != nil {
			t.Fatalf("first ReleaseObject failed: %v", firstErr)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("first ReleaseObject did not finish after Class_Terminate resumed")
	}

	if got := calls.Load(); got != 1 {
		t.Fatalf("Class_Terminate calls after concurrent releases = %d, want exactly 1", got)
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("close context: %v", err)
	}
}

// Source: internal/interpreter/class_terminate_panic_cleanup_test.go
func TestClassTerminatePanicIsReportedOnceAndDoesNotSkipCleanup(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	var calls atomic.Int32
	panicValue := "terminate callback panic"

	if err := ctx.RegisterBuiltinFunction("PanicFromTerminate", func([]runtime.Variant) (runtime.Variant, error) {
		calls.Add(1)
		panic(panicValue)
	}); err != nil {
		t.Fatalf("register panic builtin: %v", err)
	}
	if err := ctx.RegisterClassModule(&ast.Module{
		Name: "TerminatePanicCleanupProbe",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{
				Access: ast.PublicAccess,
				Variables: []*ast.VariableDeclarator{
					{Name: "Value", Type: &ast.TypeReference{Name: "Long"}},
				},
			},
			&ast.ProcedureDeclaration{
				Kind: ast.SubProcedure,
				Name: "Class_Terminate",
				Body: parseStatementsForContext("PanicFromTerminate()"),
			},
		},
	}); err != nil {
		t.Fatalf("register class: %v", err)
	}

	value, err := ctx.Evaluate(parseExpressionForContext("New TerminatePanicCleanupProbe"))
	if err != nil {
		t.Fatalf("construct class: %v", err)
	}
	object, err := value.Object()
	if err != nil {
		t.Fatalf("read class object: %v", err)
	}
	instance := object.(*classInstance)
	if !instance.initialized {
		t.Fatal("Class_Initialize lifecycle should have completed before explicit release")
	}

	releaseErr := ctx.ReleaseObject(value)
	if !errors.Is(releaseErr, ErrClassTerminateFailed) {
		t.Fatalf("ReleaseObject error = %v, want ErrClassTerminateFailed", releaseErr)
	}
	if !strings.Contains(releaseErr.Error(), "Class_Terminate panicked") {
		t.Fatalf("ReleaseObject error = %v, want preserved Class_Terminate panic diagnostic", releaseErr)
	}
	if got := calls.Load(); got != 1 {
		t.Fatalf("Class_Terminate calls after panic = %d, want 1", got)
	}
	if !instance.isDisposed() {
		t.Fatal("instance resources should still be disposed after Class_Terminate panics")
	}
	if got := ctx.classInstanceCount(); got != 0 {
		t.Fatalf("registered class instances after cleanup = %d, want 0", got)
	}

	if err := ctx.ReleaseObject(value); err != nil {
		t.Fatalf("retry ReleaseObject after completed cleanup: %v", err)
	}
	if got := calls.Load(); got != 1 {
		t.Fatalf("Class_Terminate calls after idempotent release = %d, want exactly 1", got)
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("close context after terminate panic: %v", err)
	}
}


func TestClassTerminatePanicNilIsReportedOnceAndDoesNotSkipCleanup(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	var calls atomic.Int32
	if err := ctx.RegisterBuiltinFunction("PanicNilFromTerminate", func([]runtime.Variant) (runtime.Variant, error) {
		calls.Add(1)
		panic(nil)
	}); err != nil {
		t.Fatalf("register panic(nil) builtin: %v", err)
	}
	if err := ctx.RegisterClassModule(&ast.Module{
		Name: "TerminatePanicNilCleanupProbe",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{
				Access: ast.PublicAccess,
				Variables: []*ast.VariableDeclarator{
					{Name: "Value", Type: &ast.TypeReference{Name: "Long"}},
				},
			},
			&ast.ProcedureDeclaration{
				Kind: ast.SubProcedure,
				Name: "Class_Terminate",
				Body: parseStatementsForContext("PanicNilFromTerminate()"),
			},
		},
	}); err != nil {
		t.Fatalf("register class: %v", err)
	}

	value, err := ctx.Evaluate(parseExpressionForContext("New TerminatePanicNilCleanupProbe"))
	if err != nil {
		t.Fatalf("construct class: %v", err)
	}
	object, err := value.Object()
	if err != nil {
		t.Fatalf("read class object: %v", err)
	}
	instance := object.(*classInstance)

	releaseErr := ctx.ReleaseObject(value)
	if !errors.Is(releaseErr, ErrClassTerminateFailed) {
		t.Fatalf("ReleaseObject error = %v, want ErrClassTerminateFailed", releaseErr)
	}
	if !strings.Contains(releaseErr.Error(), "Class_Terminate panicked") {
		t.Fatalf("ReleaseObject error = %v, want panic(nil) diagnostic", releaseErr)
	}
	if calls.Load() != 1 {
		t.Fatalf("Class_Terminate calls = %d, want exactly 1", calls.Load())
	}
	if !instance.isDisposed() {
		t.Fatal("instance resources were not disposed after Class_Terminate panic(nil)")
	}
	if got := ctx.classInstanceCount(); got != 0 {
		t.Fatalf("registered instances after cleanup = %d, want 0", got)
	}
	if err := ctx.ReleaseObject(value); err != nil {
		t.Fatalf("idempotent ReleaseObject: %v", err)
	}
	if calls.Load() != 1 {
		t.Fatalf("Class_Terminate called again after disposal: %d", calls.Load())
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("close context: %v", err)
	}
}

// Source: internal/interpreter/class_terminate_reentrant_self_release_test.go
func TestClassTerminateReentrantReleaseOfSameInstanceIsRejectedWithoutDeadlock(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	var instanceValue runtime.Variant
	var nestedReleaseErr error
	terminationCalls := 0

	if err := ctx.RegisterBuiltinFunction("ReleaseTerminatingInstance", func([]runtime.Variant) (runtime.Variant, error) {
		nestedReleaseErr = ctx.ReleaseObject(instanceValue)
		return runtime.Empty(), nil
	}); err != nil {
		t.Fatalf("register reentrant release builtin: %v", err)
	}
	if err := ctx.RegisterClassModule(&ast.Module{
		Name: "ReentrantSelfReleaseProbe",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Kind: ast.SubProcedure,
				Name: "Class_Terminate",
				Body: parseStatementsForContext("ReleaseTerminatingInstance()\nMarkTerminationOnce()"),
			},
		},
	}); err != nil {
		t.Fatalf("register class: %v", err)
	}
	if err := ctx.RegisterBuiltinFunction("MarkTerminationOnce", func([]runtime.Variant) (runtime.Variant, error) {
		terminationCalls++
		return runtime.Empty(), nil
	}); err != nil {
		t.Fatalf("register termination marker: %v", err)
	}

	var err error
	instanceValue, err = ctx.Evaluate(parseExpressionForContext("New ReentrantSelfReleaseProbe"))
	if err != nil {
		t.Fatalf("construct class: %v", err)
	}
	object, err := instanceValue.Object()
	if err != nil {
		t.Fatalf("read class object: %v", err)
	}
	instance := object.(*classInstance)

	if err := ctx.ReleaseObject(instanceValue); err != nil {
		t.Fatalf("outer ReleaseObject: %v", err)
	}
	if !errors.Is(nestedReleaseErr, ErrClassInstanceDisposalInProgress) {
		t.Fatalf("nested ReleaseObject error = %v, want ErrClassInstanceDisposalInProgress", nestedReleaseErr)
	}
	if terminationCalls != 1 {
		t.Fatalf("Class_Terminate continued statements = %d, want 1", terminationCalls)
	}
	if !instance.isDisposed() {
		t.Fatal("outer release did not finish disposing the instance")
	}
	if got := ctx.classInstanceCount(); got != 0 {
		t.Fatalf("registered instances after reentrant release = %d, want 0", got)
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("close context: %v", err)
	}
}

// Source: internal/interpreter/class_terminate_reference_lease_race_test.go
type terminateLeaseRaceResourceState struct {
 entered chan struct{}
 resume chan struct{}
 closes atomic.Int32
 failFirst atomic.Bool
}

type terminateLeaseRaceResource struct { state *terminateLeaseRaceResourceState }

func (o *terminateLeaseRaceResource) CloneAutomationObjectReference() (runtime.Object, error) {
 return &terminateLeaseRaceResource{state:o.state}, nil
}
func (o *terminateLeaseRaceResource) Close() error {
 n:=o.state.closes.Add(1)
 if n==1 {
  close(o.state.entered)
  <-o.state.resume
  if o.state.failFirst.Load() { return errors.New("injected Class_Terminate cleanup failure") }
 }
 return nil
}

func TestClassTerminateRunsOnceWhenExplicitDisposeRacesFinalLease(t *testing.T) {
 for _, failFirst := range []bool{false,true} {
  name:="success"
  if failFirst { name="retry" }
  t.Run(name,func(t *testing.T) {
   ctx:=NewEvaluationContext(semantic.ModuleOptions{Explicit:true})
   var terminateCalls atomic.Int32
   if err:=ctx.RegisterBuiltinFunction("RecordTerminate",func([]runtime.Variant)(runtime.Variant,error){
    terminateCalls.Add(1); return runtime.Empty(),nil
   }); err!=nil { t.Fatal(err) }
   objectType:=&ast.TypeReference{Name:"Object",IsObject:true}
   module:=&ast.Module{
    Name:"TerminateLeaseRace"+name,Kind:ast.ClassModule,
    Declarations:[]ast.Declaration{
     &ast.VariableDeclaration{Variables:[]*ast.VariableDeclarator{{Name:"mResource",Type:objectType}}},
     &ast.ProcedureDeclaration{Kind:ast.SubProcedure,Name:"Class_Terminate",Body:parseStatementsForContext("RecordTerminate()")},
    },
   }
   if err:=ctx.RegisterClassModule(module);err!=nil {t.Fatal(err)}
   value,err:=ctx.Evaluate(parseExpressionForContext("New TerminateLeaseRace"+name))
   if err!=nil {t.Fatal(err)}
   object,err:=value.Object();if err!=nil {t.Fatal(err)}
   instance:=object.(*classInstance)
   state:=&terminateLeaseRaceResourceState{entered:make(chan struct{}),resume:make(chan struct{})}
   state.failFirst.Store(failFirst)
   if err:=instance.fields.Assign("mResource",runtime.ObjectValue(&terminateLeaseRaceResource{state:state}),ast.SetAssignment);err!=nil {t.Fatal(err)}
   lease,err:=instance.RetainObjectReference();if err!=nil {t.Fatal(err)}

   releaseDone:=make(chan error,1)
   go func(){releaseDone<-ctx.ReleaseObject(value)}()
   select {
   case <-state.entered:
   case <-time.After(2*time.Second): t.Fatal("Class_Terminate disposal did not reach owned resource cleanup")
   }
   if err:=lease.Close();err!=nil {t.Fatalf("close final lease during Class_Terminate cleanup: %v",err)}
   if got:=terminateCalls.Load();got!=1 {t.Fatalf("Class_Terminate calls during blocked cleanup=%d, want 1",got)}
   close(state.resume)
   select {
   case err:=<-releaseDone:
    if failFirst && err==nil {t.Fatal("first ReleaseObject succeeded despite injected cleanup failure")}
    if !failFirst && err!=nil {t.Fatalf("ReleaseObject: %v",err)}
   case <-time.After(2*time.Second):t.Fatal("explicit disposal did not finish")
   }
   if failFirst {
    if instance.isDisposed(){t.Fatal("instance marked disposed after failed owned resource cleanup")}
    if err:=ctx.ReleaseObject(value);err!=nil {t.Fatalf("retry ReleaseObject: %v",err)}
   }
   if got:=terminateCalls.Load();got!=1 {t.Fatalf("Class_Terminate invocation count after retry=%d, want 1",got)}
   wantCloses:=int32(1);if failFirst {wantCloses=2}
   if got:=state.closes.Load();got!=wantCloses {t.Fatalf("owned resource Close calls=%d, want %d",got,wantCloses)}
   if !instance.isDisposed(){t.Fatal("instance did not finish disposal")}
   if err:=lease.Close();err!=nil {t.Fatalf("idempotent final lease close: %v",err)}
   if got:=terminateCalls.Load();got!=1 {t.Fatalf("idempotent lease close reran Class_Terminate: %d",got)}
   if err:=ctx.Close();err!=nil {t.Fatalf("close context: %v",err)}
  })
 }
}
