package interpreter

import (
	"errors"
	"reflect"
	"strings"
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

type typedCleanupFailure struct {
	resource string
}

func (e *typedCleanupFailure) Error() string {
	return e.resource + " Release failed"
}

var (
	errCleanupFieldA = &typedCleanupFailure{resource: "field A"}
	errCleanupFieldB = errors.New("field B Release failed")
	errCleanupStaticA = errors.New("Static A Release failed")
	errCleanupStaticB = errors.New("Static B Release failed")
)

type multiCauseReleaseState struct {
	attempts map[string]int
	order []string
	causes map[string]error
	panicOnce map[string]bool
}

type multiCauseReleaseObject struct {
	state *multiCauseReleaseState
	name string
}

func (o *multiCauseReleaseObject) CloneAutomationObjectReference() (runtime.Object, error) {
	return &multiCauseReleaseObject{state: o.state, name: o.name}, nil
}

func (o *multiCauseReleaseObject) Close() error {
	o.state.attempts[o.name]++
	o.state.order = append(o.state.order, o.name)
	if o.state.panicOnce[o.name] {
		delete(o.state.panicOnce, o.name)
		panic(o.name + " Release panic")
	}
	if cause := o.state.causes[o.name]; cause != nil {
		delete(o.state.causes, o.name)
		return cause
	}
	return nil
}

// A constructor rollback can encounter several independent Host Release
// failures. Every environment must still be visited, and only failed cells
// must remain owned for the subsequent context teardown retry.
func TestFailedClassInitializeAggregatesMultipleOwnedReferenceCleanupFailures(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	state := &multiCauseReleaseState{
		attempts: make(map[string]int),
		causes: map[string]error{
			"fieldA": errCleanupFieldA,
			"fieldB": errCleanupFieldB,
			"staticA": errCleanupStaticA,
		},
		panicOnce: map[string]bool{"staticB": true},
	}
	sources := []struct {
		variable string
		name     string
	}{
		{variable: "sourceFieldA", name: "fieldA"},
		{variable: "sourceFieldB", name: "fieldB"},
		{variable: "sourceStaticA", name: "staticA"},
		{variable: "sourceStaticB", name: "staticB"},
	}
	for _, source := range sources {
		if err := ctx.DeclareVariable(source.variable, runtime.ObjectValue(&multiCauseReleaseObject{
			state: state,
			name: source.name,
		})); err != nil {
			t.Fatalf("declare %s: %v", source.variable, err)
		}
	}

	objectType := &ast.TypeReference{Name: "Object", IsObject: true}
	classModule := &ast.Module{
		Name: "MultipleConstructorCleanupFailures",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{
				{Name: "fieldA", Type: objectType},
				{Name: "fieldB", Type: objectType},
			}},
			&ast.ProcedureDeclaration{
				Access: ast.PublicAccess, Kind: ast.SubProcedure, Name: "KeepStaticA",
				Parameters: []*ast.Parameter{{Name: "item", Type: objectType, Passing: ast.ByVal}},
				Body: parseStatementsForContext("Static held As Object\nSet held = item"),
			},
			&ast.ProcedureDeclaration{
				Access: ast.PublicAccess, Kind: ast.SubProcedure, Name: "KeepStaticB",
				Parameters: []*ast.Parameter{{Name: "item", Type: objectType, Passing: ast.ByVal}},
				Body: parseStatementsForContext("Static held As Object\nSet held = item"),
			},
			&ast.ProcedureDeclaration{
				Kind: ast.SubProcedure, Name: "Class_Initialize",
				Body: parseStatementsForContext(
					"Set fieldA = sourceFieldA\n" +
						"Set fieldB = sourceFieldB\n" +
						"KeepStaticA sourceStaticA\n" +
						"KeepStaticB sourceStaticB\n" +
						"missingVariable = 1",
				),
			},
		},
	}
	if err := ctx.RegisterClassModule(classModule); err != nil {
		t.Fatalf("register class: %v", err)
	}

	_, constructionErr := ctx.Evaluate(parseExpressionForContext("New MultipleConstructorCleanupFailures"))
	if constructionErr == nil {
		t.Fatal("construction unexpectedly succeeded")
	}
	if !strings.Contains(constructionErr.Error(), "staticB Release panic") {
		t.Errorf("construction error = %v, want panic detail from Static B Release", constructionErr)
	}
	if !errors.Is(constructionErr, ErrClassInitializeFailed) {
		t.Fatalf("construction error = %v, want ErrClassInitializeFailed", constructionErr)
	}
	var typedCause *typedCleanupFailure
	if !errors.As(constructionErr, &typedCause) || typedCause == nil || typedCause.resource != "field A" {
		t.Errorf("errors.As(constructionErr) = %#v, want typed field A cleanup failure", typedCause)
	}
	for name, cause := range map[string]error{
		"fieldA": errCleanupFieldA,
		"fieldB": errCleanupFieldB,
		"staticA": errCleanupStaticA,
		} {
		if !errors.Is(constructionErr, cause) {
			t.Errorf("construction error = %v, want errors.Is for %s cause", constructionErr, name)
		}
	}
	if got, want := state.order, []string{"staticB", "staticA", "fieldB", "fieldA"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("rollback cleanup order = %v, want %v", got, want)
	}
	for _, source := range sources {
		if got := state.attempts[source.name]; got != 1 {
			t.Errorf("rollback attempts for %s = %d, want 1", source.name, got)
		}
	}
	if got := ctx.classInstanceCount(); got != 1 {
		t.Fatalf("registered instances after partial rollback = %d, want 1 retryable instance", got)
	}

	state.order = nil
	if err := ctx.Close(); err != nil {
		t.Fatalf("context Close should retry every failed cleanup obligation: %v", err)
	}
	if got := ctx.classInstanceCount(); got != 0 {
		t.Fatalf("registered instances after context retry = %d, want 0", got)
	}
	for _, source := range sources {
		if got := state.attempts[source.name]; got != 2 {
			t.Errorf("total attempts for %s = %d, want failed rollback plus one successful retry/caller release", source.name, got)
		}
	}
	if got, want := state.order, []string{"staticB", "staticA", "fieldB", "fieldA", "staticB", "staticA", "fieldB", "fieldA"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("cleanup order across retry and caller teardown = %v, want %v", got, want)
	}
}
