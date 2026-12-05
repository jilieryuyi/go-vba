# Implements ParamArray compatibility — 2026-12-06

## Change

Added a positive class-registration regression test for a complete interface method signature containing:

1. A required ByRef Long parameter.
2. An Optional ByVal Long parameter with a default value.
3. A final ByVal Variant ParamArray parameter.

The concrete class implements the interface using different parameter names for all three positions. Registration must succeed because the parameter names are intentionally not part of the implementation signature comparison, while passing mode, Optional flag, ParamArray flag, declared type, and default expression must match.

## Why this case matters

Earlier negative tests established that changing ByRef/ByVal, Optional, ParamArray, or Optional default metadata is rejected. This positive case prevents the validator from becoming over-restrictive and checks that the supported combination is accepted as one coherent signature.

## Verification

- Commit: `78fa20645c8873899015d7494f68369afac9ec90`.
- No local test execution is claimed.
- CI has repeatedly failed before exposing runner steps/logs. This test remains unverified until a Go 1.23 job actually executes it.

## Next

Exercise the accepted contract through an actual interface-typed instance call, including named Optional arguments and ParamArray packing, then verify the implementation receives the correct values and ByRef writes reach the caller.
