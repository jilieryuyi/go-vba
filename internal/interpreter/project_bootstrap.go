package interpreter

import (
	"fmt"
	"strings"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/project"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

// NewEvaluationContextFromProject creates an executable context from a fully
// loaded project. Semantic validation runs before any runtime registration;
// module registration follows Project.Modules order. Reference contexts are
// preflighted before registration and connected only after local registration
// succeeds, so a local runtime-registration error cannot mutate target graphs.
//
// referencedContexts is keyed by the importing project's reference alias.
// Runtime contexts are required only for references used for execution. A
// loaded project may be referenced solely for compile-time type imports or
// auto-registered Class dependencies, in which case no runtime context is
// necessary.
func NewEvaluationContextFromProject(
	model *project.Project,
	referencedContexts map[string]*EvaluationContext,
) (*EvaluationContext, *semantic.ProjectAnalysis, error) {
	if model == nil {
		return nil, nil, fmt.Errorf("VBA project is nil")
	}
	analysis, err := semantic.ValidateProjectSemantics(model)
	if err != nil {
		return nil, analysis, fmt.Errorf("validate VBA project %q: %w", model.Name, err)
	}

	context := NewEvaluationContext(semantic.ModuleOptions{})
	context.semanticBindings = analysis.Bindings
	if err := context.SetProjectIdentity(model.Identity()); err != nil {
		return nil, analysis, err
	}
	registerProjectReferenceIdentityPaths(context, model)
	targets, err := resolveProjectRuntimeTargets(model, referencedContexts)
	if err != nil {
		return nil, analysis, err
	}
	// Preflight every referenced execution graph before RegisterProjectReference
	// can rebind any coordinator. This prevents a later frozen/active target
	// from leaving earlier referenced contexts partially joined on failure.
	for _, reference := range model.References {
		target := targets[normalizeIdentifier(reference.Name)]
		if target == nil {
			continue
		}
		if err := validateProjectRuntimeGraphCanJoin(target); err != nil {
			return nil, analysis, fmt.Errorf("VBA project %q reference %q cannot join execution graph: %w", model.Name, reference.Name, err)
		}
	}
	if err := importReferencedTypesUsedByProject(context, model, analysis); err != nil {
		return nil, analysis, fmt.Errorf("import referenced VBA type dependencies: %w", err)
	}
	var localClassModules []*ast.Module
	for _, module := range model.Modules {
		if module != nil && module.Syntax != nil && module.Kind == ast.ClassModule {
			localClassModules = append(localClassModules, module.Syntax)
		}
	}
	if len(localClassModules) > 0 {
		if err := context.RegisterClassModules(localClassModules); err != nil {
			return nil, analysis, fmt.Errorf("register VBA project %q Class Modules: %w", model.Name, err)
		}
	}
	for index, module := range model.Modules {
		if module == nil || module.Syntax == nil {
			return nil, analysis, fmt.Errorf("VBA project %q module %d has no syntax", model.Name, index)
		}
		if module.Kind == ast.ClassModule {
			continue
		}
		if err := context.RegisterModule(module.Syntax); err != nil {
			return nil, analysis, fmt.Errorf("register VBA project %q module %q: %w", model.Name, module.Name, err)
		}
	}
	for _, reference := range model.References {
		target := targets[normalizeIdentifier(reference.Name)]
		if target == nil {
			continue
		}
		if err := context.RegisterProjectReference(reference.Name, target); err != nil {
			return nil, analysis, fmt.Errorf("register VBA project reference %q: %w", reference.Name, err)
		}
	}
	return context, analysis, nil
}

// resolveProjectRuntimeTargets canonicalizes caller-supplied aliases once.
// A Go map may contain keys that differ only by VBA's case-insensitive
// identifier rules; silently selecting one would make project bootstrap
// nondeterministic.
func resolveProjectRuntimeTargets(model *project.Project, supplied map[string]*EvaluationContext) (map[string]*EvaluationContext, error) {
	targets := make(map[string]*EvaluationContext)
	for alias, target := range supplied {
		key := normalizeIdentifier(strings.TrimSpace(alias))
		if key == "" {
			return nil, fmt.Errorf("VBA project runtime context has an empty reference alias")
		}
		if _, exists := targets[key]; exists {
			return nil, fmt.Errorf("VBA project runtime context contains duplicate case-insensitive alias %q", alias)
		}
		targets[key] = target
	}
	for _, reference := range model.References {
		if reference.Target == nil {
			continue
		}
		key := normalizeIdentifier(strings.TrimSpace(reference.Name))
		target := targets[key]
		if target == nil {
			// Semantic project references also serve compile-time purposes:
			// imported UDT/Enum declarations and discovered Class dependencies
			// are materialized into this context by importReferencedTypesUsedByProject.
			// Do not require a separately bootstrapped runtime context unless
			// the caller actually supplied one for executable project dispatch.
			continue
		}
		// Contexts created through NewEvaluationContextFromProject carry an
		// immutable project identity. When supplied, it must agree with the
		// semantic reference target; otherwise qualified runtime calls could
		// execute a different project than the one whose exports were checked.
		// Empty identities remain accepted for legacy host-created contexts.
		expectedIdentity := reference.Target.Identity()
		if actualIdentity := strings.TrimSpace(target.projectIdentity); actualIdentity != "" &&
			!strings.EqualFold(actualIdentity, expectedIdentity) {
			return nil, fmt.Errorf(
				"VBA project %q reference %q runtime context identity mismatch: got %q, want %q",
				model.Name, reference.Name, actualIdentity, expectedIdentity,
			)
		}
	}
	return targets, nil
}

// validateProjectRuntimeGraphCanJoin checks the same lifecycle constraints as
// UseProjectExecutionCoordinator without mutating any context. Bootstrap uses
// it as a preflight pass across all references before joining the first graph.
func validateProjectRuntimeGraphCanJoin(root *EvaluationContext) error {
	visited := make(map[*EvaluationContext]bool)
	var visit func(*EvaluationContext) error
	visit = func(current *EvaluationContext) error {
		if current == nil || visited[current] {
			return nil
		}
		visited[current] = true
		if current.callDepth != 0 || current.executeDepth != 0 {
			return ErrResetDuringExecution
		}
		if current.projectExecution != nil &&
			(current.projectExecution.depth() != 0 || current.projectExecution.isFrozen()) {
			return ErrResetDuringExecution
		}
		for _, referenced := range current.projectReferences {
			if err := visit(referenced); err != nil {
				return err
			}
		}
		return nil
	}
	return visit(root)
}


// registerProjectReferenceIdentityPaths retains the semantic owner of each
// transitive reference path. Autoloaded Class definitions live in the importing
// context when no runtime context was supplied, so qualified New can still
// select the exact owner without inventing a runtime project graph.
func registerProjectReferenceIdentityPaths(context *EvaluationContext, root *project.Project) {
	if context == nil || root == nil {
		return
	}
	if context.projectReferenceIdentities == nil {
		context.projectReferenceIdentities = make(map[string]string)
	}
	if context.projectReferenceProjects == nil {
		context.projectReferenceProjects = make(map[string]*project.Project)
	}
	var visit func(*project.Project, []string, map[string]bool)
	visit = func(owner *project.Project, aliases []string, path map[string]bool) {
		if owner == nil {
			return
		}
		for _, reference := range owner.References {
			if reference.Target == nil || strings.TrimSpace(reference.Name) == "" {
				continue
			}
			nextAliases := append(append([]string(nil), aliases...), reference.Name)
			identity := reference.Target.Identity()
			context.projectReferenceIdentities[projectReferenceIdentityPathKey(nextAliases)] = identity
			context.projectReferenceProjects[identity] = reference.Target
			if path[identity] {
				continue
			}
			nextPath := make(map[string]bool, len(path)+1)
			for existing := range path {
				nextPath[existing] = true
			}
			nextPath[identity] = true
			visit(reference.Target, nextAliases, nextPath)
		}
	}
	visit(root, nil, map[string]bool{root.Identity(): true})
}

func projectReferenceIdentityPathKey(aliases []string) string {
	normalized := make([]string, 0, len(aliases))
	for _, alias := range aliases {
		normalized = append(normalized, normalizeIdentifier(strings.TrimSpace(alias)))
	}
	return strings.Join(normalized, "\x00")
}
