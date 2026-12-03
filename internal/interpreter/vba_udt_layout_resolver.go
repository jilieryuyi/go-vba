package interpreter

import (
	"fmt"
	"strings"

	"github.com/jilieryuyi/go-vba/internal/runtime"
)

// VBAUDTLayoutProfile describes target ABI alignment. It deliberately contains
// no defaults: callers must provide the alignment for every field kind used.
// This prevents the interpreter from presenting a guessed host ABI as VBA ABI.
type VBAUDTLayoutProfile struct {
	FieldAlignment map[runtime.Kind]int
	StructAlignment int
}

// BuildVBAUDTLayout resolves a declared UDT in a module and calculates an
// explicit layout using the supplied ABI profile. The current safe subset is
// fixed-width intrinsic scalars and nested UDTs. Arrays and fixed Strings are
// rejected until the AST carries their complete storage metadata.
func (c *EvaluationContext) BuildVBAUDTLayout(moduleName, typeName string, profile VBAUDTLayoutProfile) (VBAUDTLayout, error) {
	if c == nil {
		return VBAUDTLayout{}, fmt.Errorf("VBA UDT layout resolver: nil evaluation context")
	}
	module := c.modules[normalizeIdentifier(moduleName)]
	if module == nil {
		return VBAUDTLayout{}, fmt.Errorf("VBA UDT layout resolver: unknown module %q", moduleName)
	}
	if profile.StructAlignment < 1 || profile.StructAlignment > 16 {
		return VBAUDTLayout{}, fmt.Errorf("VBA UDT layout profile: StructAlignment must be between 1 and 16")
	}
	for kind, alignment := range profile.FieldAlignment {
		if kind == runtime.EmptyKind || alignment < 1 || alignment > 16 || alignment&(alignment-1) != 0 {
			return VBAUDTLayout{}, fmt.Errorf("VBA UDT layout profile: alignment for %s must be a power of two from 1 through 16 (got %d)", kind, alignment)
		}
	}
	if profile.StructAlignment&(profile.StructAlignment-1) != 0 {
		return VBAUDTLayout{}, fmt.Errorf("VBA UDT layout profile: StructAlignment must be a power of two from 1 through 16")
	}
	active := make(map[string]bool)
	var resolve func(string) (VBAUDTLayout, int, error)
	resolve = func(name string) (VBAUDTLayout, int, error) {
		key := normalizeIdentifier(name)
		declaration := module.userTypes[key]
		if declaration == nil {
			return VBAUDTLayout{}, 0, fmt.Errorf("VBA UDT %s: type %q is not visible in module %s", typeName, name, moduleName)
		}
		identity := normalizeIdentifier(moduleName) + "." + key
		if active[identity] {
			return VBAUDTLayout{}, 0, fmt.Errorf("VBA UDT %s: recursive by-value declaration %s", typeName, identity)
		}
		active[identity] = true
		defer delete(active, identity)

		fields := make([]VBAUDTFieldLayout, 0, len(declaration.Fields))
		offset := 0
		maxAlignment := 1
		for _, field := range declaration.Fields {
			if field == nil || strings.TrimSpace(field.Name) == "" {
				return VBAUDTLayout{}, 0, fmt.Errorf("VBA UDT %s: invalid field declaration", declaration.Name)
			}
			if field.IsArray || len(field.Dimensions) != 0 {
				return VBAUDTLayout{}, 0, fmt.Errorf("VBA UDT %s.%s: automatic layout does not support array fields until constant bounds are resolved", declaration.Name, field.Name)
			}
			if field.Type == nil || field.Type.IsVariant || field.Type.IsObject {
				return VBAUDTLayout{}, 0, fmt.Errorf("VBA UDT %s.%s: Variant/Object or missing field type has no supported fixed layout", declaration.Name, field.Name)
			}
			fieldType := strings.TrimSpace(field.Type.Name)
			if fieldType == "" || strings.EqualFold(fieldType, "String") {
				return VBAUDTLayout{}, 0, fmt.Errorf("VBA UDT %s.%s: String requires explicit fixed-width metadata; automatic layout is unavailable", declaration.Name, field.Name)
			}

			var fieldLayout VBAUDTFieldLayout
			var alignment int
			if kind, intrinsic := vbaUDTIntrinsicKind(fieldType); intrinsic {
				alignment = profile.FieldAlignment[kind]
				if alignment == 0 {
					return VBAUDTLayout{}, 0, fmt.Errorf("VBA UDT layout profile: missing alignment for %s field %s.%s", kind, declaration.Name, field.Name)
				}
				fieldLayout = VBAUDTFieldLayout{Name: field.Name, Kind: kind}
			} else {
				nested, nestedAlignment, err := resolve(fieldType)
				if err != nil {
					return VBAUDTLayout{}, 0, fmt.Errorf("VBA UDT %s.%s: %w", declaration.Name, field.Name, err)
				}
				alignment = nestedAlignment
				fieldLayout = VBAUDTFieldLayout{Name: field.Name, Kind: runtime.UserDefinedKind, Nested: &nested}
			}
			if alignment > maxAlignment {
				maxAlignment = alignment
			}
			offset = alignVBAUDTOffset(offset, alignment)
			fieldLayout.Offset = offset
			if fieldLayout.Nested != nil {
				fieldLayout.Size = fieldLayout.Nested.Size
			} else {
				width, err := vbaFileValueSize(fieldLayout.Kind)
				if err != nil {
					return VBAUDTLayout{}, 0, fmt.Errorf("VBA UDT %s.%s: %w", declaration.Name, field.Name, err)
				}
				fieldLayout.Size = width
			}
			if fieldLayout.Size > (1<<24)-offset {
				return VBAUDTLayout{}, 0, fmt.Errorf("VBA UDT %s: record exceeds the 16 MiB layout limit", declaration.Name)
			}
			offset += fieldLayout.Size
			fields = append(fields, fieldLayout)
		}
		structAlignment := profile.StructAlignment
		if maxAlignment < structAlignment {
			// The target profile may impose a larger aggregate alignment.
		} else {
			structAlignment = maxAlignment
		}
		size := alignVBAUDTOffset(offset, structAlignment)
		if size > 1<<24 {
			return VBAUDTLayout{}, 0, fmt.Errorf("VBA UDT %s: aligned record size %d exceeds the 16 MiB layout limit", declaration.Name, size)
		}
		layout, err := NewVBAUDTLayout(declaration.Name, fields)
		if err != nil {
			return VBAUDTLayout{}, 0, err
		}
		// NewVBAUDTLayout computes the last occupied byte. Preserve trailing
		// aggregate padding mandated by the profile.
		if size > layout.Size {
			layout.Size = size
		}
		return layout, structAlignment, nil
	}
	layout, _, err := resolve(typeName)
	if err != nil {
		return VBAUDTLayout{}, err
	}
	return layout, nil
}

func alignVBAUDTOffset(offset, alignment int) int {
	if alignment <= 1 {
		return offset
	}
	remainder := offset % alignment
	if remainder == 0 {
		return offset
	}
	return offset + alignment - remainder
}

// VBAUDTScalarAlignmentProfile is a convenience constructor only; callers
// still choose the actual ABI values and aggregate alignment explicitly.
func VBAUDTScalarAlignmentProfile(structAlignment int, alignments map[runtime.Kind]int) VBAUDTLayoutProfile {
	copied := make(map[runtime.Kind]int, len(alignments))
	for kind, alignment := range alignments {
		copied[kind] = alignment
	}
	return VBAUDTLayoutProfile{FieldAlignment: copied, StructAlignment: structAlignment}
}

