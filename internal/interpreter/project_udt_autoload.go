package interpreter

import (
	"errors"
	"fmt"
	"strings"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/project"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

// importReferencedTypesUsedByProject discovers external Enum and UDT names appearing in
// module declarations and local declarations, then imports each complete
// dependency graph before any module is registered. Local declarations retain
// precedence; only names unresolved by the consumer project's own scopes are
// considered for project-reference lookup.
func importReferencedTypesUsedByProject(context *EvaluationContext, model *project.Project, analysis *semantic.ProjectAnalysis) error {
	if context == nil || model == nil || analysis == nil || analysis.References == nil || len(model.References) == 0 {
		return nil
	}
	scopes, err := semantic.BuildProjectScopes(model)
	if err != nil {
		return err
	}

	aliasesByIdentity := make(map[string]string)
	projectsByIdentity := make(map[string]*project.Project)
	for _, reference := range model.References {
		if reference.Target == nil {
			continue
		}
		identity := reference.Target.Identity()
		if _, exists := aliasesByIdentity[identity]; !exists {
			aliasesByIdentity[identity] = reference.Name
			projectsByIdentity[identity] = reference.Target
		}
	}

	seen := make(map[string]bool)
	for _, module := range model.Modules {
		if module == nil || module.Syntax == nil {
			continue
		}
		var typeReferences []*ast.TypeReference
		for _, declaration := range module.Syntax.Declarations {
			typeReferences = appendDeclarationTypeReferences(typeReferences, declaration)
			if procedure, ok := declaration.(*ast.ProcedureDeclaration); ok && procedure != nil {
				typeReferences = collectStatementTypeReferences(typeReferences, procedure.Body)
			}
		}
		typeReferences = collectStatementTypeReferences(typeReferences, module.Syntax.Body)

		for _, typeReference := range typeReferences {
			if typeReference == nil || typeReference.IsObject || typeReference.IsVariant {
				continue
			}
			name := strings.TrimSpace(typeReference.Name)
			key := normalizeIdentifier(name)
			if key == "" || seen[key] {
				continue
			}

			if _, localErr := scopes.ResolveTypeReference(module.Name, typeReference); localErr == nil {
				continue
			} else if !errors.Is(localErr, semantic.ErrUnknownType) {
				return fmt.Errorf("resolve local type %s in module %s: %w", name, module.Name, localErr)
			}

			symbol, resolveErr := analysis.References.ResolveUnqualified(name)
			if resolveErr != nil {
				return fmt.Errorf("resolve referenced type %s used by module %s: %w", name, module.Name, resolveErr)
			}
			if symbol == nil {
				continue
			}
			alias := aliasesByIdentity[symbol.ProjectIdentity]
			switch symbol.Kind {
			case semantic.EnumSymbol:
				target := projectsByIdentity[symbol.ProjectIdentity]
				if target == nil {
					return fmt.Errorf("referenced Enum %s is exported by an unknown project identity %s", name, symbol.ProjectIdentity)
				}
				var ownerModule *ast.Module
				for _, candidate := range target.Modules {
					if candidate != nil && candidate.Syntax != nil && strings.EqualFold(candidate.Name, symbol.ModuleName) {
						ownerModule = candidate.Syntax
						break
					}
				}
				if ownerModule == nil {
					return fmt.Errorf("referenced Enum %s has no owning module %s in project %s", name, symbol.ModuleName, target.Name)
				}
				resolved := semantic.ResolvedType{
					Name: symbol.Name, Kind: semantic.EnumType, Symbol: symbol,
					ProjectIdentity: symbol.ProjectIdentity, ModuleName: symbol.ModuleName,
				}
				if err := context.ImportReferencedEnum(resolved, ownerModule); err != nil {
					return fmt.Errorf("auto-import referenced Enum %s from %s.%s: %w", name, alias, symbol.ModuleName, err)
				}
				seen[key] = true
			case semantic.UserTypeSymbol:
				if alias == "" {
					return fmt.Errorf("referenced UDT %s is exported by an unknown project identity %s", name, symbol.ProjectIdentity)
				}
				if err := context.ImportReferencedUserTypeGraphFromResolver(analysis.References, alias, symbol.ModuleName, symbol.Name); err != nil {
					return fmt.Errorf("auto-import referenced UDT %s from %s.%s: %w", name, alias, symbol.ModuleName, err)
				}
				seen[key] = true
			}
		}
	}
	return nil
}

func appendDeclarationTypeReferences(out []*ast.TypeReference, declaration ast.Declaration) []*ast.TypeReference {
	add := func(reference *ast.TypeReference) {
		if reference != nil {
			out = append(out, reference)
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
	return out
}

func collectStatementTypeReferences(out []*ast.TypeReference, statements []ast.Statement) []*ast.TypeReference {
	for _, statement := range statements {
		switch node := statement.(type) {
		case *ast.LocalDeclarationStatement:
			if node != nil {
				out = appendDeclarationTypeReferences(out, node.Declaration)
			}
		case *ast.BlockStatement:
			if node != nil {
				out = collectStatementTypeReferences(out, node.Statements)
			}
		case *ast.IfStatement:
			if node == nil {
				continue
			}
			for _, branch := range node.Branches {
				if branch != nil {
					out = collectStatementTypeReferences(out, branch.Body)
				}
			}
			out = collectStatementTypeReferences(out, node.ElseBody)
		case *ast.ForStatement:
			if node != nil {
				out = collectStatementTypeReferences(out, node.Body)
			}
		case *ast.ForEachStatement:
			if node != nil {
				out = collectStatementTypeReferences(out, node.Body)
			}
		case *ast.DoStatement:
			if node != nil {
				out = collectStatementTypeReferences(out, node.Body)
			}
		case *ast.WhileStatement:
			if node != nil {
				out = collectStatementTypeReferences(out, node.Body)
			}
		case *ast.SelectStatement:
			if node == nil {
				continue
			}
			for _, clause := range node.Cases {
				if clause != nil {
					out = collectStatementTypeReferences(out, clause.Body)
				}
			}
		case *ast.WithStatement:
			if node != nil {
				out = collectStatementTypeReferences(out, node.Body)
			}
		}
	}
	return out
}
