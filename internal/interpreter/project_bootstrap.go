package interpreter

import (
	"fmt"
	"strings"

	"github.com/jilieryuyi/go-vba/internal/project"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

// NewEvaluationContextFromProject creates an executable context from a fully
// loaded project. Semantic validation runs before any runtime registration;
// module registration then follows Project.Modules order and project-reference
// aliases are connected before modules become callable.
//
// referencedContexts is keyed by the importing project's reference alias.
// References that point to type libraries rather than loaded VBA Projects do
// not require an EvaluationContext.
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
	if err := context.SetProjectIdentity(model.Identity()); err != nil {
		return nil, analysis, err
	}
	for _, reference := range model.References {
		if reference.Target == nil {
			continue
		}
		var target *EvaluationContext
		for alias, candidate := range referencedContexts {
			if strings.EqualFold(strings.TrimSpace(alias), reference.Name) {
				target = candidate
				break
			}
		}
		if target == nil {
			return nil, analysis, fmt.Errorf("VBA project %q reference %q has no runtime context", model.Name, reference.Name)
		}
		if err := context.RegisterProjectReference(reference.Name, target); err != nil {
			return nil, analysis, fmt.Errorf("register VBA project reference %q: %w", reference.Name, err)
		}
	}
	for index, module := range model.Modules {
		if module == nil || module.Syntax == nil {
			return nil, analysis, fmt.Errorf("VBA project %q module %d has no syntax", model.Name, index)
		}
		if err := context.RegisterModule(module.Syntax); err != nil {
			return nil, analysis, fmt.Errorf("register VBA project %q module %q: %w", model.Name, module.Name, err)
		}
	}
	return context, analysis, nil
}
