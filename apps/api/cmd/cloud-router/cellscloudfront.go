package main

import (
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strings"
)

// The URL map on AWS: a CloudFront Function that reads the same rules as
// Google's load balancer and the local router, and picks the origin named
// as the rule's backend. cells-nearest is an origin whose name has one
// Route 53 latency record with a health check per cell it holds.

//go:embed cellscloudfront.js
var cloudFrontFunction string

// maxCloudFrontFunction is the most bytes CloudFront takes in a function.
const maxCloudFrontFunction = 10 * 1024

// cellPlaceholder stands for a cell's id in a rule written once for every
// remote cell.
const cellPlaceholder = "{}"

// buildCloudFrontFunction writes m as a CloudFront Function. Neighbouring
// rules that differ in their cell's id only become one, so a cell adds its
// id and nothing else.
func buildCloudFrontFunction(m *CellsURLMap) (string, error) {
	type rule struct {
		body  string
		cells []string
	}
	var rules []rule
	for _, r := range m.RouteRules {
		cell := ""
		for _, c := range m.Cells {
			if r.Service == c.ID {
				cell = c.ID
			}
		}
		body, err := json.Marshal([]any{r.Service, r.AbortStatus, cloudFrontMatches(r.MatchRules)})
		if err != nil {
			return "", err
		}
		text := string(body)
		if cell != "" {
			text = cloudFrontPerCell(text, cell)
		}
		if n := len(rules); cell != "" && n > 0 && rules[n-1].body == text {
			rules[n-1].cells = append(rules[n-1].cells, cell)
			continue
		}
		rules = append(rules, rule{body: text, cells: []string{cell}})
	}
	lines := make([]string, len(rules))
	for i, r := range rules {
		cells, err := json.Marshal(r.cells)
		if err != nil {
			return "", err
		}
		lines[i] = "  " + strings.TrimSuffix(r.body, "]") + "," + string(cells) + "],\n"
	}
	remove := make([]string, len(m.RequestHeadersToRemove))
	for i, h := range m.RequestHeadersToRemove {
		remove[i] = strings.ToLower(h)
	}
	removed, err := json.Marshal(remove)
	if err != nil {
		return "", err
	}
	out := strings.NewReplacer(
		"__REMOVE__", string(removed),
		"__DEFAULT__", fmt.Sprintf("%q", m.DefaultService),
		"__RULES__", "[\n"+strings.Join(lines, "")+"]",
	).Replace(cloudFrontFunction)
	if len(out) > maxCloudFrontFunction {
		return "", fmt.Errorf("cloudfront: the function has %d bytes, at most %d", len(out), maxCloudFrontFunction)
	}
	return out, nil
}

// cloudFrontPerCell puts the placeholder where the cell's id stands: as the
// backend, in proj_<cell>_ and zs_<cell>_, and as a residency.
func cloudFrontPerCell(text, cell string) string {
	return strings.NewReplacer("_"+cell+"_", "_"+cellPlaceholder+"_", `"`+cell+`"`, `"`+cellPlaceholder+`"`).Replace(text)
}

func cloudFrontMatches(rules []MatchRule) [][]any {
	out := make([][]any, len(rules))
	for i, r := range rules {
		kind, path := "full", r.Full
		if r.Prefix != "" {
			kind, path = "prefix", r.Prefix
		} else if r.Template != "" {
			kind, path = "template", r.Template
		}
		headers, query := [][]string{}, [][]string{}
		for _, h := range r.Headers {
			headers = append(headers, cloudFrontValue(strings.ToLower(h.Name), h.Exact, h.Prefix))
		}
		for _, q := range r.Query {
			query = append(query, cloudFrontValue(q.Name, q.Exact, ""))
		}
		out[i] = []any{kind, path, headers, query}
	}
	return out
}

func cloudFrontValue(name, exact, prefix string) []string {
	switch {
	case exact != "":
		return []string{name, "exact", exact}
	case prefix != "":
		return []string{name, "prefix", prefix}
	default:
		return []string{name, "present", ""}
	}
}

// printCloudFrontFunction runs `nextgen-router cells-cloudfront
// URLMAP_JSON` and prints the function.
func printCloudFrontFunction(args []string) error {
	if len(args) != 1 {
		return errors.New("usage: nextgen-router cells-cloudfront URLMAP_JSON")
	}
	data, err := os.ReadFile(args[0])
	if err != nil {
		return err
	}
	m, err := readCellsURLMap(data)
	if err != nil {
		return err
	}
	out, err := buildCloudFrontFunction(m)
	if err != nil {
		return err
	}
	_, err = os.Stdout.WriteString(out)
	return err
}
