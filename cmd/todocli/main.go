// Command todocli is a small, type-safe GraphQL client for the Todo server.
//
// The GraphQL operations live in genqlient.graphql and the generated client in
// generated.go; run `go generate ./cmd/todocli` after changing either the
// operations or the server schema. See genqlient.yaml for the configuration.
//
// Usage:
//
//	todocli list   [-first N] [-after CURSOR] [-completed true|false] [-order FIELD] [-desc]
//	todocli get    -id ID
//	todocli create -text TEXT [-status STATUS] [-priority N] [-parent ID] [-child TEXT ...]
//	todocli update -id ID [-text TEXT] [-status STATUS] [-priority N]
//	               [-parent ID | -clear-parent]
//	               [-add-child ID ...] [-remove-child ID ...] [-clear-children]
//
// Every command accepts -url (default http://localhost:8081/query) and -json.
package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"strconv"
	"strings"
	"text/tabwriter"
	"time"

	"github.com/Khan/genqlient/graphql"
)

const defaultURL = "http://localhost:8081/query"

func main() {
	if err := run(os.Args[1:], os.Stdout); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return
		}
		fmt.Fprintln(os.Stderr, "todocli:", err)
		os.Exit(1)
	}
}

func run(args []string, out io.Writer) error {
	if len(args) == 0 {
		usage(out)
		return nil
	}
	cmd, rest := args[0], args[1:]
	switch cmd {
	case "list":
		return cmdList(rest, out)
	case "get":
		return cmdGet(rest, out)
	case "create":
		return cmdCreate(rest, out)
	case "update":
		return cmdUpdate(rest, out)
	case "help", "-h", "--help":
		usage(out)
		return nil
	default:
		usage(out)
		return fmt.Errorf("unknown command %q", cmd)
	}
}

func usage(w io.Writer) {
	fmt.Fprintf(w, `todocli - a GraphQL client for the Todo server

Usage:
  todocli <command> [flags]

Commands:
  list     list todos (filter, order, paginate)
  get      get a single todo by ID
  create   create a todo, optionally with children
  update   update a todo

Global flags (accepted by every command):
  -url string   GraphQL endpoint (default %s)
  -json         print the raw response as JSON

Run "todocli <command> -h" for a command's flags.

Examples:
  todocli list -first 5 -order priority -desc
  todocli list -completed false
  todocli create -text "Write docs" -priority 2 -child "Draft" -child "Review"
  todocli get -id 1
  todocli update -id 1 -status COMPLETED
`, defaultURL)
}

// client returns a GraphQL client for the given endpoint.
func client(url string) graphql.Client {
	return graphql.NewClient(url, &http.Client{Timeout: 30 * time.Second})
}

// commonFlags registers the flags shared by all commands.
func commonFlags(fs *flag.FlagSet) (url *string, asJSON *bool) {
	url = fs.String("url", defaultURL, "GraphQL endpoint")
	asJSON = fs.Bool("json", false, "print the raw response as JSON")
	return url, asJSON
}

func printJSON(w io.Writer, v any) error {
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	return enc.Encode(v)
}

func typename(s *string) string {
	if s == nil {
		return "unknown"
	}
	return *s
}

// todoView is the subset of a todo the CLI prints as text.
type todoView struct {
	id         string
	text       string
	status     TodoStatus
	priority   int
	createdAt  time.Time
	parentID   *string
	parentText string
}

func (v todoView) print(w io.Writer) {
	fmt.Fprintf(w, "#%s [%s] priority=%d\n", v.id, v.status, v.priority)
	fmt.Fprintf(w, "  created: %s\n", v.createdAt.Format(time.RFC3339))
	if v.parentID != nil {
		fmt.Fprintf(w, "  parent:  #%s %q\n", *v.parentID, v.parentText)
	} else {
		fmt.Fprintln(w, "  parent:  -")
	}
	fmt.Fprintf(w, "  text:    %q\n", v.text)
}

func printList(w io.Writer, resp *ListTodosResponse) {
	conn := resp.Todos
	if len(conn.Edges) == 0 {
		fmt.Fprintln(w, "no todos found")
		return
	}
	tw := tabwriter.NewWriter(w, 0, 4, 2, ' ', 0)
	fmt.Fprintln(tw, "ID\tSTATUS\tPRIORITY\tPARENT\tTEXT")
	for _, edge := range conn.Edges {
		node := edge.Node
		parent := "-"
		if node.Parent != nil {
			parent = fmt.Sprintf("#%s", node.Parent.Id)
		}
		fmt.Fprintf(tw, "%s\t%s\t%d\t%s\t%s\n",
			node.Id, node.Status, node.Priority, parent, node.Text)
	}
	_ = tw.Flush()
	fmt.Fprintf(w, "\n%d shown of %d", len(conn.Edges), conn.TotalCount)
	if conn.PageInfo.HasNextPage && conn.PageInfo.EndCursor != nil {
		fmt.Fprintf(w, " (next cursor: %s)", *conn.PageInfo.EndCursor)
	}
	fmt.Fprintln(w)
}

func cmdList(args []string, out io.Writer) error {
	fs := flag.NewFlagSet("list", flag.ContinueOnError)
	fs.SetOutput(out)
	url, asJSON := commonFlags(fs)
	first := fs.Int("first", 10, "maximum number of todos to return")
	after := fs.String("after", "", "cursor to continue after")
	completed := fs.String("completed", "", "filter by completion (true|false)")
	order := fs.String("order", "", "order by field (text|created_at|status|priority)")
	desc := fs.Bool("desc", false, "sort descending (requires -order)")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *first <= 0 {
		return errors.New("-first must be greater than 0")
	}
	if *desc && *order == "" {
		return errors.New("-desc requires -order")
	}

	var where *TodoWhereInput
	if *completed != "" {
		done, err := strconv.ParseBool(*completed)
		if err != nil {
			return fmt.Errorf("-completed: %w", err)
		}
		where = &TodoWhereInput{IsCompleted: &done}
	}

	var orderBy *TodoOrder
	if *order != "" {
		field, err := parseOrderField(*order)
		if err != nil {
			return err
		}
		direction := OrderDirectionAsc
		if *desc {
			direction = OrderDirectionDesc
		}
		orderBy = &TodoOrder{Field: field, Direction: direction}
	}

	var afterPtr *string
	if *after != "" {
		afterPtr = after
	}

	resp, err := ListTodos(context.Background(), client(*url),
		first, afterPtr, orderBy, where)
	if err != nil {
		return err
	}
	if *asJSON {
		return printJSON(out, resp)
	}
	printList(out, resp)
	return nil
}

func cmdGet(args []string, out io.Writer) error {
	fs := flag.NewFlagSet("get", flag.ContinueOnError)
	fs.SetOutput(out)
	url, asJSON := commonFlags(fs)
	id := fs.Int("id", 0, "todo ID (required)")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *id <= 0 {
		return errors.New("-id is required")
	}

	resp, err := GetTodo(context.Background(), client(*url), strconv.Itoa(*id))
	if err != nil {
		return err
	}
	if resp.Node == nil || *resp.Node == nil {
		return fmt.Errorf("todo %d not found", *id)
	}
	node := *resp.Node
	todo, ok := node.(*GetTodoNodeTodo)
	if !ok {
		return fmt.Errorf("id %d is a %s, not a Todo", *id, typename(node.GetTypename()))
	}
	if *asJSON {
		return printJSON(out, todo)
	}
	view := todoView{
		id:        todo.Id,
		text:      todo.Text,
		status:    todo.Status,
		priority:  todo.Priority,
		createdAt: todo.CreatedAt,
	}
	if todo.Parent != nil {
		view.parentID = &todo.Parent.Id
		view.parentText = todo.Parent.Text
	}
	view.print(out)
	return nil
}

func cmdCreate(args []string, out io.Writer) error {
	fs := flag.NewFlagSet("create", flag.ContinueOnError)
	fs.SetOutput(out)
	url, asJSON := commonFlags(fs)
	text := fs.String("text", "", "todo text (required)")
	status := fs.String("status", "", "IN_PROGRESS or COMPLETED (default IN_PROGRESS)")
	priority := fs.Int("priority", -1, "priority (default 0)")
	parent := fs.Int("parent", 0, "parent todo ID")
	var children stringList
	fs.Var(&children, "child", "child todo text (repeatable)")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *text == "" {
		return errors.New("-text is required")
	}

	input := CreateTodoInput{Text: *text}
	if *status != "" {
		s, err := parseStatus(*status)
		if err != nil {
			return err
		}
		input.Status = &s
	}
	if *priority >= 0 {
		input.Priority = priority
	}
	if *parent > 0 {
		parentID := strconv.Itoa(*parent)
		input.ParentID = &parentID
	}
	for _, child := range children {
		if child == "" {
			return errors.New("-child cannot be empty")
		}
		input.CreateChildren = append(input.CreateChildren, CreateTodoInput{Text: child})
	}

	resp, err := CreateTodo(context.Background(), client(*url), input)
	if err != nil {
		return err
	}
	todo := resp.CreateTodo
	if *asJSON {
		return printJSON(out, todo)
	}
	view := todoView{
		id:        todo.Id,
		text:      todo.Text,
		status:    todo.Status,
		priority:  todo.Priority,
		createdAt: todo.CreatedAt,
	}
	if todo.Parent != nil {
		view.parentID = &todo.Parent.Id
		view.parentText = todo.Parent.Text
	}
	view.print(out)
	return nil
}

func cmdUpdate(args []string, out io.Writer) error {
	fs := flag.NewFlagSet("update", flag.ContinueOnError)
	fs.SetOutput(out)
	url, asJSON := commonFlags(fs)
	id := fs.Int("id", 0, "todo ID (required)")
	text := fs.String("text", "", "new text")
	status := fs.String("status", "", "new status (IN_PROGRESS or COMPLETED)")
	priority := fs.Int("priority", -1, "new priority")
	parent := fs.Int("parent", 0, "new parent todo ID")
	clearParent := fs.Bool("clear-parent", false, "remove the parent")
	var addChildren, removeChildren intList
	fs.Var(&addChildren, "add-child", "child todo ID to add (repeatable)")
	fs.Var(&removeChildren, "remove-child", "child todo ID to remove (repeatable)")
	clearChildren := fs.Bool("clear-children", false, "remove all children")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *id <= 0 {
		return errors.New("-id is required")
	}
	if *parent > 0 && *clearParent {
		return errors.New("-parent and -clear-parent are mutually exclusive")
	}
	if *clearChildren && (len(addChildren) > 0 || len(removeChildren) > 0) {
		return errors.New("-clear-children cannot be combined with -add-child/-remove-child")
	}

	var input UpdateTodoInput
	changed := false
	if *text != "" {
		input.Text = text
		changed = true
	}
	if *status != "" {
		s, err := parseStatus(*status)
		if err != nil {
			return err
		}
		input.Status = &s
		changed = true
	}
	if *priority >= 0 {
		input.Priority = priority
		changed = true
	}
	if *parent > 0 {
		parentID := strconv.Itoa(*parent)
		input.ParentID = &parentID
		changed = true
	}
	if *clearParent {
		input.ClearParent = clearParent
		changed = true
	}
	if len(addChildren) > 0 {
		input.AddChildIDs = idStrings(addChildren)
		changed = true
	}
	if len(removeChildren) > 0 {
		input.RemoveChildIDs = idStrings(removeChildren)
		changed = true
	}
	if *clearChildren {
		input.ClearChildren = clearChildren
		changed = true
	}
	if !changed {
		return errors.New("nothing to update: pass at least one of -text, -status, -priority, " +
			"-parent, -clear-parent, -add-child, -remove-child, -clear-children")
	}

	resp, err := UpdateTodo(context.Background(), client(*url), strconv.Itoa(*id), input)
	if err != nil {
		return err
	}
	todo := resp.UpdateTodo
	if *asJSON {
		return printJSON(out, todo)
	}
	view := todoView{
		id:        todo.Id,
		text:      todo.Text,
		status:    todo.Status,
		priority:  todo.Priority,
		createdAt: todo.CreatedAt,
	}
	if todo.Parent != nil {
		view.parentID = &todo.Parent.Id
		view.parentText = todo.Parent.Text
	}
	view.print(out)
	return nil
}

func parseStatus(s string) (TodoStatus, error) {
	switch strings.ToUpper(strings.ReplaceAll(s, "-", "_")) {
	case string(TodoStatusInProgress), "INPROGRESS":
		return TodoStatusInProgress, nil
	case string(TodoStatusCompleted), "DONE":
		return TodoStatusCompleted, nil
	default:
		return "", fmt.Errorf("invalid status %q (want IN_PROGRESS or COMPLETED)", s)
	}
}

func parseOrderField(s string) (TodoOrderField, error) {
	switch strings.ToUpper(strings.ReplaceAll(s, "-", "_")) {
	case string(TodoOrderFieldText):
		return TodoOrderFieldText, nil
	case string(TodoOrderFieldCreatedAt), "CREATEDAT", "CREATED":
		return TodoOrderFieldCreatedAt, nil
	case string(TodoOrderFieldStatus):
		return TodoOrderFieldStatus, nil
	case string(TodoOrderFieldPriority):
		return TodoOrderFieldPriority, nil
	default:
		return "", fmt.Errorf("invalid order %q (want text, created_at, status or priority)", s)
	}
}

// stringList collects repeated string flags.
type stringList []string

func (l *stringList) String() string { return strings.Join(*l, ",") }

func (l *stringList) Set(v string) error {
	*l = append(*l, v)
	return nil
}

// intList collects repeated int flags.
type intList []int

func (l *intList) String() string {
	parts := make([]string, len(*l))
	for i, v := range *l {
		parts[i] = strconv.Itoa(v)
	}
	return strings.Join(parts, ",")
}

func (l *intList) Set(v string) error {
	n, err := strconv.Atoi(v)
	if err != nil {
		return err
	}
	if n <= 0 {
		return fmt.Errorf("ID must be greater than 0, got %d", n)
	}
	*l = append(*l, n)
	return nil
}

// idStrings converts CLI int IDs to the strings used by GraphQL's ID type.
func idStrings(ids intList) []string {
	out := make([]string, len(ids))
	for i, id := range ids {
		out[i] = strconv.Itoa(id)
	}
	return out
}
