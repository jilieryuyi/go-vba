# Shared class and property argument planning — 2026-12-06

## Changes

### Class method execution

Class instance method calls now use the same `bindPlannedProcedureArguments` execution path as standard-module procedures. The executor accepts an Optional-argument strategy callback: standard procedures retain declaring-module default evaluation, while class methods use `bindOptionalClassProcedureArgument` so defaults resolve in the instance's fields and class procedure scope.

This removes the duplicated class-method loop for explicit arguments, ByRef cells, ParamArray packing, and omitted Optional slots without changing class-specific default evaluation.

### Property setter index planning

Property Let/Set calls now send their caller-visible index arguments through the shared `planArgumentPositions` slot planner. The final setter value parameter remains reserved and is still bound independently. The property-specific Missing rule is preserved: a Missing placeholder requests the Optional index's default (including typed Optional defaults), while Missing for a required index remains an error.

The host-facing class procedure path now also uses `planHostProcedureArgumentPositions` for named/positional slot allocation. It still retains its specialized ByRef alias identity checks, one-read/one-write staging, rollback, and adapter write-back; host Missing placeholders continue to request typed Optional defaults.

## Regression coverage

Added a property setter preflight test verifying that positional-after-named index arguments fail before the property body mutates its backing field. Existing class tests cover ByRef methods, class-scoped Optional defaults, ParamArray, indexed Property Let/Set, and host reference behavior.

## Verification

Go 1.23.2 is installed in the execution environment, but the repository could not be cloned because outbound DNS/network access to github.com is unavailable; therefore tests were not run locally. Latest Actions run `47546460859` reports both jobs failed with `steps: null` and `logs_url: null`; the previous detailed run `47545865954` showed `runner_id: 0` and empty steps, indicating it failed before a runner reached test execution. This is not evidence of a source test failure, but verification remains pending.


## Follow-up: implicit Property Get calls

A bare member read such as `object.Value` previously called the Host-value binder directly with an empty value slice. It now routes through `invokeCall` with an empty source call, so the same source planner/executor handles omitted Optional Property Get parameters. This aligns implicit and explicit getter invocation while preserving class-scope Optional defaults.

Added `TestImplicitPropertyGetUsesSharedOptionalArgumentBinder`, covering an implicit Property Get with a typed Optional parameter and a declared default.
