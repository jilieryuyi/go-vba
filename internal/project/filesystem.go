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

// SourceProvider supplies project source bytes by slash-separated path.
// Implementations may wrap an os.DirFS, embed.FS, zip filesystem, or test FS.
type SourceProvider interface {
	ReadFile(name string) ([]byte, error)
}

// FSProvider adapts any fs.FS to SourceProvider.
type FSProvider struct {
	FS fs.FS
}

// ReadFile reads a source file from the configured filesystem.
func (p FSProvider) ReadFile(name string) ([]byte, error) {
	if p.FS == nil {
		return nil, fmt.Errorf("project loader: filesystem is nil")
	}
	return fs.ReadFile(p.FS, name)
}

// LoadFiles reads and parses explicitly listed .bas and .cls files.
// Paths use io/fs slash-separated syntax. Unsupported extensions (including
// .frm and .vbp) are rejected rather than silently misclassified.
func LoadFiles(name, guid string, provider SourceProvider, paths []string) (*Project, []source.Diagnostic, error) {
	if provider == nil {
		return nil, nil, fmt.Errorf("project loader: source provider is nil")
	}
	sources := make([]ModuleSource, 0, len(paths))
	for index, filePath := range paths {
		if !fs.ValidPath(filePath) {
			return nil, nil, fmt.Errorf("project loader: source %d has invalid path %q", index, filePath)
		}
		extension := strings.ToLower(path.Ext(filePath))
		var kind ast.ModuleKind
		switch extension {
		case ".bas":
			kind = ast.StandardModule
		case ".cls":
			kind = ast.ClassModule
		default:
			return nil, nil, fmt.Errorf("project loader: unsupported source extension %q for %q", extension, filePath)
		}
		data, err := provider.ReadFile(filePath)
		if err != nil {
			return nil, nil, fmt.Errorf("project loader: read %q: %w", filePath, err)
		}
		if !utf8.Valid(data) {
			return nil, nil, fmt.Errorf("project loader: %q is not valid UTF-8; decode legacy code pages before loading", filePath)
		}
		text := strings.TrimPrefix(string(data), "\uFEFF")
		moduleName := strings.TrimSuffix(path.Base(filePath), path.Ext(filePath))
		sources = append(sources, ModuleSource{
			Name: moduleName,
			Kind: kind,
			Path: filePath,
			Text: text,
		})
	}
	return LoadSources(name, guid, sources)
}
