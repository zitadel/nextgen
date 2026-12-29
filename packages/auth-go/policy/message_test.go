package policy

import (
	"slices"
	"strings"
	"testing"
	"time"
)

func TestParse(t *testing.T) {
	t.Parallel()
	m, err := parse([]byte(`{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"x","arguments":{"team_id":"a","Name":"data"}}}`))
	if err != nil || m.method != "tools/call" || m.name != "x" || m.arguments["team_id"] != "a" || m.arguments["Name"] != "data" {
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
		`{"a":` + strings.Repeat("[", 64) + strings.Repeat("]", 64) + `}`,
		``,
	} {
		if _, err := parse([]byte(bad)); err == nil {
			t.Error(bad)
		}
	}
	exactNumbers := `{"method":"tools/call","params":{"name":"x","arguments":{"n":[1.0,1e30,-1.5e30,0.0,0.30000000000000004]}}}`
	parsed, err := parse([]byte(exactNumbers))
	if err != nil {
		t.Error(err)
	}
	if got, _ := parsed.arguments["n"].([]any); !slices.Equal(got, []any{1.0, 1e30, -1.5e30, 0.0, 0.30000000000000004}) {
		t.Error(got)
	}
}

func TestParseRefusesNumbersThatLoseDigits(t *testing.T) {
	t.Parallel()
	for name, body := range map[string]string{
		"refuses the fraction that loses digits 1.0000000000000001":       `{"params":{"arguments":{"n":1.0000000000000001}}}`,
		"refuses the fraction that loses digits 0.1000000000000000000001": `{"params":{"arguments":{"n":0.1000000000000000000001}}}`,
		"refuses the fraction that loses digits 1.5000000000000001e0":     `{"params":{"arguments":{"n":1.5000000000000001e0}}}`,
		"refuses a number that loses digits outside the arguments":        `{"params":{"_meta":{"id":9007199254740993}}}`,
		"refuses a task ID that is a number":                              `{"method":"tasks/get","params":{"taskId":1}}`,
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			if _, err := parse([]byte(body)); err == nil {
				t.Error(body)
			}
		})
	}
}

// Where the endpoint and the server could read two different entries, the message is
// refused or read as the server reads it.
func TestParseAgreesWithTheServer(t *testing.T) {
	t.Parallel()
	for body, want := range map[string]string{
		`{"method":"tools/call","params":{"name":"a","ref":{"name":"b"}}}`:                      "a",
		`{"method":"prompts/get","params":{"name":"a","ref":{"type":"ref/prompt","name":"b"}}}`: "a",
		`{"method":"completion/complete","params":{"ref":{"type":"ref/prompt","name":"b"}}}`:    "b",
	} {
		if m, err := parse([]byte(body)); err != nil || m.name != want {
			t.Error(body, m.name, err)
		}
	}
	m, err := parse([]byte(`{"method":"resources/read","params":{"uri":"file:///a","ref":{"uri":"file:///b"}}}`))
	if err != nil || m.uri != "file:///a" {
		t.Error(m.uri, err)
	}
	for _, bad := range []string{
		`{"method":"tools/call","param` + "\u017f" + `":{"name":"x"}}`,
		`{"method":"tools/call","params":{"name":"x","argument` + "\u017f" + `":{}}}`,
		`{"method":"tools/call","params":{"name":"x","arguments":{"listId":"a","li` + "\u017f" + `tId":"b"}}}`,
		`{"method":"tools/call","params":{"name":"x","arguments":{"li` + "\u017f" + `tId":"b"}}}`,
		`{"method":"tools/call","params":{"name":"x","arguments":{"to` + "\u212a" + `en":"b"}}}`,
		`{"method":"tools/call","params":{"name":"x","arguments":{"id":9007199254740993}}}`,
		`{"method":"tools/call","params":{"name":"x","arguments":{"id":9007199254740993.0}}}`,
		`{"method":"tools/call","params":{"name":"x","arguments":{"id":1.00000000000000001}}}`,
		`{"method":"tools/call","params":{"name":"x","arguments":{"id":1e-400}}}`,
		`{"method":"tools/call","params":{"name":"x","arguments":{"id":1.5e-9223372036854775808}}}`,
		`{"method":"tools/call","params":{"name":"x\ud800"}}`,
		`{"a":1,"a":2}`,
		`{"method":"x","Method":"y"}`,
		`{"params":{"NAME":"x"}}`,
		`{"params":{"arguments":{"Name":"a","name":"b"}}}`,
		`{"params":{"arguments":{"` + "\u017f" + `ize":1}}}`,
		`{"params":{"Arguments":{}}}`,
		strings.Repeat("[", 65) + strings.Repeat("]", 65),
		`{`,
	} {
		if _, err := parse([]byte(bad)); err == nil {
			t.Error(bad)
		}
	}
}

func TestParseRefusesAStringThatNeverEnds(t *testing.T) {
	t.Parallel()
	start := time.Now()
	if _, err := parse([]byte(`"` + strings.Repeat(`\"`, 100_000))); err == nil {
		t.Error("an unended string was read")
	}
	if elapsed := time.Since(start); elapsed >= time.Second {
		t.Error(elapsed)
	}
}
