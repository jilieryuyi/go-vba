package interpreter

import (
	"fmt"
	"reflect"
	"strconv"
	"strings"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/token"
)

// VBAUDTLayoutProfile describes target ABI alignment. It deliberately contains
// no defaults: callers must provide the alignment for every field kind used.
// This prevents the interpreter from presenting a guessed host ABI as VBA ABI.
type VBAUDTLayoutProfile struct {
	FieldAlignment       map[runtime.Kind]int
	StructAlignment      int
	FixedStringEncoding  string
}

// BuildVBAUDTLayout resolves a declared UDT in a module and calculates an
// explicit layout using the supplied ABI profile. The resolver supports fixed-width scalars,
// literal-bound fixed arrays (including String*n elements), explicitly ASCII fixed Strings,
// and nested UDTs. It rejects expressions
// that require evaluating module constants or target-specific ABI guesses.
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
		if !isVBAUDTProfileFieldKind(kind) {
			return VBAUDTLayout{}, fmt.Errorf("VBA UDT layout profile: %s is not a supported scalar or fixed String field kind", kind)
		}
		if alignment < 1 || alignment > 16 || alignment&(alignment-1) != 0 {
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
			if field.Type == nil || field.Type.IsVariant || field.Type.IsObject {
				return VBAUDTLayout{}, 0, fmt.Errorf("VBA UDT %s.%s: Variant/Object or missing field type has no supported fixed layout", declaration.Name, field.Name)
			}
			fieldType := strings.TrimSpace(field.Type.Name)

			var fieldLayout VBAUDTFieldLayout
			var alignment int
			if strings.EqualFold(fieldType, "String") {
				length, ok := literalInteger(field.Type.FixedLength)
				if !ok || length < 1 || length > maxVBAUDTFixedStringLength {
					return VBAUDTLayout{}, 0, fmt.Errorf("VBA UDT %s.%s: fixed String length must be an integer literal from 1 through %d", declaration.Name, field.Name, maxVBAUDTFixedStringLength)
				}
				if profile.FixedStringEncoding != "ASCII" {
					return VBAUDTLayout{}, 0, fmt.Errorf("VBA UDT layout profile: fixed String requires explicit supported encoding ASCII")
				}
				alignment = profile.FieldAlignment[runtime.StringKind]
				if alignment == 0 {
					return VBAUDTLayout{}, 0, fmt.Errorf("VBA UDT layout profile: missing alignment for String field %s.%s", declaration.Name, field.Name)
				}
				if field.IsArray || len(field.Dimensions) != 0 {
					bounds := make([]runtime.ArrayBound, 0, len(field.Dimensions))
					for _, dimension := range field.Dimensions {
						if dimension == nil {
							return VBAUDTLayout{}, 0, fmt.Errorf("VBA UDT %s.%s: nil array bound", declaration.Name, field.Name)
						}
						upper, valid := literalInteger(dimension.Upper)
						if !valid {
							return VBAUDTLayout{}, 0, fmt.Errorf("VBA UDT %s.%s: array upper bound must be an integer literal", declaration.Name, field.Name)
						}
						lower := int64(0)
						if dimension.Lower != nil {
							lower, valid = literalInteger(dimension.Lower)
							if !valid {
								return VBAUDTLayout{}, 0, fmt.Errorf("VBA UDT %s.%s: array lower bound must be an integer literal", declaration.Name, field.Name)
							}
						}
						bounds = append(bounds, runtime.ArrayBound{Lower: lower, Upper: upper})
					}
					if len(bounds) == 0 {
						return VBAUDTLayout{}, 0, fmt.Errorf("VBA UDT %s.%s: array declaration has no dimensions", declaration.Name, field.Name)
					}
					fieldLayout = VBAUDTFieldLayout{
						Name: field.Name, Kind: runtime.ArrayKind, ElementKind: runtime.StringKind,
						ElementSize: int(length), Encoding: "ASCII", ArrayBounds: bounds,
					}
				} else {
					fieldLayout = VBAUDTFieldLayout{Name: field.Name, Kind: runtime.StringKind, Size: int(length), Encoding: "ASCII"}
				}
			} else if kind, intrinsic := vbaUDTIntrinsicKind(fieldType); intrinsic || moduleDeclaresEnum(module.module, fieldType) {
				enumName, enumIdentity := "", ""
				if !intrinsic {
					kind = runtime.LongKind
					enumDecl := moduleEnumDeclaration(module.module, fieldType)
					enumName = enumDecl.Name
					enumIdentity = normalizeIdentifier(moduleName) + "." + normalizeIdentifier(enumName)
					projectID := strings.TrimSpace(module.projectIdentity)
					if projectID == "" { projectID = strings.TrimSpace(c.projectIdentity) }
					if projectID != "" { enumIdentity = projectID + "." + enumIdentity }
				}
				alignment = profile.FieldAlignment[kind]
				if alignment == 0 {
					return VBAUDTLayout{}, 0, fmt.Errorf("VBA UDT layout profile: missing alignment for %s field %s.%s", kind, declaration.Name, field.Name)
				}
				if len(field.Dimensions) != 0 || field.IsArray {
					bounds := make([]runtime.ArrayBound, 0, len(field.Dimensions))
					for _, dimension := range field.Dimensions {
						if dimension == nil {
							return VBAUDTLayout{}, 0, fmt.Errorf("VBA UDT %s.%s: nil array bound", declaration.Name, field.Name)
						}
						upper, ok := literalInteger(dimension.Upper)
						if !ok {
							return VBAUDTLayout{}, 0, fmt.Errorf("VBA UDT %s.%s: array upper bound must be an integer literal", declaration.Name, field.Name)
						}
						lower := int64(0)
						if dimension.Lower != nil {
							var valid bool
							lower, valid = literalInteger(dimension.Lower)
							if !valid {
								return VBAUDTLayout{}, 0, fmt.Errorf("VBA UDT %s.%s: array lower bound must be an integer literal", declaration.Name, field.Name)
							}
						}
						bounds = append(bounds, runtime.ArrayBound{Lower: lower, Upper: upper})
					}
					if len(bounds) == 0 {
						return VBAUDTLayout{}, 0, fmt.Errorf("VBA UDT %s.%s: array declaration has no dimensions", declaration.Name, field.Name)
					}
					fieldLayout = VBAUDTFieldLayout{Name: field.Name, Kind: runtime.ArrayKind, ElementKind: kind, ArrayBounds: bounds, ElementEnumTypeName: enumName, ElementEnumTypeIdentity: enumIdentity}
				} else {
					fieldLayout = VBAUDTFieldLayout{Name: field.Name, Kind: kind, EnumTypeName: enumName, EnumTypeIdentity: enumIdentity}
				}
			} else {
				nested, nestedAlignment, err := resolve(fieldType)
				if err != nil {
					return VBAUDTLayout{}, 0, fmt.Errorf("VBA UDT %s.%s: %w", declaration.Name, field.Name, err)
				}
				alignment = nestedAlignment
				if field.IsArray || len(field.Dimensions) != 0 {
					bounds := make([]runtime.ArrayBound, 0, len(field.Dimensions))
					for _, dimension := range field.Dimensions {
						if dimension == nil {
							return VBAUDTLayout{}, 0, fmt.Errorf("VBA UDT %s.%s: nil array bound", declaration.Name, field.Name)
						}
						upper, ok := literalInteger(dimension.Upper)
						if !ok {
							return VBAUDTLayout{}, 0, fmt.Errorf("VBA UDT %s.%s: array upper bound must be an integer literal", declaration.Name, field.Name)
						}
						lower := int64(0)
						if dimension.Lower != nil {
							var valid bool
							lower, valid = literalInteger(dimension.Lower)
							if !valid {
								return VBAUDTLayout{}, 0, fmt.Errorf("VBA UDT %s.%s: array lower bound must be an integer literal", declaration.Name, field.Name)
							}
						}
						bounds = append(bounds, runtime.ArrayBound{Lower: lower, Upper: upper})
					}
					if len(bounds) == 0 {
						return VBAUDTLayout{}, 0, fmt.Errorf("VBA UDT %s.%s: array declaration has no dimensions", declaration.Name, field.Name)
					}
					fieldLayout = VBAUDTFieldLayout{Name: field.Name, Kind: runtime.ArrayKind, ElementKind: runtime.UserDefinedKind, ArrayElementNested: &nested, ArrayBounds: bounds}
				} else {
					fieldLayout = VBAUDTFieldLayout{Name: field.Name, Kind: runtime.UserDefinedKind, Nested: &nested}
				}
			}
			if alignment > maxAlignment {
				maxAlignment = alignment
			}
			offset = alignVBAUDTOffset(offset, alignment)
			fieldLayout.Offset = offset
			if fieldLayout.Nested != nil {
				fieldLayout.Size = fieldLayout.Nested.Size
			} else if fieldLayout.Kind == runtime.ArrayKind {
				temporary, err := NewVBAUDTLayout(declaration.Name, []VBAUDTFieldLayout{{
					Name: field.Name, Kind: fieldLayout.Kind, ElementKind: fieldLayout.ElementKind,
					ElementSize: fieldLayout.ElementSize, Encoding: fieldLayout.Encoding,
					ArrayElementNested: fieldLayout.ArrayElementNested, ArrayBounds: fieldLayout.ArrayBounds,
				}})
				if err != nil {
					return VBAUDTLayout{}, 0, fmt.Errorf("VBA UDT %s.%s: %w", declaration.Name, field.Name, err)
				}
				fieldLayout.Size = temporary.Size
			} else if fieldLayout.Kind != runtime.StringKind {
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
		layout.TypeIdentity = module.udtIdentities[key]
		if layout.TypeIdentity == "" {
			return VBAUDTLayout{}, 0, fmt.Errorf("VBA UDT layout resolver: declaration identity for %s.%s is unavailable", moduleRuntimeName(module), declaration.Name)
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


func literalInteger(expression ast.Expression) (int64, bool) {
	switch value := expression.(type) {
	case *ast.LiteralExpression:
		if value.Token.Kind != token.IntegerLiteral {
			return 0, false
		}
		raw := strings.TrimSpace(value.Token.Lexeme)
		if raw == "" {
			return 0, false
		}
		if strings.ContainsAny(raw, "&HhOo") {
			base := 10
			if len(raw) > 2 && raw[0] == '&' && (raw[1] == 'H' || raw[1] == 'h') {
				base, raw = 16, raw[2:]
			} else if len(raw) > 2 && raw[0] == '&' && (raw[1] == 'O' || raw[1] == 'o') {
				base, raw = 8, raw[2:]
			}
			raw = strings.TrimRight(raw, "%&^")
			n, err := strconv.ParseInt(raw, base, 64)
			return n, err == nil
		}
		raw = strings.TrimRight(raw, "%&^")
		n, err := strconv.ParseInt(raw, 10, 64)
		return n, err == nil
	case *ast.UnaryExpression:
		if value.Operator.Kind != token.Minus {
			return 0, false
		}
		n, ok := literalInteger(value.Operand)
		if !ok || n == -1<<63 {
			return 0, false
		}
		return -n, true
	case *ast.ParenthesizedExpression:
		return literalInteger(value.Inner)
	default:
		return 0, false
	}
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



// isVBAUDTProfileFieldKind restricts profile keys to field kinds for which
// this interpreter has an explicit fixed-width record representation.
func isVBAUDTProfileFieldKind(kind runtime.Kind) bool {
	if kind == runtime.StringKind {
		return true
	}
	_, err := vbaFileValueSize(kind)
	return err == nil
}

// moduleDeclaresEnum reports whether a name resolves to an Enum declared in
// the module whose UDT layout is being built.
func moduleEnumDeclaration(module *ast.Module, name string) *ast.EnumDeclaration {
	if module == nil { return nil }
	for _, declaration := range module.Declarations {
		enum, ok := declaration.(*ast.EnumDeclaration)
		if ok && enum != nil && strings.EqualFold(enum.Name, name) { return enum }
	}
	return nil
}

func moduleDeclaresEnum(module *ast.Module, name string) bool {
	return moduleEnumDeclaration(module, name) != nil
}

// BuildVBAUDTStreamLayout resolves a UDT declaration into the declaration-ordered
// file representation. It deliberately does not apply host ABI alignment;
// Random/Binary UDT members are serialized consecutively.
func (c *EvaluationContext) BuildVBAUDTStreamLayout(moduleName, typeName string) (VBAUDTStreamLayout, error) {
	if c == nil {
		return VBAUDTStreamLayout{}, fmt.Errorf("VBA UDT stream resolver: nil evaluation context")
	}
	module := c.modules[normalizeIdentifier(moduleName)]
	if module == nil {
		return VBAUDTStreamLayout{}, fmt.Errorf("VBA UDT stream resolver: unknown module %q", moduleName)
	}
	active := make(map[string]bool)
	var resolve func(string) (VBAUDTStreamLayout, error)
	resolve = func(name string) (VBAUDTStreamLayout, error) {
		key := normalizeIdentifier(name)
		declaration := module.userTypes[key]
		if declaration == nil {
			return VBAUDTStreamLayout{}, fmt.Errorf("VBA UDT stream %s: type %q is not visible in module %s", typeName, name, moduleName)
		}
		identity := module.udtIdentities[key]
		if identity == "" {
			return VBAUDTStreamLayout{}, fmt.Errorf("VBA UDT stream resolver: declaration identity for %s.%s is unavailable", moduleRuntimeName(module), declaration.Name)
		}
		if active[identity] {
			return VBAUDTStreamLayout{}, fmt.Errorf("VBA UDT stream %s: recursive by-value declaration %s", typeName, identity)
		}
		active[identity] = true
		defer delete(active, identity)

		fields := make([]VBAUDTStreamField, 0, len(declaration.Fields))
		for _, field := range declaration.Fields {
			if field == nil || strings.TrimSpace(field.Name) == "" || field.Type == nil {
				return VBAUDTStreamLayout{}, fmt.Errorf("VBA UDT stream %s: invalid field declaration", declaration.Name)
			}
			fieldType := strings.TrimSpace(field.Type.Name)
			if field.Type.IsObject {
				return VBAUDTStreamLayout{}, fmt.Errorf("VBA UDT stream %s.%s: Object members have no supported file representation", declaration.Name, field.Name)
			}
			if field.Type.IsVariant || strings.EqualFold(fieldType, "Variant") {
				if field.IsArray || len(field.Dimensions) != 0 {
					member := VBAUDTStreamField{Name: field.Name, Kind: runtime.ArrayKind, ElementKind: runtime.EmptyKind}
					if len(field.Dimensions) == 0 {
						// An array declaration without explicit bounds is a dynamic
						// Variant array. Its elements carry individual Variant
						// descriptors in the stream representation.
						member.DynamicArray = true
					} else {
						// Explicit bounds describe a fixed Variant array. Keep
						// declaration-time bounds so the stream decoder can validate
						// the encoded descriptor before decoding any elements.
						member.FixedArray = true
						member.ArrayBounds = make([]runtime.ArrayBound, 0, len(field.Dimensions))
						for _, dimension := range field.Dimensions {
							if dimension == nil {
								return VBAUDTStreamLayout{}, fmt.Errorf("VBA UDT stream %s.%s: nil array bound", declaration.Name, field.Name)
							}
							upper, valid := literalInteger(dimension.Upper)
							if !valid {
								return VBAUDTStreamLayout{}, fmt.Errorf("VBA UDT stream %s.%s: array upper bound must be an integer literal", declaration.Name, field.Name)
							}
							lower := int64(0)
							if dimension.Lower != nil {
								lower, valid = literalInteger(dimension.Lower)
								if !valid {
									return VBAUDTStreamLayout{}, fmt.Errorf("VBA UDT stream %s.%s: array lower bound must be an integer literal", declaration.Name, field.Name)
								}
							}
							member.ArrayBounds = append(member.ArrayBounds, runtime.ArrayBound{Lower: lower, Upper: upper})
						}
					}
					fields = append(fields, member)
					continue
				}
				fields = append(fields, VBAUDTStreamField{Name: field.Name, Variant: true})
				continue
			}

			var member VBAUDTStreamField
			if strings.EqualFold(fieldType, "String") {
				width, ok := literalInteger(field.Type.FixedLength)
				if !ok || width < 1 || width > maxVBAUDTFixedStringLength {
					return VBAUDTStreamLayout{}, fmt.Errorf("VBA UDT stream %s.%s: String members require a fixed integer width from 1 through %d", declaration.Name, field.Name, maxVBAUDTFixedStringLength)
				}
				member = VBAUDTStreamField{Name: field.Name, Kind: runtime.StringKind, FixedStringSize: int(width), Encoding: "ANSI"}
			} else {
				kind, intrinsic := vbaUDTIntrinsicKind(fieldType)
				enumName, enumID := "", ""
				if !intrinsic && moduleDeclaresEnum(module.module, fieldType) {
					kind = runtime.LongKind
					enumDecl := moduleEnumDeclaration(module.module, fieldType)
					enumName = enumDecl.Name
					enumID = identity
					projectID := strings.TrimSpace(module.projectIdentity)
					if projectID == "" {
						projectID = strings.TrimSpace(c.projectIdentity)
					}
					enumID = projectID + "." + normalizeIdentifier(moduleName) + "." + normalizeIdentifier(enumName)
				} else if !intrinsic {
					nested, err := resolve(fieldType)
					if err != nil {
						return VBAUDTStreamLayout{}, fmt.Errorf("VBA UDT stream %s.%s: %w", declaration.Name, field.Name, err)
					}
					member = VBAUDTStreamField{Name: field.Name, Kind: runtime.UserDefinedKind, Nested: &nested}
				} else {
					member = VBAUDTStreamField{Name: field.Name, Kind: kind}
				}
				if enumName != "" {
					member = VBAUDTStreamField{Name: field.Name, Kind: runtime.LongKind, EnumName: enumName, EnumID: enumID}
				}
			}

			if field.IsArray || len(field.Dimensions) != 0 {
				if len(field.Dimensions) == 0 {
					if member.Kind == runtime.UserDefinedKind {
						member = VBAUDTStreamField{Name: field.Name, Kind: runtime.ArrayKind, DynamicArray: true, ElementKind: runtime.UserDefinedKind, ElementNested: member.Nested}
					} else {
						member = VBAUDTStreamField{Name: field.Name, Kind: runtime.ArrayKind, DynamicArray: true, ElementKind: member.Kind, ElementSize: member.FixedStringSize, Encoding: member.Encoding}
					}
				} else {
					bounds := make([]runtime.ArrayBound, 0, len(field.Dimensions))
					for _, dimension := range field.Dimensions {
						if dimension == nil {
							return VBAUDTStreamLayout{}, fmt.Errorf("VBA UDT stream %s.%s: nil array bound", declaration.Name, field.Name)
						}
						upper, ok := literalInteger(dimension.Upper)
						if !ok {
							return VBAUDTStreamLayout{}, fmt.Errorf("VBA UDT stream %s.%s: array upper bound must be an integer literal", declaration.Name, field.Name)
						}
						lower := int64(0)
						if dimension.Lower != nil {
							var valid bool
							lower, valid = literalInteger(dimension.Lower)
							if !valid {
								return VBAUDTStreamLayout{}, fmt.Errorf("VBA UDT stream %s.%s: array lower bound must be an integer literal", declaration.Name, field.Name)
							}
						}
						bounds = append(bounds, runtime.ArrayBound{Lower: lower, Upper: upper})
					}
					if len(bounds) == 0 {
						return VBAUDTStreamLayout{}, fmt.Errorf("VBA UDT stream %s.%s: fixed array has no dimensions", declaration.Name, field.Name)
					}
					if member.Kind == runtime.UserDefinedKind {
						member = VBAUDTStreamField{Name: field.Name, Kind: runtime.ArrayKind, FixedArray: true, ArrayBounds: bounds, ElementKind: runtime.UserDefinedKind, ElementNested: member.Nested}
					} else {
						member = VBAUDTStreamField{Name: field.Name, Kind: runtime.ArrayKind, FixedArray: true, ArrayBounds: bounds, ElementKind: member.Kind, ElementSize: member.FixedStringSize, Encoding: member.Encoding, ElementEnumName: member.EnumName, ElementEnumID: member.EnumID}
					}
				}
			}
			fields = append(fields, member)
		}
		layout, err := NewVBAUDTStreamLayout(declaration.Name, fields)
		if err != nil {
			return VBAUDTStreamLayout{}, err
		}
		layout.TypeIdentity = identity
		return layout, nil
	}
	return resolve(typeName)
}


// RegisterVBAUDTStreamLayout installs a declaration-ordered stream layout only
// when its canonical declaration identity belongs to this evaluation context.
// It is separate from RegisterVBAUDTLayout and never changes fixed ABI layouts.
func (c *EvaluationContext) RegisterVBAUDTStreamLayout(layout VBAUDTStreamLayout) error {
	if c == nil {
		return fmt.Errorf("VBA UDT stream layout: nil evaluation context")
	}
	identity := strings.TrimSpace(layout.TypeIdentity)
	if identity == "" {
		return fmt.Errorf("VBA UDT stream layout %s: declaration identity is required", layout.Name)
	}
	validated, err := NewVBAUDTStreamLayout(layout.Name, layout.Fields)
	if err != nil {
		return err
	}
	validated.TypeIdentity = identity
	var declaration *ast.UserTypeDeclaration
	var declarationModule *moduleRuntime
	for _, module := range c.modules {
		if module == nil {
			continue
		}
		for key, registeredIdentity := range module.udtIdentities {
			if registeredIdentity == identity {
				declaration = module.userTypes[key]
				declarationModule = module
				break
			}
		}
		if declaration != nil {
			break
		}
	}
	if declaration == nil || declarationModule == nil {
		return fmt.Errorf("VBA UDT stream layout %s: declaration identity %q is not registered in this context", layout.Name, identity)
	}
	expected, err := c.BuildVBAUDTStreamLayout(moduleRuntimeName(declarationModule), declaration.Name)
	if err != nil {
		return fmt.Errorf("VBA UDT stream layout %s: resolve declaration before registration: %w", layout.Name, err)
	}
	if !strings.EqualFold(declaration.Name, validated.Name) || len(declaration.Fields) != len(validated.Fields) ||
		!reflect.DeepEqual(validated.Fields, expected.Fields) {
		return fmt.Errorf("VBA UDT stream layout %s does not match declaration-derived field shape for %s", validated.Name, declaration.Name)
	}
	for i, field := range validated.Fields {
		declared := declaration.Fields[i]
		if declared == nil || !strings.EqualFold(strings.TrimSpace(declared.Name), field.Name) {
			return fmt.Errorf("VBA UDT stream layout %s: field %d does not match declaration order", validated.Name, i+1)
		}
	}
	if c.udtStreamLayouts == nil {
		c.udtStreamLayouts = make(map[string]VBAUDTStreamLayout)
	}
	if existing, ok := c.udtStreamLayouts[identity]; ok {
		if !strings.EqualFold(existing.Name, validated.Name) || !reflect.DeepEqual(existing.Fields, validated.Fields) {
			return fmt.Errorf("VBA UDT stream layout identity collision for %q", identity)
		}
	}
	snapshot, err := cloneVBAUDTStreamLayout(&validated, make(map[*VBAUDTStreamLayout]bool))
	if err != nil {
		return err
	}
	c.udtStreamLayouts[identity] = snapshot
	return nil
}

// registeredVBAUDTStreamLayout returns an isolated snapshot keyed by canonical
// UDT declaration identity, never by the potentially ambiguous display name.
func (c *EvaluationContext) registeredVBAUDTStreamLayout(identity string) (VBAUDTStreamLayout, bool) {
	if c == nil {
		return VBAUDTStreamLayout{}, false
	}
	layout, ok := c.udtStreamLayouts[strings.TrimSpace(identity)]
	if !ok {
		return VBAUDTStreamLayout{}, false
	}
	cloned, err := cloneVBAUDTStreamLayout(&layout, make(map[*VBAUDTStreamLayout]bool))
	if err != nil {
		return VBAUDTStreamLayout{}, false
	}
	return cloned, true
}
