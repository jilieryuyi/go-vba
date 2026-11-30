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

If a qualified lookup still identifies more than one exported declaration within the selected module, project analysis emits SEM013 over the complete qualified member expression. This code is reserved for ambiguity, distinct from missing alias/module/member failures.

Unqualified imported-name ambiguity is not yet promoted to a source diagnostic. The import scope prevents a lower-priority reference from silently replacing an ambiguous higher-priority export, but the source binding pass still needs to retain the relevant identifier span.
