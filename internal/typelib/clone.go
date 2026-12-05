package typelib

// Clone returns an independent structural snapshot of a type library.
// Slices and nested parameter/member/type records are copied. Values stored in
// Default and Value remain opaque payloads; providers should use immutable
// scalar values there or own their payload-copy policy.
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
	clone.Types[i].Variables = cloneVariables(l.Types[i].Variables)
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
		if members[i].ReturnTypeLibrary != nil {
			identity := *members[i].ReturnTypeLibrary
			cloned[i].ReturnTypeLibrary = &identity
		}
		if members[i].Parameters != nil {
			cloned[i].Parameters = append([]Parameter(nil), members[i].Parameters...)
			for parameterIndex := range members[i].Parameters {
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
		if variables[i].TypeLibrary != nil {
			identity := *variables[i].TypeLibrary
			cloned[i].TypeLibrary = &identity
		}
	}
	return cloned
}
