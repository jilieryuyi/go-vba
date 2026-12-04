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
	clone.Types = make([]Type, len(l.Types))
	for i := range l.Types {
		clone.Types[i] = l.Types[i]
		clone.Types[i].Members = cloneMembers(l.Types[i].Members)
		if l.Types[i].SourceInterfaces != nil {
			clone.Types[i].SourceInterfaces = append([]string(nil), l.Types[i].SourceInterfaces...)
		}
	}
	clone.Constants = cloneMembers(l.Constants)
	return &clone
}

func cloneMembers(members []Member) []Member {
	if members == nil {
		return nil
	}
	cloned := make([]Member, len(members))
	for i := range members {
		cloned[i] = members[i]
		if members[i].Parameters != nil {
			cloned[i].Parameters = append([]Parameter(nil), members[i].Parameters...)
		}
	}
	return cloned
}
