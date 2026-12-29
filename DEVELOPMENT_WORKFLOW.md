# Development Workflow Rules

## Report the Next Test Command After Every Code Commit

This is a mandatory rule for all ongoing development work in this repository:

1. Immediately after each commit that adds or changes production code or tests, the developer must post a user-facing update in the development conversation.
2. That update must include the **next test command**, written out in full as a directly executable Bash command. Do not merely name a test, describe the test scope, or say that tests will be run later.
3. Choose the narrowest relevant test command for the next verification step (for example, a focused `go test` invocation with an explicit `-run` expression, `-count=1`, and a suitable timeout). If the focused test passes, continue with the next appropriate broader test and report that command when the next code commit is made.
4. The command must match the code and tests just committed, the repository's supported Go version, and the current platform. Never invent a test name or claim a command passed unless it was actually executed and passed.
5. If the next test cannot be run in the current environment, still provide the exact command for a suitable Go 1.26-capable Bash environment and state the environmental blocker and that the result remains unverified.
6. Documentation-only commits do not require a test command; state explicitly that no test command is required for that documentation-only commit.

A code-commit report is incomplete unless it contains the commit identifier, a concise change summary, the actual verification result (or blocker), and the next test command in a copyable code block.

This rule applies to every subsequent commit on the `main` branch and is not optional.
## Go Test Command Output Must Be Bare

Whenever reporting a test command to the user, provide only the Go test command itself. Do not wrap it in shell bookkeeping or append any non-test shell commands.

- Allowed: `go test ./internal/runtime -run '^TestExample$' -count=1 -v -timeout=60s`
- Forbidden: `rc=$?`, `printf 'GO_TEST_EXIT_CODE=...'`, `exit "$rc"`, or similar status-capture/reporting wrappers.
- Do not add `git pull`, directory changes, environment setup, or other shell commands to the test-command block unless the user explicitly asks for a complete shell script.
- Report the test result separately in ordinary prose when it is available. The copyable command block must contain only the `go test` invocation.
- This rule applies to every test command in every subsequent development update, including commands provided after documentation-only commits.
