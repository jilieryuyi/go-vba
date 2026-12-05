# Module-aware InStr, InStrRev, and Replace — 2026-12-06

## Implementation

Updated the string search/replacement intrinsics to read the active module's comparison option from the evaluation context.

- `InStr` now inherits `Option Compare` when Compare is omitted or `vbUseCompareOption (-1)`; explicit Binary/Text modes still override the module.
- `InStrRev` follows the same rule.
- `Replace` now inherits the module option when its sixth argument is omitted or -1.
- Database mode remains an explicit host-collation boundary and returns `ErrUnsupportedCompare`.
- Corrected `Replace` arity to its documented three-to-six positional arguments; a seventh argument is rejected.

The option is read at invocation time through closures registered on the evaluation context, matching the module option switching/restoration used for procedure execution.

## Regression coverage

Added `TestStringSearchAndReplaceInheritModuleCompare`, covering Text module behavior for forward/reverse search and replacement, explicit Binary override, Database-mode rejection, and excess Replace arguments.

## Verification

- Implementation: `e5b18f35`.
- Tests: `479744fe`.
- Workflow `47543133800` and retry attempt 2 failed before runner allocation; both jobs report runner ID 0 and zero steps.
- No local test run is claimed.
