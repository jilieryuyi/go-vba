# GoVBA continuation — 2026-12-11

## Recursive GoSub / For Each / Err.Erl regression

Added `internal/interpreter/recursive_resume_next_gosub_foreach_err_erl_test.go`.

The regression composes three interpreter control-flow features in one execution:
- three recursive procedure activations, each owning its own `For Each` enumerator;
- a `GoSub` worker invoked from inside the loop, with a numbered division-by-zero statement at line 200;
- caller-side `On Error Resume Next`, followed by `Return` from the worker and a read of `Err.Erl`.

The test asserts that all six loop iterations reach the worker tail and return site, every activation completes, the captured source line remains 200 after the GoSub return, the final VBA error number remains 11, and no GoSub/loop/handler/procedure-frame state leaks.

## Validation boundary

The test is committed as a regression specification but has not been executed locally in this session. The latest observed GitHub Actions push run for the preceding main commit (`2bb1e37a099c0c457f1e3fde97001159df73fd96`, run `48643194051`) failed both Go 1.23 and Windows native Automation jobs with `steps: null` and no log URLs. This is non-diagnostic infrastructure output; it does not establish a source compilation or test failure. Do not report this test as passing until a runner executes it.

## Next

Run the focused test, then `go test ./...`, `go test -race ./...`, and the Windows cross-build/native Automation matrix on a functioning runner. If the test exposes a defect, fix the interpreter state transition rather than weakening the assertions.
