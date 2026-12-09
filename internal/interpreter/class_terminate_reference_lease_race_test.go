package interpreter

import (
 "errors"
 "sync/atomic"
 "testing"
 "time"

 "github.com/jilieryuyi/go-vba/internal/ast"
 "github.com/jilieryuyi/go-vba/internal/runtime"
 "github.com/jilieryuyi/go-vba/internal/semantic"
)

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
