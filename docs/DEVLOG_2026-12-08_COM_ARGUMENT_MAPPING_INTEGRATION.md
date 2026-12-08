# Development Log — End-to-End COM Argument Index Mapping

Date: 2026-12-08

## Scope

Added platform-neutral integration coverage across the complete argument-ordering path:

1. Source-level DispatchRequest arguments.
2. BuildAutomationDispatchParameters DISPPARAMS ordering.
3. The raw zero-based puArgErr index returned by IDispatch::Invoke.
4. EnrichAutomationArgumentErrorInfo resolution against the exact DISPPARAMS argument slice.
5. Wrapped Automation error formatting.

## Named argument case

The test supplies positional, named, positional arguments in source order and verifies the resulting rgvarg order is named-first followed by positional arguments in reverse order. It resolves each raw index and checks the matching parameter identity.

## Property Put case

The test verifies that the assigned value occupies the first rgvarg slot and is paired with DISPID_PROPERTYPUT (-3). A puArgErr of zero must resolve to the property value slot and be formatted as a property-value error, not as the named index parameter.

## Validation

The tests are committed but have not been executed locally. No gofmt, focused/full Go tests, race, vet, or Windows native Automation pass is claimed. CI validation remains required.
