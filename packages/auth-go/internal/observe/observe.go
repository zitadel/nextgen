// Package observe starts the operations that an observer is told about.
package observe

import (
	"context"

	"go.zitadel.com/auth/port"
	"go.zitadel.com/auth/telemetry"
)

// Start starts an operation. Without an observer it does nothing.
func Start(ctx context.Context, observer port.ZitadelObserver, operation string) (context.Context, port.ZitadelOperationEnd) {
	if observer == nil {
		return ctx, func(error, ...telemetry.ZitadelAttribute) {}
	}
	return observer(ctx, operation)
}
