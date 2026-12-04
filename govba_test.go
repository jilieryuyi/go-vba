package govba

import "testing"

func TestPublicSessionRegistersAndInvokesClassObject(t *testing.T) {
	session:=NewSession()
	source:=`Private mValue As Long
Public Property Get Value() As Long
    Value = mValue
End Property
Public Property Let Value(newValue As Long)
    mValue = newValue
End Property
Public Function Add(amount As Long) As Long
    Add = mValue + amount
End Function`
	if err:=session.RegisterClassModule("Counter",source); err!=nil { t.Fatalf("register class: %v",err) }
	object,err:=session.NewObject("Counter")
	if err!=nil { t.Fatalf("create object: %v",err) }
	if object.VBATypeName()!="Counter" { t.Fatalf("type name = %q",object.VBATypeName()) }
	if err:=object.LetMember("Value",Long(40)); err!=nil { t.Fatalf("set Value: %v",err) }
	value,err:=object.ReadMember("Value")
	if err!=nil { t.Fatalf("read Value: %v",err) }
	if got,err:=value.Int64(); err!=nil || got!=40 { t.Fatalf("Value = %d, err = %v; want 40",got,err) }
	result,err:=object.InvokeMember("Add",[]Value{Long(2)})
	if err!=nil { t.Fatalf("invoke Add: %v",err) }
	if got,err:=result.Int64(); err!=nil || got!=42 { t.Fatalf("Add result = %d, err = %v; want 42",got,err) }
}

func TestPublicSessionReportsInvalidClassSource(t *testing.T) {
	session:=NewSession()
	if err:=session.RegisterClassModule("Broken","Public Sub Work(\nEnd Sub"); err==nil {
		t.Fatal("expected malformed class source to fail")
	}
}

func TestPublicAssignmentKindValidation(t *testing.T) {
	if _,err:=AssignmentKind(99).internal(); err==nil { t.Fatal("expected invalid assignment kind error") }
}
