# Object-valued Property Get recreation on Property Set Resume

Date: 2026-12-06

## Question

When an outer object-valued Property Set fails and the caller executes bare `Resume`, does the retried statement evaluate its Property Get source again and pass the newly returned object to the setter?

## Regression scenario

- `factory.Value` is an object-valued Property Get.
- Every getter activation creates a new child instance and stamps its public `Value` member with the activation count.
- `sink.Child` is an object-valued Property Set that fails on its first activation and stores the argument on its second.
- The caller handles the first error and executes bare `Resume`.

## Assertions

- Getter and setter each execute twice.
- The stored child reports `Value = 2`, proving the successful setter received the second getter activation's object rather than the first activation's object.
- Caller continuation, Err metadata, and procedure/handler cleanup remain intact.

## Regression

`TestPropertySetResumeRecreatesObjectReturnedByNestedPropertyGet` in `internal/interpreter/property_set_resume_recreates_getter_object_test.go`.

## Scope and validation

This test targets interpreter-level statement re-evaluation and object identity. It does not prove native COM reference-counting or temporary-object destruction semantics. The test has been committed but not executed in this workflow; no pass is claimed.


## CI status update

The associated push workflow run `47629591621` and its retry both failed before any runner was allocated. Linux and Windows jobs expose no steps or logs (`runner_id = 0`). No formatting, Go tests, or vet commands are confirmed to have run. This is an infrastructure limitation, not a pass or a test failure.


## Stronger object-identity assertion

The factory retains the first getter result in `firstCreated`. The test then checks both `factory.FirstCreated.Value = 1` and `sink.Child.Value = 2`, so the failed attempt's object and successful retry's object are both observable. This distinguishes object identity through independent retained references. It does not claim deterministic destruction or native COM reference counting.
