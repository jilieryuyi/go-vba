# ByVal Variant array isolation across ParamArray forwarding

Added `TestParamArrayPassedToByValVariantIsolatedFromCallerMutation`.

The outer function receives a ParamArray and passes the ParamArray variable as one ordinary ByVal Variant argument to an inner Sub. The inner Sub writes a new value to element zero. After the inner call returns, the outer function reads element zero and must still observe the original value.

This test establishes that the Variant array container is isolated at the ByVal procedure boundary. It does not imply deep-copying referenced objects: object identity within the copied array remains governed by the existing object-reference semantics.

Commit:
- `b0e431d2` — verify ByVal ParamArray array isolation.

GitHub Actions has not allocated a runner (`runner_id=0`, `steps=0`); no test execution result is claimed.
