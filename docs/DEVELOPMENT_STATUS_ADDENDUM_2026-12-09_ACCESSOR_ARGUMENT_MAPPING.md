# Development status — indexed property accessor argument mapping

Date: 2026-12-09

## Change

Indexed external property proxy writes now map index arguments by visible declaration order from Property Get to the selected Property Put/PutRef signature. The mapping does not assume matching parameter names across accessors. Hidden LCID/retval parameters are excluded; argument count, ParamArray shape, and omitted Optional compatibility are checked before dispatch. The assigned value is appended in the setter's final visible value slot.

Both named and default indexed proxy paths use the shared mapping. Regression fixtures now use deliberately different names for Get, Put, and PutRef index parameters.

Commits: `818ebb1da85ea0bd9df69ef285fb94a06a65c458`, `ca75cfa8eed5075d12c114a03c5ee135b686582a`, `40a7668dd955ba4066676d7975be8de2e0262b6e`.

## Validation

No local Go build or test execution is available in this session. Recent GitHub Actions jobs report failure with missing step metadata/logs, so their cause remains undetermined.
