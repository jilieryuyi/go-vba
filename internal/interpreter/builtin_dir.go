package interpreter

import (
	"fmt"
	"path"
	"strings"

	"github.com/jilieryuyi/go-vba/internal/runtime"
)

// VBAFileEntry is a directory item returned by an injected filesystem.
// Name is the entry's leaf name, not a full path.
type VBAFileEntry struct {
	Name       string
	Attributes int32
	IsDir      bool
}

// FileSystemDirectory is an optional extension implemented by filesystem
// providers that support VBA Dir enumeration. Keeping it separate from
// FileSystem preserves compatibility for metadata-only providers.
type FileSystemDirectory interface {
	ReadDir(directory string) ([]VBAFileEntry, error)
}

// FileSystemDirPathResolver is an optional provider capability for splitting a
// VBA Dir pathname into the provider's directory namespace and filename mask.
// It lets virtual filesystems preserve drive, UNC, and non-OS path semantics.
// Providers that do not implement it retain the portable slash-based fallback.
type FileSystemDirPathResolver interface {
	ResolveDirPath(pathname string) (directory, pattern string, err error)
}

// FileSystemDirMacIDReader is an optional Macintosh-specific capability.
// Providers implement it only when they can interpret MacID file-type values.
type FileSystemDirMacIDReader interface {
	ReadDirByMacID(pathname string, macID int32) ([]VBAFileEntry, error)
}

const (
	vbReadOnlyAttr  int32 = 1
	vbHiddenAttr    int32 = 2
	vbSystemAttr    int32 = 4
	vbVolumeAttr    int32 = 8
	vbDirectoryAttr int32 = 16
	vbArchiveAttr   int32 = 32
	vbAliasAttr     int32 = 64
)

type directoryCursor struct {
	matches []string
	next    int
}

func (c *EvaluationContext) registerDirFunction() error {
	return c.RegisterBuiltinFunction("Dir", func(args []runtime.Variant) (runtime.Variant, error) {
		if err := requireBuiltinArity("Dir", args, 0, 2); err != nil {
			return runtime.Variant{}, err
		}
		if len(args) == 0 {
			return c.nextDirMatch()
		}
		// Every pathname-bearing Dir call starts a new enumeration. Clear the
		// previous cursor before validation so a failed search cannot leave a
		// stale sequence available to a subsequent Dir().
		c.dirCursor = nil
		pattern, err := builtinStringArgument("Dir", args[0])
		if err != nil {
			return runtime.Variant{}, err
		}
		if pattern == "" {
			c.dirCursor = nil
			return runtime.String(""), nil
		}
		attributes := int32(0)
		if len(args) == 2 {
			value, err := runtime.Convert(args[1], runtime.LongKind)
			if err != nil {
				return runtime.Variant{}, fmt.Errorf("Dir attributes: %w", err)
			}
			n, err := value.Int64()
			// Windows Dir flags occupy bits 0..4. Macintosh additionally
			// defines vbAlias (64), while values greater than 256 are MacID
			// file-type selectors. Provider support is checked in startDir.
			if err != nil || n < 0 || (n <= 256 && n&^(int64(31)|int64(vbAliasAttr)) != 0) {
				return runtime.Variant{}, fmt.Errorf("Dir: invalid attributes")
			}
			attributes = int32(n)
		}
		return c.startDir(pattern, attributes)
	})
}

func (c *EvaluationContext) startDir(pattern string, attributes int32) (runtime.Variant, error) {
	fs, err := c.requireFileSystem("Dir")
	if err != nil {
		return runtime.Variant{}, err
	}
	reader, ok := fs.(FileSystemDirectory)
	if !ok {
		return runtime.Variant{}, fmt.Errorf("Dir: filesystem provider does not support directory enumeration")
	}
	if attributes > 256 {
		macReader, supported := fs.(FileSystemDirMacIDReader)
		if !supported {
			return runtime.Variant{}, fmt.Errorf("Dir: MacID attributes are not supported by this filesystem provider")
		}
		entries, err := macReader.ReadDirByMacID(pattern, attributes)
		if err != nil {
			return runtime.Variant{}, fmt.Errorf("Dir %q: MacID lookup: %w", pattern, err)
		}
		matches := make([]string, 0, len(entries))
		for _, entry := range entries {
			if entry.Name != "" && entry.Name != "." && entry.Name != ".." {
				matches = append(matches, entry.Name)
			}
		}
		c.dirCursor = &directoryCursor{matches: matches}
		return c.nextDirMatch()
	}
	if attributes&vbAliasAttr != 0 {
		if _, supported := fs.(FileSystemDirMacIDReader); !supported {
			return runtime.Variant{}, fmt.Errorf("Dir: vbAlias is not supported by this filesystem provider")
		}
	}
	var directory, mask string
	if resolver, ok := fs.(FileSystemDirPathResolver); ok {
		directory, mask, err = resolver.ResolveDirPath(pattern)
		if err != nil {
			return runtime.Variant{}, fmt.Errorf("Dir %q: resolve path: %w", pattern, err)
		}
	} else {
		directory, mask = path.Split(strings.ReplaceAll(pattern, "\\", "/"))
	}
	if directory == "" {
		directory = "."
	}
	if mask == "" {
		mask = "*"
	}
	// Windows Dir treats *.* as the all-files wildcard, including names
	// without an extension. Go's path.Match does not, so normalize it here.
	if mask == "*.*" {
		mask = "*"
	}
	entries, err := reader.ReadDir(directory)
	if err != nil {
		return runtime.Variant{}, fmt.Errorf("Dir %q: %w", pattern, err)
	}
	matches := make([]string, 0, len(entries))
	for _, entry := range entries {
		if entry.Name == "" || entry.Name == "." || entry.Name == ".." {
			continue
		}
		matched, matchErr := matchVBADirPattern(mask, entry.Name)
		if matchErr != nil {
			return runtime.Variant{}, fmt.Errorf("Dir %q: invalid pattern: %w", pattern, matchErr)
		}
		if !matched || !dirAttributesMatch(entry, attributes) {
			continue
		}
		matches = append(matches, entry.Name)
	}
	c.dirCursor = &directoryCursor{matches: matches}
	return c.nextDirMatch()
}

// matchVBADirPattern implements the two wildcard operators defined for VBA Dir:
// * matches zero or more characters and ? matches exactly one character.
// Other characters, including # and square brackets, are literal in Dir
// patterns (the richer character-class syntax belongs to Like matching).
// Matching is case-insensitive to model Windows file lookup.
func matchVBADirPattern(pattern, name string) (bool, error) {
	var normalized strings.Builder
	for _, ch := range pattern {
		if ch == '[' {
			// path.Match treats '[' as a character-class opener. Escape it so
			// Dir treats it as an ordinary filename character instead.
			normalized.WriteString(`\[`)
			continue
		}
		normalized.WriteRune(ch)
	}
	return path.Match(strings.ToLower(normalized.String()), strings.ToLower(name))
}

func dirAttributesMatch(entry VBAFileEntry, requested int32) bool {
	attributes := entry.Attributes
	// Providers may express directory-ness through either the explicit IsDir
	// field or the VBA attribute bit. Treat both representations identically.
	isDirectory := entry.IsDir || attributes&vbDirectoryAttr != 0
	if isDirectory {
		attributes |= vbDirectoryAttr
	}
	// VBA documents vbVolume as an exclusive selector: requesting it
	// returns volume labels instead of ordinary files. If combined with any
	// other attribute, vbVolume is ignored.
	if requested == vbVolumeAttr {
		return attributes&vbVolumeAttr != 0
	}
	if attributes&vbVolumeAttr != 0 {
		return false
	}
	// Macintosh vbAlias is a selector for alias entries, not an additive
	// attribute that should leave ordinary files in the result set.
	if requested&vbAliasAttr != 0 && attributes&vbAliasAttr == 0 {
		return false
	}
	// Ordinary files (including archive-marked files) are always eligible.
	// Special attributes add entries to that normal-file set.
	if attributes&vbReadOnlyAttr != 0 && requested&vbReadOnlyAttr == 0 {
		return false
	}
	if attributes&vbHiddenAttr != 0 && requested&vbHiddenAttr == 0 {
		return false
	}
	if attributes&vbSystemAttr != 0 && requested&vbSystemAttr == 0 {
		return false
	}
	if attributes&vbAliasAttr != 0 && requested&vbAliasAttr == 0 {
		return false
	}
	if isDirectory && requested&vbDirectoryAttr == 0 {
		return false
	}
	return true
}

func (c *EvaluationContext) nextDirMatch() (runtime.Variant, error) {
	if c.dirCursor == nil {
		return runtime.Variant{}, fmt.Errorf("Dir: pathname must be specified before enumeration")
	}
	if c.dirCursor.next >= len(c.dirCursor.matches) {
		c.dirCursor = nil
		return runtime.String(""), nil
	}
	name := c.dirCursor.matches[c.dirCursor.next]
	c.dirCursor.next++
	return runtime.String(name), nil
}
