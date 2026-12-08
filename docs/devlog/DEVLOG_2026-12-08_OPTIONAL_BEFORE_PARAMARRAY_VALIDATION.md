# Optional parameters preceding ParamArray

- Corrected `validateProcedureParameters`: a final ParamArray is not itself Optional and cannot have a default, but it may follow preceding Optional parameters.
- The old `optionalSeen` guard rejected this signature even though the property-get integration tests already exercise the supported shape. That guard also blocked the newly added ordinary Function/ParamArray test from registering its module.
- Added a declaration-validation regression case for an Optional parameter followed by a final Variant ParamArray.
- The ordinary procedure integration test covers omitted Optional positional slot followed by variadic values and an empty ParamArray.
- Commits: implementation `9b7de504df78e9260e0bf098a9dfc4fc608b7a46`; validation test `b78cbdad25c486c741c797763895a4bf511b050d`.
- Runtime tests remain unverified in this environment. GitHub Actions runs currently fail before runner allocation (zero steps); this is not evidence of a Go test failure or success.
