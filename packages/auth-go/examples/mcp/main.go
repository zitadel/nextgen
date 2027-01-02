package main

import (
	"cmp"
	"context"
	"fmt"
	"log"
	"net/http"
	"os"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"go.zitadel.com/auth"
	"go.zitadel.com/auth/config"
	"go.zitadel.com/auth/policy"
)

const (
	address  = "localhost:3002"
	resource = "http://localhost:3002/mcp"
)

type todo struct{ id, title string }

type todos struct {
	mu    sync.Mutex
	next  int
	lists map[string][]todo
}

type nothing struct{}

type addition struct {
	ListID string `json:"listId" jsonschema:"the ID of the list"`
	Title  string `json:"title" jsonschema:"what there is to do"`
}

type removal struct {
	ListID string `json:"listId" jsonschema:"the ID of the list"`
	TodoID string `json:"todoId" jsonschema:"the ID of the to-do in that list"`
}

func text(s string) *mcp.CallToolResult {
	return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: s}}}
}

func whoami(_ context.Context, req *mcp.CallToolRequest, _ nothing) (*mcp.CallToolResult, any, error) {
	caller, _ := policy.CallerFrom(req)
	return text(string(caller.ID())), nil, nil
}

func (t *todos) list(context.Context, *mcp.CallToolRequest, nothing) (*mcp.CallToolResult, any, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	var lines []string
	for _, name := range []string{"groceries", "work"} {
		for _, item := range t.lists[name] {
			lines = append(lines, name+" "+item.id+" "+item.title)
		}
	}
	return text(strings.Join(lines, "\n")), nil, nil
}

func (t *todos) add(_ context.Context, _ *mcp.CallToolRequest, in addition) (*mcp.CallToolResult, any, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if _, ok := t.lists[in.ListID]; !ok {
		return nil, nil, fmt.Errorf("there is no list %s", in.ListID)
	}
	t.next++
	id := fmt.Sprintf("todo-%d", t.next)
	t.lists[in.ListID] = append(t.lists[in.ListID], todo{id, in.Title})
	return text("added " + id + " to " + in.ListID), nil, nil
}

func (t *todos) delete(_ context.Context, _ *mcp.CallToolRequest, in removal) (*mcp.CallToolResult, any, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	i := slices.IndexFunc(t.lists[in.ListID], func(item todo) bool { return item.id == in.TodoID })
	if i < 0 {
		return nil, nil, fmt.Errorf("to-do %s is not in list %s", in.TodoID, in.ListID)
	}
	t.lists[in.ListID] = slices.Delete(t.lists[in.ListID], i, i+1)
	return text("deleted " + in.TodoID + " from " + in.ListID), nil, nil
}

func newServer() *mcp.Server {
	store := &todos{lists: map[string][]todo{
		"groceries": {{"g1", "Buy milk"}},
		"work":      {{"w1", "Write the report"}},
	}}
	server := mcp.NewServer(&mcp.Implementation{Name: "todo-demo", Version: "1"}, nil)
	mcp.AddTool(server, &mcp.Tool{Name: "whoami", Description: "Says who you are."}, whoami)
	mcp.AddTool(server, &mcp.Tool{
		Name: "list_todos", Description: "Lists the to-dos of all lists.",
		Meta: policy.Scopes("todos:read"),
	}, store.list)
	mcp.AddTool(server, &mcp.Tool{
		Name: "add_todo", Description: "Adds a to-do.",
		Meta: policy.Scopes("todos:write"),
	}, store.add)
	mcp.AddTool(server, &mcp.Tool{
		Name: "delete_todo", Description: "Deletes a to-do.",
		Meta: policy.Scopes("todos:delete"),
	}, store.delete)
	return server
}

func run() error {
	cfg, err := config.FromEnv(os.LookupEnv)
	if err != nil {
		return err
	}
	a, err := auth.New(cfg)
	if err != nil {
		return err
	}
	server := newServer()
	endpoint, err := policy.Serve(a, func(*http.Request) *mcp.Server { return server },
		policy.WithResourceURL(resource))
	if err != nil {
		return err
	}
	mux := http.NewServeMux()
	mux.Handle("/mcp", endpoint)
	mux.Handle("/.well-known/", endpoint)
	web := &http.Server{Addr: cmp.Or(os.Getenv("MCP_ADDRESS"), address), Handler: mux, ReadHeaderTimeout: 10 * time.Second}
	log.Printf("listening on %s", resource)
	return web.ListenAndServe()
}

func main() { log.Fatal(run()) }
