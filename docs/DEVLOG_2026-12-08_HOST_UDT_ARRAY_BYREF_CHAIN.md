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
