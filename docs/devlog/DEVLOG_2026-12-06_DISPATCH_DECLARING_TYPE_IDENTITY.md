# External dispatch carries declaring type identity

## Change

The semantic binding now retains a canonical `typelib.TypeIdentity`, but the runtime-neutral dispatch request previously forwarded only the library identity and display type name. That discarded the declaration identity at the Host Adapter boundary.

This change adds `runtime.DispatchRequest.TypeIdentity`. `BuildExternalDispatchRequest` forwards the canonical key when the binding has a qualified Type Library identity and rejects a descriptor whose declaring type belongs to a different library than the binding's `LibraryIdentity`.

The field remains empty for legacy/manual dispatch requests that do not carry type-library metadata, preserving the existing name-only compatibility path.

## Regression coverage

- The external dispatch metadata test asserts the exact canonical type identity reaches the runtime request.
- A negative test asserts a declaring type/library mismatch is rejected before constructing a host request.

## Commits

- Runtime contract: `2565ecd3`
- Interpreter forwarding and validation: `d391c878`
- Regression tests: `827afb79`

## Verification

The repository CI workflow runs gofmt, `go test ./...`, and `go vet ./...` on Linux and Windows. No completed workflow result is claimed for these commits yet.
