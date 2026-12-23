package smoke_test_test

import (
	"testing"

	"github.com/gruntwork-io/terratest/modules/helm"

	"github.com/onsi/gomega"

	"github.com/zitadel/nextgen/packages/helm/tests/assert"
	setup "github.com/zitadel/nextgen/packages/helm/tests/smoke/support"
	"github.com/zitadel/nextgen/packages/helm/tests/support"
)

func TestPersistentVolumeClaimMatrix(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		name      string
		setValues map[string]string
		claim     *assert.PersistentVolumeClaimAssertion
	}{
		{
			name:      "default-keeps-data-on-uninstall",
			setValues: map[string]string{"zitadel.database.host": ""},
			claim: &assert.PersistentVolumeClaimAssertion{
				ObjectMeta: assert.ObjectMetaAssertion{
					Annotations: assert.Matching[map[string]string](
						gomega.HaveKeyWithValue("helm.sh/resource-policy", "keep"),
					),
				},
			},
		},
		{
			name: "annotation-can-be-removed",
			setValues: map[string]string{
				"zitadel.database.host":                             "",
				"persistence.annotations.helm\\.sh/resource-policy": "null",
			},
			claim: &assert.PersistentVolumeClaimAssertion{
				ObjectMeta: assert.ObjectMetaAssertion{
					Annotations: assert.Matching[map[string]string](
						gomega.Not(gomega.HaveKey("helm.sh/resource-policy")),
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

				env.AssertPartial(t, releaseName+"-data", *tc.claim)
			})
		})
	}
}

func TestSQLiteSettingsKeepTheDataVolume(t *testing.T) {
	t.Parallel()

	out := helm.RenderTemplate(
		t,
		&helm.Options{SetValues: map[string]string{
			"zitadel.config.database.sqlite.path": "/var/lib/zitadel/nextgen-data/zitadel.db",
		}},
		setup.ChartPath(t),
		"r",
		[]string{"templates/pvc.yaml"},
	)

	gomega.NewWithT(t).Expect(out).To(gomega.ContainSubstring(`kind: PersistentVolumeClaim`))
}
