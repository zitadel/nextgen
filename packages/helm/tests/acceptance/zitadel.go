package acceptance

import (
	"context"
	"crypto/tls"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"maps"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"github.com/gruntwork-io/terratest/modules/helm"
	"github.com/gruntwork-io/terratest/modules/k8s"
	"github.com/joho/godotenv"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

const pullSecretName = "regcred"

func init() {
	_, filename, _, ok := runtime.Caller(0)
	if !ok {
		return
	}
	root := filepath.Join(filepath.Dir(filename), "..", "..")
	_ = godotenv.Load(filepath.Join(root, ".env"))
}

const (
	zitadelRelease   = "zitadel-test"
	defaultMasterkey = `{"kty":"oct","k":"AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA"}`
)

// ZitadelOption configures Zitadel installation.
type ZitadelOption func(*zitadelConfig)

type zitadelConfig struct {
	domain              string
	masterkeySecretName string
	dbHost              string
	dbPassword          string
	dbPasswordRefName   string
	dbSSLMode           string
	dbCACertRef         string
	dbClientCertRef     string
	dbClientKeyRef      string
	selfSignedCert      bool
	useGateway          bool
	additionalValues    map[string]string
}

// WithDomain sets the ingress hostname for the Zitadel deployment. The test
// URL must use the same domain so Traefik routes the request correctly.
func WithDomain(domain string) ZitadelOption {
	return func(c *zitadelConfig) {
		c.domain = domain
	}
}

// WithDatabaseHost sets the PostgreSQL host for the Zitadel deployment.
func WithDatabaseHost(host string) ZitadelOption {
	return func(c *zitadelConfig) {
		c.dbHost = host
	}
}

// WithDatabasePassword sets an inline database password.
func WithDatabasePassword(password string) ZitadelOption {
	return func(c *zitadelConfig) {
		c.dbPassword = password
	}
}

// WithDatabasePasswordRef references an existing Kubernetes Secret for the
// database password. The secret must contain a key named "password".
func WithDatabasePasswordRef(secretName string) ZitadelOption {
	return func(c *zitadelConfig) {
		c.dbPasswordRefName = secretName
	}
}

// WithDatabaseSSLMode sets the PostgreSQL SSL mode (e.g. "disable",
// "verify-ca", "verify-full").
func WithDatabaseSSLMode(mode string) ZitadelOption {
	return func(c *zitadelConfig) {
		c.dbSSLMode = mode
	}
}

// WithDatabaseCACert references a Kubernetes Secret containing the CA
// certificate for verifying the database server. The secret must contain a
// key named "ca.crt".
func WithDatabaseCACert(secretName string) ZitadelOption {
	return func(c *zitadelConfig) {
		c.dbCACertRef = secretName
	}
}

// WithDatabaseClientCert references Kubernetes Secrets containing the client
// certificate and key for mutual TLS authentication with the database. Both
// secrets may be the same. Expected keys are "tls.crt" and "tls.key".
func WithDatabaseClientCert(certSecretName, keySecretName string) ZitadelOption {
	return func(c *zitadelConfig) {
		c.dbClientCertRef = certSecretName
		c.dbClientKeyRef = keySecretName
	}
}

// WithMasterkeySecret references an existing secret for the masterkey.
func WithMasterkeySecret(secretName string) ZitadelOption {
	return func(c *zitadelConfig) {
		c.masterkeySecretName = secretName
	}
}

// WithSelfSignedCert enables self-signed certificate generation.
func WithSelfSignedCert(additionalDNSName string) ZitadelOption {
	return func(c *zitadelConfig) {
		c.selfSignedCert = true
		if additionalDNSName != "" {
			c.additionalValues["tls.additionalDnsNames[0]"] = additionalDNSName
		}
	}
}

// WithGateway configures Zitadel to use Gateway API HTTPRoute instead of Ingress.
func WithGateway(gatewayName, gatewayNamespace string) ZitadelOption {
	return func(c *zitadelConfig) {
		c.useGateway = true
		c.additionalValues["gateway.httpRoute.enabled"] = "true"
		c.additionalValues["gateway.httpRoute.parentRefs[0].name"] = gatewayName
		c.additionalValues["gateway.httpRoute.parentRefs[0].namespace"] = gatewayNamespace
		c.additionalValues["gateway.httpRoute.parentRefs[0].sectionName"] = "web"
	}
}

// InstallZitadel installs the nextgen Zitadel chart with the provided options.
func InstallZitadel(t *testing.T, k *k8s.KubectlOptions, opts ...ZitadelOption) {
	t.Helper()

	cfg := &zitadelConfig{
		additionalValues: make(map[string]string),
	}
	for _, opt := range opts {
		opt(cfg)
	}

	_, filename, _, _ := runtime.Caller(0)
	chartPath := filepath.Join(filepath.Dir(filename), "..", "..")

	values := map[string]string{
		"replicaCount": "1",
	}

	if repo := os.Getenv("TEST_IMAGE_REPOSITORY"); repo != "" {
		values["image.repository"] = repo
		if tag := os.Getenv("TEST_IMAGE_TAG"); tag != "" {
			values["image.tag"] = tag
		}
	}

	if server := os.Getenv("TEST_IMAGE_PULL_SECRET_SERVER"); server != "" {
		createPullSecret(t, k, server,
			os.Getenv("TEST_IMAGE_PULL_SECRET_USERNAME"),
			os.Getenv("TEST_IMAGE_PULL_SECRET_PASSWORD"),
		)
		values["imagePullSecrets[0].name"] = pullSecretName
	}

	hostname := cfg.domain
	if hostname == "" {
		hostname = "zitadel.test.local"
	}

	if cfg.useGateway {
		values["ingress.enabled"] = "false"
	} else {
		values["ingress.enabled"] = "true"
		values["ingress.hostname"] = hostname
	}

	if cfg.masterkeySecretName != "" {
		values["zitadel.masterkeyRef.name"] = cfg.masterkeySecretName
	} else {
		values["zitadel.masterkey"] = defaultMasterkey
	}

	if cfg.dbHost != "" {
		values["zitadel.database.host"] = cfg.dbHost
	}

	if cfg.dbPassword != "" {
		values["zitadel.database.password"] = cfg.dbPassword
	}

	if cfg.dbPasswordRefName != "" {
		values["zitadel.database.passwordRef.name"] = cfg.dbPasswordRefName
	}

	if cfg.dbSSLMode != "" {
		values["zitadel.database.sslmode"] = cfg.dbSSLMode
	}

	if cfg.dbCACertRef != "" {
		values["zitadel.database.tls.caCertRef.name"] = cfg.dbCACertRef
	}

	if cfg.dbClientCertRef != "" {
		values["zitadel.database.tls.clientCertRef.name"] = cfg.dbClientCertRef
	}

	if cfg.dbClientKeyRef != "" {
		values["zitadel.database.tls.clientKeyRef.name"] = cfg.dbClientKeyRef
	}

	if cfg.selfSignedCert {
		values["tls.enabled"] = "true"
		values["tls.autoGenerated"] = "true"
		values["service.annotations.traefik\\.ingress\\.kubernetes\\.io/service\\.serversscheme"] = "https"
	}

	maps.Copy(values, cfg.additionalValues)

	options := &helm.Options{
		KubectlOptions: k,
		SetValues:      values,
		ExtraArgs: map[string][]string{
			"upgrade": {"--install", "--wait", "--timeout", "10m"},
		},
	}

	require.NoError(t, helm.UpgradeE(t, options, chartPath, zitadelRelease))
}

// checkHealthz polls the /healthz endpoint until it returns HTTP 200 or the
// context expires.
func checkHealthz(ctx context.Context, t *testing.T, baseURL string) {
	t.Helper()

	client := &http.Client{
		Transport: &http.Transport{
			TLSClientConfig: &tls.Config{InsecureSkipVerify: true},
		},
		Timeout: 5 * time.Second,
	}

	require.EventuallyWithTf(t, func(collect *assert.CollectT) {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, baseURL+"/healthz", nil)
		if !assert.NoError(collect, err) {
			return
		}
		resp, err := client.Do(req)
		if !assert.NoError(collect, err) {
			return
		}
		defer resp.Body.Close()
		assert.Equal(collect, 200, resp.StatusCode)
	}, 2*time.Minute, time.Second, "healthz endpoint did not return 200")
}

// createPullSecret creates a docker-registry secret in the test namespace so
// that K3s can pull from a private container registry.
func createPullSecret(t *testing.T, k *k8s.KubectlOptions, server, username, password string) {
	t.Helper()

	dockerConfig := map[string]any{
		"auths": map[string]any{
			server: map[string]string{
				"username": username,
				"password": password,
				"auth":     base64.StdEncoding.EncodeToString([]byte(username + ":" + password)),
			},
		},
	}
	dockerConfigJSON, err := json.Marshal(dockerConfig)
	require.NoError(t, err)

	clientset, err := k8s.GetKubernetesClientFromOptionsE(t, k)
	require.NoError(t, err)

	secret := &corev1.Secret{
		ObjectMeta: metav1.ObjectMeta{
			Name:      pullSecretName,
			Namespace: k.Namespace,
		},
		Type: corev1.SecretTypeDockerConfigJson,
		Data: map[string][]byte{
			corev1.DockerConfigJsonKey: dockerConfigJSON,
		},
	}

	_, err = clientset.CoreV1().Secrets(k.Namespace).Create(context.Background(), secret, metav1.CreateOptions{})
	require.NoError(t, err)
}

// BuildAPIBaseURL constructs the API base URL from domain and port.
func BuildAPIBaseURL(domain, port string, useTLS bool) string {
	scheme := "http"
	if useTLS {
		scheme = "https"
	}
	if port != "" {
		return fmt.Sprintf("%s://%s:%s", scheme, domain, port)
	}
	return fmt.Sprintf("%s://%s", scheme, domain)
}
