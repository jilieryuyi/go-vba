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
