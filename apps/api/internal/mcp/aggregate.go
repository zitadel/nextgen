package mcp

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"net/http"
	"slices"
	"strconv"
	"strings"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"
)

// A tool written in code beside the ones the spec generates (ADR 092 keeps
// writes generated; a question an agent asks of many resources at once is
// the endpoint's own). aggregateEvents answers "how many, of what, when" in
// one call where listEvents would take an agent a page at a time: it pages
// listEvents itself, as the caller, and counts. It reads nothing listEvents
// would not answer the same credential, and its scopes are listEvents'.

const (
	aggregateTool = "aggregateEvents"
	// aggregateSource is the operation the tool pages, whose filters,
	// scopes and tool set it takes.
	aggregateSource = "listEvents"
	// aggregatePage is the most events one page of listEvents holds.
	aggregatePage = 100
	// aggregateDefault and aggregateMost bound how many events one call
	// reads: enough for a dashboard's window, few enough that a call answers
	// within a request's time.
	aggregateDefault = 5_000
	aggregateMost    = 20_000
	// aggregateGroups is the most groups an answer lists; the rest are
	// summed in other.
	aggregateGroups = 200
)

// aggregateDimensions are what events can be grouped by, each read from an
// event as listEvents answers it.
var aggregateDimensions = map[string]func(event map[string]any) string{
	"event_type": func(e map[string]any) string { return str(e["event_type"]) },
	"category":   func(e map[string]any) string { return str(e["category"]) },
	"day":        func(e map[string]any) string { return prefix(str(e["created_at"]), len("2006-01-02")) },
	"hour":       func(e map[string]any) string { return prefix(str(e["created_at"]), len("2006-01-02T15")) },
	"user_id":    func(e map[string]any) string { return str(e["user_id"]) },
	"client_id":  func(e map[string]any) string { return str(e["client_id"]) },
	"actor_type": func(e map[string]any) string { return str(e["actor_type"]) },
	"operation_id": func(e map[string]any) string {
		payload, _ := e["payload"].(map[string]any)
		return str(payload["operation_id"])
	},
	"status": func(e map[string]any) string {
		payload, _ := e["payload"].(map[string]any)
		return str(payload["status"])
	},
}

func str(value any) string {
	switch v := value.(type) {
	case nil:
		return ""
	case string:
		return v
	case json.Number:
		return v.String()
	case float64:
		return strconv.FormatFloat(v, 'f', -1, 64)
	default:
		return fmt.Sprint(v)
	}
}

func prefix(value string, n int) string {
	if len(value) < n {
		return value
	}
	return value[:n]
}

// aggregateOffering is the tool, offered to the credentials listEvents is
// offered to, in its set.
func (c *catalog) aggregateOffering() (offering, bool, error) {
	var source operation
	found := false
	for _, op := range c.operations {
		if op.id == aggregateSource {
			source, found = op, true
		}
	}
	if !found || !source.offered() || len(source.tags) != 1 {
		return offering{}, false, nil
	}
	schema, err := c.inputSchema(source)
	if err != nil {
		return offering{}, false, err
	}
	properties, _ := schema["properties"].(map[string]any)
	for _, name := range []string{"page_token", "limit", "order", fieldsArgument} {
		delete(properties, name)
	}
	dimensions := slices.Sorted(maps.Keys(aggregateDimensions))
	properties["group_by"] = map[string]any{
		"type":        "array",
		"minItems":    1,
		"maxItems":    3,
		"items":       map[string]any{"type": "string", "enum": dimensions},
		"description": "What to count events by; day and hour bucket created_at in UTC.",
	}
	properties["max_events"] = map[string]any{
		"type":        "integer",
		"minimum":     1,
		"maximum":     aggregateMost,
		"description": fmt.Sprintf("The most events to read, newest first; default %d.", aggregateDefault),
	}
	schema["required"] = []string{"group_by"}

	op := source
	op.id = aggregateTool
	op.coveredAs = aggregateSource
	op.summary = "Count events"
	op.description = "Counts the project's events, grouped by what you name, over the filters listEvents takes."
	op.agentNote = "One call reads up to max_events events and answers the counts, not the events: use it for a dashboard, a trend or a question like how many sign-ins failed per day. truncated says it stopped before the oldest event that matches."
	built := tool(op, schema)
	built.Description = op.description + " " + op.agentNote
	return offering{op: op, tool: built, set: setName(op.tags[0])}, true, nil
}

// aggregateResult is what aggregateEvents answers.
type aggregateResult struct {
	GroupBy []string         `json:"group_by"`
	Groups  []aggregateGroup `json:"groups"`
	// Other sums the groups past aggregateGroups.
	Other int `json:"other,omitempty"`
	// Scanned is how many events were read.
	Scanned int `json:"scanned"`
	// Truncated says more events match than max_events let the call read.
	Truncated bool `json:"truncated"`
	// Newest and Oldest are the created_at of the newest and oldest event
	// read: the window the counts cover.
	Newest string `json:"newest,omitempty"`
	Oldest string `json:"oldest,omitempty"`
}

type aggregateGroup struct {
	Key   map[string]string `json:"key"`
	Count int               `json:"count"`
}

// aggregateHandler pages listEvents as the caller and counts what it reads.
func (s *server) aggregateHandler(source operation) sdk.ToolHandler {
	return func(ctx context.Context, req *sdk.CallToolRequest) (*sdk.CallToolResult, error) {
		from, ok := ctx.Value(contextKey{}).(caller)
		if !ok {
			return nil, errors.New("mcp: a tool was called outside the endpoint's handler")
		}
		args := map[string]json.RawMessage{}
		if len(req.Params.Arguments) > 0 {
			if err := json.Unmarshal(req.Params.Arguments, &args); err != nil {
				return failure(map[string]any{"message": "the arguments are not a JSON object"}), nil
			}
		}
		var groupBy []string
		if err := json.Unmarshal(args["group_by"], &groupBy); err != nil || len(groupBy) == 0 || len(groupBy) > 3 {
			return failure(map[string]any{"message": "group_by names one to three of " + strings.Join(slices.Sorted(maps.Keys(aggregateDimensions)), ", ")}), nil
		}
		for _, dimension := range groupBy {
			if aggregateDimensions[dimension] == nil {
				return failure(map[string]any{"message": fmt.Sprintf("group_by: %q is none of %s", dimension, strings.Join(slices.Sorted(maps.Keys(aggregateDimensions)), ", "))}), nil
			}
		}
		most := aggregateDefault
		if raw, given := args["max_events"]; given {
			if err := json.Unmarshal(raw, &most); err != nil || most < 1 || most > aggregateMost {
				return failure(map[string]any{"message": fmt.Sprintf("max_events is a whole number from 1 to %d", aggregateMost)}), nil
			}
		}
		delete(args, "group_by")
		delete(args, "max_events")
		args["limit"] = json.RawMessage(strconv.Itoa(aggregatePage))

		counts := map[string]int{}
		keys := map[string]map[string]string{}
		result := aggregateResult{GroupBy: groupBy}
		for result.Scanned < most {
			inner, err := source.request(ctx, s.cfg.PathPrefix, args, from)
			if err != nil {
				return failure(map[string]any{"message": err.Error()}), nil
			}
			recorded := &recorder{header: http.Header{}}
			s.cfg.API.ServeHTTP(recorded, inner)
			if !recorded.succeeded() {
				return recorded.result(), nil
			}
			var page struct {
				Events        []map[string]any `json:"events"`
				NextPageToken string           `json:"next_page_token"`
			}
			decoder := json.NewDecoder(bytes.NewReader(recorded.body.Bytes()))
			decoder.UseNumber()
			if err := decoder.Decode(&page); err != nil {
				return nil, fmt.Errorf("mcp: decode a page of %s: %w", aggregateSource, err)
			}
			for _, event := range page.Events {
				if result.Scanned >= most {
					result.Truncated = true
					break
				}
				result.Scanned++
				at := str(event["created_at"])
				if result.Newest == "" {
					result.Newest = at
				}
				result.Oldest = at
				key := map[string]string{}
				parts := make([]string, len(groupBy))
				for i, dimension := range groupBy {
					value := aggregateDimensions[dimension](event)
					key[dimension], parts[i] = value, value
				}
				joined := strings.Join(parts, "\x00")
				counts[joined]++
				keys[joined] = key
			}
			if page.NextPageToken == "" {
				break
			}
			if result.Scanned >= most {
				result.Truncated = true
				break
			}
			args["page_token"], _ = json.Marshal(page.NextPageToken)
		}
		order := slices.SortedFunc(maps.Keys(counts), func(a, b string) int {
			if counts[a] != counts[b] {
				return counts[b] - counts[a]
			}
			return strings.Compare(a, b)
		})
		for i, joined := range order {
			if i >= aggregateGroups {
				result.Other += counts[joined]
				continue
			}
			result.Groups = append(result.Groups, aggregateGroup{Key: keys[joined], Count: counts[joined]})
		}
		if result.Groups == nil {
			result.Groups = []aggregateGroup{}
		}
		body, err := json.Marshal(result)
		if err != nil {
			return nil, err
		}
		return structured(body), nil
	}
}
