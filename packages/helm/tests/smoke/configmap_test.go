package smoke_test_test

import (
	"testing"

	"github.com/onsi/gomega"

	"github.com/zitadel/nextgen/packages/helm/tests/assert"
	setup "github.com/zitadel/nextgen/packages/helm/tests/smoke/support"
	"github.com/zitadel/nextgen/packages/helm/tests/support"
)

func TestConfigMapMatrix(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		name      string
		setValues map[string]string
		zitadel   *assert.ConfigMapAssertion
	}{
		{
			name:      "default-config",
			setValues: map[string]string{},
			zitadel: &assert.ConfigMapAssertion{
				ObjectMeta: assert.ObjectMetaAssertion{
					Labels: assert.Matching[map[string]string](gomega.And(
						gomega.HaveKeyWithValue("app.kubernetes.io/name", "zitadel"),
						gomega.HaveKeyWithValue("app.kubernetes.io/managed-by", "Helm"),
					)),
					Annotations: assert.Matching[map[string]string](gomega.And(
						gomega.HaveKeyWithValue("helm.sh/hook", "pre-install,pre-upgrade"),
						gomega.HaveKeyWithValue("helm.sh/hook-delete-policy", "before-hook-creation"),
						gomega.HaveKeyWithValue("helm.sh/hook-weight", "0"),
					)),
				},
				Data: assert.Matching[map[string]string](
					gomega.HaveKey("nextgen.yaml"),
				),
			},
		},
		{
			name: "custom-config-content",
			setValues: map[string]string{
				"zitadel.config.instrumentation.log.level": "debug",
			},
			zitadel: &assert.ConfigMapAssertion{
				Data: assert.Matching[map[string]string](
					gomega.HaveKeyWithValue("nextgen.yaml", gomega.ContainSubstring("level: debug")),
				),
			},
		},
		{
			name: "common-labels",
			setValues: map[string]string{
				"commonLabels.team": "platform",
			},
			zitadel: &assert.ConfigMapAssertion{
				ObjectMeta: assert.ObjectMetaAssertion{
					Labels: assert.Matching[map[string]string](
						gomega.HaveKeyWithValue("team", "platform"),
					),
				},
			},
		},
		{
			name: "common-annotations",
			setValues: map[string]string{
				"commonAnnotations.managed-by": "terraform",
			},
			zitadel: &assert.ConfigMapAssertion{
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

				if tc.zitadel != nil {
					env.AssertPartial(t, releaseName+"-config", *tc.zitadel)
				}
			})
		})
	}
}
