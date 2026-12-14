package interpreter

import (
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

func TestClassAsNewFieldIsOwnedByParentEnvironment(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	childModule := &ast.Module{
		Name: "AsNewChild",
		Kind: ast.ClassModule,
	}
	if err := ctx.RegisterClassModule(childModule); err != nil {
		t.Fatalf("register child class: %v", err)
	}

	parentModule := &ast.Module{
		Name: "AsNewParent",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Access: ast.PublicAccess, Variables: []*ast.VariableDeclarator{
				{
					Name:    "Child",
					Type:    &ast.TypeReference{Name: "AsNewChild"},
					IsAsNew: true,
				},
			}},
		},
	}
	if err := ctx.RegisterClassModule(parentModule); err != nil {
		t.Fatalf("register parent class: %v", err)
	}

	parentValue, err := ctx.Evaluate(parseExpressionForContext("New AsNewParent"))
	if err != nil {
		t.Fatalf("construct parent: %v", err)
	}
	if err := ctx.DeclareVariable("parent", parentValue); err != nil {
		t.Fatalf("declare parent variable: %v", err)
	}
	childValue, err := ctx.Evaluate(parseExpressionForContext("parent.Child"))
	if err != nil {
		t.Fatalf("read lazy As New child: %v", err)
	}
	childObject, err := childValue.Object()
	if err != nil {
		t.Fatalf("read child object: %v", err)
	}
	childInstance, ok := childObject.(*classInstance)
	if !ok {
		t.Fatalf("As New child type = %T, want *classInstance", childObject)
	}
	if childInstance.isDisposed() {
		t.Fatal("As New child was disposed before parent teardown")
	}
	parentObject, err := parentValue.Object()
	if err != nil {
		t.Fatalf("read parent object: %v", err)
	}
	parentInstance := parentObject.(*classInstance)
	if err := parentInstance.fields.Assign("Child", runtime.Nothing(), ast.SetAssignment); err != nil {
		t.Fatalf("assign Nothing to As New field: %v", err)
	}
	if !childInstance.isDisposed() {
		t.Fatal("assigning Nothing did not release the previous As New child")
	}
	recreatedValue, err := parentInstance.fields.Get("Child")
	if err != nil {
		t.Fatalf("recreate As New child after Nothing: %v", err)
	}
	recreatedObject, err := recreatedValue.Object()
	if err != nil {
		t.Fatalf("read recreated child object: %v", err)
	}
	recreatedInstance := recreatedObject.(*classInstance)
	if recreatedInstance == childInstance || recreatedInstance.isDisposed() {
		t.Fatal("As New field did not create a fresh live child after Nothing")
	}

	if err := ctx.ReleaseObject(parentValue); err != nil {
		t.Fatalf("release parent: %v", err)
	}
	if !recreatedInstance.isDisposed() {
		t.Fatal("parent teardown did not release its lazily-created As New child")
	}
	if len(ctx.classInstances) != 0 {
		t.Fatalf("registered class instances after parent teardown = %d, want 0", len(ctx.classInstances))
	}

	if err := ctx.Close(); err != nil {
		t.Fatalf("close context: %v", err)
	}

}

func TestClassAsNewFieldRepeatedReadsReuseSingleOwnedInstance(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	var childTerminateCalls int
	if err := ctx.RegisterBuiltinFunction("MarkRepeatedAsNewChildTermination", func([]runtime.Variant) (runtime.Variant, error) {
		childTerminateCalls++
		return runtime.Empty(), nil
	}); err != nil {
		t.Fatalf("register child termination marker: %v", err)
	}
	childModule := &ast.Module{
		Name: "RepeatedAsNewChild",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Kind: ast.SubProcedure,
				Name: "Class_Terminate",
				Body: parseStatementsForContext("MarkRepeatedAsNewChildTermination()"),
			},
		},
	}
	if err := ctx.RegisterClassModule(childModule); err != nil {
		t.Fatalf("register child class: %v", err)
	}
	parentModule := &ast.Module{
		Name: "RepeatedAsNewParent",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Access: ast.PublicAccess, Variables: []*ast.VariableDeclarator{{
				Name:    "Child",
				Type:    &ast.TypeReference{Name: "RepeatedAsNewChild"},
				IsAsNew: true,
			}}},
		},
	}
	if err := ctx.RegisterClassModule(parentModule); err != nil {
		t.Fatalf("register parent class: %v", err)
	}

	parentValue, err := ctx.Evaluate(parseExpressionForContext("New RepeatedAsNewParent"))
	if err != nil {
		t.Fatalf("construct parent: %v", err)
	}
	if err := ctx.DeclareVariable("repeatedParent", parentValue); err != nil {
		t.Fatalf("declare parent variable: %v", err)
	}

	firstValue, err := ctx.Evaluate(parseExpressionForContext("repeatedParent.Child"))
	if err != nil {
		t.Fatalf("first lazy field read: %v", err)
	}
	firstObject, err := firstValue.Object()
	if err != nil {
		t.Fatalf("read first child object: %v", err)
	}
	firstInstance, ok := firstObject.(*classInstance)
	if !ok {
		t.Fatalf("first child object type = %T, want *classInstance", firstObject)
	}

	secondValue, err := ctx.Evaluate(parseExpressionForContext("repeatedParent.Child"))
	if err != nil {
		t.Fatalf("second lazy field read: %v", err)
	}
	secondObject, err := secondValue.Object()
	if err != nil {
		t.Fatalf("read second child object: %v", err)
	}
	secondInstance, ok := secondObject.(*classInstance)
	if !ok {
		t.Fatalf("second child object type = %T, want *classInstance", secondObject)
	}
	if firstInstance != secondInstance {
		t.Fatal("repeated As New field reads constructed different instances")
	}
	if firstInstance.isDisposed() {
		t.Fatal("repeated As New field read returned a disposed instance")
	}
	if got := len(ctx.snapshotClassInstances()); got != 2 {
		t.Fatalf("registered instances after repeated reads = %d, want parent and one child", got)
	}
	if childTerminateCalls != 0 {
		t.Fatalf("child Class_Terminate calls before parent release = %d, want 0", childTerminateCalls)
	}

	if err := ctx.ReleaseObject(parentValue); err != nil {
		t.Fatalf("release parent: %v", err)
	}
	if !firstInstance.isDisposed() {
		t.Fatal("parent release did not dispose its cached As New child")
	}
	if childTerminateCalls != 1 {
		t.Fatalf("child Class_Terminate calls after parent release = %d, want exactly 1", childTerminateCalls)
	}
	if got := len(ctx.snapshotClassInstances()); got != 0 {
		t.Fatalf("registered instances after parent release = %d, want 0", got)
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("close context: %v", err)
	}
}

func TestClassAsNewFieldReplacementReleasesOnlyItsOwnedReference(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	var terminateCalls int
	if err := ctx.RegisterBuiltinFunction("MarkReplacementAsNewTermination", func([]runtime.Variant) (runtime.Variant, error) {
		terminateCalls++
		return runtime.Empty(), nil
	}); err != nil {
		t.Fatalf("register termination marker: %v", err)
	}
	child := &ast.Module{
		Name: "ReplacementAsNewChild",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Kind: ast.SubProcedure,
				Name: "Class_Terminate",
				Body: parseStatementsForContext("MarkReplacementAsNewTermination()"),
			},
		},
	}
	parent := &ast.Module{
		Name: "ReplacementAsNewParent",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Access: ast.PublicAccess, Variables: []*ast.VariableDeclarator{{
				Name:    "Child",
				Type:    &ast.TypeReference{Name: "ReplacementAsNewChild"},
				IsAsNew: true,
			}}},
		},
	}
	if err := ctx.RegisterClassModule(child); err != nil {
		t.Fatalf("register child class: %v", err)
	}
	if err := ctx.RegisterClassModule(parent); err != nil {
		t.Fatalf("register parent class: %v", err)
	}

	parentValue, err := ctx.Evaluate(parseExpressionForContext("New ReplacementAsNewParent"))
	if err != nil {
		t.Fatalf("construct parent: %v", err)
	}
	if err := ctx.DeclareVariable("replacementParent", parentValue); err != nil {
		t.Fatalf("declare parent: %v", err)
	}
	firstValue, err := ctx.Evaluate(parseExpressionForContext("replacementParent.Child"))
	if err != nil {
		t.Fatalf("read initial As New child: %v", err)
	}
	firstObject, err := firstValue.Object()
	if err != nil {
		t.Fatalf("read initial child object: %v", err)
	}
	firstInstance := firstObject.(*classInstance)
	if err := ctx.DeclareVariable("oldChildAlias", firstValue); err != nil {
		t.Fatalf("retain old child alias: %v", err)
	}

	// Assigning the field's current object back to itself must be a no-op
	// with respect to identity and lifetime, even though the assignment path
	// temporarily acquires another owned reference.
	if err := ctx.Execute(parseStatementsForContext("Set replacementParent.Child = replacementParent.Child")); err != nil {
		t.Fatalf("self-assign As New child field: %v", err)
	}
	selfAssignedValue, err := ctx.Evaluate(parseExpressionForContext("replacementParent.Child"))
	if err != nil {
		t.Fatalf("read self-assigned child: %v", err)
	}
	selfAssignedObject, err := selfAssignedValue.Object()
	if err != nil {
		t.Fatalf("read self-assigned child object: %v", err)
	}
	if selfAssignedObject != firstInstance {
		t.Fatal("self-assignment changed As New field object identity")
	}
	if firstInstance.isDisposed() || terminateCalls != 0 {
		t.Fatalf("self-assignment changed child lifetime: disposed=%v Class_Terminate calls=%d", firstInstance.isDisposed(), terminateCalls)
	}

	if err := ctx.Execute(parseStatementsForContext("Set replacementParent.Child = New ReplacementAsNewChild")); err != nil {
		t.Fatalf("replace As New child: %v", err)
	}
	if firstInstance.isDisposed() {
		t.Fatal("replacing the field disposed an old child still retained by an independent alias")
	}
	if terminateCalls != 0 {
		t.Fatalf("Class_Terminate calls immediately after replacement = %d, want 0", terminateCalls)
	}
	secondValue, err := ctx.Evaluate(parseExpressionForContext("replacementParent.Child"))
	if err != nil {
		t.Fatalf("read replacement child: %v", err)
	}
	secondObject, err := secondValue.Object()
	if err != nil {
		t.Fatalf("read replacement child object: %v", err)
	}
	secondInstance := secondObject.(*classInstance)
	if firstInstance == secondInstance {
		t.Fatal("field replacement retained the original child instance")
	}
	if secondInstance.isDisposed() {
		t.Fatal("replacement child is already disposed")
	}

	if err := ctx.Execute(parseStatementsForContext("Set oldChildAlias = Nothing")); err != nil {
		t.Fatalf("release old child alias: %v", err)
	}
	if !firstInstance.isDisposed() {
		t.Fatal("releasing the final old-child alias did not dispose the replaced child")
	}
	if terminateCalls != 1 {
		t.Fatalf("Class_Terminate calls after old alias release = %d, want 1", terminateCalls)
	}

	if err := ctx.ReleaseObject(parentValue); err != nil {
		t.Fatalf("release parent: %v", err)
	}
	if !secondInstance.isDisposed() {
		t.Fatal("parent release did not dispose the replacement child")
	}
	if terminateCalls != 2 {
		t.Fatalf("total Class_Terminate calls = %d, want 2", terminateCalls)
	}
	if got := len(ctx.snapshotClassInstances()); got != 0 {
		t.Fatalf("registered instances after release = %d, want 0", got)
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("close context: %v", err)
	}
}

func TestClassAsNewFieldClearedThroughVBARecreatesOnNextRead(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	var terminateCalls int
	if err := ctx.RegisterBuiltinFunction("MarkClearRecreateAsNewTermination", func([]runtime.Variant) (runtime.Variant, error) {
		terminateCalls++
		return runtime.Empty(), nil
	}); err != nil {
		t.Fatalf("register termination marker: %v", err)
	}
	child := &ast.Module{
		Name: "ClearRecreateAsNewChild",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Kind: ast.SubProcedure,
				Name: "Class_Terminate",
				Body: parseStatementsForContext("MarkClearRecreateAsNewTermination()"),
			},
		},
	}
	parent := &ast.Module{
		Name: "ClearRecreateAsNewParent",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Access: ast.PublicAccess, Variables: []*ast.VariableDeclarator{{
				Name:    "Child",
				Type:    &ast.TypeReference{Name: "ClearRecreateAsNewChild"},
				IsAsNew: true,
			}}},
		},
	}
	if err := ctx.RegisterClassModule(child); err != nil {
		t.Fatalf("register child class: %v", err)
	}
	if err := ctx.RegisterClassModule(parent); err != nil {
		t.Fatalf("register parent class: %v", err)
	}

	parentValue, err := ctx.Evaluate(parseExpressionForContext("New ClearRecreateAsNewParent"))
	if err != nil {
		t.Fatalf("construct parent: %v", err)
	}
	if err := ctx.DeclareVariable("clearRecreateParent", parentValue); err != nil {
		t.Fatalf("declare parent: %v", err)
	}

	firstValue, err := ctx.Evaluate(parseExpressionForContext("clearRecreateParent.Child"))
	if err != nil {
		t.Fatalf("materialize initial As New field: %v", err)
	}
	firstObject, err := firstValue.Object()
	if err != nil {
		t.Fatalf("read initial child object: %v", err)
	}
	first := firstObject.(*classInstance)
	if err := runtime.CloseOwnedObjectReferences(firstValue); err != nil {
		t.Fatalf("release initial child expression result: %v", err)
	}

	if err := ctx.Execute(parseStatementsForContext("Set clearRecreateParent.Child = Nothing")); err != nil {
		t.Fatalf("clear As New field through VBA: %v", err)
	}
	if !first.isDisposed() {
		t.Fatal("clearing As New field did not dispose its only-owned child")
	}
	if terminateCalls != 1 {
		t.Fatalf("Class_Terminate after clearing field = %d, want 1", terminateCalls)
	}

	recreatedValue, err := ctx.Evaluate(parseExpressionForContext("clearRecreateParent.Child"))
	if err != nil {
		t.Fatalf("read cleared As New field: %v", err)
	}
	recreatedObject, err := recreatedValue.Object()
	if err != nil {
		t.Fatalf("read recreated child object: %v", err)
	}
	recreated := recreatedObject.(*classInstance)
	if recreated == first {
		t.Fatal("reading a cleared As New field returned the disposed prior instance")
	}
	if recreated.isDisposed() {
		t.Fatal("reading a cleared As New field returned a disposed instance")
	}
	if terminateCalls != 1 {
		t.Fatalf("Class_Terminate during lazy recreation = %d, want still 1", terminateCalls)
	}
	if got := ctx.classInstanceCount(); got != 2 {
		t.Fatalf("registered instances after lazy recreation = %d, want parent and new child", got)
	}
	if err := runtime.CloseOwnedObjectReferences(recreatedValue); err != nil {
		t.Fatalf("release recreated child expression result: %v", err)
	}

	if err := ctx.ReleaseObject(parentValue); err != nil {
		t.Fatalf("release parent: %v", err)
	}
	if !recreated.isDisposed() {
		t.Fatal("parent release did not dispose recreated As New child")
	}
	if terminateCalls != 2 {
		t.Fatalf("total Class_Terminate calls = %d, want 2", terminateCalls)
	}
	if got := ctx.classInstanceCount(); got != 0 {
		t.Fatalf("registered instances after parent release = %d, want 0", got)
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("close context: %v", err)
	}
}
