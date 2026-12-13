package todo

// These tests double as usage examples for the GraphQL API: each test issues a
// real GraphQL operation against an in-memory server and asserts on the result.
//
// Run them with:
//
//	go test -run TestGraphQL -v ./...
//
// They cover creating, querying (node/nodes), updating, listing with pagination,
// ordering, filtering (including the custom isCompleted filter), and creating
// child todos in a single transactional mutation.

import (
	"fmt"
	"strings"
	"testing"

	"todo/ent/enttest"
	"todo/ent/migrate"

	"entgo.io/contrib/entgql"
	"entgo.io/ent/dialect"
	"github.com/99designs/gqlgen/client"
	"github.com/99designs/gqlgen/graphql/handler"

	_ "github.com/mattn/go-sqlite3"
)

// gqlTodo mirrors the GraphQL "Todo" type. Fields not selected are left at
// their zero value.
type gqlTodo struct {
	ID        string            `json:"id"` // GraphQL ID marshals as a string
	Text      string            `json:"text"`
	Status    string            `json:"status"`
	Priority  int               `json:"priority"`
	CreatedAt string            `json:"createdAt"`
	Parent    *gqlTodo          `json:"parent"`
	Children  gqlTodoConnection `json:"children"` // Relay connection (edge annotation)
}

type gqlPageInfo struct {
	HasNextPage     bool    `json:"hasNextPage"`
	HasPreviousPage bool    `json:"hasPreviousPage"`
	StartCursor     *string `json:"startCursor"`
	EndCursor       *string `json:"endCursor"`
}

type gqlTodoEdge struct {
	Node   gqlTodo `json:"node"`
	Cursor string  `json:"cursor"`
}

type gqlTodoConnection struct {
	Edges      []gqlTodoEdge `json:"edges"`
	PageInfo   gqlPageInfo   `json:"pageInfo"`
	TotalCount int           `json:"totalCount"`
}

// newGraphQLClient builds an in-memory Ent client + GraphQL handler per test.
func newGraphQLClient(t *testing.T) *client.Client {
	t.Helper()
	dsn := fmt.Sprintf("file:%s?mode=memory&cache=shared&_fk=1",
		strings.ReplaceAll(t.Name(), "/", "_"))
	c := enttest.Open(t, dialect.SQLite, dsn,
		enttest.WithMigrateOptions(migrate.WithGlobalUniqueID(true)),
	)
	t.Cleanup(func() { _ = c.Close() })

	srv := handler.NewDefaultServer(NewSchema(c))
	// Mutations run in a transaction, and nested createChildren resolvers use
	// ent.FromContext(ctx).
	srv.Use(entgql.Transactioner{TxOpener: c})
	return client.New(srv)
}

// createTodo runs the createTodo mutation and returns the created node.
func createTodo(t *testing.T, c *client.Client, input map[string]any) gqlTodo {
	t.Helper()
	var resp struct {
		CreateTodo gqlTodo `json:"createTodo"`
	}
	err := c.Post(`mutation CreateTodo($input: CreateTodoInput!) {
		createTodo(input: $input) {
			id
			text
			status
			priority
			parent { id }
		}
	}`, &resp, client.Var("input", input))
	if err != nil {
		t.Fatalf("createTodo: %v", err)
	}
	return resp.CreateTodo
}

func TestGraphQL_CreateAndQuery(t *testing.T) {
	c := newGraphQLClient(t)

	created := createTodo(t, c, map[string]any{
		"text":     "Create GraphQL Example",
		"status":   "IN_PROGRESS",
		"priority": 2,
	})
	if created.ID == "" || created.Text != "Create GraphQL Example" {
		t.Fatalf("unexpected created todo: %+v", created)
	}
	if created.Status != "IN_PROGRESS" || created.Priority != 2 {
		t.Fatalf("unexpected status/priority: %+v", created)
	}

	// Query a single node by its ID.
	var nodeResp struct {
		Node *gqlTodo `json:"node"`
	}
	err := c.Post(`query Node($id: ID!) {
		node(id: $id) {
			... on Todo {
				id
				text
				status
				priority
			}
		}
	}`, &nodeResp, client.Var("id", created.ID))
	if err != nil {
		t.Fatalf("node query: %v", err)
	}
	if nodeResp.Node == nil || nodeResp.Node.ID != created.ID {
		t.Fatalf("unexpected node: %+v", nodeResp.Node)
	}

	// Query multiple nodes by ID.
	second := createTodo(t, c, map[string]any{"text": "Second"})
	var nodesResp struct {
		Nodes []*gqlTodo `json:"nodes"`
	}
	err = c.Post(`query Nodes($ids: [ID!]!) {
		nodes(ids: $ids) { id ... on Todo { text } }
	}`, &nodesResp, client.Var("ids", []string{created.ID, second.ID}))
	if err != nil {
		t.Fatalf("nodes query: %v", err)
	}
	if len(nodesResp.Nodes) != 2 {
		t.Fatalf("expected 2 nodes, got %d", len(nodesResp.Nodes))
	}
}

func TestGraphQL_Update(t *testing.T) {
	c := newGraphQLClient(t)

	parent := createTodo(t, c, map[string]any{"text": "Parent"})
	child := createTodo(t, c, map[string]any{"text": "Child"})

	var resp struct {
		UpdateTodo gqlTodo `json:"updateTodo"`
	}
	err := c.Post(`mutation UpdateTodo($id: ID!, $input: UpdateTodoInput!) {
		updateTodo(id: $id, input: $input) {
			id
			text
			status
			priority
			parent { id }
		}
	}`, &resp,
		client.Var("id", child.ID),
		client.Var("input", map[string]any{
			"text":     "Child (updated)",
			"status":   "COMPLETED",
			"priority": 5,
			"parentID": parent.ID,
		}),
	)
	if err != nil {
		t.Fatalf("updateTodo: %v", err)
	}
	got := resp.UpdateTodo
	if got.Text != "Child (updated)" || got.Status != "COMPLETED" || got.Priority != 5 {
		t.Fatalf("unexpected updated todo: %+v", got)
	}
	if got.Parent == nil || got.Parent.ID != parent.ID {
		t.Fatalf("expected parent %s, got %+v", parent.ID, got.Parent)
	}
}

func TestGraphQL_ListOrderAndPaginate(t *testing.T) {
	c := newGraphQLClient(t)

	for _, in := range []struct {
		text     string
		priority int
	}{
		{"low", 1},
		{"high", 3},
		{"mid", 2},
	} {
		createTodo(t, c, map[string]any{"text": in.text, "priority": in.priority})
	}

	var firstPage struct {
		Todos gqlTodoConnection `json:"todos"`
	}
	err := c.Post(`query ListTodos($first: Int) {
		todos(first: $first, orderBy: {field: PRIORITY, direction: DESC}) {
			totalCount
			edges {
				node { id text priority }
				cursor
			}
			pageInfo { hasNextPage endCursor }
		}
	}`, &firstPage, client.Var("first", 2))
	if err != nil {
		t.Fatalf("todos query: %v", err)
	}
	conn := firstPage.Todos
	if conn.TotalCount != 3 {
		t.Fatalf("expected totalCount 3, got %d", conn.TotalCount)
	}
	if len(conn.Edges) != 2 {
		t.Fatalf("expected 2 edges, got %d", len(conn.Edges))
	}
	if conn.Edges[0].Node.Priority != 3 || conn.Edges[1].Node.Priority != 2 {
		t.Fatalf("expected priorities [3 2], got [%d %d]",
			conn.Edges[0].Node.Priority, conn.Edges[1].Node.Priority)
	}
	if !conn.PageInfo.HasNextPage || conn.PageInfo.EndCursor == nil {
		t.Fatalf("expected a next page with a cursor: %+v", conn.PageInfo)
	}

	// Continue after the last cursor.
	var nextPage struct {
		Todos gqlTodoConnection `json:"todos"`
	}
	err = c.Post(`query ListTodosAfter($first: Int, $after: Cursor) {
		todos(first: $first, after: $after, orderBy: {field: PRIORITY, direction: DESC}) {
			edges { node { priority } }
			pageInfo { hasNextPage }
		}
	}`, &nextPage,
		client.Var("first", 2),
		client.Var("after", *conn.PageInfo.EndCursor),
	)
	if err != nil {
		t.Fatalf("todos after query: %v", err)
	}
	if len(nextPage.Todos.Edges) != 1 || nextPage.Todos.Edges[0].Node.Priority != 1 {
		t.Fatalf("unexpected next page: %+v", nextPage.Todos)
	}
	if nextPage.Todos.PageInfo.HasNextPage {
		t.Fatalf("expected no next page")
	}
}

func TestGraphQL_Filter(t *testing.T) {
	c := newGraphQLClient(t)

	createTodo(t, c, map[string]any{"text": "done", "status": "COMPLETED"})
	createTodo(t, c, map[string]any{"text": "open", "status": "IN_PROGRESS"})

	countTodos := func(query string, vars ...client.Option) int {
		t.Helper()
		var resp struct {
			Todos gqlTodoConnection `json:"todos"`
		}
		if err := c.Post(query, &resp, vars...); err != nil {
			t.Fatalf("filter query: %v", err)
		}
		return resp.Todos.TotalCount
	}

	// Generated predicate: status.
	got := countTodos(`query { todos(where: {status: COMPLETED}) { totalCount } }`)
	if got != 1 {
		t.Fatalf("status filter: expected 1, got %d", got)
	}

	// Custom predicate from extended.graphql/todo.graphql: isCompleted.
	got = countTodos(`query { todos(where: {isCompleted: true}) { totalCount } }`)
	if got != 1 {
		t.Fatalf("isCompleted=true filter: expected 1, got %d", got)
	}
	got = countTodos(`query { todos(where: {isCompleted: false}) { totalCount } }`)
	if got != 1 {
		t.Fatalf("isCompleted=false filter: expected 1, got %d", got)
	}

	// Combining predicates.
	got = countTodos(`query { todos(where: {textContains: "o", status: COMPLETED}) { totalCount } }`)
	if got != 1 {
		t.Fatalf("combined filter: expected 1, got %d", got)
	}
}

func TestGraphQL_CreateChildren(t *testing.T) {
	c := newGraphQLClient(t)

	var resp struct {
		CreateTodo gqlTodo `json:"createTodo"`
	}
	err := c.Post(`mutation CreateTodoWithChildren($input: CreateTodoInput!) {
		createTodo(input: $input) {
			id
			text
			children {
				totalCount
				edges {
					node {
						id
						text
						status
					}
				}
			}
		}
	}`, &resp, client.Var("input", map[string]any{
		"text":   "parent",
		"status": "IN_PROGRESS",
		"createChildren": []any{
			map[string]any{"text": "children1", "status": "IN_PROGRESS"},
			map[string]any{"text": "children2", "status": "COMPLETED"},
		},
	}))
	if err != nil {
		t.Fatalf("createTodo with children: %v", err)
	}
	parent := resp.CreateTodo
	if len(parent.Children.Edges) != 2 {
		t.Fatalf("expected 2 children, got %d: %+v", len(parent.Children.Edges), parent)
	}
	statuses := map[string]string{}
	for _, edge := range parent.Children.Edges {
		ch := edge.Node
		statuses[ch.Text] = ch.Status
		if ch.ID == "" {
			t.Fatalf("child has no ID: %+v", ch)
		}
	}
	if statuses["children1"] != "IN_PROGRESS" || statuses["children2"] != "COMPLETED" {
		t.Fatalf("unexpected child statuses: %+v", statuses)
	}

	// Children are linked to the parent: filtering by hasParent should find them.
	var linked struct {
		Todos gqlTodoConnection `json:"todos"`
	}
	err = c.Post(`query { todos(where: {hasParent: true}) { totalCount } }`, &linked)
	if err != nil {
		t.Fatalf("hasParent filter: %v", err)
	}
	if linked.Todos.TotalCount != 2 {
		t.Fatalf("expected 2 linked children, got %d", linked.Todos.TotalCount)
	}
}
