# Qualified cross-library default interface resolution

## Problem

A CoClass can expose a default interface declared by a referenced Type Library. The semantic resolver previously looked up `DefaultInterface` only in the CoClass's own library. This ignored the qualified `DefaultInterfaceRef.Library` identity and could either reject a valid reference or select the wrong interface when names collide.

## Changes

- `ResolveExternalDefaultMember` now honors `DefaultInterfaceRef`.
- A reference without a library identity continues to resolve in the CoClass's own library for backward compatibility.
- A qualified reference resolves by exact Type Library identity and case-insensitive type name.
- `ProjectScopes` retains all loaded Type Library snapshots in `ExternalLibraries`. This is deliberately separate from ordinary unqualified scope lookup, which applies name-precedence rules and may hide colliding names.
- Missing and ambiguous qualified targets return explicit semantic errors.

## Regression coverage

`TestResolveExternalDefaultMemberUsesQualifiedCrossLibraryInterface` builds a CoClass library that contains a same-named local `ICollection` while its qualified default interface points to a different referenced library. The resolver must return `ICollection.Item` from the referenced library, not the local collision.

## Commits

- `180239ba366c53dc98b73a31151f02ad6d33cc4f` — qualified default interface lookup.
- `118c487306ebcdbccb5fce275fa16e6ec9656554` — cross-library regression.
- `acb3341aea678a0e165920a736731a7da565f439` — retain loaded library snapshots.
- `b0a69e0414edd0a387eafeae01ea722a12137c8e` — resolve exact identity despite name shadowing.
- `ac5383dbcb7f14ca0543ae0c05c935af10610e4a` — name-collision regression.


- Follow-up correctness fix: the resolved symbol now carries the referenced interface's own `ExternalLibrary` identity (not the CoClass library identity), so downstream DISPID/type metadata remains paired with the declaring library. Commit: `49620d18a1c551de09ff9adb5a211ff6ac0b50f1`.

## Validation

No local Go test or gofmt execution is available in this session. CI must run formatting, focused semantic tests, `go test ./...`, race, vet, and Windows/amd64 Automation validation before this change can be marked verified.
