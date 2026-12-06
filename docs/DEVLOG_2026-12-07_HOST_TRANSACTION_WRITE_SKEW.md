# Host transaction read-set validation and write-skew prevention

## Regression scenario

Added `TestHostTransactionReadSetValidationPreventsWriteSkew` using two locations with the invariant:

`A1 != 0 || B1 != 0`

Two transactions begin from the same snapshot, both read both locations, and stage disjoint writes:

- Transaction 1 stages `A1 = 0`.
- Transaction 2 stages `B1 = 0`.

If validation checked only the write set, both transactions could commit and violate the invariant. The test requires the first commit to succeed and the second to return the typed `ErrHostArgumentTransactionConflict`, because the second transaction's read set includes the location changed by the first commit.

The final state must be exactly one complete winner (`A1=0, B1=1` in the deterministic commit order); both values may not become zero. It also checks versions and Close counts.

## Contract boundary

This test exercises the synchronized adapter conformance fixture. It demonstrates the required adapter behavior: validate the complete declared read/write set (or provide an equivalent serializable conflict protocol), not merely staged locations. A real adapter must include every location whose value influenced the decision in its transaction descriptor. If an input location is omitted from the declared set, the coordinator cannot detect that dependency.

No production code or public interface changed.

## Verification

Not executed locally. CI must reach actual Go test steps before a pass is claimed. Required checks remain formatting, full tests, race detector, vet, and Windows native Automation.

## Commit

- `01912bc81b6c1566f17f06b60a1262ca09abe889`
