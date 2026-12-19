package semantic

import (
	"fmt"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/source"
)

const (
	diagnosticGetTargetNotVariable = "SEM030"
	diagnosticGetTargetForbiddenType = "SEM031"
)

// DiagnoseGetFileTargets enforces the MS-VBAL §5.4.5.12 declaration-type
// restriction for simple identifier targets. Member/index target classification
// remains the responsibility of the expression binder.
func DiagnoseGetFileTargets(moduleName string, statements []ast.Statement, scope *Scope, scopes *ProjectScopes, references *ProjectReferenceResolver) []source.Diagnostic {
	if scope == nil || scopes == nil {
		return nil
	}
	var diagnostics []source.Diagnostic
	var visit func([]ast.Statement)
	visit = func(items []ast.Statement) {
		for _, statement := range items {
			switch node := statement.(type) {
			case *ast.GetFileStatement:
				target, ok := node.Target.(*ast.IdentifierExpression)
				if !ok || target == nil {
					continue
				}
				symbol, found := scope.Lookup(target.Name)
				if !found || symbol == nil {
					continue // Undeclared-name diagnostics own this case.
				}
				if symbol.Kind != VariableSymbol && symbol.Kind != ParameterSymbol {
					diagnostics = append(diagnostics, source.Diagnostic{
						Code: diagnosticGetTargetNotVariable, Severity: source.SeverityError,
						Message: fmt.Sprintf("Get target %q must be classified as a variable", target.Name),
						Span: target.GetSpan(),
					})
					continue
				}
				if symbol.DeclaredType == nil {
					continue // An untyped declaration is an implicit Variant.
				}
				if getTargetTypeForbidden(*symbol.DeclaredType, scopes, references, make(map[string]bool)) {
					diagnostics = append(diagnostics, source.Diagnostic{
						Code: diagnosticGetTargetForbiddenType, Severity: source.SeverityError,
						Message: fmt.Sprintf("Get target %q cannot have declared type %s, Object, a named class, or a UDT recursively containing either", target.Name, symbol.DeclaredType.Name),
						Span: target.GetSpan(),
					})
				}
			case *ast.BlockStatement:
				if node != nil { visit(node.Statements) }
			case *ast.IfStatement:
				if node != nil {
					for _, branch := range node.Branches { if branch != nil { visit(branch.Body) } }
					visit(node.ElseBody)
				}
			case *ast.ForStatement:
				if node != nil { visit(node.Body) }
			case *ast.ForEachStatement:
				if node != nil { visit(node.Body) }
			case *ast.DoStatement:
				if node != nil { visit(node.Body) }
			case *ast.WhileStatement:
				if node != nil { visit(node.Body) }
			case *ast.SelectStatement:
				if node != nil { for _, clause := range node.Cases { if clause != nil { visit(clause.Body) } } }
			case *ast.WithStatement:
				if node != nil { visit(node.Body) }
			}
		}
	}
	visit(statements)
	return diagnostics
}

func getTargetTypeForbidden(resolved ResolvedType, scopes *ProjectScopes, references *ProjectReferenceResolver, active map[string]bool) bool {
	switch resolved.Kind {
	case ObjectType, ClassInstanceType:
		return true
	case UserDefinedType:
		identity := resolved.IdentityKey()
		if active[identity] { return false }
		active[identity] = true
		defer delete(active, identity)
		if resolved.Symbol == nil { return false }
		declaration, ok := resolved.Symbol.Node.(*ast.UserTypeDeclaration)
		if !ok || declaration == nil { return false }
		for _, field := range declaration.Fields {
			if field == nil || field.Type == nil { continue }
			var fieldType ResolvedType
			var err error
			if len(field.Type.ProjectAliases) > 0 {
				if references == nil { continue }
				fieldType, err = references.ResolveQualifiedTypeReference(field.Type)
			} else {
				fieldType, err = scopes.ResolveTypeReference(resolved.ModuleName, field.Type)
				if err != nil && references != nil {
					if imported, _, importedErr := references.ResolveUnqualifiedType(field.Type.Name); importedErr == nil {
						fieldType, err = imported, nil
					}
				}
			}
			if err == nil && getTargetTypeForbidden(fieldType, scopes, references, active) {
				return true
			}
		}
	}
	return false
}
