# Development Log — Inherited External Member Lookup

Date: 2026-12-08

## Changes

- Extended `ResolveExternalMembers` from direct-interface-only lookup to root-first interface inheritance lookup through the TypeLib resolver.
- CoClass lookup starts from its declared default interface, including the normalized `ImplementedInterfaces.Default` fallback, and follows qualified cross-library base interfaces.
- Every returned symbol retains the actual declaring interface and Type Library identity. Constants with no Automation invocation kind remain resolvable.
- Invocation-specific and unqualified lookup select the nearest interface declaration family first. Derived redeclarations replace the inherited family as a unit, preventing a derived getter from being paired with a base setter.
- Added regression tests for inherited `Count`, derived method redeclaration/DISPID precedence, and accessor-family coherence.

## Commits

- Implementation: `0283235e0da196a6431c786ef83f366933281fe4`
- Nearest-declaration behavior: `52c9936b8e670ea2246dd678916cb16ceda82474`
- Tests: `2af39a84d09201b2023c09c8a494d2b66e3e0eef`

## Validation

GitHub Actions run [47954210988](https://github.com/jilieryuyi/go-vba/actions/runs/47954210988) failed before job steps were created (`steps: null`) for both Linux and Windows jobs. Failed jobs were re-run; the re-run result is pending.

No test pass is claimed. Formatting, focused semantic tests, full `go test ./...`, race, vet, and Windows/amd64 Automation validation remain outstanding.
