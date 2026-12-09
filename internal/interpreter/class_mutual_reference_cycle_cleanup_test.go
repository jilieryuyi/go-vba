package interpreter

import (
 "errors"
 "sync/atomic"
 "testing"

 "github.com/jilieryuyi/go-vba/internal/ast"
 "github.com/jilieryuyi/go-vba/internal/runtime"
 "github.com/jilieryuyi/go-vba/internal/semantic"
)

type cyclicClassReleaseState struct { closes atomic.Int32 }
type cyclicClassReleaseObject struct { state *cyclicClassReleaseState }
func (o *cyclicClassReleaseObject) CloneAutomationObjectReference() (runtime.Object,error) { return &cyclicClassReleaseObject{state:o.state},nil }
func (o *cyclicClassReleaseObject) Close() error { if o.state.closes.Add(1)==1 { return errors.New("injected cyclic peer cleanup failure") }; return nil }

func TestMutuallyOwnedClassInstancesUnwindCycleAndRetryFailedSide(t *testing.T) {
 ctx:=NewEvaluationContext(semantic.ModuleOptions{Explicit:true})
 var terminateA,terminateB atomic.Int32
 if err:=ctx.RegisterBuiltinFunction("RecordCycleTerminateA",func([]runtime.Variant)(runtime.Variant,error){terminateA.Add(1);return runtime.Empty(),nil});err!=nil {t.Fatal(err)}
 if err:=ctx.RegisterBuiltinFunction("RecordCycleTerminateB",func([]runtime.Variant)(runtime.Variant,error){terminateB.Add(1);return runtime.Empty(),nil});err!=nil {t.Fatal(err)}
 obj:=&ast.TypeReference{Name:"Object",IsObject:true}
 moduleA:=&ast.Module{Name:"CycleNodeA",Kind:ast.ClassModule,Declarations:[]ast.Declaration{
  &ast.VariableDeclaration{Variables:[]*ast.VariableDeclarator{{Name:"mPeer",Type:obj},{Name:"mResource",Type:obj}}},
  &ast.ProcedureDeclaration{Kind:ast.SubProcedure,Name:"Class_Terminate",Body:parseStatementsForContext("RecordCycleTerminateA()")},
 }}
 moduleB:=&ast.Module{Name:"CycleNodeB",Kind:ast.ClassModule,Declarations:[]ast.Declaration{
  &ast.VariableDeclaration{Variables:[]*ast.VariableDeclarator{{Name:"mPeer",Type:obj}}},
  &ast.ProcedureDeclaration{Kind:ast.SubProcedure,Name:"Class_Terminate",Body:parseStatementsForContext("RecordCycleTerminateB()")},
 }}
 if err:=ctx.RegisterClassModule(moduleA);err!=nil {t.Fatal(err)}
 if err:=ctx.RegisterClassModule(moduleB);err!=nil {t.Fatal(err)}
 valueA,err:=ctx.Evaluate(parseExpressionForContext("New CycleNodeA"));if err!=nil {t.Fatal(err)}
 valueB,err:=ctx.Evaluate(parseExpressionForContext("New CycleNodeB"));if err!=nil {t.Fatal(err)}
 rawA,err:=valueA.Object();if err!=nil {t.Fatal(err)}
 rawB,err:=valueB.Object();if err!=nil {t.Fatal(err)}
 instanceA:=rawA.(*classInstance);instanceB:=rawB.(*classInstance)
 if err:=instanceA.fields.Assign("mPeer",runtime.ObjectValue(instanceB),ast.SetAssignment);err!=nil {t.Fatalf("A retains B: %v",err)}
 if err:=instanceB.fields.Assign("mPeer",runtime.ObjectValue(instanceA),ast.SetAssignment);err!=nil {t.Fatalf("B retains A: %v",err)}
 state:=&cyclicClassReleaseState{}
 if err:=instanceA.fields.Assign("mResource",runtime.ObjectValue(&cyclicClassReleaseObject{state:state}),ast.SetAssignment);err!=nil {t.Fatalf("assign failing resource: %v",err)}

 firstErr:=ctx.ReleaseObject(valueA)
 if firstErr==nil {t.Fatal("first A disposal succeeded despite injected resource failure")}
 if !instanceB.isDisposed() {t.Fatal("peer B did not finish disposal while A was already disposing")}
 if instanceA.isDisposed() {t.Fatal("A was marked disposed while its resource cleanup remained pending")}
 if got:=terminateA.Load();got!=1 {t.Fatalf("A Class_Terminate calls after first disposal=%d, want 1",got)}
 if got:=terminateB.Load();got!=1 {t.Fatalf("B Class_Terminate calls during cycle unwind=%d, want 1",got)}
 if got:=state.closes.Load();got!=1 {t.Fatalf("failing resource Close attempts=%d, want 1",got)}

 if err:=ctx.ReleaseObject(valueA);err!=nil {t.Fatalf("retry A disposal: %v",err)}
 if !instanceA.isDisposed() {t.Fatal("A did not finish disposal after resource retry")}
 if !instanceB.isDisposed() {t.Fatal("B lost disposed state after A retry")}
 if got:=terminateA.Load();got!=1 {t.Fatalf("A Class_Terminate reran on retry: %d",got)}
 if got:=terminateB.Load();got!=1 {t.Fatalf("B Class_Terminate reran during A retry: %d",got)}
 if got:=state.closes.Load();got!=2 {t.Fatalf("resource Close attempts after retry=%d, want 2",got)}
 if err:=ctx.Close();err!=nil {t.Fatalf("close EvaluationContext: %v",err)}
}
