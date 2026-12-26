package mcpauth

import "testing"

func TestParse(t *testing.T) {
	t.Parallel()
	m, err := parse([]byte(`{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"x","arguments":{"team_id":"a","Name":"data"}}}`))
	if err != nil || m.method != "tools/call" || m.name != "x" || m.arguments["team_id"] != "a" {
		t.Fatal(m, err)
	}
	for _, bad := range []string{
		`[{"method":"ping"}]`,
		`{"method":"ping","method":"tools/call"}`,
		`{"method":"ping","Method":"tools/call"}`,
		`{"Method":"tools/call"}`,
		`{"method":"tools/call","params":{"Name":"x"}}`,
		`{"method":"tools/call","params":{"name":"a","arguments":{"t":1,"t":2}}}`,
		`{"method":1}`,
		`{"method":"ping"} {}`,
		``,
	} {
		if _, err := parse([]byte(bad)); err == nil {
			t.Error(bad)
		}
	}
}
