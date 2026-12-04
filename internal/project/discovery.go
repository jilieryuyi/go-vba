package project

import (
	"fmt"
	"io/fs"
	"path"
	"sort"
	"strings"

	"github.com/jilieryuyi/go-vba/internal/source"
)

// DiscoverSourceFiles returns supported .bas and .cls files below root.
// Paths are relative to fsys and sorted lexicographically for reproducible
// project module order. Unsupported files and directories are ignored.
func DiscoverSourceFiles(fsys fs.FS, root string) ([]string, error) {
	if fsys == nil {
		return nil, fmt.Errorf("project loader: filesystem is nil")
	}
	if root == "" {
		root = "."
	}
	if root != "." && !fs.ValidPath(root) {
		return nil, fmt.Errorf("project loader: invalid source root %q", root)
	}
	var paths []string
	err := fs.WalkDir(fsys, root, func(filePath string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return fmt.Errorf("project loader: scan %q: %w", filePath, walkErr)
		}
		if entry.IsDir() {
			return nil
		}
		extension := strings.ToLower(path.Ext(filePath))
		if extension == ".bas" || extension == ".cls" {
			paths = append(paths, filePath)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	sort.Strings(paths)
	return paths, nil
}

// LoadDirectory discovers supported source files below root and loads them
// atomically into a project. The resulting module order is deterministic.
func LoadDirectory(name, guid string, fsys fs.FS, root string) (*Project, []source.Diagnostic, error) {
	paths, err := DiscoverSourceFiles(fsys, root)
	if err != nil {
		return nil, nil, err
	}
	return LoadFiles(name, guid, FSProvider{FS: fsys}, paths)
}
