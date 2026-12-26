package ginspec_test

import (
	"context"
	"log"
	"os"
	"testing"
	"time"

	"github.com/testcontainers/testcontainers-go"
	"github.com/testcontainers/testcontainers-go/wait"
)

const image = "ghcr.io/zitadel/mock-oauth2-server:8.1.0-zitadel.5"

// server is the address of the mock server of the whole run.
var server string

func run(m *testing.M) int {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	container, err := testcontainers.Run(ctx, image,
		testcontainers.WithExposedPorts("8080/tcp"),
		testcontainers.WithEnv(map[string]string{"JSON_CONFIG_PATH": "/config.json"}),
		testcontainers.WithFiles(testcontainers.ContainerFile{
			HostFilePath: "../../../auth-testdata/navikt/config.json", ContainerFilePath: "/config.json", FileMode: 0o444,
		}),
		testcontainers.WithWaitStrategy(wait.ForHTTP("/zitadel/.well-known/openid-configuration").WithPort("8080/tcp")),
	)
	defer func() {
		if err := testcontainers.TerminateContainer(container); err != nil {
			log.Print(err)
		}
	}()
	if err != nil {
		log.Print(err)
		return 1
	}
	if server, err = container.PortEndpoint(ctx, "8080/tcp", "http"); err != nil {
		log.Print(err)
		return 1
	}
	return m.Run()
}

func TestMain(m *testing.M) { os.Exit(run(m)) }
