//go:build js && wasm

// Go Wasm side of the Hyperdrive probe: the same pgx v5 the API uses, with
// sockets bridged to the Worker exactly like PR 4022's socket.go.inc.
package main

import (
	"context"
	"crypto/pbkdf2"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"errors"
	"net"
	"syscall/js"
	"time"

	"github.com/jackc/pgx/v5"
)

type request struct {
	URL    string `json:"url"`    // direct DSN, or Hyperdrive DSN with credentials
	Socket string `json:"socket"` // name passed back to ngConnect
	GoTLS  bool   `json:"goTLS"`  // pgx does TLS in Wasm (PR 4022 direct path)
	Mode   string `json:"mode"`   // pgx QueryExecMode name
	N      int    `json:"n"`      // timed queries
	Warmup int    `json:"warmup"` // untimed queries first
	Tx     bool   `json:"tx"`     // run the timed queries inside one transaction
	CA     string `json:"ca"`     // PEM roots for GoTLS
	SNI    string `json:"sni"`    // server name for GoTLS
	Keep   bool   `json:"keep"`   // keep the connection for the next request (Durable Object arm)
}

// One kept connection per Go instance; only the Durable Object arm uses it.
var kept *pgx.Conn

type result struct {
	ConnectMs float64           `json:"connectMs"`
	QueriesMs []float64         `json:"queriesMs"`
	BeginMs   float64           `json:"beginMs,omitempty"`
	CommitMs  float64           `json:"commitMs,omitempty"`
	Params    map[string]string `json:"params,omitempty"`
	Error     string            `json:"error,omitempty"`
	Stage     string            `json:"stage,omitempty"`
	Reused    bool              `json:"reused,omitempty"`
}

var modes = map[string]pgx.QueryExecMode{
	"cache_statement": pgx.QueryExecModeCacheStatement,
	"cache_describe":  pgx.QueryExecModeCacheDescribe,
	"describe_exec":   pgx.QueryExecModeDescribeExec,
	"exec":            pgx.QueryExecModeExec,
	"simple_protocol": pgx.QueryExecModeSimpleProtocol,
}

func ms(d time.Duration) float64 { return float64(d.Microseconds()) / 1000 }

func run(raw string) (out result) {
	var r request
	if err := json.Unmarshal([]byte(raw), &r); err != nil {
		return result{Error: err.Error(), Stage: "input"}
	}
	mode, ok := modes[r.Mode]
	if !ok {
		return result{Error: "unknown mode " + r.Mode, Stage: "input"}
	}
	cfg, err := pgx.ParseConfig(r.URL)
	if err != nil {
		return result{Error: "parse config", Stage: "config"}
	}
	cfg.DefaultQueryExecMode = mode
	cfg.Fallbacks = nil
	cfg.LookupFunc = func(context.Context, string) ([]string, error) { return []string{"127.0.0.1"}, nil }
	if r.GoTLS {
		ca := x509.NewCertPool()
		if !ca.AppendCertsFromPEM([]byte(r.CA)) {
			return result{Error: "no CA", Stage: "config"}
		}
		cfg.TLSConfig = &tls.Config{RootCAs: ca, ServerName: r.SNI, MinVersion: tls.VersionTLS12}
	} else {
		cfg.TLSConfig = nil
	}
	cfg.DialFunc = func(context.Context, string, string) (net.Conn, error) { return openSocket(r.Socket) }

	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	var conn *pgx.Conn
	if r.Keep && kept != nil && !kept.IsClosed() && kept.Config().ConnString() == cfg.ConnString() {
		conn = kept
		out.Reused = true
	} else {
		start := time.Now()
		conn, err = pgx.ConnectConfig(ctx, cfg)
		out.ConnectMs = ms(time.Since(start))
		if err != nil {
			out.Error, out.Stage = err.Error(), "connect"
			return
		}
	}
	if r.Keep {
		kept = conn
		defer func() {
			if out.Error != "" {
				conn.Close(context.Background())
				kept = nil
			}
		}()
	} else {
		defer conn.Close(context.Background())
	}
	out.Params = map[string]string{}
	for _, k := range []string{"server_version", "standard_conforming_strings", "client_encoding", "integer_datetimes", "DateStyle", "application_name"} {
		out.Params[k] = conn.PgConn().ParameterStatus(k)
	}
	q := func(i int64) error {
		var v int64
		return conn.QueryRow(ctx, "SELECT $1::int8", i).Scan(&v)
	}
	for i := 0; i < r.Warmup; i++ {
		if err := q(int64(i)); err != nil {
			out.Error, out.Stage = err.Error(), "warmup"
			return
		}
	}
	var tx pgx.Tx
	if r.Tx {
		t := time.Now()
		if tx, err = conn.Begin(ctx); err != nil {
			out.Error, out.Stage = err.Error(), "begin"
			return
		}
		out.BeginMs = ms(time.Since(t))
	}
	out.QueriesMs = make([]float64, 0, r.N)
	for i := 0; i < r.N; i++ {
		t := time.Now()
		if err := q(int64(i)); err != nil {
			out.Error, out.Stage = err.Error(), "query"
			return
		}
		out.QueriesMs = append(out.QueriesMs, ms(time.Since(t)))
	}
	if tx != nil {
		t := time.Now()
		if err := tx.Commit(ctx); err != nil {
			out.Error, out.Stage = err.Error(), "commit"
			return
		}
		out.CommitMs = ms(time.Since(t))
	}
	return
}

// Workers' clock only moves on I/O, so a pure-CPU loop measures nothing in
// production. This is for local comparison only.
func pbkdf2Ms(n int) float64 {
	start := time.Now()
	for i := 0; i < n; i++ {
		pbkdf2.Key(sha256.New, "correct horse battery staple", []byte("0123456789abcdef"), 4096, 32)
	}
	return ms(time.Since(start)) / float64(n)
}

func await(p js.Value) (js.Value, error) {
	type answer struct {
		v   js.Value
		err error
	}
	ch := make(chan answer, 1)
	yes := js.FuncOf(func(_ js.Value, args []js.Value) any { ch <- answer{args[0], nil}; return nil })
	no := js.FuncOf(func(_ js.Value, args []js.Value) any { ch <- answer{err: errors.New("socket rejected")}; return nil })
	defer yes.Release()
	defer no.Release()
	p.Call("then", yes, no)
	a := <-ch
	return a.v, a.err
}

// Copy of PR 4022's openWorkerSocket: net.Pipe plus a reader and a writer goroutine.
func openSocket(name string) (net.Conn, error) {
	jsConn, err := await(js.Global().Call("hdProbeConnect", name))
	if err != nil {
		return nil, err
	}
	client, bridge := net.Pipe()
	go func() {
		defer bridge.Close()
		for {
			value, err := await(jsConn.Call("read"))
			if err != nil || value.Get("done").Bool() {
				return
			}
			chunk := value.Get("value")
			b := make([]byte, chunk.Get("byteLength").Int())
			js.CopyBytesToGo(b, chunk)
			if _, err := bridge.Write(b); err != nil {
				return
			}
		}
	}()
	go func() {
		defer bridge.Close()
		defer jsConn.Call("close")
		buf := make([]byte, 32768)
		for {
			n, err := bridge.Read(buf)
			if err != nil {
				return
			}
			chunk := js.Global().Get("Uint8Array").New(n)
			js.CopyBytesToJS(chunk, buf[:n])
			if _, err := await(jsConn.Call("write", chunk)); err != nil {
				return
			}
		}
	}()
	return client, nil
}

func main() {
	js.Global().Set("hdProbeRun", js.FuncOf(func(_ js.Value, a []js.Value) any {
		raw, done := a[0].String(), a[1]
		go func() {
			b, _ := json.Marshal(run(raw))
			done.Invoke(string(b))
		}()
		return nil
	}))
	js.Global().Set("hdProbePbkdf2", js.FuncOf(func(_ js.Value, a []js.Value) any {
		return pbkdf2Ms(a[0].Int())
	}))
	js.Global().Call("hdProbeReady")
	select {}
}
