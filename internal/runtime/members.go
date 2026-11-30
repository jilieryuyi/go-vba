package runtime

// MemberReader exposes a readable member on an opaque host object. Names are
// VBA identifiers and are matched case-insensitively by the adapter.
type MemberReader interface {
	ReadMember(name string) (Variant, error)
}

// MemberInvoker exposes a callable method or indexed Property Get on a host
// object. The adapter owns overload resolution and host-specific semantics.
type MemberInvoker interface {
	InvokeMember(name string, arguments []Variant) (Variant, error)
}

// MemberLetWriter handles VBA Let-style assignment to a host member.
type MemberLetWriter interface {
	LetMember(name string, value Variant) error
}

// MemberSetWriter handles VBA Set-style object-reference assignment.
type MemberSetWriter interface {
	SetMember(name string, value Variant) error
}


// IndexedMemberLetWriter handles a Property Let assignment whose target has
// index arguments, such as obj.Item(1) = value.
type IndexedMemberLetWriter interface {
	LetMemberWithArguments(name string, arguments []Variant, value Variant) error
}

// IndexedMemberSetWriter handles an indexed Property Set assignment.
type IndexedMemberSetWriter interface {
	SetMemberWithArguments(name string, arguments []Variant, value Variant) error
}
