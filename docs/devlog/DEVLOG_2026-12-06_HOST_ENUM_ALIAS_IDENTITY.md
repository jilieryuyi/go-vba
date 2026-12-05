# Host Enum ByRef alias declaration identity

Added `TestHostProcedureEnumAliasesRequireMatchingDeclarationIdentity` to the Host procedure versioned-array test file. Two distinct Enum declarations are bound to ByRef parameters that report the same stable Host storage identity. The call must be rejected with `ErrUnsupportedArgument` before either Host reference is read or written.

This extends the existing Host scalar alias matrix beyond primitive numeric/Variant declarations. It protects declaration identity at the alias preflight boundary and ensures invalid aliases cannot trigger adapter callbacks.

Commit: `d3187c45`.

Verification: GitHub Actions run `47582534538` failed on both Go 1.23 jobs. The job API returned no step details, and the downloadable log blob returned `BlobNotFound`, including after a retry (attempt 2). No test pass or code failure has been established from these results.
