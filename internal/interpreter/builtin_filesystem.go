package interpreter

import (
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/jilieryuyi/go-vba/internal/runtime"
)

// VBAFileInfo is the filesystem metadata exposed to VBA. Attributes use the
// vbReadOnly/vbHidden/vbSystem/vbDirectory/vbArchive bit values.
type VBAFileInfo struct {
	Size       int64
	ModifiedAt time.Time
	Attributes int32
	IsDir      bool
}

// FileSystem is the capability boundary for VBA filesystem intrinsics.
// Implementations may map paths to a sandbox, virtual filesystem, or an Office
// host's storage provider. GoVBA never silently falls back to os.* access.
type FileSystem interface {
	Stat(path string) (VBAFileInfo, error)
	CurrentDir() (string, error)
}

// SetFileSystem grants this EvaluationContext the supplied filesystem
// capability. Passing nil revokes it. The capability is scoped to this context.
func (c *EvaluationContext) SetFileSystem(filesystem FileSystem) {
	if c != nil {
		// A provider change revokes the old stream capability. Best-effort close
		// all handles before dropping the reference to the previous provider.
		_ = c.CloseAllFiles()
		c.fileSystem = filesystem
		c.dirCursor = nil
	}
}

func (c *EvaluationContext) requireFileSystem(name string) (FileSystem, error) {
	if c == nil || c.fileSystem == nil {
		return nil, fmt.Errorf("%s: filesystem capability is not configured", name)
	}
	return c.fileSystem, nil
}

func (c *EvaluationContext) registerBuiltInFileFunctions() error {
	functions := map[string]BuiltinFunction{
		"FileLen": func(args []runtime.Variant) (runtime.Variant, error) {
			if err := requireBuiltinArity("FileLen", args, 1, 1); err != nil {
				return runtime.Variant{}, err
			}
			path, err := builtinStringArgument("FileLen", args[0])
			if err != nil {
				return runtime.Variant{}, err
			}
			fs, err := c.requireFileSystem("FileLen")
			if err != nil {
				return runtime.Variant{}, err
			}
			info, err := fs.Stat(path)
			if err != nil {
				return runtime.Variant{}, fmt.Errorf("FileLen %q: %w", path, err)
			}
			if info.IsDir {
				return runtime.Variant{}, fmt.Errorf("FileLen %q: path is a directory", path)
			}
			if info.Size < 0 || info.Size > math.MaxInt32 {
				return runtime.Variant{}, fmt.Errorf("FileLen %q: file size exceeds VBA Long range", path)
			}
			return runtime.Long(int32(info.Size)), nil
		},
		"FileDateTime": func(args []runtime.Variant) (runtime.Variant, error) {
			if err := requireBuiltinArity("FileDateTime", args, 1, 1); err != nil {
				return runtime.Variant{}, err
			}
			path, err := builtinStringArgument("FileDateTime", args[0])
			if err != nil {
				return runtime.Variant{}, err
			}
			fs, err := c.requireFileSystem("FileDateTime")
			if err != nil {
				return runtime.Variant{}, err
			}
			info, err := fs.Stat(path)
			if err != nil {
				return runtime.Variant{}, fmt.Errorf("FileDateTime %q: %w", path, err)
			}
			return runtime.Date(info.ModifiedAt), nil
		},
		"GetAttr": func(args []runtime.Variant) (runtime.Variant, error) {
			if err := requireBuiltinArity("GetAttr", args, 1, 1); err != nil {
				return runtime.Variant{}, err
			}
			path, err := builtinStringArgument("GetAttr", args[0])
			if err != nil {
				return runtime.Variant{}, err
			}
			fs, err := c.requireFileSystem("GetAttr")
			if err != nil {
				return runtime.Variant{}, err
			}
			info, err := fs.Stat(path)
			if err != nil {
				return runtime.Variant{}, fmt.Errorf("GetAttr %q: %w", path, err)
			}
			attributes := info.Attributes
			if info.IsDir {
				attributes |= 16 // vbDirectory
			}
			return runtime.Long(attributes), nil
		},
		"CurDir": func(args []runtime.Variant) (runtime.Variant, error) {
			if err := requireBuiltinArity("CurDir", args, 0, 1); err != nil {
				return runtime.Variant{}, err
			}
			if len(args) == 1 {
				drive, err := builtinStringArgument("CurDir", args[0])
				if err != nil {
					return runtime.Variant{}, err
				}
				if strings.TrimSpace(drive) != "" {
					return runtime.Variant{}, fmt.Errorf("CurDir: drive-qualified current directories are not supported by this filesystem provider")
				}
			}
			fs, err := c.requireFileSystem("CurDir")
			if err != nil {
				return runtime.Variant{}, err
			}
			path, err := fs.CurrentDir()
			if err != nil {
				return runtime.Variant{}, fmt.Errorf("CurDir: %w", err)
			}
			return runtime.String(path), nil
		},
	}
	for name, function := range functions {
		if err := c.RegisterBuiltinFunction(name, function); err != nil {
			return err
		}
	}
	return nil
}
