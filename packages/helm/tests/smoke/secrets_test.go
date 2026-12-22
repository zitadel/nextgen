package smoke_test_test

import (
	"testing"

	"github.com/gruntwork-io/terratest/modules/helm"

	"github.com/onsi/gomega"
	corev1 "k8s.io/api/core/v1"

	"github.com/zitadel/nextgen/packages/helm/tests/assert"
	setup "github.com/zitadel/nextgen/packages/helm/tests/smoke/support"
	"github.com/zitadel/nextgen/packages/helm/tests/support"
)

func TestMasterkeySecretMatrix(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		name      string
		setValues map[string]string
		masterkey *assert.SecretAssertion
	}{
		{
			name:      "default-masterkey",
			setValues: map[string]string{},
			masterkey: &assert.SecretAssertion{
				ObjectMeta: assert.ObjectMetaAssertion{
					Labels: assert.Matching[map[string]string](gomega.And(
						gomega.HaveKeyWithValue("app.kubernetes.io/name", "zitadel"),
						gomega.HaveKeyWithValue("app.kubernetes.io/managed-by", "Helm"),
					)),
					Annotations: assert.Matching[map[string]string](gomega.And(
						gomega.HaveKeyWithValue("helm.sh/hook", "pre-install"),
						gomega.HaveKeyWithValue("helm.sh/resource-policy", "keep"),
					)),
				},
				Immutable: assert.SomePtr(true),
				Type:      assert.Some(corev1.SecretTypeOpaque),
				Data: assert.Matching[map[string][]byte](
					gomega.HaveKeyWithValue("masterkey", gomega.MatchRegexp(`^\{"kty":"oct","k":"[A-Za-z0-9_-]{43}"\}$`)),
				),
			},
		},
		{
			name: "explicit-masterkey-value",
			setValues: map[string]string{
				"zitadel.masterkey": `\{"kty":"oct"\,"k":"AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA"\}`,
			},
			masterkey: &assert.SecretAssertion{
				Immutable: assert.SomePtr(true),
				Data: assert.Matching[map[string][]byte](
					gomega.HaveKeyWithValue("masterkey", gomega.MatchJSON(`{"kty":"oct","k":"AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA"}`)),
				),
			},
		},
		{
			name: "masterkey-common-annotations",
			setValues: map[string]string{
				"commonAnnotations.managed-by": "terraform",
			},
			masterkey: &assert.SecretAssertion{
				ObjectMeta: assert.ObjectMetaAssertion{
					Annotations: assert.Matching[map[string]string](
						gomega.HaveKeyWithValue("managed-by", "terraform"),
					),
				},
			},
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			support.WithNamespace(t, func(env *support.Env) {
				releaseName := setup.InstallZitadel(t, env, tc.name, tc.setValues)

				if tc.masterkey != nil {
					env.AssertPartial(t, releaseName+"-masterkey", *tc.masterkey)
				}
			})
		})
	}
}

func TestDatabaseSecretMatrix(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		name      string
		setValues map[string]string
		dbSecret  *assert.SecretAssertion
	}{
		{
			name:      "default-db-secret",
			setValues: map[string]string{},
			dbSecret: &assert.SecretAssertion{
				ObjectMeta: assert.ObjectMetaAssertion{
					Labels: assert.Matching[map[string]string](gomega.And(
						gomega.HaveKeyWithValue("app.kubernetes.io/name", "zitadel"),
						gomega.HaveKeyWithValue("app.kubernetes.io/managed-by", "Helm"),
					)),
					Annotations: assert.Matching[map[string]string](
						gomega.Not(gomega.HaveKey("helm.sh/hook")),
					),
				},
				Type: assert.Some(corev1.SecretTypeOpaque),
				Data: assert.Matching[map[string][]byte](
					gomega.HaveKeyWithValue("dsn", gomega.Not(gomega.BeEmpty())),
				),
			},
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			support.WithNamespace(t, func(env *support.Env) {
				releaseName := setup.InstallZitadel(t, env, tc.name, tc.setValues)

				if tc.dbSecret != nil {
					env.AssertPartial(t, releaseName+"-db", *tc.dbSecret)
				}
			})
		})
	}
}

func TestDatabaseDSNBracketsAnIPv6Host(t *testing.T) {
	t.Parallel()

	out := helm.RenderTemplate(
		t,
		&helm.Options{SetValues: map[string]string{
			"zitadel.database.host": "fd00::10",
		}},
		setup.ChartPath(t),
		"r",
		[]string{"templates/secret_db.yaml"},
	)

	gomega.NewWithT(t).Expect(out).To(gomega.ContainSubstring(`[fd00::10]:5432`))
}
