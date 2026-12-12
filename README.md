# Go-Ent-Todo-Tutorial

Working through ent's official [Todo + GraphQL tutorial](https://entgo.io/docs/tutorial-todo-gql), step by step.

This is a **learning repo**, not a finished application. It follows the tutorial series in order and marks progress as each step lands. The reference implementation the tutorial itself points to is [`a8m/ent-graphql-example`](https://github.com/a8m/ent-graphql-example) — this repo is not a fork of it, just a personal walk-through.

## Progress

| Step | Tutorial page | Status |
| --- | --- | --- |
| 1 | [Query and Mutation](https://entgo.io/docs/tutorial-todo-crud) — basic ent | ✅ done |
| 2 | [GraphQL Introduction](https://entgo.io/docs/tutorial-todo-gql) — entgql + gqlgen server | ⬜ next |
| 3 | [Relay Node Interface](https://entgo.io/docs/tutorial-todo-gql-node) | ⬜ |
| 4 | [Relay Cursor Connections](https://entgo.io/docs/tutorial-todo-gql-paginate) | ⬜ |
| 5 | [Field Collection](https://entgo.io/docs/tutorial-todo-gql-field-collection) | ⬜ |
| 6 | [Transactional Mutations](https://entgo.io/docs/tutorial-todo-gql-tx-mutation) | ⬜ |
| 7 | [Mutation Inputs](https://entgo.io/docs/tutorial-todo-gql-mutation-input) | ⬜ |
| 8 | [Filter Inputs](https://entgo.io/docs/tutorial-todo-gql-filter-input) | ⬜ |
| 9 | [Schema Generator](https://entgo.io/docs/tutorial-todo-gql-schema-generator) | ⬜ |

## Where we are now

Currently at **step 1 — plain ent + SQLite, no GraphQL yet**:

- `go.mod` has no `entgql` or `gqlgen` dependencies.
- There is no `ent.graphql`, `gqlgen.yml`, `resolver.go`, `generated.go`, or `cmd/todo/` directory — those arrive in step 2.
- The `Todo` schema is complete.
- `example_test.go` reproduces the tutorial's example: create todos, link a parent and child, query, and traverse edges. It runs against an in-memory SQLite database.

> **Delta from the tutorial:** code generation currently lives in `ent/generate.go` (`go generate ./ent`). When step 2 adds `entgql` and `gqlgen`, the tutorial moves this to a root-level `generate.go` plus `ent/entc.go`. Expect that change next.

## Data model

The schema (`ent/schema/todo.go`) is the single source of truth; everything else under `ent/` is generated.

| Field / Edge | Type | Notes |
| --- | --- | --- |
| `text` | text | `NotEmpty()` |
| `created_at` | time | defaults to `time.Now`, immutable |
| `status` | enum | `IN_PROGRESS` (default) or `COMPLETED` |
| `priority` | int | default `0` |
| `parent` → `children` | self-edge | each todo has at most one parent and any number of children |

The self-edge models a dependency tree. The example builds:

```text
Add GraphQL Example
└── Add Tracing Example
```

## Project layout

```text
ent/schema/todo.go   ← hand-written schema (edit this)
ent/                 ← generated code (do not edit)
example_test.go      ← step 1 walkthrough + test
go.mod
go.sum
```

## Prerequisites

- Go 1.27.5 or newer (see `go.mod`).
- A C compiler with cgo enabled — `mattn/go-sqlite3` is cgo-based (`CGO_ENABLED=1`).

## Running

```bash
go mod download

# Run the tests (executes the step 1 example against in-memory SQLite)
go test ./...

# Show the example's output explicitly
go test -run ExampleTodo -v ./...

# Regenerate ent code after editing ent/schema/todo.go
go generate ./ent
```

A passing example prints:

```text
1: "Add GraphQL Example"
2: "Add Tracing Example"
2: "Add Tracing Example"
1: "Add GraphQL Example"
1: "Add GraphQL Example"
```

## Notes and divergences

Intentional differences from the tutorial, kept here for reference:

- **Codegen location:** generation lives in `ent/generate.go` (`go generate ./ent`) until step 2 relocates it to the project root.
- **`go.mod`:** includes a `replace` directive pinning `golang.org/x/tools` to a newer version, plus a recent Go toolchain version.
- **`opencode.jsonc`:** local agent/model configuration for OpenCode; unrelated to the tutorial itself.

## References

- [Query and Mutation](https://entgo.io/docs/tutorial-todo-crud)
- [GraphQL Introduction](https://entgo.io/docs/tutorial-todo-gql)
- [Relay Node Interface](https://entgo.io/docs/tutorial-todo-gql-node)
- [Relay Cursor Connections](https://entgo.io/docs/tutorial-todo-gql-paginate)
- [Field Collection](https://entgo.io/docs/tutorial-todo-gql-field-collection)
- [Transactional Mutations](https://entgo.io/docs/tutorial-todo-gql-tx-mutation)
- [Mutation Inputs](https://entgo.io/docs/tutorial-todo-gql-mutation-input)
- [Filter Inputs](https://entgo.io/docs/tutorial-todo-gql-filter-input)
- [Schema Generator](https://entgo.io/docs/tutorial-todo-gql-schema-generator)
- [ent documentation](https://entgo.io/docs/getting-started)
- Reference implementation: [`a8m/ent-graphql-example`](https://github.com/a8m/ent-graphql-example)

## License

Tutorial scratch repo — no license.
