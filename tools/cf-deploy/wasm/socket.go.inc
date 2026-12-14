package postgres

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"net"
	"syscall/js"
	"time"

	"github.com/zitadel/nextgen/internal/workerhost"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

var workerPool *pgxpool.Pool

func ResetWorkerPool() {
	if workerPool != nil {
		workerPool.Reset()
	}
}

func configureWorker(p *pgxpool.Config) error {
	c := p.ConnConfig
	ca := x509.NewCertPool()
	if !ca.AppendCertsFromPEM([]byte(workerhost.Host.Get("ngCA").String())) {
		return errors.New("no CA bundle")
	}
	// The Worker negotiates TLS natively (SSLRequest + startTls with host
	// verification) before handing the stream to pgx. Keep the bundled CA
	// check above so a missing bundle still fails fast.
	_ = tls.VersionTLS12
	c.TLSConfig = nil
	c.Fallbacks = nil
	c.DialFunc = dial
	c.LookupFunc = func(context.Context, string) ([]string, error) { return []string{"127.0.0.1"}, nil }
	p.MinConns = 0
	if workerhost.Warm {
		p.MaxConns = 2
		p.MaxConnIdleTime = time.Minute
		p.HealthCheckPeriod = 15 * time.Second
		p.MaxConnLifetime = 10 * time.Minute
	}
	before := p.BeforeConnect
	p.BeforeConnect = func(ctx context.Context, cfg *pgx.ConnConfig) error {
		if before != nil {
			if err := before(ctx, cfg); err != nil {
				return err
			}
		}
		hd := workerhost.Host.Get("ngHyper")
		if hd.IsNull() || hd.IsUndefined() {
			return nil
		}
		if workerhost.Warm || cfg.Database != "preview_cf_pr_4022_454ae7bf" {
			return errors.New("unexpected Hyperdrive target")
		}
		// These credentials work only on the local binding socket. Hyperdrive
		// owns the TLS connection to the origin. Never fall back to direct TCP.
		cfg.Database = hd.Get("database").String()
		cfg.User = hd.Get("user").String()
		cfg.Password = hd.Get("password").String()
		cfg.TLSConfig = nil
		cfg.DialFunc = func(context.Context, string, string) (net.Conn, error) { return openWorkerSocket(true) }
		return nil
	}
	after := p.AfterConnect
	p.AfterConnect = func(ctx context.Context, conn *pgx.Conn) error {
		// Check the actual origin of a warm direct or Hyperdrive connection
		// before handing it to the application.
		// Use the extended protocol here. The simple protocol failed during
		// connection setup on the live Hyperdrive binding.
		if hd := workerhost.Host.Get("ngHyper"); workerhost.Warm || (!hd.IsNull() && !hd.IsUndefined()) {
			var ok bool
			err := conn.QueryRow(ctx, `SELECT current_database() = 'preview_cf_pr_4022_454ae7bf'
				AND NOT pg_has_role(current_user, 'postgres', 'MEMBER')
				AND NOT pg_has_role(current_user, 'pg_read_all_data', 'MEMBER')
				AND NOT pg_has_role(current_user, 'pg_write_all_data', 'MEMBER')
				AND NOT has_schema_privilege(current_user, 'zitadel_nextgen', 'CREATE')`,
				pgx.QueryExecModeExec).Scan(&ok)
			if err != nil || !ok {
				return errors.New("unexpected origin or privileges")
			}
		}
		if after != nil {
			if err := after(ctx, conn); err != nil {
				return err
			}
		}
		workerhost.Host.Call("ngConnected")
		return nil
	}
	return nil
}

// The Worker always connects to the host from its secret. pgx handles TLS.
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

func dial(ctx context.Context, network, addr string) (net.Conn, error) {
	return openWorkerSocket(false)
}
func openWorkerSocket(hyperdrive bool) (net.Conn, error) {
	jsConn, err := await(workerhost.Host.Call("ngConnect", hyperdrive))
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
