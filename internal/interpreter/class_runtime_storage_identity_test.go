package interpreter

import "testing"

func TestHostArgumentStorageIdentitySeparatesAdapterAndPositionNamespaces(t *testing.T) {
	adapter := hostArgumentStorageIdentity{
		kind:     hostArgumentStorageByAdapter,
		identity: "argument:0",
	}
	position := hostArgumentStorageIdentity{
		kind:     hostArgumentStorageByPosition,
		position: 0,
	}
	if adapter == position {
		t.Fatal("adapter identity must not collide with a positional fallback")
	}
}

func TestHostArgumentStorageIdentityGroupsOnlyEqualAdapterKeys(t *testing.T) {
	first := hostArgumentStorageIdentity{kind: hostArgumentStorageByAdapter, identity: "host-cell-1"}
	repeated := hostArgumentStorageIdentity{kind: hostArgumentStorageByAdapter, identity: "host-cell-1"}
	other := hostArgumentStorageIdentity{kind: hostArgumentStorageByAdapter, identity: "host-cell-2"}
	if first != repeated {
		t.Fatal("equal adapter identities should group the same Host storage location")
	}
	if first == other {
		t.Fatal("different adapter identities must remain independent")
	}
}

func TestHostArgumentStorageIdentityKeepsLegacyArgumentsIndependent(t *testing.T) {
	first := hostArgumentStorageIdentity{kind: hostArgumentStorageByPosition, position: 0}
	second := hostArgumentStorageIdentity{kind: hostArgumentStorageByPosition, position: 1}
	if first == second {
		t.Fatal("legacy references without adapter identity must not be aliased")
	}
}
