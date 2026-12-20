package acceptance

import (
	"context"
	"fmt"
	"testing"

	"github.com/gruntwork-io/terratest/modules/k8s"
	"github.com/stretchr/testify/require"

	"github.com/zitadel/nextgen/packages/helm/tests/internal/testcluster"
)

// TestPostgresInsecure validates a basic deployment with an insecure
// PostgreSQL connection (trust auth, no TLS) routed through ingress.
func TestPostgresInsecure(t *testing.T) {
	domain := "pg-insecure.127.0.0.1.sslip.io"
	url := BuildAPIBaseURL(domain, httpsPort, true)

	testcluster.WithNamespace(t, func(ctx context.Context, k *k8s.KubectlOptions) {
		InstallPostgres(t, k, WithPostgresDatabase("zitadel"))
		InstallZitadel(t, k, WithDomain(domain), WithDatabaseHost("db-postgresql"))
		checkHealthz(ctx, t, url)
	})
}

// TestPostgresPassword validates PostgreSQL with password authentication.
func TestPostgresPassword(t *testing.T) {
	domain := "pg-password.127.0.0.1.sslip.io"
	url := BuildAPIBaseURL(domain, httpsPort, true)

	testcluster.WithNamespace(t, func(ctx context.Context, k *k8s.KubectlOptions) {
		InstallPostgres(t, k,
			WithPostgresDatabase("zitadel"),
			WithPostgresPassword("testpassword123"),
		)
		InstallZitadel(t, k,
			WithDomain(domain),
			WithDatabaseHost("db-postgresql"),
			WithDatabasePassword("testpassword123"),
		)
		checkHealthz(ctx, t, url)
	})
}

// TestPostgresPasswordRef validates PostgreSQL with the password read from a
// pre-existing Kubernetes Secret.
func TestPostgresPasswordRef(t *testing.T) {
	domain := "pg-passref.127.0.0.1.sslip.io"
	url := BuildAPIBaseURL(domain, httpsPort, true)

	testcluster.WithNamespace(t, func(ctx context.Context, k *k8s.KubectlOptions) {
		testcluster.CreateOpaqueSecret(t, k, "pg-password", map[string]string{
			"password": "testpassword123",
		})
		InstallPostgres(t, k,
			WithPostgresDatabase("zitadel"),
			WithPostgresPassword("testpassword123"),
		)
		InstallZitadel(t, k,
			WithDomain(domain),
			WithDatabaseHost("db-postgresql"),
			WithDatabasePasswordRef("pg-password"),
		)
		checkHealthz(ctx, t, url)
	})
}

// TestPostgresSecure validates PostgreSQL with TLS (verify-ca) and password
// authentication.
func TestPostgresSecure(t *testing.T) {
	domain := "pg-secure.127.0.0.1.sslip.io"
	url := BuildAPIBaseURL(domain, httpsPort, true)

	testcluster.WithNamespace(t, func(ctx context.Context, k *k8s.KubectlOptions) {
		ca, err := testcluster.GenerateCA("Test PostgreSQL CA")
		require.NoError(t, err)

		serverCert, err := ca.SignCertificate("db-postgresql", []string{
			"db-postgresql",
			fmt.Sprintf("db-postgresql.%s.svc", k.Namespace),
			fmt.Sprintf("db-postgresql.%s.svc.cluster.local", k.Namespace),
		})
		require.NoError(t, err)

		testcluster.CreateTLSSecret(t, k, "pg-server-cert", ca.Cert, serverCert.Cert, serverCert.Key)
		testcluster.CreateOpaqueSecret(t, k, "pg-ca-cert", map[string]string{
			"ca.crt": string(ca.Cert),
		})

		InstallPostgres(t, k,
			WithPostgresDatabase("zitadel"),
			WithPostgresPassword("testpassword123"),
			WithPostgresTLS("pg-server-cert"),
		)
		InstallZitadel(t, k,
			WithDomain(domain),
			WithDatabaseHost("db-postgresql"),
			WithDatabasePassword("testpassword123"),
			WithDatabaseSSLMode("verify-ca"),
			WithDatabaseCACert("pg-ca-cert"),
		)
		checkHealthz(ctx, t, url)
	})
}

// TestPostgresMutualTLS validates PostgreSQL with mutual TLS authentication.
// Both the server and client authenticate each other via certificates signed
// by the same CA. No password is used.
func TestPostgresMutualTLS(t *testing.T) {
	domain := "pg-mtls.127.0.0.1.sslip.io"
	url := BuildAPIBaseURL(domain, httpsPort, true)

	testcluster.WithNamespace(t, func(ctx context.Context, k *k8s.KubectlOptions) {
		ca, err := testcluster.GenerateCA("Test PostgreSQL CA")
		require.NoError(t, err)

		serverCert, err := ca.SignCertificate("db-postgresql", []string{
			"db-postgresql",
			fmt.Sprintf("db-postgresql.%s.svc", k.Namespace),
			fmt.Sprintf("db-postgresql.%s.svc.cluster.local", k.Namespace),
		})
		require.NoError(t, err)

		clientCert, err := ca.SignCertificate("postgres", nil)
		require.NoError(t, err)

		testcluster.CreateTLSSecret(t, k, "pg-server-cert", ca.Cert, serverCert.Cert, serverCert.Key)
		testcluster.CreateTLSSecret(t, k, "pg-client-cert", ca.Cert, clientCert.Cert, clientCert.Key)

		InstallPostgres(t, k,
			WithPostgresDatabase("zitadel"),
			WithPostgresMutualTLS("pg-server-cert"),
		)
		InstallZitadel(t, k,
			WithDomain(domain),
			WithDatabaseHost("db-postgresql"),
			WithDatabaseSSLMode("verify-full"),
			WithDatabaseCACert("pg-client-cert"),
			WithDatabaseClientCert("pg-client-cert", "pg-client-cert"),
		)
		checkHealthz(ctx, t, url)
	})
}

// TestIngress validates that Zitadel is reachable through a Kubernetes Ingress
// resource. This is the default routing mode.
func TestIngress(t *testing.T) {
	domain := "ingress.127.0.0.1.sslip.io"
	url := BuildAPIBaseURL(domain, httpsPort, true)

	testcluster.WithNamespace(t, func(ctx context.Context, k *k8s.KubectlOptions) {
		InstallPostgres(t, k, WithPostgresDatabase("zitadel"))
		InstallZitadel(t, k, WithDomain(domain), WithDatabaseHost("db-postgresql"))
		checkHealthz(ctx, t, url)
	})
}

// TestGatewayAPI validates that Zitadel is reachable through Gateway API
// HTTPRoute resources instead of traditional Kubernetes Ingress.
func TestGatewayAPI(t *testing.T) {
	domain := "gateway.127.0.0.1.sslip.io"
	url := BuildAPIBaseURL(domain, httpPort, false)

	testcluster.WithNamespace(t, func(ctx context.Context, k *k8s.KubectlOptions) {
		InstallPostgres(t, k, WithPostgresDatabase("zitadel"))
		InstallZitadel(t, k,
			WithDomain(domain),
			WithDatabaseHost("db-postgresql"),
			WithGateway("traefik-gateway", "kube-system"),
		)
		checkHealthz(ctx, t, url)
	})
}
