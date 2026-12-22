package semantic

import (
	"errors"
	"fmt"
	"strconv"
	"strings"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/token"
	"github.com/jilieryuyi/go-vba/internal/typelib"
)

// TypeKind identifies the language-level category of a resolved VBA type.
type TypeKind uint8

const (
	InvalidType TypeKind = iota
	IntrinsicType
	VariantType
	ObjectType
	EnumType
	UserDefinedType
	ClassInstanceType
	ExternalLibraryType
)

// ResolvedType is a stable semantic description of a VBA type reference.
// It deliberately contains no Office/runtime object implementation.
// TypeIdentity is the canonical identity of a resolved VBA type.
// Project declarations are keyed by project/module/name; imported Automation
// types use the declaring Type Library's GUID-qualified identity.
type TypeIdentity struct {
	Kind            TypeKind
	ProjectIdentity string
	ModuleName      string
	Name            string
	ExternalKey     string
}

// Key returns a deterministic, case-insensitive identity key.
func (i TypeIdentity) Key() string {
	if i.ExternalKey != "" {
		return "external|" + i.ExternalKey
	}
	return fmt.Sprintf("%d|%s|%s|%s",
		i.Kind,
		strings.ToLower(strings.TrimSpace(i.ProjectIdentity)),
		normalizeName(i.ModuleName),
		normalizeName(i.Name),
	)
}

type ResolvedType struct {
	Name            string
	Kind            TypeKind
	Symbol          *Symbol
	ProjectIdentity string
	ModuleName      string
	ExternalLibrary *typelib.Library
	ExternalType    *typelib.Type
}

var ErrInvalidTypeIdentity = errors.New("invalid resolved type identity")

// Identity returns the canonical identity of this resolved type.
func (t ResolvedType) Identity() TypeIdentity {
	identity := TypeIdentity{
		Kind: t.Kind, ProjectIdentity: t.ProjectIdentity,
		ModuleName: t.ModuleName, Name: t.Name,
	}
	if t.Kind == ExternalLibraryType && t.ExternalLibrary != nil && t.ExternalType != nil {
		identity.ExternalKey = t.ExternalType.Identity(t.ExternalLibrary.Identity).Key()
	}
	return identity
}

// IdentityKey is a convenience form for maps and stable comparisons.
func (t ResolvedType) IdentityKey() string {
	return t.Identity().Key()
}

// Validate rejects incomplete semantic type descriptors. It deliberately
// validates identity metadata, not whether the source declaration is legal.
func (t ResolvedType) Validate() error {
	if t.Kind == InvalidType {
		return fmt.Errorf("%w: invalid type kind", ErrInvalidTypeIdentity)
	}
	if strings.TrimSpace(t.Name) == "" {
		return fmt.Errorf("%w: empty type name", ErrInvalidTypeIdentity)
	}
	if t.Kind == ExternalLibraryType {
		if t.ExternalLibrary == nil || t.ExternalType == nil {
			return fmt.Errorf("%w: incomplete external type identity", ErrInvalidTypeIdentity)
		}
		if strings.TrimSpace(t.Identity().ExternalKey) == "" {
			return fmt.Errorf("%w: empty external type key", ErrInvalidTypeIdentity)
		}
		return nil
	}
	if t.Kind == EnumType || t.Kind == UserDefinedType || t.Kind == ClassInstanceType {
		if strings.TrimSpace(t.ProjectIdentity) == "" || strings.TrimSpace(t.ModuleName) == "" {
			return fmt.Errorf("%w: incomplete project type identity", ErrInvalidTypeIdentity)
		}
	}
	return nil
}

var (
	ErrUnknownType       = errors.New("unknown VBA type")
	ErrAmbiguousType     = errors.New("ambiguous VBA type")
	ErrInvalidTypeTarget = errors.New("name does not denote a type")
)

var intrinsicTypeNames = map[string]bool{
	"boolean": true, "byte": true, "currency": true, "date": true,
	"double": true, "integer": true, "long": true,
	"longlong": true, "longptr": true, "single": true, "string": true,
}

// ResolveTypeReference resolves an AST type reference in the context of a
// module. Local declarations take precedence; public project types are visible
// across modules. The returned descriptor is metadata only and does not create
// runtime values or Office host objects.
func (p *ProjectScopes) ResolveTypeReference(moduleName string, reference *ast.TypeReference) (ResolvedType, error) {
	if p == nil || reference == nil {
		return ResolvedType{}, ErrUnknownType
	}
	if reference.IsVariant || normalizeName(reference.Name) == "variant" {
		return ResolvedType{Name: "Variant", Kind: VariantType}, nil
	}
	name := reference.Name
	key := normalizeName(name)
	if key == "" {
		return ResolvedType{}, fmt.Errorf("%w: empty type name", ErrUnknownType)
	}
	if intrinsicTypeNames[key] {
		return ResolvedType{Name: name, Kind: IntrinsicType}, nil
	}
	// Decimal is a Variant subtype created by CDec, not a declared VBA type.
	if key == "decimal" {
		return ResolvedType{}, fmt.Errorf("%w: Decimal is only valid as a Variant subtype", ErrInvalidTypeTarget)
	}
	// Object, Collection and ErrObject are Automation-provided types, so a
	// type library may declare them explicitly. Use the built-in identity only
	// when no declaration is visible; otherwise a CoClass/interface of the same
	// name must win so its members stay reachable.
	intrinsicObjectType := key == "object" || key == "collection" || key == "errobject"

	moduleScope, moduleExists := p.ModuleScope(moduleName)
	if moduleExists {
		// Class modules are project-level type declarations. Resolve them
		// before considering same-spelled local values in the current module.
		if classes := p.Project.LookupLocalAll(name); len(classes) > 0 {
			var classTypes []*Symbol
			for _, candidate := range classes {
				if candidate != nil && candidate.Kind == ClassSymbol {
					classTypes = append(classTypes, candidate)
				}
			}
			if len(classTypes) > 0 {
				return resolvedDeclaredType(name, classTypes)
			}
		}
		// VBA value members and type declarations occupy distinct semantic
		// namespaces. A same-named local variable must not hide a public UDT
		// declared in a sibling standard module (for example, a class member
		// named SafePayload whose declared type is SafePayload).
		local := moduleScope.LookupLocalAll(name)
		var localTypes []*Symbol
		for _, candidate := range local {
			if candidate == nil {
				continue
			}
			switch candidate.Kind {
			case EnumSymbol, UserTypeSymbol, ClassSymbol:
				localTypes = append(localTypes, candidate)
			}
		}
		if len(localTypes) > 0 {
			return resolvedDeclaredType(name, localTypes)
		}
		if len(local) > 0 {
			// A local value declaration shadows inherited values, not types.
			// Search every inherited scope layer independently: an imported
			// value with this spelling must not hide a Public UDT in the
			// project-member layer farther down the chain.
			if inheritedTypes := lookupInheritedTypeSymbols(moduleScope.Parent, name); len(inheritedTypes) > 0 {
				if len(inheritedTypes) == 1 && inheritedTypes[0].Kind == ExternalTypeSymbol {
					return resolvedExternalType(inheritedTypes[0])
				}
				return resolvedDeclaredType(name, inheritedTypes)
			}
		}
		// Class modules are project-level type declarations rather than
		// members of a module scope. Resolve them before walking imported and
		// sibling-member visibility layers, whose same-named non-type symbols
		// must not turn a valid class type into an invalid type target.
		if classes := p.Project.LookupLocalAll(name); len(classes) > 0 {
			var classTypes []*Symbol
			for _, candidate := range classes {
				if candidate != nil && candidate.Kind == ClassSymbol {
					classTypes = append(classTypes, candidate)
				}
			}
			if len(classTypes) > 0 {
				return resolvedDeclaredType(name, classTypes)
			}
		}
		// The integrated project analysis places loaded project-reference
		// exports between the local module and owning project scopes.
		if imported := moduleScope.LookupAll(name); len(imported) > 0 && len(moduleScope.LookupLocalAll(name)) == 0 {
			var typeSymbols []*Symbol
			hasNonType := false
			for _, candidate := range imported {
				if candidate == nil {
					continue
				}
				switch candidate.Kind {
				case ExternalTypeSymbol:
					typeSymbols = append(typeSymbols, candidate)
				case EnumSymbol, UserTypeSymbol, ClassSymbol:
					typeSymbols = append(typeSymbols, candidate)
				case BuiltinSymbol:
					// The lexical builtins scope also declares Object, Collection
					// and ErrObject. Those placeholders must not shadow a real
					// CoClass/interface declaration of the same name.
					if !intrinsicObjectType {
						hasNonType = true
					}
				default:
					hasNonType = true
				}
			}
			// The visible name group is a single precedence layer. A name only
			// denotes a type when at least one member is a type declaration;
			// competing non-type declarations alone must not be reported as
			// type ambiguity.
			if hasNonType {
				if len(typeSymbols) > 0 && len(imported) > 1 {
					return ResolvedType{}, fmt.Errorf("%w: %s", ErrAmbiguousType, name)
				}
				if len(typeSymbols) == 0 {
					// Class modules occupy the project type namespace, independently
					// of imported/project-member declarations with the same spelling.
					// Check that namespace before classifying the visible member as an
					// invalid type target; otherwise valid class declarations become
					// unresolvable during integrated project analysis.
					var classTypes []*Symbol
					for _, candidate := range p.Project.LookupLocalAll(name) {
						if candidate != nil && candidate.Kind == ClassSymbol {
							classTypes = append(classTypes, candidate)
						}
					}
					if len(classTypes) > 0 {
						return resolvedDeclaredType(name, classTypes)
					}
					if intrinsicObjectType {
						return ResolvedType{Name: name, Kind: ObjectType}, nil
					}
					return ResolvedType{}, fmt.Errorf("%w: %s", ErrInvalidTypeTarget, name)
				}
			}
			if len(typeSymbols) > 0 {
				if len(typeSymbols) == 1 && typeSymbols[0].Kind == ExternalTypeSymbol {
					return resolvedExternalType(typeSymbols[0])
				}
				return resolvedDeclaredType(name, typeSymbols)
			}
			if intrinsicObjectType {
				return ResolvedType{Name: name, Kind: ObjectType}, nil
			}
			return ResolvedType{}, fmt.Errorf("%w: %s", ErrInvalidTypeTarget, name)
		}
	}
	if p.Project == nil {
		if intrinsicObjectType {
			return ResolvedType{Name: name, Kind: ObjectType}, nil
		}
		return ResolvedType{}, fmt.Errorf("%w: %s", ErrUnknownType, name)
	}
	var candidates []*Symbol
	visibleNonType := false
	for moduleKey, scope := range p.Modules {
		for _, symbol := range scope.LookupLocalAll(name) {
			if symbol == nil {
				continue
			}
			visible := moduleKey == normalizeName(moduleName) ||
				symbol.Access == ast.PublicAccess || symbol.Access == ast.GlobalAccess
			if !visible {
				continue
			}
			switch symbol.Kind {
			case EnumSymbol, UserTypeSymbol:
				candidates = append(candidates, symbol)
			default:
				visibleNonType = true
			}
		}
	}
	// Class modules are type names registered in the project scope rather
	// than declarations inside their own member scopes.
	for _, symbol := range p.Project.LookupLocalAll(name) {
		if symbol != nil && symbol.Kind == ClassSymbol {
			candidates = append(candidates, symbol)
		}
	}
	if len(candidates) == 0 {
		if visibleNonType {
			return ResolvedType{}, fmt.Errorf("%w: %s", ErrInvalidTypeTarget, name)
		}
		if intrinsicObjectType {
			return ResolvedType{Name: name, Kind: ObjectType}, nil
		}
		return ResolvedType{}, fmt.Errorf("%w: %s", ErrUnknownType, name)
	}
	return resolvedDeclaredType(name, candidates)
}

// lookupInheritedTypeSymbols walks each inherited scope layer and returns
// the first layer containing type declarations. Non-type declarations in a
// nearer layer do not shadow declarations in the separate type namespace.
func lookupInheritedTypeSymbols(scope *Scope, name string) []*Symbol {
	for current := scope; current != nil; current = current.Parent {
		var matches []*Symbol
		for _, candidate := range current.LookupLocalAll(name) {
			if candidate == nil {
				continue
			}
			switch candidate.Kind {
			case EnumSymbol, UserTypeSymbol, ClassSymbol, ExternalTypeSymbol:
				matches = append(matches, candidate)
			}
		}
		if len(matches) > 0 {
			return matches
		}
	}
	return nil
}

func resolvedDeclaredType(name string, symbols []*Symbol) (ResolvedType, error) {
	var selected *Symbol
	for _, symbol := range symbols {
		if symbol == nil {
			continue
		}
		switch symbol.Kind {
		case EnumSymbol, UserTypeSymbol, ClassSymbol:
		default:
			continue
		}
		if selected != nil {
			return ResolvedType{}, fmt.Errorf("%w: %s", ErrAmbiguousType, name)
		}
		selected = symbol
	}
	if selected == nil {
		return ResolvedType{}, fmt.Errorf("%w: %s", ErrInvalidTypeTarget, name)
	}
	kind := InvalidType
	switch selected.Kind {
	case EnumSymbol:
		kind = EnumType
	case UserTypeSymbol:
		kind = UserDefinedType
	case ClassSymbol:
		kind = ClassInstanceType
	}
	return ResolvedType{Name: selected.Name, Kind: kind, Symbol: selected, ProjectIdentity: selected.ProjectIdentity, ModuleName: selected.ModuleName}, nil
}

func resolvedExternalType(symbol *Symbol) (ResolvedType, error) {
	if symbol == nil || symbol.ExternalType == nil || symbol.ExternalLibrary == nil {
		return ResolvedType{}, fmt.Errorf("%w: incomplete external type metadata", ErrInvalidTypeTarget)
	}
	return ResolvedType{
		Name: symbol.Name, Kind: ExternalLibraryType, Symbol: symbol,
		ProjectIdentity: symbol.ExternalLibrary.Identity.Key(),
		ModuleName:      symbol.ExternalLibrary.Name,
		ExternalLibrary: symbol.ExternalLibrary,
		ExternalType:    symbol.ExternalType,
	}, nil
}

var (
	ErrInvalidArrayType = errors.New("invalid VBA array type declaration")
)

// ArrayDimension is one statically declared dimension of a VBA array.
// Bounds are inclusive, matching VBA's lower-bound To upper-bound syntax.
type ArrayDimension struct {
	Lower int64
	Upper int64
}

// ArrayTypeDescriptor records the language-level element type and shape of an
// array declaration. Rank zero is reserved for a dynamic array whose rank is
// not yet fixed by a ReDim statement.
type ArrayTypeDescriptor struct {
	Element ResolvedType
	Rank    int
	Bounds  []ArrayDimension
	Dynamic bool
}

// Validate rejects inconsistent array metadata before it enters a declaration
// registry. It does not allocate storage or evaluate source expressions.
func (a ArrayTypeDescriptor) Validate() error {
	if a.Element.Kind == InvalidType || normalizeName(a.Element.Name) == "" {
		return fmt.Errorf("%w: missing element type", ErrInvalidArrayType)
	}
	if a.Rank < 0 {
		return fmt.Errorf("%w: negative rank %d", ErrInvalidArrayType, a.Rank)
	}
	if (!a.Dynamic && len(a.Bounds) != a.Rank) || (len(a.Bounds) != 0 && len(a.Bounds) != a.Rank) {
		return fmt.Errorf("%w: rank %d has %d bound pairs", ErrInvalidArrayType, a.Rank, len(a.Bounds))
	}
	if !a.Dynamic && a.Rank == 0 {
		return fmt.Errorf("%w: fixed array requires at least one dimension", ErrInvalidArrayType)
	}
	if a.Rank == 0 && len(a.Bounds) != 0 {
		return fmt.Errorf("%w: rank-zero dynamic array cannot carry bounds", ErrInvalidArrayType)
	}
	for index, bound := range a.Bounds {
		if bound.Upper < bound.Lower {
			return fmt.Errorf("%w: dimension %d has invalid bounds %d To %d", ErrInvalidArrayType, index+1, bound.Lower, bound.Upper)
		}
	}
	return nil
}

// CompatibleWith compares array declaration contracts. Element type identity
// is always significant; known ranks must agree; and fixed shapes must match
// every inclusive lower/upper bound. An unspecified dynamic rank may be
// completed later by ReDim and therefore does not conflict with a known rank.
func (a ArrayTypeDescriptor) CompatibleWith(other ArrayTypeDescriptor) bool {
	if a.Validate() != nil || other.Validate() != nil {
		return false
	}
	if a.Element.IdentityKey() != other.Element.IdentityKey() || a.Dynamic != other.Dynamic {
		return false
	}
	if a.Rank != 0 && other.Rank != 0 && a.Rank != other.Rank {
		return false
	}
	if !a.Dynamic {
		if len(a.Bounds) != len(other.Bounds) {
			return false
		}
		for index := range a.Bounds {
			if a.Bounds[index] != other.Bounds[index] {
				return false
			}
		}
	}
	return true
}

// ErrInvalidReDim describes an invalid ReDim shape transition.
var ErrInvalidReDim = errors.New("invalid ReDim operation")

// ReDim returns the new shape of a dynamic array without mutating the original
// descriptor. Bounds are inclusive and must already have been evaluated by
// the caller. Fixed arrays cannot be resized.
func (a ArrayTypeDescriptor) ReDim(bounds []ArrayDimension, preserve bool) (ArrayTypeDescriptor, error) {
	if err := a.Validate(); err != nil {
		return ArrayTypeDescriptor{}, fmt.Errorf("%w: %v", ErrInvalidReDim, err)
	}
	if !a.Dynamic {
		return ArrayTypeDescriptor{}, fmt.Errorf("%w: fixed arrays cannot be resized", ErrInvalidReDim)
	}
	if len(bounds) == 0 {
		return ArrayTypeDescriptor{}, fmt.Errorf("%w: at least one dimension is required", ErrInvalidReDim)
	}
	next := ArrayTypeDescriptor{
		Element: a.Element,
		Rank:    len(bounds),
		Bounds:  append([]ArrayDimension(nil), bounds...),
		Dynamic: true,
	}
	if err := next.Validate(); err != nil {
		return ArrayTypeDescriptor{}, fmt.Errorf("%w: %v", ErrInvalidReDim, err)
	}
	if preserve {
		if a.Rank == 0 {
			return ArrayTypeDescriptor{}, fmt.Errorf("%w: Preserve requires an allocated array shape", ErrInvalidReDim)
		}
		if a.Rank != next.Rank {
			return ArrayTypeDescriptor{}, fmt.Errorf("%w: Preserve cannot change rank from %d to %d", ErrInvalidReDim, a.Rank, next.Rank)
		}
		for index := 0; index < a.Rank; index++ {
			oldBound, newBound := a.Bounds[index], next.Bounds[index]
			if oldBound.Lower != newBound.Lower || (index < a.Rank-1 && oldBound.Upper != newBound.Upper) {
				return ArrayTypeDescriptor{}, fmt.Errorf("%w: Preserve may change only the upper bound of the last dimension", ErrInvalidReDim)
			}
		}
	}
	return next, nil
}

// Erase returns the post-Erase shape. Erasing a dynamic array deallocates it;
// erasing a fixed array resets its elements but leaves its declared bounds.
func (a ArrayTypeDescriptor) Erase() (ArrayTypeDescriptor, error) {
	if err := a.Validate(); err != nil {
		return ArrayTypeDescriptor{}, err
	}
	next := a
	next.Bounds = append([]ArrayDimension(nil), a.Bounds...)
	if a.Dynamic {
		next.Rank = 0
		next.Bounds = nil
	}
	return next, nil
}

// ResolveReDimBounds resolves dimension clauses using the declaring
// module's scope. Constant names (including Enum members) are evaluated using
// the same semantic constant evaluator used by declarations and defaults.
func (p *ProjectScopes) ResolveReDimBounds(moduleName string, dimensions []*ast.ArrayBound) ([]ArrayDimension, error) {
	if p == nil {
		return nil, fmt.Errorf("%w: missing project scopes", ErrInvalidReDim)
	}
	scope, ok := p.ModuleScope(moduleName)
	if !ok {
		return nil, fmt.Errorf("%w: unknown module %q", ErrInvalidReDim, moduleName)
	}
	return p.ResolveReDimBoundsInScope(scope, moduleName, dimensions)
}

// ResolveReDimBoundsInScope resolves bounds in the lexical scope where the
// ReDim statement appears. This allows procedure-local constants and
// parameters to participate in compile-time evaluation without changing the
// module-specific Option Base default.
func (p *ProjectScopes) ResolveReDimBoundsInScope(scope *Scope, moduleName string, dimensions []*ast.ArrayBound) ([]ArrayDimension, error) {
	if p == nil || scope == nil || len(dimensions) == 0 {
		return nil, fmt.Errorf("%w: scope and at least one dimension are required", ErrInvalidReDim)
	}
	options := p.ModuleOptions[normalizeName(moduleName)]
	bounds := make([]ArrayDimension, 0, len(dimensions))
	for index, dimension := range dimensions {
		if dimension == nil || dimension.Upper == nil {
			return nil, fmt.Errorf("%w: dimension %d is incomplete", ErrInvalidReDim, index+1)
		}
		lower := int64(options.Base)
		if dimension.Lower != nil {
			value, err := evaluateReDimInteger(dimension.Lower, scope)
			if err != nil {
				return nil, fmt.Errorf("%w: dimension %d lower bound: %v", ErrInvalidReDim, index+1, err)
			}
			lower = value
		}
		upper, err := evaluateReDimInteger(dimension.Upper, scope)
		if err != nil {
			return nil, fmt.Errorf("%w: dimension %d upper bound: %v", ErrInvalidReDim, index+1, err)
		}
		bounds = append(bounds, ArrayDimension{Lower: lower, Upper: upper})
	}
	candidate := ArrayTypeDescriptor{
		Element: ResolvedType{Name: "Variant", Kind: VariantType},
		Rank:    len(bounds), Bounds: bounds, Dynamic: true,
	}
	if err := candidate.Validate(); err != nil {
		return nil, fmt.Errorf("%w: %v", ErrInvalidReDim, err)
	}
	return bounds, nil
}

func evaluateReDimInteger(expression ast.Expression, scope *Scope) (int64, error) {
	value, err := EvaluateConstantExpression(expression, scope)
	if err != nil {
		return 0, err
	}
	if value.Kind != ConstantInteger {
		return 0, ErrNotConstantExpression
	}
	return value.Int, nil
}

// ResolveArrayTypeDescriptor resolves an AST array declaration into a
// host-neutral semantic contract. Fixed bounds must be compile-time integer
// literals; an omitted lower bound uses the declaring module's Option Base.
func (p *ProjectScopes) ResolveArrayTypeDescriptor(moduleName string, declaration *ast.VariableDeclarator) (ArrayTypeDescriptor, error) {
	if p == nil {
		return ArrayTypeDescriptor{}, fmt.Errorf("%w: missing project scopes", ErrInvalidArrayType)
	}
	moduleScope, ok := p.ModuleScope(moduleName)
	if !ok {
		return ArrayTypeDescriptor{}, fmt.Errorf("%w: unknown declaring module %q", ErrInvalidArrayType, moduleName)
	}
	return p.ResolveArrayTypeDescriptorInScope(moduleScope, moduleName, declaration)
}

// resolveTypeReferenceInScope first honors intrinsic types, then resolves
// declarations visible in the supplied lexical scope before falling back to
// the project/module resolver. This is necessary for imported declarations:
// their source module may not be part of the consuming project's module map.
func (p *ProjectScopes) resolveTypeReferenceInScope(scope *Scope, moduleName string, reference *ast.TypeReference) (ResolvedType, error) {
	if p == nil || scope == nil || reference == nil {
		return ResolvedType{}, ErrUnknownType
	}
	// A qualified name is a project/member path, not a lexical identifier. It
	// must reach the project reference resolver instead of being looked up as
	// a browsable symbol in the surrounding scope chain.
	if len(reference.ProjectAliases) > 0 {
		return ResolvedType{}, ErrUnknownType
	}
	if reference.IsVariant || normalizeName(reference.Name) == "variant" ||
		intrinsicTypeNames[normalizeName(reference.Name)] ||
		normalizeName(reference.Name) == "object" ||
		normalizeName(reference.Name) == "collection" ||
		normalizeName(reference.Name) == "errobject" {
		return p.ResolveTypeReference(moduleName, reference)
	}
	local := scope.LookupAll(reference.Name)
	if len(local) > 0 {
		for _, symbol := range local {
			if symbol == nil {
				continue
			}
			if symbol.Kind == ExternalTypeSymbol {
				return resolvedExternalType(symbol)
			}
			switch symbol.Kind {
			case EnumSymbol, UserTypeSymbol, ClassSymbol:
				return resolvedDeclaredType(reference.Name, local)
			default:
				return ResolvedType{}, fmt.Errorf("%w: %s", ErrInvalidTypeTarget, reference.Name)
			}
		}
	}
	return p.ResolveTypeReference(moduleName, reference)
}

// ResolveArrayTypeDescriptorInScope resolves an array declaration using the
// lexical scope in which it is declared. This permits procedure-local constants
// to participate in fixed local array bounds while preserving module Option Base.
func (p *ProjectScopes) ResolveArrayTypeDescriptorInScope(scope *Scope, moduleName string, declaration *ast.VariableDeclarator) (ArrayTypeDescriptor, error) {
	if p == nil || scope == nil || declaration == nil || !declaration.IsArray {
		return ArrayTypeDescriptor{}, fmt.Errorf("%w: scope and array declaration are required", ErrInvalidArrayType)
	}
	element := ResolvedType{Name: "Variant", Kind: VariantType}
	if declaration.Type != nil {
		resolved, err := p.resolveTypeReferenceInScope(scope, moduleName, declaration.Type)
		if err != nil {
			return ArrayTypeDescriptor{}, fmt.Errorf("%w: element %q: %v", ErrInvalidArrayType, declaration.Type.Name, err)
		}
		element = resolved
	}
	descriptor := ArrayTypeDescriptor{Element: element, Rank: len(declaration.Dimensions), Dynamic: len(declaration.Dimensions) == 0}
	if descriptor.Dynamic {
		return descriptor, descriptor.Validate()
	}
	options := p.ModuleOptions[normalizeName(moduleName)]
	for index, dimension := range declaration.Dimensions {
		if dimension == nil || dimension.Upper == nil {
			return ArrayTypeDescriptor{}, fmt.Errorf("%w: dimension %d is incomplete", ErrInvalidArrayType, index+1)
		}
		lower := int64(options.Base)
		if dimension.Lower != nil {
			value, evalErr := evaluateReDimInteger(dimension.Lower, scope)
			if evalErr != nil {
				return ArrayTypeDescriptor{}, fmt.Errorf("%w: dimension %d lower bound: %v", ErrInvalidArrayType, index+1, evalErr)
			}
			lower = value
		}
		upper, evalErr := evaluateReDimInteger(dimension.Upper, scope)
		if evalErr != nil {
			return ArrayTypeDescriptor{}, fmt.Errorf("%w: dimension %d upper bound: %v", ErrInvalidArrayType, index+1, evalErr)
		}
		descriptor.Bounds = append(descriptor.Bounds, ArrayDimension{Lower: lower, Upper: upper})
	}
	if err := descriptor.Validate(); err != nil {
		return ArrayTypeDescriptor{}, err
	}
	return descriptor, nil
}

func constantIntegerExpression(expression ast.Expression) (int64, bool) {
	switch value := expression.(type) {
	case *ast.LiteralExpression:
		if value.Token.Kind != token.IntegerLiteral {
			return 0, false
		}
		lexeme := strings.ReplaceAll(value.Token.Lexeme, "_", "")
		parsed, err := strconv.ParseInt(lexeme, 0, 64)
		if err == nil {
			return parsed, true
		}
		parsed, err = strconv.ParseInt(lexeme, 10, 64)
		return parsed, err == nil
	case *ast.ParenthesizedExpression:
		return constantIntegerExpression(value.Inner)
	case *ast.UnaryExpression:
		if value.Operator.Lexeme != "-" && value.Operator.Lexeme != "+" {
			return 0, false
		}
		operand, ok := constantIntegerExpression(value.Operand)
		if !ok {
			return 0, false
		}
		if value.Operator.Lexeme == "-" {
			if operand == -1<<63 {
				return 0, false
			}
			return -operand, true
		}
		return operand, true
	default:
		return 0, false
	}
}
