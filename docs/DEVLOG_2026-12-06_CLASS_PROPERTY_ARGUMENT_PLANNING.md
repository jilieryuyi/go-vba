# Shared class and property argument planning — 2026-12-06

## Changes

### Class method execution

Class instance method calls now use the same `bindPlannedProcedureArguments` execution path as standard-module procedures. The executor accepts an Optional-argument strategy callback: standard procedures retain declaring-module default evaluation, while class methods use `bindOptionalClassProcedureArgument` so defaults resolve in the instance's fields and class procedure scope.

This removes the duplicated class-method loop for explicit arguments, ByRef cells, ParamArray packing, and omitted Optional slots without changing class-specific default evaluation.

### Property setter index planning

Property Let/Set calls now send their caller-visible index arguments through the shared `planArgumentPositions` slot planner. The final setter value parameter remains reserved and is still bound independently. The property-specific Missing rule is preserved: a Missing placeholder requests the Optional index's default (including typed Optional defaults), while Missing for a required index remains an error.

The existing host-member binder continues to construct ByRef cells from Automation references and apply class-specific value conversion.

## Regression coverage

Added a property setter preflight test verifying that positional-after-named index arguments fail before the property body mutates its backing field. Existing class tests cover ByRef methods, class-scoped Optional defaults, ParamArray, indexed Property Let/Set, and host reference behavior.

## Verification

No local Go execution was available. Actions have historically reported failures without step/log metadata; inspect the latest workflow run after these commits. Do not claim tests passed unless a runner provides successful results.
