package postgres

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"net"
	"syscall/js"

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
	if !ca.AppendCertsFromPEM([]byte(js.Global().Get("ngCA").String())) {
		return errors.New("no CA bundle")
	}
	c.TLSConfig = &tls.Config{RootCAs: ca, ServerName: c.Host, MinVersion: tls.VersionTLS12}
	c.Fallbacks = nil
	c.DialFunc = dial
	c.LookupFunc = func(context.Context, string) ([]string, error) { return []string{"127.0.0.1"}, nil }
	p.MinConns = 0
	before := p.BeforeConnect
	p.BeforeConnect = func(ctx context.Context, cfg *pgx.ConnConfig) error {
		if before != nil {
			if err := before(ctx, cfg); err != nil {
				return err
			}
		}
		hd := js.Global().Get("ngHyper")
		if hd.IsNull() || hd.IsUndefined() {
			return nil
		}
		if hd.Get("database").String() != cfg.Database {
			return errors.New("unexpected Hyperdrive target")
		}
		// These credentials work only on the local binding socket. Hyperdrive
		// owns the TLS connection to the origin. Never fall back to direct TCP.
		cfg.User = hd.Get("user").String()
		cfg.Password = hd.Get("password").String()
		cfg.TLSConfig = nil
		cfg.DialFunc = func(context.Context, string, string) (net.Conn, error) { return openWorkerSocket(true) }
		return nil
	}
	after := p.AfterConnect
	p.AfterConnect = func(ctx context.Context, conn *pgx.Conn) error {
		if after != nil {
			if err := after(ctx, conn); err != nil {
				return err
			}
		}
		js.Global().Call("ngConnected")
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
	jsConn, err := await(js.Global().Call("ngConnect", hyperdrive))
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
