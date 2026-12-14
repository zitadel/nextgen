package server

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"syscall/js"

	"github.com/zitadel/nextgen/internal/workerhost"

	"github.com/zitadel/nextgen/internal/storage/dialect/postgres"
)

var WorkerConfig string

func FailWorker(stage string) { workerhost.Host.Call("ngFail", stage) }

func StartWorker() {
	cfg, err := readConfig("")
	WorkerConfig = ""
	if err != nil {
		FailWorker("config")
		return
	}
	if len(cfg.Server.MasterKeys) == 0 {
		FailWorker("key")
		return
	}
	if err := run(context.Background(), cfg, nil, phases{serve: true}); err != nil {
		FailWorker("server")
	}
}

func serveWorker(handler http.Handler) error {
	workerhost.Host.Set("ngHandle", js.FuncOf(func(_ js.Value, a []js.Value) any {
		go func() {
			done := a[4]
			defer func() {
				if recover() != nil {
					done.Invoke(500, "{}", js.Global().Get("Uint8Array").New(0))
				}
			}()
			body := make([]byte, a[3].Get("byteLength").Int())
			js.CopyBytesToGo(body, a[3])
			req := httptest.NewRequest(a[0].String(), a[1].String(), bytes.NewReader(body))
			req.RequestURI = req.URL.RequestURI()
			var headers map[string][]string
			if json.Unmarshal([]byte(a[2].String()), &headers) != nil {
				panic("invalid headers")
			}
			for k, values := range headers {
				for _, v := range values {
					req.Header.Add(k, v)
				}
			}
			rec := httptest.NewRecorder()
			handler.ServeHTTP(rec, req)
			if !workerhost.Warm {
				postgres.ResetWorkerPool()
			}
			res := rec.Result()
			defer res.Body.Close()
			out, _ := json.Marshal(res.Header)
			data := js.Global().Get("Uint8Array").New(rec.Body.Len())
			js.CopyBytesToJS(data, rec.Body.Bytes())
			done.Invoke(res.StatusCode, string(out), data)
		}()
		return nil
	}))
	workerhost.Host.Call("ngReady")
	select {}
}
