// Package govba exposes the public API for embedding GoVBA and adapting VBA
// class objects to external host applications.
package govba

import (
	"fmt"
	"math/big"
	"strings"
	"time"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/interpreter"
	"github.com/jilieryuyi/go-vba/internal/lexer"
	"github.com/jilieryuyi/go-vba/internal/parser"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
	"github.com/jilieryuyi/go-vba/internal/source"
)

// Value is an opaque VBA Variant. Its representation is private so public
// callers never need to import the interpreter's internal runtime package.
type Value struct{ inner runtime.Variant }
type ValueKind string

const (
	EmptyValueKind ValueKind = "Empty"
	NullValueKind ValueKind = "Null"
	NothingValueKind ValueKind = "Nothing"
	ErrorValueKind ValueKind = "Error"
	BooleanValueKind ValueKind = "Boolean"
	ByteValueKind ValueKind = "Byte"
	IntegerValueKind ValueKind = "Integer"
	LongValueKind ValueKind = "Long"
	LongLongValueKind ValueKind = "LongLong"
	LongPtrValueKind ValueKind = "LongPtr"
	SingleValueKind ValueKind = "Single"
	DoubleValueKind ValueKind = "Double"
	CurrencyValueKind ValueKind = "Currency"
	DecimalValueKind ValueKind = "Decimal"
	DateValueKind ValueKind = "Date"
	StringValueKind ValueKind = "String"
	ObjectValueKind ValueKind = "Object"
	ArrayValueKind ValueKind = "Array"
	UserDefinedValueKind ValueKind = "UserDefined"
	MissingValueKind ValueKind = "Missing"
)

func Empty() Value { return Value{inner: runtime.Empty()} }
func Null() Value { return Value{inner: runtime.Null()} }
func Nothing() Value { return Value{inner: runtime.Nothing()} }
func Missing() Value { return Value{inner: runtime.Missing()} }
func ErrorValue(code int32) Value { return Value{inner: runtime.ErrorValue(code)} }
func Boolean(v bool) Value { return Value{inner: runtime.Boolean(v)} }
func Byte(v byte) Value { return Value{inner: runtime.Byte(v)} }
func Integer(v int16) Value { return Value{inner: runtime.Integer(v)} }
func Long(v int32) Value { return Value{inner: runtime.Long(v)} }
func LongLong(v int64) Value { return Value{inner: runtime.LongLong(v)} }
func LongPtr(v int64) Value { return Value{inner: runtime.LongPtr(v)} }
func Single(v float32) Value { return Value{inner: runtime.Single(v)} }
func Double(v float64) Value { return Value{inner: runtime.Double(v)} }
func Currency(scaled int64) Value { return Value{inner: runtime.Currency(scaled)} }
func Decimal(value *big.Rat) (Value, error) {
	v, err := runtime.Decimal(value)
	return Value{inner: v}, err
}
func Date(value time.Time) Value { return Value{inner: runtime.Date(value)} }
func String(v string) Value { return Value{inner: runtime.String(v)} }
func Object(value HostObject) Value {
	if value == nil { return Nothing() }
	return Value{inner: runtime.ObjectValue(value)}
}
func Array(values []Value) Value { return Value{inner: runtime.Array(publicValues(values))} }
type ArrayBound struct { Lower, Upper int64 }
func ArrayWithBounds(bounds []ArrayBound, initial Value) (Value, error) {
	internalBounds:=make([]runtime.ArrayBound,len(bounds))
	for i,b:=range bounds { internalBounds[i]=runtime.ArrayBound{Lower:b.Lower,Upper:b.Upper} }
	v,err:=runtime.ArrayWithBounds(internalBounds,initial.inner)
	return Value{inner:v},err
}
func UserDefinedValue(typeName string, fields map[string]Value) Value {
	internalFields:=make(map[string]runtime.Variant,len(fields))
	for name,value:=range fields { internalFields[name]=value.inner }
	return Value{inner:runtime.UserDefinedValue(typeName,internalFields)}
}
func (v Value) Kind() ValueKind { return ValueKind(v.inner.Kind().String()) }
func (v Value) Bool() (bool,error) { return v.inner.Bool() }
func (v Value) Int64() (int64,error) { return v.inner.Int64() }
func (v Value) Float64() (float64,error) { return v.inner.Float64() }
func (v Value) Text() (string,error) { return v.inner.Text() }
func (v Value) Time() (time.Time,error) { return v.inner.Time() }
func (v Value) ArrayBounds() ([]ArrayBound,error) {
	bounds,err:=v.inner.ArrayBounds(); if err!=nil { return nil,err }
	out:=make([]ArrayBound,len(bounds))
	for i,b:=range bounds { out[i]=ArrayBound{Lower:b.Lower,Upper:b.Upper} }
	return out,nil
}
func (v Value) Element(index int) (Value,error) {
	item,err:=v.inner.Element(index); return Value{inner:item},err
}
func (v *Value) SetElement(index int,value Value) error { return v.inner.SetElement(index,value.inner) }
func (v Value) ArrayAt(indices []int64) (Value,error) {
	item,err:=v.inner.ArrayAt(indices); return Value{inner:item},err
}
func (v *Value) SetArrayAt(indices []int64,value Value) error { return v.inner.SetArrayAt(indices,value.inner) }
func (v Value) Fields() (map[string]Value,error) {
	fields,err:=v.inner.Fields(); if err!=nil { return nil,err }
	out:=make(map[string]Value,len(fields))
	for name,value:=range fields { out[name]=Value{inner:value} }
	return out,nil
}

// AssignmentKind distinguishes VBA value assignment from object assignment.
type AssignmentKind uint8
const (
	LetAssignment AssignmentKind = iota + 1
	SetAssignment
)
func (k AssignmentKind) internal() (ast.AssignmentKind,error) {
	switch k {
	case LetAssignment: return ast.LetAssignment,nil
	case SetAssignment: return ast.SetAssignment,nil
	default: return 0,fmt.Errorf("govba: invalid assignment kind %d",k)
	}
}

// CallArgument is one positional or named host argument. Empty Name denotes
// positional binding; named parameters are matched case-insensitively.
type CallArgument struct { Name string; Value Value }

// HostObject is the public invocation contract for VBA class instances and
// typed Implements views.
type HostObject interface {
	VBATypeName() string
	ImplementsVBAType(name string) bool
	ReadMember(name string) (Value,error)
	LetMember(name string,value Value) error
	SetMember(name string,value Value) error
	LetMemberWithArguments(name string,indices []Value,value Value) error
	SetMemberWithArguments(name string,indices []Value,value Value) error
	InvokeMember(name string,arguments []Value) (Value,error)
	InvokeMemberWithNamedArguments(name string,arguments []CallArgument) (Value,[]CallArgument,error)
	AssignPropertyWithNamedArguments(name string,arguments []CallArgument,kind AssignmentKind) ([]CallArgument,error)
	DefaultMemberName() (string,error)
	InvokeDefaultMemberWithNamedArguments(arguments []CallArgument) (Value,[]CallArgument,error)
	AssignDefaultPropertyWithNamedArguments(arguments []CallArgument,kind AssignmentKind) ([]CallArgument,error)
}

type hostObject struct { inner interpreter.HostObject }
func (o *hostObject) VBATypeName() string { return o.inner.VBATypeName() }
func (o *hostObject) ImplementsVBAType(name string) bool { return o.inner.ImplementsVBAType(name) }
func (o *hostObject) ReadMember(name string) (Value,error) {
	v,err:=o.inner.ReadMember(name); return Value{inner:v},err
}
func (o *hostObject) LetMember(name string,value Value) error { return o.inner.LetMember(name,value.inner) }
func (o *hostObject) SetMember(name string,value Value) error { return o.inner.SetMember(name,value.inner) }
func publicValues(values []Value) []runtime.Variant {
	out:=make([]runtime.Variant,len(values)); for i:=range values { out[i]=values[i].inner }; return out
}
func (o *hostObject) LetMemberWithArguments(name string,indices []Value,value Value) error {
	return o.inner.LetMemberWithArguments(name,publicValues(indices),value.inner)
}
func (o *hostObject) SetMemberWithArguments(name string,indices []Value,value Value) error {
	return o.inner.SetMemberWithArguments(name,publicValues(indices),value.inner)
}
func (o *hostObject) InvokeMember(name string,arguments []Value) (Value,error) {
	v,err:=o.inner.InvokeMember(name,publicValues(arguments)); return Value{inner:v},err
}
func internalArguments(arguments []CallArgument) []interpreter.HostCallArgument {
	out:=make([]interpreter.HostCallArgument,len(arguments))
	for i,a:=range arguments { out[i]=interpreter.HostCallArgument{Name:a.Name,Value:a.Value.inner} }
	return out
}
func publicArguments(arguments []interpreter.HostCallArgument) []CallArgument {
	out:=make([]CallArgument,len(arguments))
	for i,a:=range arguments { out[i]=CallArgument{Name:a.Name,Value:Value{inner:a.Value}} }
	return out
}
func (o *hostObject) InvokeMemberWithNamedArguments(name string,arguments []CallArgument) (Value,[]CallArgument,error) {
	v,updated,err:=o.inner.InvokeMemberWithNamedArguments(name,internalArguments(arguments))
	return Value{inner:v},publicArguments(updated),err
}
func (o *hostObject) AssignPropertyWithNamedArguments(name string,arguments []CallArgument,kind AssignmentKind) ([]CallArgument,error) {
	k,err:=kind.internal(); if err!=nil { return nil,err }
	updated,err:=o.inner.AssignPropertyWithNamedArguments(name,internalArguments(arguments),k)
	return publicArguments(updated),err
}
func (o *hostObject) DefaultMemberName() (string,error) { return o.inner.DefaultMemberName() }
func (o *hostObject) InvokeDefaultMemberWithNamedArguments(arguments []CallArgument) (Value,[]CallArgument,error) {
	v,updated,err:=o.inner.InvokeDefaultMemberWithNamedArguments(internalArguments(arguments))
	return Value{inner:v},publicArguments(updated),err
}
func (o *hostObject) AssignDefaultPropertyWithNamedArguments(arguments []CallArgument,kind AssignmentKind) ([]CallArgument,error) {
	k,err:=kind.internal(); if err!=nil { return nil,err }
	updated,err:=o.inner.AssignDefaultPropertyWithNamedArguments(internalArguments(arguments),k)
	return publicArguments(updated),err
}

// Session owns an isolated VBA evaluation context. Calls must be serialized by
// the embedding application; a Session is not safe for concurrent use.
type Session struct { context *interpreter.EvaluationContext }
func NewSession() *Session {
	return &Session{context:interpreter.NewEvaluationContext(semantic.ModuleOptions{})}
}

// RegisterClassModule parses and registers a VBA Class Module source.
func (s *Session) RegisterClassModule(name,sourceText string) error {
	if s==nil || s.context==nil { return fmt.Errorf("govba: nil session") }
	tokens,diagnostics:=lexer.New(sourceText).Scan()
	if err:=frontEndError("lex",diagnostics); err!=nil { return err }
	module,diagnostics:=parser.New(tokens).ParseModule(name,ast.ClassModule)
	if err:=frontEndError("parse",diagnostics); err!=nil { return err }
	return s.context.RegisterClassModule(module)
}

// RegisterObjectFactory makes a host-provided object available to VBA through
// CreateObject-style factory lookup. The returned object must implement the
// public HostObject contract and should be safe for the Session's serialized use.
func (s *Session) RegisterObjectFactory(name string, factory func() (HostObject, error)) error {
	if s == nil || s.context == nil { return fmt.Errorf("govba: nil session") }
	if strings.TrimSpace(name) == "" || factory == nil { return fmt.Errorf("govba: object factory requires a name and function") }
	return s.context.RegisterObjectFactory(name, func() (runtime.Object, error) {
		object, err := factory()
		if err != nil { return nil, err }
		if object == nil { return nil, fmt.Errorf("govba: object factory %q returned nil", name) }
		return object, nil
	})
}

// NewObject creates an instance of a previously registered VBA class module.
func (s *Session) NewObject(className string) (HostObject,error) {
	if s==nil || s.context==nil { return nil,fmt.Errorf("govba: nil session") }
	tokens,diagnostics:=lexer.New("New "+strings.TrimSpace(className)).Scan()
	if err:=frontEndError("lex",diagnostics); err!=nil { return nil,err }
	expression,diagnostics:=parser.New(tokens).ParseExpression()
	if err:=frontEndError("parse",diagnostics); err!=nil { return nil,err }
	value,err:=s.context.Evaluate(expression); if err!=nil { return nil,err }
	object,err:=interpreter.HostObjectFromVariant(value); if err!=nil { return nil,err }
	return &hostObject{inner:object},nil
}

func frontEndError(stage string,diagnostics []source.Diagnostic) error {
	var messages []string
	for _,d:=range diagnostics {
		if d.Severity==source.SeverityError { messages=append(messages,fmt.Sprintf("%s: %s",d.Code,d.Message)) }
	}
	if len(messages)==0 { return nil }
	return fmt.Errorf("govba: %s failed: %s",stage,strings.Join(messages,"; "))
}

var _ HostObject = (*hostObject)(nil)
