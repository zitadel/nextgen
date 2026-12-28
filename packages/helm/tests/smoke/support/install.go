package support

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/gruntwork-io/terratest/modules/helm"
	"github.com/gruntwork-io/terratest/modules/k8s"
	"github.com/stretchr/testify/require"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	testsupport "github.com/zitadel/nextgen/packages/helm/tests/support"
)

const pullSecretName = "regcred"

// installTimeout is shorter than the go test timeout, so a failed install is
// reported, with its logs, before the test run stops.
const installTimeout = "10m"

// ChartPath returns the absolute path to the Zitadel Helm chart.
func ChartPath(t *testing.T) string {
	t.Helper()
	_, filename, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("failed to determine caller info for chart path resolution")
	}
	absPath, err := filepath.Abs(filepath.Join(filepath.Dir(filename), "..", "..", ".."))
	require.NoError(t, err)
	return absPath
}

// InstallZitadel installs the Zitadel chart with PostgreSQL and standard
// configuration. Returns the generated release name.
func InstallZitadel(t *testing.T, env *testsupport.Env, testName string, setValues map[string]string) string {
	t.Helper()

	return install(t, env, testName, setValues, []string{"--install", "--wait", "--timeout", installTimeout})
}

// InstallZitadelWithoutWait installs the chart like InstallZitadel but does not
// wait for the pods. Use it for a case that names things which do not exist,
// such as a Secret or a registry, so only the created objects can be checked.
//
// @param t the running test.
// @param env the test's namespace and clients.
// @param testName the case name, used in the release name.
// @param setValues values set on top of the common ones.
// @return the release name.
func InstallZitadelWithoutWait(t *testing.T, env *testsupport.Env, testName string, setValues map[string]string) string {
	t.Helper()

	return install(t, env, testName, setValues, []string{"--install", "--timeout", installTimeout})
}

// install runs the shared install with the given helm upgrade arguments.
//
// @param t the running test.
// @param env the test's namespace and clients.
// @param testName the case name, used in the release name.
// @param setValues values set on top of the common ones.
// @param upgradeArgs the extra arguments for helm upgrade.
// @return the release name.
func install(t *testing.T, env *testsupport.Env, testName string, setValues map[string]string, upgradeArgs []string) string {
	t.Helper()

	chartPath := ChartPath(t)

	env.Logger.Logf(t, "namespace %q created; installing PostgreSQL…", env.Namespace)
	WithPostgres(t, env)

	commonSetValues := map[string]string{
		"zitadel.database.host": fmt.Sprintf("db-postgresql.%s.svc", env.Namespace),
		// CI builds the server image without the console, and these tests only
		// need the server to serve.
		"zitadel.console.enabled": "false",
	}

	if repo := os.Getenv("TEST_IMAGE_REPOSITORY"); repo != "" {
		commonSetValues["image.repository"] = repo
		if tag := os.Getenv("TEST_IMAGE_TAG"); tag != "" {
			commonSetValues["image.tag"] = tag
		}
	}

	if server := os.Getenv("TEST_IMAGE_PULL_SECRET_SERVER"); server != "" {
		createPullSecret(t, env, server,
			os.Getenv("TEST_IMAGE_PULL_SECRET_USERNAME"),
			os.Getenv("TEST_IMAGE_PULL_SECRET_PASSWORD"),
		)
		commonSetValues["pod.imagePullSecrets[0].name"] = pullSecretName
	}

	releaseName := env.MakeRelease("zitadel-test", testName)

	mergedSetValues := make(map[string]string)
	maps.Copy(mergedSetValues, commonSetValues)
	maps.Copy(mergedSetValues, setValues)

	helmOptions := &helm.Options{
		KubectlOptions: env.Kube,
		SetValues:      mergedSetValues,
		ExtraArgs: map[string][]string{
			"upgrade": upgradeArgs,
		},
	}

	if err := helm.UpgradeE(t, helmOptions, chartPath, releaseName); err != nil {
		dumpNamespace(t, env)
		require.NoError(t, err)
	}

	return releaseName
}

// createPullSecret creates a docker-registry secret in the test namespace so
// that K3s can pull from a private container registry.
func createPullSecret(t *testing.T, env *testsupport.Env, server, username, password string) {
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

	secret := &corev1.Secret{
		ObjectMeta: metav1.ObjectMeta{
			Name:      pullSecretName,
			Namespace: env.Kube.Namespace,
		},
		Type: corev1.SecretTypeDockerConfigJson,
		Data: map[string][]byte{
			corev1.DockerConfigJsonKey: dockerConfigJSON,
		},
	}

	_, err = env.Client.CoreV1().Secrets(env.Kube.Namespace).Create(env.Ctx, secret, metav1.CreateOptions{})
	require.NoError(t, err)
	env.Logger.Logf(t, "created image pull secret %q for %s", pullSecretName, server)
}

// dumpNamespace writes every pod's description and container logs, and the
// namespace events, to the test log. Each test has its own namespace, so no
// resource name has to be guessed.
//
// @param t the running test.
// @param env the test's namespace and clients.
func dumpNamespace(t *testing.T, env *testsupport.Env) {
	namespace := env.Kube.Namespace
	kubectl := func(args ...string) {
		out, err := k8s.RunKubectlAndGetOutputE(t, env.Kube, args...)
		if err != nil {
			env.Logger.Logf(t, "warn: kubectl %v: %v", args, err)
		}
		env.Logger.Logf(t, "---- kubectl %v ----\n%s\n---- end ----", args, out)
	}

	pods, err := env.Client.CoreV1().Pods(namespace).List(env.Ctx, metav1.ListOptions{})
	if err != nil {
		env.Logger.Logf(t, "warn: list pods: %v", err)
		pods = &corev1.PodList{}
	}

	for _, pod := range pods.Items {
		kubectl("describe", "pod", pod.Name, "-n", namespace)
		kubectl("logs", pod.Name, "-n", namespace, "--all-containers", "--prefix", "--tail=500")
	}

	kubectl("get", "events", "-n", namespace, "--sort-by=.lastTimestamp")
}
