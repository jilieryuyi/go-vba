# ByRef forwarding into explicit indexed UDT array fields

Extended the explicit-index UDT array field regression to include an actual procedure invocation. The procedure accepts a UDT ByRef parameter and assigns to an explicit `IndexExpression` whose target is the parameter's array field. After the procedure returns, the caller reads the field array and verifies the updated element.

This exercises parameter binding, explicit-index lvalue normalization, array element proxy storage, UDT field writeback, and the caller-visible ByRef mutation in one integration path.

No local Go test, gofmt, or vet execution was performed.
