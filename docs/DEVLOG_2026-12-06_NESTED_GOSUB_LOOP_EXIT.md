# 2026-12-06 — Loop exits from nested GoSub targets

## Change

Added two source-level regressions:

- `TestExitDoFromNestedGoSubTargetsUnwindsBothReturnFrames`
- `TestExitForFromNestedGoSubTargetsUnwindsBothReturnFrames`

Both tests enter an outer GoSub target and then an inner GoSub target. The innermost target exits the enclosing structured loop. The Do While case uses Exit Do; the For Each case uses Exit For.

The assertions cover the two simultaneously suspended GoSub return addresses: neither target's tail nor either Return may run after the loop exit. The post-call statements are skipped, code after the loop executes, the caller resumes, and procedure execution/call frames are restored.

## Validation

The regressions are committed but have not been executed on an allocated CI runner. A workflow conclusion without actual step logs is not evidence of a passing or failing test.

## Architecture boundary

These are interpreter control-flow semantics. Office automation and object-model integration remain behind the Host Adapter to the existing Go Office kernel.
