# 2026-12-05 — Raw Automation descriptor flags in snapshot round trips

## Change

Added a codec regression that imports a Type Library descriptor, serializes it with `MarshalLibrary`, restores it with `UnmarshalLibrary`, and asserts complete structural equality.

The fixture verifies preservation of:

- Module-level and type-level VARDESC `VARFLAGS`, including unknown bits.
- FUNCDESC `FUNCFLAGS`, including unknown bits.
- PARAMDESC `PARAMFLAGS`, including unknown bits.
- External type-library qualification for a variable.
- ByRef, Optional, HasDefault, and the typed default payload.

It also verifies that semantic VARFLAGS accessors still return the correct result after restoration.

## Commit and validation

- Commit: `7944ebf01ac44899bd60fc65cd0ba713313594fd`.
- CI has not yet executed test steps for this change.
