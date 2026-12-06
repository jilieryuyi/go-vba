# 2026-12-06 Referenced Project Class Construction

## Objective

Provide a runtime construction path for Class Modules owned by referenced VBA projects without copying their definitions into the consumer project or constructing them in the consumer's execution context.

## Implementation

Added `EvaluationContext.NewReferencedClassInstance(aliases, className)` in `internal/interpreter/project_execution.go`.

The method:

- Traverses one or more project-reference aliases using the same cycle-safe runtime path resolver as cross-project procedure dispatch.
- Requires both caller and target contexts to remain open.
- Looks up the class only in the terminal project's local class registry.
- Rejects missing classes and `Option Private Module` classes.
- Verifies the class definition's project identity against the terminal runtime context when both identities are present.
- Constructs the instance through the terminal context's `newClassInstanceDefinition`.

The returned object therefore retains the declaring project's EvaluationContext. Class fields, instance state, Static locals, lifecycle procedures, and member execution remain owned by that project.

## Regression coverage

Added:

- `TestNewReferencedClassInstanceUsesOwningProjectContext`: creates a class in a third project behind two reference aliases, verifies the returned class instance belongs to the terminal context and project identity, then exercises Property Let/Get through the consumer context, invokes the public method twice to verify persistent instance state, and creates a second instance to verify state isolation.
- `TestNewReferencedClassInstanceRejectsMissingAliasAndPrivateModule`: verifies missing aliases, `Option Private Module`, and unexposed classes are rejected.
- The runtime test now evaluates `New SecondAlias.ThirdAlias.Widget` from source.
- `TestAnalyzeProjectSemanticsBindsTransitiveQualifiedNewClassExpression`: verifies the `NewExpression` binds to the terminal project's exposed Class symbol.

## Scope

The runtime API is now reachable from VBA source expressions such as `New Lib.Widget` and transitive paths such as `New FirstAlias.SecondAlias.Widget`. The parser preserves the dotted class path, the interpreter routes it through the project-reference chain, and semantic analysis records a `QualifiedMemberBinding` on the `NewExpression` pointing to the declaring Class symbol. Referenced construction also requires the class module to be explicitly exposed with `VB_Exposed = True`, in addition to rejecting `Option Private Module`.

## Validation

The GitHub Actions jobs for recent commits have continued to return failed jobs without step summaries or log URLs. The repository file API does not provide a local Go execution environment, so this change must not be considered test-verified until CI or a local Go toolchain reports actual test results.


## Referenced Class interface projection

Added `EvaluationContext.NewReferencedClassInterface(aliases, className, interfaceName)`.

This constructs the referenced class in its terminal project and projects the instance through an explicitly exposed interface Class Module declared by that same project. The interface contract is looked up in the instance owner's context, not the consumer's local class registry. The operation rejects hidden interface contracts and classes that do not implement the requested interface.

Regression tests:

- `TestNewReferencedClassInterfaceDispatchesInDeclaringProject`: resolves a two-hop reference, projects an exposed Reader through IReader, verifies concrete type identity and owner context, then dispatches the interface method to the implementation's private `_IReader_Read` member.
- `TestNewReferencedClassInterfaceRejectsUnimplementedOrHiddenContract`: verifies that a non-exposed interface cannot be projected.

This is an explicit runtime API for obtaining a typed interface view. Source-level project-qualified interface declarations and `As`/assignment binding remain separate follow-up work.


## Cross-project object argument identity

Added an integration regression test around `InvokePublicProcedure` using a caller-owned Class instance passed into a different EvaluationContext.

- ByRef object parameter: the referenced project's procedure invokes a method on the caller-owned instance and the mutation is visible to the caller; assigning `Nothing` through the ByRef parameter clears the caller's variable.
- ByVal object parameter: the referenced project's procedure mutates the same underlying instance, so the caller sees the mutation; assigning `Nothing` only rebinds the callee's local parameter slot and does not clear the caller's variable.

This confirms the intended VBA distinction across project boundaries: ByVal object parameters copy the object reference, not the object; ByRef parameters alias the caller's variable cell. The new coverage is in `TestInvokePublicProcedurePreservesCrossProjectByRefObjectIdentity`.


## Referenced-project Class object return

Added `TestInvokePublicProcedureReturnsClassOwnedByReferencedProject`.

A public factory Function in a referenced project returns a newly constructed, exposed Class instance. The test verifies:

- The returned Variant retains Object kind after the Function activation frame closes.
- The returned `classInstance` retains the declaring project's `EvaluationContext`.
- Its VBA type identity remains the exact project-qualified Class identity, not a name-only identity.
- The returned instance can be stored in the consumer context and invoked there; member dispatch still executes against the owning project.

This exercises the object-return path across the project boundary independently of ByRef/ByVal argument passing. It does not yet establish source-level interface-typed factory return declarations or automatic interface projection for project-qualified Class return types.


## Referenced-project interface construction and dispatch

Added two integration tests for `NewReferencedClassInterface`:

- `TestNewReferencedClassInterfaceProjectsDeclaringProjectContract` constructs an exposed Class through a project-reference alias, projects it to the exposed interface registered by the declaring project, checks that the static interface view and concrete project-qualified Class identity are both retained, and invokes the interface member from the consumer context.
- `TestNewReferencedClassInterfaceRejectsUnexposedOrUnimplementedContract` verifies that a hidden interface contract is rejected and that a Class which does not implement the requested contract cannot be projected.

The interface view is intentionally resolved against the target Class instance's owning context. A same-named interface in the consumer must not substitute its contract or implementation dispatch.
