package project

import (
	"fmt"
	"io/fs"
	"path"
	"strings"
	"unicode/utf8"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/source"
)

// LoadVBP reads a VB project manifest and atomically loads its supported
// Module (.bas) and Class (.cls) declarations. Designer-backed entries remain
// available through Project.VBP and are not misparsed as source modules.
func LoadVBP(manifestPath string, provider SourceProvider) (*Project, []source.Diagnostic, error) {
	if provider == nil {
		return nil, nil, fmt.Errorf("project vbp loader: source provider is nil")
	}
	if !fs.ValidPath(manifestPath) {
		return nil, nil, fmt.Errorf("project vbp loader: invalid manifest path %q", manifestPath)
	}
	data, err := provider.ReadFile(manifestPath)
	if err != nil {
		return nil, nil, fmt.Errorf("project vbp loader: read %q: %w", manifestPath, err)
	}
	if !utf8.Valid(data) {
		return nil, nil, fmt.Errorf("project vbp loader: %q is not valid UTF-8; decode legacy code pages before loading", manifestPath)
	}
	manifest, err := ParseVBP(strings.NewReader(strings.TrimPrefix(string(data), "\uFEFF")))
	if err != nil {
		return nil, nil, err
	}
	projectName := strings.TrimSpace(manifest.First("Name"))
	if projectName == "" {
		projectName = strings.TrimSuffix(path.Base(manifestPath), path.Ext(manifestPath))
	}
	root := path.Dir(manifestPath)
	if root == "." {
		root = ""
	}
	sources := make([]ModuleSource, 0, len(manifest.Files))
	for _, entry := range manifest.Files {
		var moduleKind ast.ModuleKind
		switch entry.Kind {
		case VBPStandardModule:
			moduleKind = ast.StandardModule
			if !strings.EqualFold(path.Ext(entry.Path), ".bas") {
				return nil, nil, fmt.Errorf("project vbp loader: Module %q must reference a .bas file, got %q", entry.Name, entry.Path)
			}
		case VBPClassModule:
			moduleKind = ast.ClassModule
			if !strings.EqualFold(path.Ext(entry.Path), ".cls") {
				return nil, nil, fmt.Errorf("project vbp loader: Class %q must reference a .cls file, got %q", entry.Name, entry.Path)
			}
		default:
			continue
		}
		filePath := entry.Path
		if root != "" {
			filePath = path.Join(root, filePath)
		}
		fileData, readErr := provider.ReadFile(filePath)
		if readErr != nil {
			return nil, nil, fmt.Errorf("project vbp loader: read %q for %s %q: %w", filePath, entry.Kind, entry.Name, readErr)
		}
		if !utf8.Valid(fileData) {
			return nil, nil, fmt.Errorf("project vbp loader: %q is not valid UTF-8; decode legacy code pages before loading", filePath)
		}
		sources = append(sources, ModuleSource{
			Name: entry.Name,
			Kind: moduleKind,
			Path: filePath,
			Text: strings.TrimPrefix(string(fileData), "\uFEFF"),
		})
	}
	loaded, diagnostics, err := LoadSourcesWithKind(projectName, "", SourceProject, sources)
	if err != nil || loaded == nil {
		return loaded, diagnostics, err
	}
	loaded.VBP = manifest
	for _, parsedReference := range manifest.ParsedReferences {
		name := parsedReference.Description
		if name == "" {
			name = parsedReference.GUID
		}
		if name == "" {
			name = parsedReference.Raw
		}
		reference := Reference{
			Name:    name,
			Path:    parsedReference.Path,
			GUID:    parsedReference.GUID,
			Version: parsedReference.Version,
			LCID:    parsedReference.LCID,
			Raw:     parsedReference.Raw,
			Kind:    parsedReference.Prefix,
		}
		if err := loaded.AddReference(reference); err != nil {
			return nil, diagnostics, fmt.Errorf("project vbp loader: add reference %q: %w", name, err)
		}
	}
	return loaded, diagnostics, nil
}
