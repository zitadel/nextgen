package crypto

import (
	"context"
	"encoding/json"
	"syscall/js"

	"github.com/zitadel/nextgen/internal/workerhost"
)

func (h *PasswapHasher) offload(ctx context.Context, op, encoded, target string) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}
	payload, err := json.Marshal(struct {
		Config              HashConfig
		Project             *HasherConfig
		Op, Encoded, Target string
	}{h.workerConfig, h.workerProject, op, encoded, target})
	if err != nil {
		return "", ErrHashingBusy
	}
	ch := make(chan string, 1)
	cb := js.FuncOf(func(_ js.Value, args []js.Value) any { ch <- args[0].String(); return nil })
	defer cb.Release()
	workerhost.Host.Call("ngHash", string(payload), cb)
	var result struct{ State, Value string }
	if json.Unmarshal([]byte(<-ch), &result) != nil {
		return "", ErrHashingBusy
	}
	if err := ctx.Err(); err != nil {
		return "", err
	}
	switch result.State {
	case "ok":
		if op == "hash" && result.Value == "" {
			return "", ErrHashingBusy
		}
		return result.Value, nil
	case "mismatch":
		return "", ErrHashMismatch
	case "rehash":
		return "", ErrRehashFailed
	case "long":
		return "", ErrPasswordTooLong
	case "invalid":
		return "", ErrInvalidHash
	default:
		return "", ErrHashingBusy
	}
}
