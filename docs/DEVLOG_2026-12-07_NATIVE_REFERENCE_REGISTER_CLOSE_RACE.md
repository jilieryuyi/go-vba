# Native COM reference Register/Close race regression

Date: 2026-12-07

## Coverage

Added a Windows/amd64 regression covering all three owned native COM wrapper types:

- `NativeAutomationUnknownReference`
- `NativeAutomationDispatchReference`
- `NativeAutomationInterfaceReference`

The test deliberately holds the resource-scope mutex after `Register` has reserved the wrapper's registration state. It then calls `Close` while registration is blocked before `AutomationResourceScope.Own` can attach the cleanup callback.

## Expected lifecycle

1. `Register` reserves the wrapper by setting `registering`.
2. A concurrent `Close` returns `ErrNativeAutomationReferenceRegistrationInProgress` and does not invoke native `Release`.
3. `Register` attaches exactly one cleanup callback after the scope lock is released.
4. Scope cleanup invokes exactly one native `Release`, and the wrapper pointer becomes zero.

A fake COM vtable and an injected Release function keep the regression deterministic without requiring a live COM server.

## Validation

The test is committed for the Windows/amd64 CI job. It has not been executed locally in this session. Recent Actions runs have failed before runner assignment (`runner_id=0`, empty step lists), so no passing Windows or Go test result is claimed.
