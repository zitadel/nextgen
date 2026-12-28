// Package acceptance_test contains end-to-end acceptance tests that validate
// full Zitadel nextgen deployments against a real K3s cluster.
//
// A K3s cluster is started automatically via testcontainers before any test
// runs. The cluster is torn down when the suite completes. No external cluster
// or manual setup is required.
package acceptance

import (
	"context"
	"log"
	"os"
	"testing"
	"time"

	"github.com/zitadel/nextgen/packages/helm/tests/internal/testcluster"
)

const k3sStartupTimeout = 15 * time.Minute

// httpsPort holds the dynamically mapped host port for the Traefik HTTPS
// NodePort (30443).
var httpsPort string

// httpPort holds the dynamically mapped host port for the Traefik HTTP
// NodePort (30080). Used by Gateway API tests.
var httpPort string

func TestMain(m *testing.M) {
	os.Exit(run(m))
}

func run(m *testing.M) int {
	ctx, cancel := context.WithTimeout(context.Background(), k3sStartupTimeout)
	defer cancel()

	cluster, err := testcluster.Start(ctx)
	if err != nil {
		log.Printf("failed to start K3s cluster: %v", err)
		return 1
	}
	defer cluster.Cleanup()

	httpsPort = cluster.HTTPSPort
	httpPort = cluster.HTTPPort

	return m.Run()
}
