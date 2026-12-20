// Package project organizes parsed VBA modules into project-level containers.
package project

import (
	"fmt"
	"strings"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/lexer"
	"github.com/jilieryuyi/go-vba/internal/parser"
	"github.com/jilieryuyi/go-vba/internal/source"
)

// ModuleSource is one source unit supplied to the project loader. Name and Kind
// are project metadata (for example, a .bas module name or .cls class name);
// Path is retained for diagnostics and source navigation.
type ModuleSource struct {
	Name string
	Kind ast.ModuleKind
	Path string
	Text string
}

// LoadSources lexes and parses source units while allowing host-supplied module
// names for headerless fragments. When a VB_Name header is present, it is
// authoritative. Use LoadSourcesStrict for MS-VBAL-conforming project sources.
func LoadSources(name, guid string, sources []ModuleSource) (*Project, []source.Diagnostic, error) {
	return loadSources(name, guid, sources, false)
}

// LoadSourcesStrict requires each source unit to provide a valid MS-VBAL module
// header and derives its logical module identity from VB_Name.
func LoadSourcesStrict(name, guid string, sources []ModuleSource) (*Project, []source.Diagnostic, error) {
	return loadSources(name, guid, sources, true)
}

func loadSources(name, guid string, sources []ModuleSource, requireHeader bool) (*Project, []source.Diagnostic, error) {
	staging, err := New(name)
	if err != nil {
		return nil, nil, err
	}
	staging.GUID = strings.TrimSpace(guid)

	var diagnostics []source.Diagnostic
	parsed := make([]*ast.Module, 0, len(sources))
	for index, input := range sources {
		moduleName := strings.TrimSpace(input.Name)
		if moduleName == "" {
			return nil, diagnostics, fmt.Errorf("project loader: source %d has an empty module name", index)
		}
		tokens, lexDiagnostics := lexer.New(input.Text).Scan()
		diagnostics = append(diagnostics, lexDiagnostics...)
		module, parseDiagnostics := parser.New(tokens).ParseModule(moduleName, input.Kind)
		diagnostics = append(diagnostics, parseDiagnostics...)
		if module == nil {
			return nil, diagnostics, fmt.Errorf("project loader: parser returned no AST for module %q", moduleName)
		}
		if declaredName, found, headerErr := moduleHeaderName(module); headerErr != nil {
			return nil, diagnostics, fmt.Errorf("project loader: module %q: %w", moduleName, headerErr)
		} else if found {
			module.Name = declaredName
		} else if requireHeader {
			return nil, diagnostics, fmt.Errorf("project loader: module %q is missing its required VB_Name header", moduleName)
		}
		if len([]rune(module.Name)) > 31 {
			return nil, diagnostics, fmt.Errorf("project loader: module name %q exceeds the 31-character limit", module.Name)
		}
		for _, previous := range parsed {
			if strings.EqualFold(previous.Name, module.Name) {
				return nil, diagnostics, fmt.Errorf("project loader: duplicate module %q", module.Name)
			}
		}
		parsed = append(parsed, module)
	}

	for _, diagnostic := range diagnostics {
		if diagnostic.Severity == source.SeverityError {
			return nil, diagnostics, nil
		}
	}
	for index, module := range parsed {
		if _, err := staging.AddModule(module, sources[index].Path); err != nil {
			return nil, diagnostics, fmt.Errorf("project loader: register module %q: %w", module.Name, err)
		}
	}
	return staging, diagnostics, nil
}
