package semantic

import (
	"fmt"

	"github.com/jilieryuyi/go-vba/internal/project"
	"github.com/jilieryuyi/go-vba/internal/source"
)

// LoadProjectSources parses every source unit and validates the complete
// project in one transaction. Unlike RegisterModule, this boundary has the
// complete declaration set and project-reference graph needed for cross-module
// constant, type, visibility, and Option Explicit diagnostics.
func LoadProjectSources(name, guid string, inputs []project.ModuleSource) (*project.Project, *ProjectAnalysis, []source.Diagnostic, error) {
	model, parseDiagnostics, err := project.LoadSources(name, guid, inputs)
	if err != nil || model == nil {
		return nil, nil, parseDiagnostics, err
	}
	analysis, err := ValidateProjectSemantics(model)
	if err != nil {
		return nil, analysis, parseDiagnostics, fmt.Errorf("VBA project %q: %w", model.Name, err)
	}
	return model, analysis, parseDiagnostics, nil
}

// LoadProjectFiles is the filesystem-backed counterpart of
// LoadProjectSources. Semantic validation is performed only after every
// supported source file has been parsed and indexed.
func LoadProjectFiles(name, guid string, provider project.SourceProvider, paths []string) (*project.Project, *ProjectAnalysis, []source.Diagnostic, error) {
	model, parseDiagnostics, err := project.LoadFiles(name, guid, provider, paths)
	if err != nil || model == nil {
		return nil, nil, parseDiagnostics, err
	}
	analysis, err := ValidateProjectSemantics(model)
	if err != nil {
		return nil, analysis, parseDiagnostics, fmt.Errorf("VBA project %q: %w", model.Name, err)
	}
	return model, analysis, parseDiagnostics, nil
}

// LoadVBAProject loads a VBP manifest and its supported source modules, then
// validates the resulting complete project before returning it to callers.
func LoadVBAProject(manifestPath string, provider project.SourceProvider) (*project.Project, *ProjectAnalysis, []source.Diagnostic, error) {
	model, parseDiagnostics, err := project.LoadVBP(manifestPath, provider)
	if err != nil || model == nil {
		return nil, nil, parseDiagnostics, err
	}
	analysis, err := ValidateProjectSemantics(model)
	if err != nil {
		return nil, analysis, parseDiagnostics, fmt.Errorf("VBA project %q: %w", model.Name, err)
	}
	return model, analysis, parseDiagnostics, nil
}
