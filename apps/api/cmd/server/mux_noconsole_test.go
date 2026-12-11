//go:build noconsole

package server

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/zitadel/nextgen/internal/storage/dialect/idgen"
)

// The other mux tests serve the console's source page in place of its build,
// so this is the one that runs the mux's own embeddedConsole. A binary built
// without the console refuses to start with it switched on, rather than mount
// a handler that is not there.
func TestBuildHTTPMuxRefusesAConsoleTheBinaryLeftOut(t *testing.T) {
	mux, err := buildHTTPMux(uiConfig(true), idgen.NewULID(), doubleServers(t, echo), idpCallbackEcho(),
		staticResolver(consoleRuntime{Mode: ConsoleModeStandalone, ConsoleProjectID: "proj_first"}, nil),
		nil, nil, nil, nil)

	require.ErrorContains(t, err, "the binary was built with -tags noconsole")
	assert.Nil(t, mux)
}
