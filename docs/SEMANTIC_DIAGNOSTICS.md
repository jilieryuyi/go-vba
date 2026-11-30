# Semantic diagnostics

This document records the initial semantic diagnostic contract. Semantic diagnostics are separate from Parser diagnostics (PAR codes) and use the SEM prefix.

## Current codes

| Code | Meaning |
|---|---|
| SEM001 | Semantic analysis received an invalid module input |
| SEM002 | Duplicate module Option statement |
| SEM003 | Option Explicit has an unsupported value |
| SEM004 | Option Compare is missing or invalid |
| SEM005 | Option Base is not 0 or 1 |
| SEM006 | Unknown Option statement |
| SEM007 | Option Explicit found an unresolved identifier |
| SEM008 | Friend is used outside a class/form procedure declaration |
| SEM009 | A class/form module constant is not Private |
| SEM010 | Property Get/Let/Set access levels do not match |
| SEM011 | Option Private must be followed by Module |

## Contract

- Codes are stable identifiers; do not reuse a code for a different condition.
- Diagnostics use source.Diagnostic and must carry a non-empty code/message, severity, and a meaningful source span.
- A diagnostic must describe a static condition that the current semantic pass can establish. Do not report runtime behavior as a compile-time fact.
- When a rule depends on an incomplete symbol catalog or missing project reference, preserve the unresolved binding rather than guessing.

## SEM010 — Property accessor visibility

A same-name Property Get/Let/Set group must use one effective access level. The analyzer compares the result of EffectiveAccess, so an omitted modifier and an explicit Public modifier are equivalent where the declaration's default is Public. A mismatch produces one SEM010 diagnostic for the property group.

SEM010 does not validate accessor parameter lists, index parameter compatibility, the final value parameter of Property Let/Set, or the return type of Property Get. Those checks require signature analysis and remain out of scope for this diagnostic.

## Validation

Every new semantic diagnostic requires tests for:
1. the triggering condition and expected code;
2. a nearby valid case that must not trigger;
3. a valid source span;
4. project-level aggregation when the diagnostic is part of the integrated analysis entry point.

## SEM011 — Option Private Module

The valid form is Option Private Module. The parser's generic OptionStatement representation stores Private as the option name and Module as its value; semantic analysis validates this pair and sets ModuleOptions.PrivateModule. Missing or unsupported values produce SEM011. The flag is retained as module metadata and is applied by the initial cross-project export view.


## SEM012 — Qualified project-reference lookup failure

A dotted expression rooted at a declared project-reference alias is resolved as `Alias.Module.Member`. If the alias has no loaded target, the module is not exported, or the member is absent from the module's export view, project analysis emits SEM012 over the complete qualified member expression. Ordinary object member access is not interpreted as a project reference unless its root resolves to a declared reference alias.

The resolver API continues to expose typed errors (`ErrUnknownProjectReference`, `ErrUnknownReferencedModule`, and `ErrUnknownReferencedMember`) for callers that perform lookup outside the integrated source analysis.

## SEM013 — Ambiguous qualified project-reference member

If a qualified lookup still identifies more than one exported declaration within the selected module, project analysis emits SEM013 over the complete qualified member expression. The same code is emitted over the identifier span when an unqualified name is absent from the local/project/built-in scope but is ambiguous in the loaded project references. In that case SEM007 is suppressed so the user receives one precise ambiguity diagnostic rather than a misleading undeclared-name error.


## SEM014 — Unknown type name

A declared type reference does not resolve to an intrinsic type, Variant/Object category, visible project Enum/UDT/Class declaration, or loaded project-reference Enum/UDT export. This diagnostic is independent of Option Explicit because type references are compile-time declarations.

## SEM015 — Type reference does not name a type

The identifier is visible but resolves to a declaration category that cannot be used as a type, such as a procedure or variable.

## SEM016 — Ambiguous type name

More than one visible Enum or UDT declaration has the requested type name. The analyzer reports the type reference span rather than selecting a declaration by module iteration order.

These diagnostics cover the initial name-resolution layer only. They do not imply full expression type inference, field/member checking, Type Library loading, or runtime type enforcement.


SEM015 also covers reserved value subtypes that are not valid declared types. In particular, VBA Decimal values are represented as a Variant subtype and are created through conversion (for example, CDec); `As Decimal` is not a valid declaration type.


## SEM017 — Property accessor parameter count

A Property Let/Set declaration must include a final value parameter. When a Property Get accessor exists, its index parameter count must match the setter's parameter count minus that final value parameter. When both Let and Set exist, their index parameter counts must agree.

## SEM018 — Property index parameter mismatch

Corresponding index parameters in Property Get/Let/Set must have compatible declared types and matching ByRef/ByVal, Optional, and ParamArray modifiers.

## SEM019 — Property value type mismatch

The final value parameter of Property Let/Set must have the same declared type as the Property Get return type. An omitted type is treated as Variant for this initial signature comparison.

These checks are an initial signature contract, not a complete implementation of VBA property invocation, named-argument binding, or object assignment semantics.
