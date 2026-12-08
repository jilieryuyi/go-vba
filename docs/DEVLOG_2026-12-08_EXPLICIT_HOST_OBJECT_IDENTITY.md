# Development log — explicit Host object identity

Date: 2026-12-08

## Runtime contract

Added optional `runtime.HostObjectIdentity`:

```go
type HostObjectIdentity interface {
    HostObjectIdentity() string
}
```

The identifier must be non-empty, stable for the object's lifetime, and unique across distinct live object instances in the interpreter process. This contract is specifically for adapters backed by non-comparable Go values (maps, slices, or wrappers containing them).

## Interpreter behavior

The common Host property identity helper now:
- Uses the receiver interface directly when its dynamic Go type is comparable.
- Uses an explicit HostObjectIdentity token when the receiver is non-comparable.
- Returns no shared identity when a non-comparable receiver does not implement the contract.

Member name normalization and evaluated index arguments remain part of the storage key, so different members or indexed locations are not merged.

## Regression coverage

Tests cover the identity helper and the actual ordinary Host member l-value factory.

## Validation

Changes are committed to main. No gofmt, compilation, or test execution result is available in this session; CI runner jobs have not produced step logs.
