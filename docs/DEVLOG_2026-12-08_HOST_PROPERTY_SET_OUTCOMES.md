# Development log — Host Property Set outcomes

Date: 2026-12-08

## Implementation

Added optional runtime interfaces:

- `MemberSetWriterWithOutcome`
- `IndexedMemberSetWriterWithOutcome`

Both return `(committed bool, err error)`. Ordinary and indexed Host l-value writes prefer these interfaces for VBA Set assignment. A callback that reports committed=true with an error is tagged with the interpreter's committed-assignment marker. A callback returning false with nil error is rejected.

Existing Property Set interfaces remain source-compatible and supported.

## Regression tests

Added direct tests for ordinary and indexed Host Property Set callbacks that publish their new value and then return an error. The tests assert that the committed-assignment marker survives the Host setter path.

## Commits

- Runtime interfaces: `a62f68ac2ebfbdac15f566f5212cd90a37807c54`
- Interpreter integration: `18c772714fda541d29eb4d1f4a34a178bf64db9c`
- Regression tests: `54eae7a6ee3aa88c639249b8a2c8777b0edb31e6`

## Validation

Latest Actions run `48042298840` is marked failed, but both jobs expose `steps=null` and `logs_url=null`. This does not identify a source/test failure. No Go tests have been confirmed passing.
