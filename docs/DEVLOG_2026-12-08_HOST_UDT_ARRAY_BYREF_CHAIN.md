# Mixed Host / UDT / array ByRef chain

## Change

Added `TestHostMemberUDTArrayNestedFieldByRefAliasChain` in
`internal/interpreter/host_udt_array_byref_chain_test.go`.

The test follows a single assignable expression across these storage layers:

`root.Child.Record.Items(0).Payload.Value`

- `root.Child` is a Host-provided nested object member.
- `Record` is a UDT exposed through a Host member.
- `Items` is a UDT array field.
- `Items(0)` selects an array element.
- `Payload.Value` traverses nested UDT fields.

The same final scalar location is supplied twice to a procedure as ByRef parameters. The procedure mutates the first alias and then reads/writes through the second.

## Expected invariants

- Both source occurrences resolve to the same logical storage location.
- Each explicit Host getter executes once; alias handling does not reevaluate the receiver chain.
- Both ByRef parameters observe the same mutation history.
- The modified UDT is committed through the Host setter once.

## Validation status

The regression, development-plan entry, and this log are committed. The GitHub Actions environment has repeatedly reported runner-allocation failures (runner ID 0 with no executed steps); this test is therefore not claimed as passing. Focused and full-suite execution remain required.


## Multidimensional extension

Added `TestHostMemberMultidimensionalUDTArrayNestedFieldByRefAliasChain`.

The test repeats the same mixed storage path with a two-dimensional UDT array field and explicit bounds `1 To 1, -1 To 0`. The source addresses `Items(1, -1)` twice as ByRef arguments. It verifies the two references alias the same nested scalar, the negative lower bound is respected, each explicit Host getter runs twice in total (once per source occurrence), and the Host UDT is committed once.

This is committed regression coverage, not a passing-test claim: Actions runners continue to terminate before job steps start.


## Assertion correction

A review against the existing duplicate-alias regression showed that the expected scalar value must be **6**, not 8. Starting at 2, the first ByRef assignment changes the shared location to 3; the second statement then reads 3 through both aliases and stores 6. Corrected both one-dimensional and multidimensional mixed-chain assertions accordingly. Also removed an unused local type reference from the first test, which would otherwise prevent compilation. These corrections are committed; CI execution is still required.
