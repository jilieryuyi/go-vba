package typelib

// Clone returns an independent structural snapshot of a type library.
// Slices and nested parameter/member/type records are copied. AutomationValue payloads in Default and Value are recursively copied. Other
// opaque payloads remain provider-owned and should be immutable or copied by
// the provider's payload policy.
func (l *Library) Clone() *Library {
	if l == nil {
		return nil
	}
	clone := *l
	if l.References != nil {
		clone.References = append([]Identity(nil), l.References...)
	}
	clone.Types = make([]Type, len(l.Types))
	for i := range l.Types {
		clone.Types[i] = *l.Types[i].Clone()
	}
	clone.Constants = cloneMembers(l.Constants)
	clone.Variables = cloneVariables(l.Variables)
	return &clone
}

func cloneMembers(members []Member) []Member {
	if members == nil {
		return nil
	}
	cloned := make([]Member, len(members))
	for i := range members {
		cloned[i] = members[i]
		cloned[i].Value = cloneAutomationPayload(members[i].Value)
		if members[i].ReturnTypeLibrary != nil {
			identity := *members[i].ReturnTypeLibrary
			cloned[i].ReturnTypeLibrary = &identity
		}
		if members[i].Parameters != nil {
			cloned[i].Parameters = append([]Parameter(nil), members[i].Parameters...)
			for parameterIndex := range members[i].Parameters {
				membersDefault := members[i].Parameters[parameterIndex].Default
				cloned[i].Parameters[parameterIndex].Default = cloneAutomationPayload(membersDefault)
				if members[i].Parameters[parameterIndex].TypeLibrary != nil {
					identity := *members[i].Parameters[parameterIndex].TypeLibrary
					cloned[i].Parameters[parameterIndex].TypeLibrary = &identity
				}
			}
		}
	}
	return cloned
}

func cloneVariables(variables []Variable) []Variable {
	if variables == nil {
		return nil
	}
	cloned := make([]Variable, len(variables))
	for i := range variables {
		cloned[i] = variables[i]
		cloned[i].Value = cloneAutomationPayload(variables[i].Value)
		if variables[i].TypeLibrary != nil {
			identity := *variables[i].TypeLibrary
			cloned[i].TypeLibrary = &identity
		}
	}
	return cloned
}


func cloneAutomationPayload(value any) any {
	switch typed := value.(type) {
	case AutomationValue:
		return cloneAutomationValue(typed)
	case *AutomationValue:
		if typed == nil {
			return (*AutomationValue)(nil)
		}
		cloned := cloneAutomationValue(*typed)
		return &cloned
	default:
		return value
	}
}

func cloneAutomationValue(value AutomationValue) AutomationValue {
	cloned := value
	if value.Bounds != nil {
		cloned.Bounds = append([]ArrayBound(nil), value.Bounds...)
	}
	if value.Elements != nil {
		cloned.Elements = make([]AutomationValue, len(value.Elements))
		for i := range value.Elements {
			cloned.Elements[i] = cloneAutomationValue(value.Elements[i])
		}
	}
	if value.Referent != nil {
		referent := cloneAutomationValue(*value.Referent)
		cloned.Referent = &referent
	}
	if value.Inner != nil {
		inner := cloneAutomationValue(*value.Inner)
		cloned.Inner = &inner
	}
	return cloned
}
