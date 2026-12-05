package semantic

import (
	"errors"
	"fmt"

	"github.com/jilieryuyi/go-vba/internal/ast"
)

var (
	ErrInvalidReDimTarget = errors.New("invalid ReDim target")
	ErrNotDynamicArray    = errors.New("ReDim target is not a dynamic array")
)

// ResolveReDimTarget resolves a ReDim target against the caller's lexical
// scope. Passing a procedure scope makes local variables and parameters visible;
// a module scope resolves module-level declarations. The returned descriptor
// describes the declaration, not the current runtime allocation state.
func (p *ProjectScopes) ResolveReDimTarget(scope *Scope, moduleName string, target *ast.RedimTarget) (ArrayTypeDescriptor, error) {
	if p == nil || scope == nil || target == nil {
		return ArrayTypeDescriptor{}, ErrInvalidReDimTarget
	}
	name := target.Name
	if name == "" {
		if identifier, ok := target.Target.(*ast.IdentifierExpression); ok && identifier != nil {
			name = identifier.Name
		}
	}
	if normalizeName(name) == "" {
		return ArrayTypeDescriptor{}, fmt.Errorf("%w: target has no simple variable name", ErrInvalidReDimTarget)
	}
	symbol, found := scope.Lookup(name)
	if !found || symbol == nil {
		return ArrayTypeDescriptor{}, fmt.Errorf("%w: %s is not declared in the current scope", ErrInvalidReDimTarget, name)
	}
	declaration, ok := symbol.Node.(*ast.VariableDeclarator)
	if !ok || declaration == nil {
		return ArrayTypeDescriptor{}, fmt.Errorf("%w: %s is not a variable declaration", ErrInvalidReDimTarget, name)
	}
	if !declaration.IsArray {
		return ArrayTypeDescriptor{}, fmt.Errorf("%w: %s is not declared as an array", ErrInvalidReDimTarget, name)
	}
	ownerModule := symbol.ModuleName
	if ownerModule == "" {
		ownerModule = moduleName
	}
	descriptor, err := p.ResolveArrayTypeDescriptor(ownerModule, declaration)
	if err != nil {
		return ArrayTypeDescriptor{}, fmt.Errorf("%w: %s: %v", ErrInvalidReDimTarget, name, err)
	}
	if !descriptor.Dynamic {
		return ArrayTypeDescriptor{}, fmt.Errorf("%w: %s", ErrNotDynamicArray, name)
	}
	return descriptor, nil
}
