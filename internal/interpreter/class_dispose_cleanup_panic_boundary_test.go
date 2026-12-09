package interpreter

import (
	"errors"
	"strings"
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

type directDisposePanicState struct {
	attempts int
}

type directDisposePanicObject struct {
	state  *directDisposePanicState
	closed bool
}

func (o *directDisposePanicObject) CloneAutomationObjectReference() (runtime.Object, error) {
	return &directDisposePanicObject{state: o.state}, nil
}

func (o *directDisposePanicObject) Close() error {
	if o == nil || o.closed {
		return nil
	}
	o.state.attempts++
	if o.state.attempts == 1 {
		panic(nil)
	}
	o.closed = true
	return nil
}

func TestReleaseObjectContainsCleanupPanicAndAllowsRetry(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	state := &directDisposePanicState{}
	fields := NewChildEnvironment(ctx.projectEnvironment())
	if err := fields.Declare("resource", runtime.ObjectValue(&directDisposePanicObject{state: state}), false); err != nil {
		t.Fatalf("declare resource: %v", err)
	}
	instance := &classInstance{
		context: ctx,
		class: &classDefinition{module: &ast.Module{Name: "DirectDisposePanicProbe"}},
		fields: fields,
		initialized: true,
		staticLocals: make(map[string]*Environment),
		listeners: make(map[string]map[uint64]EventHandler),
		withEventsUnsubs: make(map[string][]func()),
		withEventsGeneration: make(map[string]uint64),
	}
	ctx.registerClassInstance(instance)
	value := runtime.ObjectValue(instance)

	firstErr := ctx.ReleaseObject(value)
	if firstErr == nil {
		t.Fatal("first ReleaseObject succeeded despite cleanup panic")
	}
	var panicErr *InterpreterCallbackPanicError
	if !errors.As(firstErr, &panicErr) {
		t.Fatalf("first ReleaseObject error = %T (%v), want InterpreterCallbackPanicError", firstErr, firstErr)
	}
	if state.attempts != 1 {
		t.Fatalf("cleanup attempts after panic = %d, want 1", state.attempts)
	}
	if instance.isDisposed() {
		t.Fatal("instance marked disposed after cleanup panic")
	}
	if got := ctx.classInstanceCount(); got != 1 {
		t.Fatalf("registered instances after cleanup panic = %d, want 1", got)
	}

	if err := ctx.ReleaseObject(value); err != nil {
		t.Fatalf("ReleaseObject retry: %v", err)
	}
	if state.attempts != 2 {
		t.Fatalf("cleanup attempts after retry = %d, want 2", state.attempts)
	}
	if !instance.isDisposed() {
		t.Fatal("instance not disposed after successful cleanup retry")
	}
	if got := ctx.classInstanceCount(); got != 0 {
		t.Fatalf("registered instances after retry = %d, want 0", got)
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("close context: %v", err)
	}
}

type directDisposeErrorPanicState struct {
	cause    error
	attempts int
}

type directDisposeErrorPanicObject struct {
	state *directDisposeErrorPanicState
}

func (o *directDisposeErrorPanicObject) CloneAutomationObjectReference() (runtime.Object, error) {
	return &directDisposeErrorPanicObject{state: o.state}, nil
}

func (o *directDisposeErrorPanicObject) Close() error {
	o.state.attempts++
	if o.state.attempts == 1 {
		panic(o.state.cause)
	}
	return nil
}

func TestReleaseObjectCleanupPanicPreservesErrorCauseAndRetry(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	cause := errors.New("underlying object cleanup panic")
	state := &directDisposeErrorPanicState{cause: cause}
	object := &directDisposeErrorPanicObject{state: state}
	fields := NewChildEnvironment(ctx.projectEnvironment())
	if err := fields.Declare("resource", runtime.ObjectValue(object), false); err != nil {
		t.Fatalf("declare resource: %v", err)
	}
	instance := &classInstance{
		context: ctx,
		class: &classDefinition{module: &ast.Module{Name: "DisposePanicCauseProbe"}},
		fields: fields,
		initialized: true,
		staticLocals: make(map[string]*Environment),
		listeners: make(map[string]map[uint64]EventHandler),
		withEventsUnsubs: make(map[string][]func()),
		withEventsGeneration: make(map[string]uint64),
	}
	ctx.registerClassInstance(instance)

	firstErr := ctx.ReleaseObject(runtime.ObjectValue(instance))
	if firstErr == nil {
		t.Fatal("first ReleaseObject succeeded despite cleanup panic")
	}
	if !errors.Is(firstErr, cause) {
		t.Fatalf("first ReleaseObject error = %v, want original panic cause", firstErr)
	}
	var panicErr *InterpreterCallbackPanicError
	if !errors.As(firstErr, &panicErr) {
		t.Fatalf("first ReleaseObject error = %T, want InterpreterCallbackPanicError", firstErr)
	}
	if state.attempts != 1 {
		t.Fatalf("cleanup attempts after panic = %d, want 1", state.attempts)
	}
	if instance.isDisposed() {
		t.Fatal("instance marked disposed after cleanup panic")
	}

	if err := ctx.ReleaseObject(runtime.ObjectValue(instance)); err != nil {
		t.Fatalf("ReleaseObject retry: %v", err)
	}
	if state.attempts != 2 {
		t.Fatalf("cleanup attempts after retry = %d, want 2", state.attempts)
	}
	if !instance.isDisposed() {
		t.Fatal("instance not disposed after successful cleanup retry")
	}
	if got := ctx.classInstanceCount(); got != 0 {
		t.Fatalf("registered instances after retry = %d, want 0", got)
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("close context: %v", err)
	}
}


type directDisposePanickingErrorPayload struct{}

func (directDisposePanickingErrorPayload) Error() string {
	panic("panic payload Error method panicked")
}

type directDisposeFormatterPanicState struct {
	attempts int
}

type directDisposeFormatterPanicObject struct {
	state *directDisposeFormatterPanicState
}

func (o *directDisposeFormatterPanicObject) CloneAutomationObjectReference() (runtime.Object, error) {
	return &directDisposeFormatterPanicObject{state: o.state}, nil
}

func (o *directDisposeFormatterPanicObject) Close() error {
	o.state.attempts++
	if o.state.attempts == 1 {
		panic(directDisposePanickingErrorPayload{})
	}
	return nil
}

func TestReleaseObjectCleanupPanicWithHostileFormatterRemainsRetryable(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	object := &directDisposeFormatterPanicObject{state: &directDisposeFormatterPanicState{}}
	fields := NewChildEnvironment(ctx.projectEnvironment())
	if err := fields.Declare("resource", runtime.ObjectValue(object), false); err != nil {
		t.Fatalf("declare resource: %v", err)
	}
	instance := &classInstance{
		context: ctx,
		class: &classDefinition{module: &ast.Module{Name: "DisposeFormatterPanicProbe"}},
		fields: fields,
		initialized: true,
		staticLocals: make(map[string]*Environment),
		listeners: make(map[string]map[uint64]EventHandler),
		withEventsUnsubs: make(map[string][]func()),
		withEventsGeneration: make(map[string]uint64),
	}
	ctx.registerClassInstance(instance)

	firstErr := ctx.ReleaseObject(runtime.ObjectValue(instance))
	if firstErr == nil {
		t.Fatal("first ReleaseObject succeeded despite cleanup panic")
	}
	var panicErr *InterpreterCallbackPanicError
	if !errors.As(firstErr, &panicErr) {
		t.Fatalf("first ReleaseObject error = %T, want InterpreterCallbackPanicError", firstErr)
	}
	// Formatting the returned error must not invoke the hostile payload
	// formatter without a recovery boundary.
	message := firstErr.Error()
	if !strings.Contains(message, "formatting panicked") {
		t.Fatalf("panic diagnostic = %q, want safe formatter fallback", message)
	}
	if instance.isDisposed() {
		t.Fatal("instance marked disposed after cleanup panic")
	}
	if err := ctx.ReleaseObject(runtime.ObjectValue(instance)); err != nil {
		t.Fatalf("ReleaseObject retry: %v", err)
	}
	if !instance.isDisposed() {
		t.Fatal("instance not disposed after successful cleanup retry")
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("close context: %v", err)
	}
}

type classDisposalMixedFailureState struct {
	attempts  map[string]int
	errorOnce map[string]error
	panicOnce map[string]bool
}

type classDisposalMixedFailureObject struct {
	state *classDisposalMixedFailureState
	name  string
}

func (o *classDisposalMixedFailureObject) CloneAutomationObjectReference() (runtime.Object, error) {
	return &classDisposalMixedFailureObject{state: o.state, name: o.name}, nil
}

func (o *classDisposalMixedFailureObject) Close() error {
	o.state.attempts[o.name]++
	if o.state.panicOnce[o.name] {
		delete(o.state.panicOnce, o.name)
		panic("injected environment release panic: " + o.name)
	}
	if err := o.state.errorOnce[o.name]; err != nil {
		delete(o.state.errorOnce, o.name)
		return err
	}
	return nil
}

// A panic while closing one owned Environment must not strand sibling
// environments or erase an earlier ordinary cleanup error. Only failed
// environments remain attached for the next disposal attempt.
func TestClassDisposalContinuesAcrossEnvironmentErrorAndPanic(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	staticCause := errors.New("Static environment release failed")
	state := &classDisposalMixedFailureState{
		attempts:  make(map[string]int),
		errorOnce: map[string]error{"zStatic": staticCause},
		panicOnce: map[string]bool{"field": true},
	}
	newEnvironment := func(name string) *Environment {
		t.Helper()
		environment := NewEnvironment()
		if err := environment.Declare("resource", runtime.ObjectValue(&classDisposalMixedFailureObject{
			state: state,
			name:  name,
		}), false); err != nil {
			t.Fatalf("declare %s resource: %v", name, err)
		}
		return environment
	}
	fields := newEnvironment("field")
	successfulStatic := newEnvironment("aStatic")
	failedStatic := newEnvironment("zStatic")
	instance := &classInstance{
		context: ctx,
		class: &classDefinition{module: &ast.Module{Name: "MixedEnvironmentDisposalProbe"}},
		fields: fields,
		staticLocals: map[string]*Environment{
			"aStatic": successfulStatic,
			"zStatic": failedStatic,
		},
		withEventsGeneration: make(map[string]uint64),
		withEventsUnsubs: make(map[string][]func()),
		listeners: make(map[string]map[uint64]EventHandler),
	}
	ctx.registerClassInstance(instance)

	firstErr := ctx.ReleaseObject(runtime.ObjectValue(instance))
	if firstErr == nil {
		t.Fatal("first disposal succeeded despite injected cleanup failures")
	}
	if !errors.Is(firstErr, staticCause) {
		t.Fatalf("first disposal error = %v, want earlier Static cleanup cause", firstErr)
	}
	if !strings.Contains(firstErr.Error(), "release Static locals of MixedEnvironmentDisposalProbe") {
		t.Fatalf("first disposal error lost Static environment context: %v", firstErr)
	}
	if !strings.Contains(firstErr.Error(), "release fields of MixedEnvironmentDisposalProbe") {
		t.Fatalf("first disposal error lost field environment context: %v", firstErr)
	}
	var panicErr *InterpreterCallbackPanicError
	if !errors.As(firstErr, &panicErr) {
		t.Fatalf("first disposal error = %T, want contained environment cleanup panic", firstErr)
	}
	if state.attempts["zStatic"] != 1 || state.attempts["aStatic"] != 1 || state.attempts["field"] != 1 {
		t.Fatalf("first-pass release attempts = %#v, want one attempt per environment", state.attempts)
	}
	if instance.disposed {
		t.Fatal("instance marked disposed while failed environments remain")
	}
	if instance.staticLocals["zStatic"] != failedStatic {
		t.Fatal("failed Static environment was not retained for retry")
	}
	if _, exists := instance.staticLocals["aStatic"]; exists {
		t.Fatal("successfully closed Static environment was retained")
	}
	if instance.fields != fields {
		t.Fatal("field environment that panicked during release was discarded")
	}

	if err := ctx.ReleaseObject(runtime.ObjectValue(instance)); err != nil {
		t.Fatalf("retry disposal: %v", err)
	}
	if !instance.disposed || instance.fields != nil || instance.staticLocals != nil {
		t.Fatal("retry did not complete disposal of all owned environments")
	}
	if state.attempts["zStatic"] != 2 || state.attempts["field"] != 2 {
		t.Fatalf("failed environments were not retried exactly once: %#v", state.attempts)
	}
	if state.attempts["aStatic"] != 1 {
		t.Fatalf("successfully closed Static environment was released again: %#v", state.attempts)
	}
	if got := ctx.classInstanceCount(); got != 0 {
		t.Fatalf("registered instances after retry = %d, want 0", got)
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("close evaluation context: %v", err)
	}
}


type lifecycleStringPanicNilPayload struct{}

func (lifecycleStringPanicNilPayload) String() string {
	panic(nil)
}

func TestSafeLifecyclePanicMessageContainsStringPanicNil(t *testing.T) {
	message := safeLifecyclePanicMessage(lifecycleStringPanicNilPayload{})
	if message != "panic value formatting panicked" {
		t.Fatalf("safeLifecyclePanicMessage = %q, want fallback diagnostic", message)
	}
}
