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

	chartPath := ChartPath(t)

	env.Logger.Logf(t, "namespace %q created; installing PostgreSQL…", env.Namespace)
	WithPostgres(t, env)

	commonSetValues := map[string]string{
		"zitadel.masterkey":     `{"kty":"oct","k":"AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA"}`,
		"zitadel.database.host": fmt.Sprintf("db-postgresql.%s.svc", env.Namespace),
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
		commonSetValues["imagePullSecrets[0].name"] = pullSecretName
	}

	releaseName := env.MakeRelease("zitadel-test", testName)

	mergedSetValues := make(map[string]string)
	maps.Copy(mergedSetValues, commonSetValues)
	maps.Copy(mergedSetValues, setValues)

	helmOptions := &helm.Options{
		KubectlOptions: env.Kube,
		SetValues:      mergedSetValues,
		ExtraArgs: map[string][]string{
			"upgrade": {"--install", "--wait", "--timeout", "30m"},
		},
	}

	if err := helm.UpgradeE(t, helmOptions, chartPath, releaseName); err != nil {
		dumpSetupAndInitJobLogs(t, env, releaseName)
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

// dumpSetupAndInitJobLogs writes pod descriptions, container logs, and
// namespace events for the init and setup jobs to the test log.
func dumpSetupAndInitJobLogs(t *testing.T, env *testsupport.Env, releaseName string) {
	namespace := env.Kube.Namespace
	jobNames := []string{fmt.Sprintf("%s-setup", releaseName), fmt.Sprintf("%s-init", releaseName)}

	for _, jobName := range jobNames {
		labelSelector := fmt.Sprintf("job-name=%s", jobName)
		pods := listPods(t, env, labelSelector)

		if len(pods) == 0 {
			env.Logger.Logf(t, "---- no pods found for job %s ----", jobName)
		}

		for _, pod := range pods {
			describeOutput, _ := k8s.RunKubectlAndGetOutputE(
				t, env.Kube,
				"describe", "pod", pod.Name, "-n", namespace,
			)
			env.Logger.Logf(t, "---- describe: pod=%s ----\n%s\n---- end describe ----", pod.Name, describeOutput)

			for _, container := range pod.Spec.Containers {
				logOutput, _ := k8s.RunKubectlAndGetOutputE(
					t,
					env.Kube,
					"logs",
					pod.Name, "-n", namespace, "-c", container.Name, "--tail=500",
				)
				env.Logger.Logf(t, "---- logs: pod=%s container=%s ----\n%s\n---- end logs ----", pod.Name, container.Name, logOutput)
			}
			for _, initContainer := range pod.Spec.InitContainers {
				logOutput, _ := k8s.RunKubectlAndGetOutputE(
					t,
					env.Kube,
					"logs",
					pod.Name, "-n", namespace, "-c", initContainer.Name, "--tail=500",
				)
				env.Logger.Logf(t, "---- logs: pod=%s initContainer=%s ----\n%s\n---- end logs ----", pod.Name, initContainer.Name, logOutput)
			}
		}
	}

	eventsOutput, _ := k8s.RunKubectlAndGetOutputE(
		t, env.Kube,
		"get", "events", "-n", namespace, "--sort-by=.lastTimestamp",
	)
	env.Logger.Logf(t, "---- events: namespace=%s ----\n%s\n---- end events ----", namespace, eventsOutput)
}

// listPods returns pods matching the given label selector, or nil on error.
func listPods(t *testing.T, env *testsupport.Env, labelSelector string) []corev1.Pod {
	podList, err := env.Client.CoreV1().Pods(env.Kube.Namespace).List(
		env.Ctx,
		metav1.ListOptions{LabelSelector: labelSelector},
	)
	if err != nil {
		env.Logger.Logf(t, "warn: list pods selector=%q: %v", labelSelector, err)
		return nil
	}
	return podList.Items
}
