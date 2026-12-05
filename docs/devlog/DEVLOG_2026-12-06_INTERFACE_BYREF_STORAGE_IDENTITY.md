# Interface object identity versus ByRef storage identity

## Regression

Added `TestDistinctInterfaceByRefSlotsShareObjectIdentityNotStorage`.

Two independently declared interface variables reference the same concrete class instance through different interface contracts. A ByRef procedure receives both references, confirms that VBA `Is` sees the same object, and replaces only the first reference.

The expected result distinguishes two identities:

- Object identity: both references initially identify the same object.
- Storage identity: each caller variable has its own assignable location, so replacing one ByRef parameter must not rebind the other.

## Runtime review

The existing interface projection wrappers expose concrete object identity through `VBAObjectIdentity`, while ByRef binding retains the caller's variable cell. This test protects the boundary between those two concepts.

No production runtime change is claimed in this pass.

## Verification

- Regression test commit: `b62c5c52`.
- No local Go test execution was performed; CI verification is pending.
