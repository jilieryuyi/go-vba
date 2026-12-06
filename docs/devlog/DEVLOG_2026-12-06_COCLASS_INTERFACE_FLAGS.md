# CoClass default and source interface classification

## Problem

COM Type Library `ImplementedInterfaces` records carry implementation flags. Treating every entry as an ordinary inherited interface incorrectly exposes source/event interface members through normal CoClass member lookup and can lose a default interface when only the IMPLTYPEFLAG_FDEFAULT metadata is populated.

## Implementation

- CoClass default interface selection now honors `DefaultInterfaceRef`, the legacy `DefaultInterface` name, and the `Default` flag on `ImplementedInterfaces`. Conflicting explicit default declarations fail registration.
- Entries marked `Source` are routed exclusively to source-interface metadata and are excluded from ordinary inherited-member lookup.
- Non-source implemented interfaces remain in the CoClass interface graph; the selected default interface is represented by the CoClass base-interface edge rather than duplicated as a secondary edge.
- Qualified default and source interface references resolve only when the target library is declared in the CoClass library's `References` and is included in the same atomic registration batch.
- Source-interface targets must be marked as source interfaces in their own Type Library definitions.

## Regression coverage

- A flagged CoClass distinguishes its default interface, secondary implemented interface, and source/event interface; event members do not leak into ordinary member dispatch.
- Qualified `DefaultInterfaceRef` and `SourceInterfaceRefs` resolve across referenced Type Libraries.

## Commits

- Runtime classification and qualified reference resolution: `dcbfe40f`
- CoClass implementation-flag regression: `12280003`
- Qualified CoClass reference regression: `08ed3b84`

## Verification

No local Go test/gofmt/vet result or completed CI run is confirmed for this change.
