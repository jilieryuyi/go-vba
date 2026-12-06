# 2026-12-06 — Exit Do from a GoSub target

## Change

Added `TestExitDoInsideGoSubUnwindsDoWhileAndSkipsReturn` in `internal/interpreter/gosub_exit_do_while_test.go`.

The test executes GoSub from inside a Do While loop. Its target increments a visit counter and executes Exit Do before its tail and Return. It asserts that the loop exits after exactly one iteration; the GoSub target tail, Return, and statement after the GoSub call are skipped; code after the loop and in the caller executes; and no procedure execution/call frame remains.

This complements the Exit For-from-GoSub regression and checks both structured loop-exit forms at the GoSub continuation boundary.

## Validation

The test is committed but has not been run on an allocated CI runner. Do not treat it as passing until logs show actual test execution.

## Architecture boundary

This is VBA interpreter control-flow behavior. Office integration remains behind the Host Adapter to the existing Go Office kernel.
