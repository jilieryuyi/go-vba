// resolveClassDefaultMember validates member-scoped VB_UserMemId attributes
// before exposing a default member. Invalid metadata must fail class
// registration rather than silently producing an object with no default.
func resolveClassDefaultMember(className string, attributes []*ast.Attribute, procedures map[string][]*ast.ProcedureDeclaration) (string, error) {
	const suffix = ".VB_UserMemId"
	defaultMember := ""
	seenDefaultAttribute := false
	for _, attribute := range attributes {
		if attribute == nil {
			continue
		}
		name := strings.TrimSpace(attribute.Name)
		if len(name) <= len(suffix) || !strings.EqualFold(name[len(name)-len(suffix):], suffix) {
			continue
		}
		memberName := strings.TrimSpace(name[:len(name)-len(suffix)])
		if memberName == "" || attribute.Value == nil {
			return "", fmt.Errorf("%w: invalid VB_UserMemId attribute in class %s", ErrUnsupportedStatement, className)
		}
		number, numeric := attributeNumber(attribute.Value)
		if !numeric {
			return "", fmt.Errorf("%w: %s.VB_UserMemId must have an integer literal value", ErrUnsupportedStatement, memberName)
		}
		if number != 0 {
			continue
		}
		if seenDefaultAttribute {
			return "", fmt.Errorf("%w: duplicate or multiple default member attributes in class %s", ErrUnsupportedStatement, className)
		}
		seenDefaultAttribute = true
		declarations := procedures[normalizeIdentifier(memberName)]
		if len(declarations) == 0 {
			return "", fmt.Errorf("%w: default member %s.%s is not declared", ErrUnsupportedStatement, className, memberName)
		}
		publicGetterCount := 0
		publicSetterCount := 0
		for _, declaration := range declarations {
			if declaration == nil || declaration.Access == ast.PrivateAccess {
				continue
			}
			switch declaration.Kind {
			case ast.FunctionProcedure, ast.PropertyGetProcedure:
				publicGetterCount++
			case ast.PropertyLetProcedure, ast.PropertySetProcedure:
				// A write-only default member is valid for indexed/default
				// assignment even when it has no Property Get counterpart.
				publicSetterCount++
			}
		}
		if publicGetterCount == 0 && publicSetterCount == 0 {
			return "", fmt.Errorf("%w: default member %s.%s has no publicly callable Property Get, Function, Property Let or Property Set", ErrUnsupportedStatement, className, memberName)
		}
		if publicGetterCount > 1 {
			return "", fmt.Errorf("%w: default member %s.%s resolves to multiple public Property Get or Function procedures", ErrUnsupportedStatement, className, memberName)
		}
		defaultMember = memberName
	}
	return defaultMember, nil
}
