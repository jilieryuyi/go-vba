# Three-frame explicit indexed UDT array ByRef forwarding

Extended the explicit indexed UDT array-field regression from a direct procedure call to three procedure frames. The caller invokes `ForwardThird`; it forwards its ByRef UDT parameter to `ForwardSecond`; that procedure forwards to `SetSecond`. The terminal procedure writes an array field element through an explicit `ast.IndexExpression` lvalue. The caller then verifies the element was changed.

This specifically exercises repeated ByRef parameter-cell forwarding through multiple frames while retaining the original UDT field array storage.

Actions lookup for the test commit returned no run at the time of documentation. No local Go test, gofmt, or vet execution was performed.
