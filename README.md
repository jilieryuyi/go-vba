# GoVBA

**GoVBA** is an independent VBA language implementation written in Go. It aims to provide a maintainable VBA front end, interpreter, runtime, and host-integration boundary without depending on Microsoft Office internals.

The project is developed from the language specification upward. It is not a macro recorder, a VBA-to-Go transpiler, or a wrapper around Microsoft Office.

## Project scope

- VBA source loading and project/module representation
- Lexical analysis, parsing, and syntax diagnostics
- Semantic analysis and name resolution
- Tree-walk interpretation
- VBA-compatible values, coercion, variables, arrays, procedures, classes, and error handling
- A host adapter boundary for external object models
- Compatibility tests and documented implementation status

**Out of scope for the language core:** reimplementing Excel, Word, PowerPoint, or the existing Go-based Office document engine. Those capabilities belong behind host adapters.

## Current status

- Overall phase: **P0 — project foundation and language specification**
- Go module and root package: **initialized**
- Local baseline: **Go 1.23.2 tests, vet, and formatting checks passed**
- CI workflow: **passing on GitHub Actions (Go 1.23, gofmt, tests, vet)**
- Source coordinates, diagnostics, and token model: **implemented; validation pending**
- Lexer: **initial tokenization subset implemented; coverage is still incomplete**
- Parser / AST: **not started**
- Runtime implementation: **not started**
- Lexer/parser implementation: **not started**
- Automated compatibility suite: **not started**
- Current delivery: engineering documentation, Go skeleton, and CI configuration

The authoritative progress record is [docs/DEVELOPMENT_STATUS.md](docs/DEVELOPMENT_STATUS.md). See [docs/DEVELOPMENT_PLAN.md](docs/DEVELOPMENT_PLAN.md), [docs/ARCHITECTURE.md](docs/ARCHITECTURE.md), and [docs/ROADMAP.md](docs/ROADMAP.md).

## Engineering principles

1. Treat VBA behavior, not superficial syntax similarity, as the compatibility target.
2. Keep language semantics independent from Office-specific object models.
3. Prefer explicit runtime representations over loosely typed shortcuts.
4. Make compatibility claims only when backed by executable tests and reference behavior.
5. Record design decisions, implementation status, and known limitations in the repository.
6. Build a readable, testable tree-walk interpreter before considering performance-oriented execution strategies.

## Development

The Go module path is `github.com/jilieryuyi/go-vba`. See the development plan for work packages and acceptance criteria.

## Documentation

| Document | Purpose |
|---|---|
| [Development plan](docs/DEVELOPMENT_PLAN.md) | Work packages, task IDs, dependencies, acceptance criteria |
| [Development status](docs/DEVELOPMENT_STATUS.md) | Current phase, completed work, blockers, next actions |
| [Architecture](docs/ARCHITECTURE.md) | Component boundaries and runtime design |
| [Compatibility](docs/COMPATIBILITY.md) | Compatibility levels, evidence, and test policy |
| [Roadmap](docs/ROADMAP.md) | Milestones and staged delivery |
| [Decision log](docs/DECISIONS.md) | Durable architectural decisions and rationale |
| [Testing strategy](docs/TESTING.md) | Unit, semantic, differential, and regression testing |
| [Language scope](docs/LANGUAGE_SCOPE.md) | Provisional VBA baseline, language scope, and host boundary |
| [Fixture conventions](testdata/README.md) | Test case IDs, sample layout, and evidence template |

## Contributing

Every implementation task should have an ID from the development plan. A change is complete only when its tests pass and the development status, compatibility notes (where applicable), and decision log (where applicable) are updated.
