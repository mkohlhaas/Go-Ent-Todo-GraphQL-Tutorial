package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"todo"
	"todo/ent/enttest"
	"todo/ent/migrate"

	"entgo.io/contrib/entgql"
	"entgo.io/ent/dialect"
	"github.com/99designs/gqlgen/graphql/handler"

	_ "github.com/mattn/go-sqlite3"
)

// newTestServer starts an in-memory Todo GraphQL server for the CLI to call.
// The returned string is the endpoint URL to pass to -url.
func newTestServer(t *testing.T) string {
	t.Helper()
	dsn := fmt.Sprintf("file:%s?mode=memory&cache=shared&_fk=1",
		strings.ReplaceAll(t.Name(), "/", "_"))
	c := enttest.Open(t, dialect.SQLite, dsn,
		enttest.WithMigrateOptions(migrate.WithGlobalUniqueID(true)),
	)
	t.Cleanup(func() { _ = c.Close() })

	srv := handler.NewDefaultServer(todo.NewSchema(c))
	srv.Use(entgql.Transactioner{TxOpener: c})
	httpSrv := httptest.NewServer(srv)
	t.Cleanup(httpSrv.Close)
	return httpSrv.URL
}

func runCLI(t *testing.T, args ...string) (string, error) {
	t.Helper()
	var out bytes.Buffer
	err := run(args, &out)
	return out.String(), err
}

var idLine = regexp.MustCompile(`^#(\d+) `)

// parseCreatedID extracts the ID from the first line of a create/get/update
// result ("#12 [IN_PROGRESS] priority=0").
func parseCreatedID(t *testing.T, out string) string {
	t.Helper()
	m := idLine.FindStringSubmatch(out)
	if m == nil {
		t.Fatalf("no ID in output:\n%s", out)
	}
	return m[1]
}

func TestCLI_CreateQueryUpdate(t *testing.T) {
	url := newTestServer(t)

	out, err := runCLI(t, "create", "-url", url, "-text", "parent",
		"-priority", "2", "-child", "first child", "-child", "second child")
	if err != nil {
		t.Fatalf("create: %v\n%s", err, out)
	}
	if !strings.Contains(out, `"parent"`) || !strings.Contains(out, "priority=2") {
		t.Fatalf("unexpected create output:\n%s", out)
	}
	parentID := parseCreatedID(t, out)

	// The children were created in the same mutation.
	out, err = runCLI(t, "list", "-url", url)
	if err != nil {
		t.Fatalf("list: %v\n%s", err, out)
	}
	for _, want := range []string{"parent", "first child", "second child"} {
		if !strings.Contains(out, want) {
			t.Fatalf("list output missing %q:\n%s", want, out)
		}
	}
	if !strings.Contains(out, "3 shown of 3") {
		t.Fatalf("unexpected list summary:\n%s", out)
	}

	// get by ID.
	out, err = runCLI(t, "get", "-url", url, "-id", parentID)
	if err != nil {
		t.Fatalf("get: %v\n%s", err, out)
	}
	if !strings.Contains(out, `"parent"`) || !strings.Contains(out, "[IN_PROGRESS]") {
		t.Fatalf("unexpected get output:\n%s", out)
	}

	// update text/status/priority.
	out, err = runCLI(t, "update", "-url", url, "-id", parentID,
		"-text", "parent (updated)", "-status", "completed", "-priority", "5")
	if err != nil {
		t.Fatalf("update: %v\n%s", err, out)
	}
	if !strings.Contains(out, "[COMPLETED]") || !strings.Contains(out, "priority=5") ||
		!strings.Contains(out, `"parent (updated)"`) {
		t.Fatalf("unexpected update output:\n%s", out)
	}

	// Custom isCompleted filter now matches only the updated parent.
	out, err = runCLI(t, "list", "-url", url, "-completed", "true")
	if err != nil {
		t.Fatalf("filter: %v\n%s", err, out)
	}
	if !strings.Contains(out, "1 shown of 1") || !strings.Contains(out, "parent (updated)") {
		t.Fatalf("unexpected filter output:\n%s", out)
	}
}

func TestCLI_OrderAndPagination(t *testing.T) {
	url := newTestServer(t)
	for _, todo := range []struct {
		text     string
		priority string
	}{
		{"low", "1"},
		{"high", "3"},
		{"mid", "2"},
	} {
		if _, err := runCLI(t, "create", "-url", url,
			"-text", todo.text, "-priority", todo.priority); err != nil {
			t.Fatalf("create %s: %v", todo.text, err)
		}
	}

	out, err := runCLI(t, "list", "-url", url, "-order", "priority", "-desc", "-first", "2")
	if err != nil {
		t.Fatalf("list: %v\n%s", err, out)
	}
	high, mid, low := strings.Index(out, "high"), strings.Index(out, "mid"), strings.Index(out, "low")
	if high < 0 || mid < 0 || low >= 0 {
		t.Fatalf("expected the first page to contain high and mid only:\n%s", out)
	}
	if high > mid {
		t.Fatalf("expected descending priority order (high before mid):\n%s", out)
	}
	if !strings.Contains(out, "2 shown of 3 (next cursor: ") {
		t.Fatalf("expected a next-page cursor:\n%s", out)
	}

	cursor := out[strings.LastIndex(out, "next cursor: ")+len("next cursor: "):]
	cursor = strings.TrimSpace(cursor)
	cursor = strings.TrimSuffix(cursor, ")")
	out, err = runCLI(t, "list", "-url", url, "-order", "priority", "-desc",
		"-first", "2", "-after", cursor)
	if err != nil {
		t.Fatalf("list after: %v\n%s", err, out)
	}
	if !strings.Contains(out, "low") || !strings.Contains(out, "1 shown of 3") {
		t.Fatalf("unexpected second page:\n%s", out)
	}
}

func TestCLI_JSON(t *testing.T) {
	url := newTestServer(t)
	out, err := runCLI(t, "create", "-url", url, "-text", "json todo",
		"-status", "COMPLETED", "-json")
	if err != nil {
		t.Fatalf("create -json: %v", err)
	}
	var created struct {
		ID       string `json:"id"`
		Text     string `json:"text"`
		Status   string `json:"status"`
		Priority int    `json:"priority"`
	}
	if err := json.Unmarshal([]byte(out), &created); err != nil {
		t.Fatalf("invalid JSON output: %v\n%s", err, out)
	}
	if created.ID == "" || created.Text != "json todo" || created.Status != "COMPLETED" {
		t.Fatalf("unexpected JSON result: %+v", created)
	}
	if _, err := strconv.Atoi(created.ID); err != nil {
		t.Fatalf("expected a numeric ID string, got %q", created.ID)
	}
}

func TestCLI_Errors(t *testing.T) {
	url := newTestServer(t)

	cases := []struct {
		name string
		args []string
		want string
	}{
		{"missing text", []string{"create", "-url", url}, "-text is required"},
		{"bad status", []string{"create", "-url", url, "-text", "x", "-status", "nope"}, "invalid status"},
		{"bad order", []string{"list", "-url", url, "-order", "nope"}, "invalid order"},
		{"desc without order", []string{"list", "-url", url, "-desc"}, "-desc requires -order"},
		{"no update flags", []string{"update", "-url", url, "-id", "1"}, "nothing to update"},
		{"missing update id", []string{"update", "-url", url, "-text", "x"}, "-id is required"},
		{"parent conflict", []string{"update", "-url", url, "-id", "1", "-parent", "2", "-clear-parent"}, "mutually exclusive"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			out, err := runCLI(t, tc.args...)
			if err == nil {
				t.Fatalf("expected an error, got output:\n%s", out)
			}
			if !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("expected error containing %q, got %q", tc.want, err)
			}
		})
	}
}
