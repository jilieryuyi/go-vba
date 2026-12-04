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
	if declaration == nil || scopes == nil {
		return nil
	}
	var references []*ast.TypeReference
	var structuralDiagnostics []source.Diagnostic
	add := func(reference *ast.TypeReference) {
		if reference != nil {
			references = append(references, reference)
		}
	}
	addParameters := func(parameters []*ast.Parameter) {
		for _, parameter := range parameters {
			if parameter != nil {
				add(parameter.Type)
			}
		}
	}
	switch node := declaration.(type) {
	case *ast.VariableDeclaration:
		for _, variable := range node.Variables {
			if variable != nil {
				add(variable.Type)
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
			if field != nil {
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
			}
		}
		for _, field := range node.Fields {
			if field != nil {
				add(field.Type)
			}
		}
	case *ast.EventDeclaration:
		addParameters(node.Parameters)
	case *ast.ExternalDeclaration:
		addParameters(node.Parameters)
		add(node.ReturnType)
	}
	return append(structuralDiagnostics, diagnoseTypeReferenceList(moduleName, references, scopes)...)
}

func diagnoseTypeReferenceList(moduleName string, references []*ast.TypeReference, scopes *ProjectScopes) []source.Diagnostic {
	var diagnostics []source.Diagnostic
	for _, reference := range references {
		if reference == nil {
			continue
		}
		if _, err := scopes.ResolveTypeReference(moduleName, reference); err != nil {
			code := "SEM014"
			switch {
			case errors.Is(err, ErrAmbiguousType):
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
	}
	return diagnostics
}

// DiagnoseDeclarationTypesWithReferences validates declaration types against
// the local project first and then against its loaded project references.
// This mirrors VBA's unqualified project-reference type lookup without
// weakening the existing local-scope diagnostics.
func DiagnoseDeclarationTypesWithReferences(moduleName string, declaration ast.Declaration, scopes *ProjectScopes, references *ProjectReferenceResolver) []source.Diagnostic {
	if declaration == nil || scopes == nil {
		return nil
	}
	var typeReferences []*ast.TypeReference
	var structural []source.Diagnostic
	add := func(reference *ast.TypeReference) {
		if reference != nil {
			typeReferences = append(typeReferences, reference)
		}
	}
	addParameters := func(parameters []*ast.Parameter) {
		for _, parameter := range parameters {
			if parameter != nil {
				add(parameter.Type)
			}
		}
	}
	switch node := declaration.(type) {
	case *ast.VariableDeclaration:
		for _, variable := range node.Variables {
			if variable != nil { add(variable.Type) }
		}
	case *ast.ConstantDeclaration:
		add(node.Type)
	case *ast.ProcedureDeclaration:
		add(node.ReturnType)
		addParameters(node.Parameters)
	case *ast.UserTypeDeclaration:
		seen := make(map[string]bool, len(node.Fields))
		for _, field := range node.Fields {
			if field == nil { continue }
			key := normalizeName(field.Name)
			if seen[key] {
				structural = append(structural, source.Diagnostic{Code:"SEM017", Severity:source.SeverityError, Message:fmt.Sprintf("duplicate UDT field name %q (field names are case-insensitive)", field.Name), Span:field.GetSpan()})
			} else { seen[key] = true }
			add(field.Type)
		}
	case *ast.EventDeclaration:
		addParameters(node.Parameters)
	case *ast.ExternalDeclaration:
		addParameters(node.Parameters)
		add(node.ReturnType)
	}
	return append(structural, diagnoseTypeReferenceListWithReferences(moduleName, typeReferences, scopes, references)...)
}

func diagnoseTypeReferenceListWithReferences(moduleName string, referencesToCheck []*ast.TypeReference, scopes *ProjectScopes, references *ProjectReferenceResolver) []source.Diagnostic {
	var diagnostics []source.Diagnostic
	for _, reference := range referencesToCheck {
		if reference == nil { continue }
		_, err := scopes.ResolveTypeReference(moduleName, reference)
		if err == nil { continue }
		if errors.Is(err, ErrUnknownType) && references != nil {
			if _, _, resolveErr := references.ResolveUnqualifiedType(reference.Name); resolveErr == nil {
				continue
			} else if resolveErr != nil {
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
		diagnostics = append(diagnostics, source.Diagnostic{Code:code, Severity:source.SeverityError, Message:fmt.Sprintf("cannot resolve type %q: %v", reference.Name, err), Span:reference.GetSpan()})
	}
	return diagnostics
}

// DiagnoseLocalDeclarationTypesWithReferences applies the same reference-aware
// type validation to Dim/Static/Const declarations nested in procedure bodies.
func DiagnoseLocalDeclarationTypesWithReferences(moduleName string, statements []ast.Statement, scopes *ProjectScopes, references *ProjectReferenceResolver) []source.Diagnostic {
	var diagnostics []source.Diagnostic
	var visit func([]ast.Statement)
	visit = func(items []ast.Statement) {
		for _, statement := range items {
			switch node := statement.(type) {
			case *ast.LocalDeclarationStatement:
				if node != nil && node.Declaration != nil {
					diagnostics = append(diagnostics, DiagnoseDeclarationTypesWithReferences(moduleName, node.Declaration, scopes, references)...)
				}
			case *ast.BlockStatement: visit(node.Statements)
			case *ast.IfStatement:
				for _, branch := range node.Branches { if branch != nil { visit(branch.Body) } }
				visit(node.ElseBody)
			case *ast.ForStatement: visit(node.Body)
			case *ast.ForEachStatement: visit(node.Body)
			case *ast.DoStatement: visit(node.Body)
			case *ast.WhileStatement: visit(node.Body)
			case *ast.SelectStatement:
				for _, clause := range node.Cases { if clause != nil { visit(clause.Body) } }
			case *ast.WithStatement: visit(node.Body)
			}
		}
	}
	visit(statements)
	return diagnostics
}

// DiagnoseLocalDeclarationTypes validates Dim/Static/Const type references
// nested in procedure statements.
func DiagnoseLocalDeclarationTypes(moduleName string, statements []ast.Statement, scopes *ProjectScopes) []source.Diagnostic {
	var diagnostics []source.Diagnostic
	var visit func([]ast.Statement)
	visit = func(items []ast.Statement) {
		for _, statement := range items {
			switch node := statement.(type) {
			case *ast.LocalDeclarationStatement:
				if node != nil && node.Declaration != nil {
					diagnostics = append(diagnostics, DiagnoseDeclarationTypes(moduleName, node.Declaration, scopes)...)
				}
			case *ast.BlockStatement:
				visit(node.Statements)
			case *ast.IfStatement:
				for _, branch := range node.Branches {
					if branch != nil {
						visit(branch.Body)
					}
				}
				visit(node.ElseBody)
			case *ast.ForStatement:
				visit(node.Body)
			case *ast.ForEachStatement:
				visit(node.Body)
			case *ast.DoStatement:
				visit(node.Body)
			case *ast.WhileStatement:
				visit(node.Body)
			case *ast.SelectStatement:
				for _, clause := range node.Cases {
					if clause != nil {
						visit(clause.Body)
					}
				}
			case *ast.WithStatement:
				visit(node.Body)
			}
		}
	}
	visit(statements)
	return diagnostics
}
