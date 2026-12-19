package semantic

import (
	"errors"
	"strings"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/source"
)

// DiagnoseUndeclaredIdentifiers reports unresolved lexical references when
// Option Explicit is enabled. Built-in and referenced-project declarations
// must be registered in the supplied scope before references are resolved.
// Me is an intrinsic class-module reference and is never treated as undeclared.
func DiagnoseUndeclaredIdentifiers(bindings []IdentifierBinding, options ModuleOptions) []source.Diagnostic {
	if !options.Explicit {
		return nil
	}
	var diagnostics []source.Diagnostic
	for _, binding := range bindings {
		if _, isTypeReference := binding.Node.(*ast.TypeReference); isTypeReference {
			continue
		}
		if binding.Symbol != nil || strings.EqualFold(strings.TrimSpace(binding.Name), "Me") || binding.Node == nil {
			continue
		}
		diagnostics = append(diagnostics, source.Diagnostic{
			Code:     "SEM007",
			Severity: source.SeverityError,
			Message:  "variable or type is not declared: " + binding.Name,
			Span:     binding.Node.GetSpan(),
		})
	}
	return diagnostics
}

// DiagnoseUndeclaredIdentifiersWithReferences suppresses SEM007 for names
// that are known to be ambiguous across loaded project references. The source
// diagnostic pass reports those names as SEM013 instead.
func DiagnoseUndeclaredIdentifiersWithReferences(bindings []IdentifierBinding, options ModuleOptions, resolver *ProjectReferenceResolver) []source.Diagnostic {
	if resolver == nil {
		return DiagnoseUndeclaredIdentifiers(bindings, options)
	}
	filtered := make([]IdentifierBinding, 0, len(bindings))
	for _, binding := range bindings {
		if binding.Symbol == nil && binding.Node != nil {
			_, err := resolver.ResolveUnqualified(binding.Name)
			if errors.Is(err, ErrAmbiguousReferencedName) {
				continue
			}
		}
		filtered = append(filtered, binding)
	}
	return DiagnoseUndeclaredIdentifiers(filtered, options)
}

// ResolveAndDiagnoseOptionExplicit collects references in a statement list
// and applies the module's Option Explicit setting.
func ResolveAndDiagnoseOptionExplicit(statements []ast.Statement, scope *Scope, options ModuleOptions) []source.Diagnostic {
	if !options.Explicit {
		return nil
	}
	diagnostics := DiagnoseUndeclaredIdentifiers(ResolveStatements(statements, scope), options)
	return append(diagnostics, diagnoseLocalDeclarationExpressions(statements, scope, options)...)
}
