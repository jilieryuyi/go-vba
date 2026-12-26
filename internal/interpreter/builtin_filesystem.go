package interpreter

import (
	"errors"
	"fmt"
	iofs "io/fs"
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

// vbaFileInfoIsDir accepts both provider directory representations. Providers may
// set IsDir, the vbDirectory attribute bit, or both; consumers must not rely on
// only one representation.
func vbaFileInfoIsDir(info VBAFileInfo) bool {
	return info.IsDir || info.Attributes&vbDirectoryAttr != 0
}

// FileSystem is the capability boundary for VBA filesystem intrinsics.
// Implementations may map paths to a sandbox, virtual filesystem, or an Office
// host's storage provider. GoVBA never silently falls back to os.* access.
// Providers should wrap io/fs sentinels (fs.ErrNotExist, fs.ErrExist and
// fs.ErrPermission) so execution can expose the corresponding VBA Err.Number.
// Use ErrPathNotFound when a required directory component is missing (VBA 76),
// and fs.ErrNotExist when the requested file itself is missing (VBA 53);
// a provider may instead return runtime.NewHostError when it needs a
// host-specific VBA number, description or Source.
type FileSystem interface {
	Stat(path string) (VBAFileInfo, error)
	CurrentDir() (string, error)
}

// FileSystemMutator is an optional capability for VBA file mutation
// statements/functions. It is deliberately separate from FileSystem so
// read-only providers remain source-compatible and cannot be mutated
// accidentally. Implementations must apply their own sandbox/path policy and
// must never remove directories through RemoveFile. RemoveFile should preserve
// the distinction between a missing target (fs.ErrNotExist) and a missing
// parent component (ErrPathNotFound).
type FileSystemMutator interface {
	CopyFile(source, destination string) error
	RemoveFile(path string) error
}

// FileSystemRenamer is an optional capability for VBA's Name statement.
// The provider owns path resolution, same-volume constraints, overwrite
// policy, and sandbox enforcement. VBA permits moving files across drives,
// while an existing directory can only be renamed on the same drive; providers
// should wrap ErrDifferentDrive when the requested operation violates the
// host's applicable volume constraint. Path-level access failures should wrap
// ErrPathFileAccess. More specific host errors may use runtime.NewHostError.
type FileSystemRenamer interface {
	RenameFile(source, destination string) error
}

// FileSystemPathIdentity optionally defines path identity in the provider's
// namespace. This is important for virtual filesystems and case-insensitive
// hosts: lexical string equality is not sufficient to determine whether an
// open handle refers to the same file as a VBA pathname.
type FileSystemPathIdentity interface {
	SameFilePath(first, second string) bool
}

// FileSystemPatternMutator is an optional extension for wildcard deletion by
// VBA Kill. The provider owns pattern matching and sandbox enforcement. It must
// never treat a directory as a deletable file: directory metadata is represented
// by either VBAFileInfo.IsDir or the vbDirectory bit in VBAFileInfo.Attributes.
type FileSystemPatternMutator interface {
	RemoveFiles(pattern string) error
}

// FileSystemDirectoryMutator is an optional capability for VBA directory
// management. Providers must enforce their own path and sandbox policy.
type FileSystemDirectoryMutator interface {
	MakeDir(path string) error
	RemoveDir(path string) error
	ChangeDir(path string) error
}

// FileSystemDriveMutator provides drive-aware operations without exposing host paths.
type FileSystemDriveMutator interface {
	ChangeDrive(drive string) error
	CurrentDirForDrive(drive string) (string, error)
}

// FileSystemAttributeMutator provides VBA SetAttr through the host's metadata
// provider. The provider remains responsible for platform-specific attribute
// semantics and path/sandbox enforcement.
type FileSystemAttributeMutator interface {
	SetAttributes(path string, attributes int32) error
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

func (c *EvaluationContext) filePathIsOpen(path string) bool {
	if c == nil {
		return false
	}
	for _, file := range c.openFiles {
		if file != nil && sameFileSystemPath(c.fileSystem, file.path, path) {
			return true
		}
	}
	return false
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
			if path == "" {
				return runtime.Variant{}, fmt.Errorf("FileLen: pathname must not be empty")
			}
			fs, err := c.requireFileSystem("FileLen")
			if err != nil {
				return runtime.Variant{}, err
			}
			// VBA FileLen is a pre-open snapshot for an already-open file;
			// in particular, Open For Output must not make it report zero.
			for _, file := range c.openFiles {
				if file == nil || !sameFileSystemPath(fs, file.path, path) {
					continue
				}
				if file.fileLenAtOpenValid {
					if file.fileLenAtOpen < 0 || file.fileLenAtOpen > math.MaxInt32 {
						return runtime.Variant{}, fmt.Errorf("FileLen %q: file size exceeds VBA Long range", path)
					}
					return runtime.Long(int32(file.fileLenAtOpen)), nil
				}
				// FileLen is defined as the size immediately before Open. If
				// that snapshot could not be obtained, do not silently replace
				// it with the live (possibly already modified) file length.
				if file.fileLenAtOpenErr != nil {
					return runtime.Variant{}, fmt.Errorf("FileLen %q: pre-open size unavailable: %w", path, file.fileLenAtOpenErr)
				}
			}
			info, err := fs.Stat(path)
			if err != nil {
				return runtime.Variant{}, fmt.Errorf("FileLen %q: %w", path, err)
			}
			if vbaFileInfoIsDir(info) {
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
			if path == "" {
				return runtime.Variant{}, fmt.Errorf("FileDateTime: pathname must not be empty")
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
			if path == "" {
				return runtime.Variant{}, fmt.Errorf("GetAttr: pathname must not be empty")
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
			if vbaFileInfoIsDir(info) {
				attributes |= 16 // vbDirectory
			}
			if attributes < 0 || attributes > math.MaxInt16 {
				return runtime.Variant{}, fmt.Errorf("GetAttr %q: attributes exceed VBA Integer range", path)
			}
			return runtime.Integer(int16(attributes)), nil
		},
		"SetAttr": func(args []runtime.Variant) (runtime.Variant, error) {
			if err := requireBuiltinArity("SetAttr", args, 2, 2); err != nil {
				return runtime.Variant{}, err
			}
			pathname, err := builtinStringArgument("SetAttr", args[0])
			if err != nil {
				return runtime.Variant{}, err
			}
			if pathname == "" {
				return runtime.Variant{}, fmt.Errorf("SetAttr: pathname must not be empty")
			}
			converted, err := runtime.Convert(args[1], runtime.LongKind)
			if err != nil {
				return runtime.Variant{}, fmt.Errorf("SetAttr attributes: %w", err)
			}
			attributeValue, err := converted.Int64()
			if err != nil {
				return runtime.Variant{}, fmt.Errorf("SetAttr attributes: %w", err)
			}
			// VBA exposes ReadOnly, Hidden, System, Archive and the Macintosh-only
			// Alias attribute as SetAttr targets. Volume and Directory are not
			// mutable targets; unknown bits are rejected rather than ignored.
			const mutableAttributes = int64(1 | 2 | 4 | 32 | 64)
			if attributeValue < 0 || attributeValue & ^mutableAttributes != 0 {
				return runtime.Variant{}, fmt.Errorf("SetAttr: invalid attribute mask %d", attributeValue)
			}
			fs, err := c.requireFileSystem("SetAttr")
			if err != nil {
				return runtime.Variant{}, err
			}
			if c.filePathIsOpen(pathname) {
				return runtime.Variant{}, fmt.Errorf("%w: SetAttr cannot change attributes of an open file", ErrFileAlreadyOpen)
			}
			if _, err := fs.Stat(pathname); err != nil {
				return runtime.Variant{}, fmt.Errorf("SetAttr %q: %w", pathname, err)
			}
			provider, ok := fs.(FileSystemAttributeMutator)
			if !ok {
				return runtime.Variant{}, fmt.Errorf("SetAttr: filesystem provider does not support attribute mutation")
			}
			if err := provider.SetAttributes(pathname, int32(attributeValue)); err != nil {
				return runtime.Variant{}, fmt.Errorf("SetAttr %q: %w", pathname, err)
			}
			return runtime.Empty(), nil
		},
		"FileCopy": func(args []runtime.Variant) (runtime.Variant, error) {
			if err := requireBuiltinArity("FileCopy", args, 2, 2); err != nil {
				return runtime.Variant{}, err
			}
			source, err := builtinStringArgument("FileCopy", args[0])
			if err != nil {
				return runtime.Variant{}, err
			}
			destination, err := builtinStringArgument("FileCopy", args[1])
			if err != nil {
				return runtime.Variant{}, err
			}
			if strings.TrimSpace(source) == "" || strings.TrimSpace(destination) == "" {
				return runtime.Variant{}, fmt.Errorf("FileCopy: source and destination paths must not be empty")
			}
			if c.filePathIsOpen(source) || c.filePathIsOpen(destination) {
				return runtime.Variant{}, fmt.Errorf("%w: FileCopy cannot copy an open file", ErrFileAlreadyOpen)
			}
			fs, err := c.requireFileSystem("FileCopy")
			if err != nil {
				return runtime.Variant{}, err
			}
			mutator, ok := fs.(FileSystemMutator)
			if !ok {
				return runtime.Variant{}, fmt.Errorf("FileCopy: filesystem provider does not support file mutation")
			}
			sourceInfo, err := fs.Stat(source)
			if err != nil {
				return runtime.Variant{}, fmt.Errorf("FileCopy source %q: %w", source, err)
			}
			if vbaFileInfoIsDir(sourceInfo) {
				return runtime.Variant{}, fmt.Errorf("FileCopy source %q: path is a directory", source)
			}
			if err := mutator.CopyFile(source, destination); err != nil {
				return runtime.Variant{}, fmt.Errorf("FileCopy %q to %q: %w", source, destination, err)
			}
			return runtime.Empty(), nil
		},
		"Kill": func(args []runtime.Variant) (runtime.Variant, error) {
			if err := requireBuiltinArity("Kill", args, 1, 1); err != nil {
				return runtime.Variant{}, err
			}
			pathname, err := builtinStringArgument("Kill", args[0])
			if err != nil {
				return runtime.Variant{}, err
			}
			if strings.TrimSpace(pathname) == "" {
				return runtime.Variant{}, fmt.Errorf("Kill: pathname must not be empty")
			}
			fs, err := c.requireFileSystem("Kill")
			if err != nil {
				return runtime.Variant{}, err
			}
			if strings.ContainsAny(pathname, "*?") {
				patternMutator, ok := fs.(FileSystemPatternMutator)
				if !ok {
					return runtime.Variant{}, fmt.Errorf("Kill: filesystem provider does not support wildcard deletion")
				}
				if err := patternMutator.RemoveFiles(pathname); err != nil {
					return runtime.Variant{}, fmt.Errorf("Kill %q: %w", pathname, err)
				}
				return runtime.Empty(), nil
			}
			if c.filePathIsOpen(pathname) {
				return runtime.Variant{}, fmt.Errorf("%w: Kill cannot delete an open file", ErrFileAlreadyOpen)
			}
			mutator, ok := fs.(FileSystemMutator)
			if !ok {
				return runtime.Variant{}, fmt.Errorf("Kill: filesystem provider does not support file mutation")
			}
			info, statErr := fs.Stat(pathname)
			if statErr == nil {
				if vbaFileInfoIsDir(info) {
					return runtime.Variant{}, fmt.Errorf("Kill %q: pathname is a directory", pathname)
				}
			} else if !errors.Is(statErr, iofs.ErrNotExist) {
				// Preserve precise provider classifications such as ErrPathNotFound
				// and permission errors. A plain missing-target result is delegated
				// to RemoveFile so the mutation capability can distinguish a missing
				// target from a missing parent component.
				return runtime.Variant{}, fmt.Errorf("Kill %q: %w", pathname, statErr)
			}
			if err := mutator.RemoveFile(pathname); err != nil {
				return runtime.Variant{}, fmt.Errorf("Kill %q: %w", pathname, err)
			}
			return runtime.Empty(), nil
		},
		"MkDir": func(args []runtime.Variant) (runtime.Variant, error) {
			if err := requireBuiltinArity("MkDir", args, 1, 1); err != nil {
				return runtime.Variant{}, err
			}
			pathname, err := builtinStringArgument("MkDir", args[0])
			if err != nil {
				return runtime.Variant{}, err
			}
			if strings.TrimSpace(pathname) == "" {
				return runtime.Variant{}, fmt.Errorf("MkDir: pathname must not be empty")
			}
			fs, err := c.requireFileSystem("MkDir")
			if err != nil {
				return runtime.Variant{}, err
			}
			mutator, ok := fs.(FileSystemDirectoryMutator)
			if !ok {
				return runtime.Variant{}, fmt.Errorf("MkDir: filesystem provider does not support directory mutation")
			}
			if err := mutator.MakeDir(pathname); err != nil {
				return runtime.Variant{}, fmt.Errorf("MkDir %q: %w", pathname, err)
			}
			return runtime.Empty(), nil
		},
		"RmDir": func(args []runtime.Variant) (runtime.Variant, error) {
			if err := requireBuiltinArity("RmDir", args, 1, 1); err != nil {
				return runtime.Variant{}, err
			}
			pathname, err := builtinStringArgument("RmDir", args[0])
			if err != nil {
				return runtime.Variant{}, err
			}
			if strings.TrimSpace(pathname) == "" {
				return runtime.Variant{}, fmt.Errorf("RmDir: pathname must not be empty")
			}
			fs, err := c.requireFileSystem("RmDir")
			if err != nil {
				return runtime.Variant{}, err
			}
			mutator, ok := fs.(FileSystemDirectoryMutator)
			if !ok {
				return runtime.Variant{}, fmt.Errorf("RmDir: filesystem provider does not support directory mutation")
			}
			info, err := fs.Stat(pathname)
			if err != nil {
				if errors.Is(err, iofs.ErrNotExist) {
					err = errors.Join(ErrPathNotFound, err)
				}
				return runtime.Variant{}, fmt.Errorf("RmDir %q: %w", pathname, err)
			}
			if !vbaFileInfoIsDir(info) {
				return runtime.Variant{}, fmt.Errorf("RmDir %q: path is not a directory", pathname)
			}
			if err := mutator.RemoveDir(pathname); err != nil {
				return runtime.Variant{}, fmt.Errorf("RmDir %q: %w", pathname, err)
			}
			return runtime.Empty(), nil
		},
		"ChDir": func(args []runtime.Variant) (runtime.Variant, error) {
			if err := requireBuiltinArity("ChDir", args, 1, 1); err != nil {
				return runtime.Variant{}, err
			}
			pathname, err := builtinStringArgument("ChDir", args[0])
			if err != nil {
				return runtime.Variant{}, err
			}
			if strings.TrimSpace(pathname) == "" {
				return runtime.Variant{}, fmt.Errorf("ChDir: pathname must not be empty")
			}
			fs, err := c.requireFileSystem("ChDir")
			if err != nil {
				return runtime.Variant{}, err
			}
			mutator, ok := fs.(FileSystemDirectoryMutator)
			if !ok {
				return runtime.Variant{}, fmt.Errorf("ChDir: filesystem provider does not support directory mutation")
			}
			info, err := fs.Stat(pathname)
			if err != nil {
				if errors.Is(err, iofs.ErrNotExist) {
					err = errors.Join(ErrPathNotFound, err)
				}
				return runtime.Variant{}, fmt.Errorf("ChDir %q: %w", pathname, err)
			}
			if !vbaFileInfoIsDir(info) {
				return runtime.Variant{}, fmt.Errorf("ChDir %q: path is not a directory", pathname)
			}
			if err := mutator.ChangeDir(pathname); err != nil {
				return runtime.Variant{}, fmt.Errorf("ChDir %q: %w", pathname, err)
			}
			return runtime.Empty(), nil
		},
		"ChDrive": func(args []runtime.Variant) (runtime.Variant, error) {
			if err := requireBuiltinArity("ChDrive", args, 1, 1); err != nil { return runtime.Variant{}, err }
			drive, err := builtinStringArgument("ChDrive", args[0]); if err != nil { return runtime.Variant{}, err }
			drive, err = normalizeVBADrive("ChDrive", drive); if err != nil { return runtime.Variant{}, err }
			fs, err := c.requireFileSystem("ChDrive"); if err != nil { return runtime.Variant{}, err }
			provider, ok := fs.(FileSystemDriveMutator); if !ok { return runtime.Variant{}, fmt.Errorf("ChDrive: filesystem provider does not support drive selection") }
			if err := provider.ChangeDrive(drive); err != nil { return runtime.Variant{}, fmt.Errorf("ChDrive %q: %w", drive, err) }
			return runtime.Empty(), nil
		},
		"CurDir": func(args []runtime.Variant) (runtime.Variant, error) {
			if err := requireBuiltinArity("CurDir", args, 0, 1); err != nil {
				return runtime.Variant{}, err
			}
			var requestedDrive string
			var err error
			if len(args) == 1 {
					requestedDrive, err = builtinStringArgument("CurDir", args[0])
				if err != nil {
					return runtime.Variant{}, err
				}
				if strings.TrimSpace(requestedDrive) != "" {
					requestedDrive, err = normalizeVBADrive("CurDir", requestedDrive)
					if err != nil {
						return runtime.Variant{}, err
					}
				}
			}
			fs, err := c.requireFileSystem("CurDir")
			if err != nil {
				return runtime.Variant{}, err
			}
			var current string
			if requestedDrive != "" {
				provider, ok := fs.(FileSystemDriveMutator)
				if !ok {
					return runtime.Variant{}, fmt.Errorf("CurDir: filesystem provider does not support drive-qualified current directories")
				}
				current, err = provider.CurrentDirForDrive(requestedDrive)
			} else {
				current, err = fs.CurrentDir()
			}
			if err != nil {
				return runtime.Variant{}, fmt.Errorf("CurDir: %w", err)
			}
			return runtime.String(current), nil
		},
	}
	for name, function := range functions {
		if err := c.RegisterBuiltinFunction(name, function); err != nil {
			return err
		}
	}
	return nil
}

// normalizeVBADrive accepts "C" and "C:" and passes an uppercase letter to providers.
func normalizeVBADrive(function, value string) (string, error) {
	value = strings.TrimSpace(value)
	if len(value) == 2 && value[1] == ':' {
		value = value[:1]
	}
	if len(value) != 1 || ((value[0] < 'A' || value[0] > 'Z') && (value[0] < 'a' || value[0] > 'z')) {
		return "", fmt.Errorf("%s: drive must be a single letter, optionally followed by a colon", function)
	}
	return strings.ToUpper(value), nil
}
