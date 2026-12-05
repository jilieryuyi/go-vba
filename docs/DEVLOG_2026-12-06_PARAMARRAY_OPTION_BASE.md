# ParamArray caller Option Base regression

Extended the interpreter argument-binding regression so the caller evaluation context uses `semantic.ModuleOptions{Base: 1}`. The test now checks the actual packed ParamArray's bounds and requires `0 To 1`.

This verifies the rule at the interpreter integration boundary: even when the caller module's default array lower bound is one, the ParamArray supplied to the callee remains zero-based. The runtime-level test continues to cover its Empty element default and defensive copying of the input slice.

Commit:
- `74dc3e97` — verify ParamArray ignores caller Option Base in interpreter binding.

GitHub Actions has not allocated a runner (`runner_id=0`, `steps=0`); no test execution result is claimed.
