// Package workerhost holds the bridge for this Wasm instance only.
package workerhost

import (
	"os"
	"syscall/js"
)

var Host = js.Global().Get("ngHosts").Call("get", os.Getenv("NG_WASM_HOST"))
var Warm = Host.Get("warm").Bool()
