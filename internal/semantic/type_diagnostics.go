package semantic

import (
	"errors"
	"fmt"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/source"
)

// DiagnoseDeclarationTypes validates every declared type independently of
// Option Explicit. Type names are compile-time references and must resolve
// even when implicit variable declarations are permitted.
func DiagnoseDeclarationTypes(moduleName string, declaration ast.Declaration, scopes *ProjectScopes) []source.Diagnostic {
	return diagnoseDeclarationTypes(moduleName, declaration, scopes, nil)
}

// DiagnoseDeclarationTypesWithReferences validates local declarations first,
// then checks loaded project references for otherwise unresolved type names.
func DiagnoseDeclarationTypesWithReferences(moduleName string, declaration ast.Declaration, scopes *ProjectScopes, references *ProjectReferenceResolver) []source.Diagnostic {
	return diagnoseDeclarationTypes(moduleName, declaration, scopes, references)
}

func diagnoseDeclarationTypes(moduleName string, declaration ast.Declaration, scopes *ProjectScopes, references *ProjectReferenceResolver) []source.Diagnostic {
	if declaration == nil || scopes == nil {
		return nil
	}
	var typeReferences []*ast.TypeReference
	var structuralDiagnostics []source.Diagnostic
	add := func(reference *ast.TypeReference) {
		if reference != nil {
			typeReferences = append(typeReferences, reference)
		}
	}
	addParameters := func(parameters []*ast.Parameter) {
		for _, parameter := range parameters {
			if parameter != nil {
				add(parameter.Type)
				if parameter.IsArray {
					declaration := &ast.VariableDeclarator{Name: parameter.Name, Type: parameter.Type, IsArray: true, Dimensions: parameter.Dimensions}
					structuralDiagnostics = append(structuralDiagnostics, diagnoseArrayDeclarator(moduleName, declaration, scopes, references)...)
				}
			}
		}
	}
	switch node := declaration.(type) {
	case *ast.VariableDeclaration:
		for _, variable := range node.Variables {
			if variable != nil {
				add(variable.Type)
				structuralDiagnostics = append(structuralDiagnostics, diagnoseArrayDeclarator(moduleName, variable, scopes, references)...)
			}
		}
	case *ast.ConstantDeclaration:
		add(node.Type)
	case *ast.ProcedureDeclaration:
		add(node.ReturnType)
		addParameters(node.Parameters)
	case *ast.UserTypeDeclaration:
		seenFields := make(map[string]bool, len(node.Fields))
		for _, field := range node.Fields {
			if field == nil {
				continue
			}
			key := normalizeName(field.Name)
			if seenFields[key] {
				structuralDiagnostics = append(structuralDiagnostics, source.Diagnostic{
					Code:     "SEM017",
					Severity: source.SeverityError,
					Message:  fmt.Sprintf("duplicate UDT field name %q (field names are case-insensitive)", field.Name),
					Span:     field.GetSpan(),
				})
			} else {
				seenFields[key] = true
			}
			add(field.Type)
			structuralDiagnostics = append(structuralDiagnostics, diagnoseArrayDeclarator(moduleName, field, scopes, references)...)
		}
	case *ast.EventDeclaration:
		addParameters(node.Parameters)
	case *ast.ExternalDeclaration:
		addParameters(node.Parameters)
		add(node.ReturnType)
	}
	return append(structuralDiagnostics, diagnoseTypeReferenceList(moduleName, typeReferences, scopes, references)...)
}

func diagnoseTypeReferenceList(moduleName string, referencesToCheck []*ast.TypeReference, scopes *ProjectScopes, projectReferences *ProjectReferenceResolver) []source.Diagnostic {
	var diagnostics []source.Diagnostic
	for _, reference := range referencesToCheck {
		if reference == nil {
			continue
		}
		if len(reference.ProjectAliases) > 0 {
			if projectReferences == nil {
				diagnostics = append(diagnostics, source.Diagnostic{
					Code: "SEM014", Severity: source.SeverityError,
					Message: fmt.Sprintf("cannot resolve qualified project type %q: project references are unavailable", reference.Name),
					Span: reference.GetSpan(),
				})
				continue
			}
			if _, err := projectReferences.ResolveQualifiedTypeReference(reference); err == nil {
				continue
			} else {
				code := "SEM014"
				if errors.Is(err, ErrAmbiguousType) || errors.Is(err, ErrAmbiguousReferencedName) {
					code = "SEM016"
				} else if errors.Is(err, ErrInvalidTypeTarget) {
					code = "SEM015"
				}
				diagnostics = append(diagnostics, source.Diagnostic{
					Code: code, Severity: source.SeverityError,
					Message: fmt.Sprintf("cannot resolve qualified project type %q: %v", reference.Name, err),
					Span: reference.GetSpan(),
				})
				continue
			}
		}
		_, err := scopes.ResolveTypeReference(moduleName, reference)
		if err == nil {
			continue
		}
		if errors.Is(err, ErrUnknownType) && projectReferences != nil {
			if _, _, resolveErr := projectReferences.ResolveUnqualifiedType(reference.Name); resolveErr == nil {
				continue
			} else {
				err = resolveErr
			}
		}
		code := "SEM014"
		switch {
		case errors.Is(err, ErrAmbiguousType), errors.Is(err, ErrAmbiguousReferencedName):
			code = "SEM016"
		case errors.Is(err, ErrInvalidTypeTarget):
			code = "SEM015"
		}
		diagnostics = append(diagnostics, source.Diagnostic{
			Code:     code,
			Severity: source.SeverityError,
			Message:  fmt.Sprintf("cannot resolve type %q: %v", reference.Name, err),
			Span:     reference.GetSpan(),
		})
	}
	return diagnostics
}

// DiagnoseLocalDeclarationTypes validates Dim/Static/Const type references
// nested in procedure statements.
func DiagnoseLocalDeclarationTypes(moduleName string, statements []ast.Statement, scopes *ProjectScopes) []source.Diagnostic {
	return diagnoseLocalDeclarationTypes(moduleName, statements, scopes, nil)
}

// DiagnoseLocalDeclarationTypesWithReferences applies reference-aware type
// validation to Dim/Static/Const declarations nested in procedure bodies.
func DiagnoseLocalDeclarationTypesWithReferences(moduleName string, statements []ast.Statement, scopes *ProjectScopes, references *ProjectReferenceResolver) []source.Diagnostic {
	return diagnoseLocalDeclarationTypes(moduleName, statements, scopes, references)
}

func diagnoseLocalDeclarationTypes(moduleName string, statements []ast.Statement, scopes *ProjectScopes, references *ProjectReferenceResolver) []source.Diagnostic {
	var diagnostics []source.Diagnostic
	var visit func([]ast.Statement)
	visit = func(items []ast.Statement) {
		for _, statement := range items {
			switch node := statement.(type) {
			case *ast.LocalDeclarationStatement:
				if node != nil && node.Declaration != nil {
					diagnostics = append(diagnostics, diagnoseDeclarationTypes(moduleName, node.Declaration, scopes, references)...)
				}
			case *ast.BlockStatement:
				if node != nil {
					visit(node.Statements)
				}
			case *ast.IfStatement:
				if node != nil {
					for _, branch := range node.Branches {
						if branch != nil {
							visit(branch.Body)
						}
					}
					visit(node.ElseBody)
				}
			case *ast.ForStatement:
				if node != nil {
					visit(node.Body)
				}
			case *ast.ForEachStatement:
				if node != nil {
					visit(node.Body)
				}
			case *ast.DoStatement:
				if node != nil {
					visit(node.Body)
				}
			case *ast.WhileStatement:
				if node != nil {
					visit(node.Body)
				}
			case *ast.SelectStatement:
				if node != nil {
					for _, clause := range node.Cases {
						if clause != nil {
							visit(clause.Body)
						}
					}
				}
			case *ast.WithStatement:
				if node != nil {
					visit(node.Body)
				}
			}
		}
	}
	visit(statements)
	return diagnostics
}


// diagnoseArrayDeclarator validates the shape of an array declaration before
// runtime registration. Referenced-project element types are left to the
// reference-aware type resolver until their identity can be projected into
// the local ProjectScopes index.
func diagnoseArrayDeclarator(moduleName string, declaration *ast.VariableDeclarator, scopes *ProjectScopes, references *ProjectReferenceResolver) []source.Diagnostic {
	if declaration == nil || !declaration.IsArray || scopes == nil {
		return nil
	}
	if declaration.Type != nil && len(declaration.Type.ProjectAliases) > 0 {
		// The local scope resolver cannot resolve a project-qualified element
		// type without losing its owner identity. Validate it through the
		// reference graph, then validate array rank/bounds independently with
		// a Variant placeholder so the short name is never rebound locally.
		if references == nil {
			return nil // The type diagnostic reports the unavailable resolver.
		}
		if _, err := references.ResolveQualifiedTypeReference(declaration.Type); err != nil {
			return nil // The type diagnostic reports the qualified resolution error.
		}
		shapeOnly := *declaration
		shapeOnly.Type = nil
		if _, err := scopes.ResolveArrayTypeDescriptor(moduleName, &shapeOnly); err != nil {
			return []source.Diagnostic{{
				Code: "SEM018", Severity: source.SeverityError,
				Message: fmt.Sprintf("invalid array declaration %q: %v", declaration.Name, err),
				Span: declaration.GetSpan(),
			}}
		}
		return nil
	}
	if declaration.Type != nil {
		if _, err := scopes.ResolveTypeReference(moduleName, declaration.Type); err != nil && errors.Is(err, ErrUnknownType) && references != nil {
			if _, _, referenceErr := references.ResolveUnqualifiedType(declaration.Type.Name); referenceErr == nil {
				return nil
			}
		}
	}
	if _, err := scopes.ResolveArrayTypeDescriptor(moduleName, declaration); err != nil {
		return []source.Diagnostic{{
			Code: "SEM018", Severity: source.SeverityError,
			Message: fmt.Sprintf("invalid array declaration %q: %v", declaration.Name, err),
			Span: declaration.GetSpan(),
		}}
	}
	return nil
}
