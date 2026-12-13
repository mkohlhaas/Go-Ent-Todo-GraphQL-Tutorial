# Go-Ent-Todo-GraphQL-Tutorial

Working through ent's official [Todo + GraphQL tutorial](https://entgo.io/docs/tutorial-todo-gql), step by step.

This is a **learning repo**, not a finished application. It follows the tutorial series in order and marks progress as each step lands. The reference implementation the tutorial itself points to is [`a8m/ent-graphql-example`](https://github.com/a8m/ent-graphql-example) — this repo is not a fork of it, just a personal walk-through.

## Progress

| Step | Tutorial page | Status |
| --- | --- | --- |
| 1 | [Query and Mutation](https://entgo.io/docs/tutorial-todo-crud) — basic ent | ✅ done |
| 2 | [GraphQL Introduction](https://entgo.io/docs/tutorial-todo-gql) — entgql + gqlgen server | ✅ done |
| 3 | [Relay Node Interface](https://entgo.io/docs/tutorial-todo-gql-node) | ✅ done |
| 4 | [Relay Cursor Connections](https://entgo.io/docs/tutorial-todo-gql-paginate) | ✅ done |
| 5 | [Field Collection](https://entgo.io/docs/tutorial-todo-gql-field-collection) | ✅ done |
| 6 | [Transactional Mutations](https://entgo.io/docs/tutorial-todo-gql-tx-mutation) | ✅ done |
| 7 | [Mutation Inputs](https://entgo.io/docs/tutorial-todo-gql-mutation-input) | ✅ done |
| 8 | [Filter Inputs](https://entgo.io/docs/tutorial-todo-gql-filter-input) | ✅ done |
| 9 | [Schema Generator](https://entgo.io/docs/tutorial-todo-gql-schema-generator) | ✅ done |

## Where we are now

All chapters of the GraphQL tutorial are implemented:

- The `Todo` schema (`ent/schema/todo.go`) includes entgql annotations for query fields, create/update mutations, ordering, and Relay connections (`QueryField()`, `Mutations(...)`, `OrderField(...)`, `RelayConnection()`).
- Code generation runs from the repo root (`go generate .` / `make generate`) via `generate.go` -> `ent/entc.go`, which enables the entgql extension, generates `ent.graphql` (`WithSchemaGenerator()` / `WithSchemaPath(...)`), and enables `WhereInput` types (`entgql.WithWhereInputs(true)`).
- gqlgen is wired (`gqlgen.yml`, `generated.go`, `resolver.go`, `ent.resolvers.go`, `todo.resolvers.go`, `extended.resolvers.go`).
- The GraphQL server is in `cmd/todo/main.go` (SQLite in-memory, Playground at `http://localhost:8081/`, query endpoint `/query`) and uses `entgql.Transactioner` so mutations run transactionally and resolvers can use `ent.FromContext(ctx)`.
- Relay Node interface is implemented (`node`/`nodes`, `Todo implements Node`, `ent/gql_node.go`).
- `todos` is a Relay cursor connection (`after`/`before`/`first`/`last`/`orderBy`/`where`) resolved via `Paginate(...)`.
- Mutations use generated Ent input types (`createTodo`, `updateTodo` with `SetInput`); `CreateTodoInput` is extended with `createChildren` (`extended.graphql` / `extended.resolvers.go`).
- Filters are enabled; `TodoWhereInput` is extended with `isCompleted` and the `todos` resolver applies `where.Filter`.
- The step 1 example (`example_test.go`) still passes (`make example`).

## GraphQL schema files

| File | Created by | Notes |
| --- | --- | --- |
| `ent.graphql` | **Generated** by Ent's entgql extension during `go generate .` (`ent/entc.go`: `WithSchemaGenerator()` + `WithSchemaPath("ent.graphql")`) | Derived from the Ent schema and its `entgql` annotations. Do not edit by hand. |
| `todo.graphql` | **Hand-written** (repo source) | App-level GraphQL: `Mutation` (`createTodo`, `updateTodo`) and the `TodoWhereInput` extension (`isCompleted`). Listed in `gqlgen.yml`. |
| `extended.graphql` | **Hand-written** (repo source) | Schema extensions for edge-creating mutations: `CreateTodoInput` gets `createChildren`. Listed in `gqlgen.yml`; gqlgen generates `extended.resolvers.go`. |

## Relay Node IDs

The GraphQL schema exposes the Relay `Node` interface (`node(id: ID!): Node`, `nodes(ids: [ID!]!): [Node]!`). In this repo IDs are plain `int`s (`gqlgen.yml` maps `ID` to `github.com/99designs/gqlgen/graphql.IntID`) — not Relay's opaque base64 `Type:localID` strings.

The object type is encoded into the numeric ID using Ent **universal IDs**:

- `cmd/todo/main.go` runs schema creation with `migrate.WithGlobalUniqueID(true)`. This allocates a disjoint ID range per table and stores the table-name mapping in the `ent_types` table.
- `ent.Client.Noder` (generated in `ent/gql_node.go`) resolves the type for an ID by computing the range bucket (`idx = id / (1<<32 - 1)`), looking up the table name in `ent_types` (ordered by `id`), then dispatching to the matching query (e.g. `todo.Table` -> `client.Todo.Query().Where(todo.ID(id)).Only(ctx)`).
- The returned ent entity implements `ent.Noder` (`IsNode()`), so gqlgen can return it as a `Node`.

So the ID alone determines which object type to load; the resolver doesn't need a separate type argument (`ent.resolvers.go` just calls `r.client.Noder(ctx, id)`). This requires universal IDs to be enabled on the migration, since the type is derived from the numeric range. With only one entity type (`Todo`) the mapping is trivial; adding more node types adds more ranges and more `switch` cases in `ent/gql_node.go`.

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
ent/schema/todo.go   ← hand-written ent schema (edit this)
ent/                 ← generated ent code (do not edit)
ent/entc.go          ← ent + entgql codegen entrypoint
generate.go          ← go:generate hook (runs ent/entc.go, then gqlgen)
ent.graphql          ← generated GraphQL schema (entgql; do not edit)
todo.graphql         ← hand-written GraphQL mutations + filter extension
extended.graphql     ← hand-written GraphQL schema extensions (createChildren)
gqlgen.yml           ← gqlgen configuration
resolver.go          ← gqlgen resolver root / dependency injection
*.resolvers.go       ← resolver implementations (ent, todo, extended)
generated.go         ← gqlgen-generated runtime (do not edit)
cmd/todo/main.go     ← GraphQL server
example_test.go      ← step 1 walkthrough + test
graphql_test.go      ← GraphQL API usage tests (create/query/update/filter/order/paginate)
Makefile             ← common tasks
go.mod
go.sum
```

## Prerequisites

- Go 1.27.5 or newer (see `go.mod`).
- A C compiler with cgo enabled — `mattn/go-sqlite3` is cgo-based (`CGO_ENABLED=1`).

## Running

```bash
go mod download

# Regenerate ent code, ent.graphql, and gqlgen resolvers after schema changes
make generate

# Run the tests (fresh run, hides packages without tests)
make test

# Show the step 1 example's output explicitly
make example

# Run the GraphQL server (listens on :8081)
make run
```

The step 1 example prints:

```text
1: "Add GraphQL Example"
2: "Add Tracing Example"
2: "Add Tracing Example"
1: "Add GraphQL Example"
1: "Add GraphQL Example"
```

The GraphQL Playground is served at `http://localhost:8081/`, with the query endpoint at `/query`.

## GraphQL tests as usage examples

`graphql_test.go` spins up an in-memory Ent client + GraphQL handler and runs real
operations, so it doubles as documentation for how to call the API:

```bash
go test -run TestGraphQL -v .
```

| Test | Demonstrates |
| --- | --- |
| `TestGraphQL_CreateAndQuery` | `createTodo`, `node(id)`, and `nodes(ids)` |
| `TestGraphQL_Update` | `updateTodo` (text, status, priority, `parentID`) |
| `TestGraphQL_ListOrderAndPaginate` | `todos` with `orderBy`, `first`, `after`, `pageInfo`, `totalCount` |
| `TestGraphQL_Filter` | generated predicates (`status`, `textContains`) and the custom `isCompleted` filter |
| `TestGraphQL_CreateChildren` | nested `createChildren` in a transactional create mutation |

Each test contains the exact GraphQL operation and variables, so copy/paste from
there into the Playground to try it interactively.

## Notes and divergences

Intentional differences from the tutorial, kept here for reference:

- **Codegen location:** generation lives at the project root (`go generate .` / `make generate`) via `generate.go` + `ent/entc.go`, which runs Ent/entgql and then gqlgen.
- **GraphQL schema files:** `ent.graphql` is generated; `todo.graphql` and `extended.graphql` are hand-written and listed in `gqlgen.yml`.
- **Makefile:** provides `generate`, `test`, `example`, `run`, `tidy`, `vet`, and `fmt` targets for the common workflow.
- **`go.mod`:** declares Go `1.27.5`, and `golang.org/x/tools` is pinned to a recent version so codegen works on this toolchain.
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
