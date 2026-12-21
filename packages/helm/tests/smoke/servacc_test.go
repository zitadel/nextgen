package smoke_test_test

import (
	"testing"

	"github.com/onsi/gomega"

	"github.com/zitadel/nextgen/packages/helm/tests/assert"
	setup "github.com/zitadel/nextgen/packages/helm/tests/smoke/support"
	"github.com/zitadel/nextgen/packages/helm/tests/support"
)

//goland:noinspection DuplicatedCode
func TestServiceAccountMatrix(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		name      string
		setValues map[string]string
		zitadel   *assert.ServiceAccountAssertion
	}{
		{
			name: "default",
			setValues: map[string]string{
				"serviceAccount.create": "true",
			},
			zitadel: &assert.ServiceAccountAssertion{
				ObjectMeta: assert.ObjectMetaAssertion{
					Labels: assert.Matching[map[string]string](gomega.And(
						gomega.HaveKeyWithValue("app.kubernetes.io/name", "zitadel"),
						gomega.HaveKeyWithValue("app.kubernetes.io/managed-by", "Helm"),
					)),
					Annotations: assert.Matching[map[string]string](
						gomega.Not(gomega.HaveKey("helm.sh/hook")),
					),
				},
				AutomountServiceAccountToken: assert.SomePtr(false),
			},
		},
		{
			name: "job-mode-hooks",
			setValues: map[string]string{
				"serviceAccount.create": "true",
				"migrationMode":         "job",
			},
			zitadel: &assert.ServiceAccountAssertion{
				ObjectMeta: assert.ObjectMetaAssertion{
					Annotations: assert.Matching[map[string]string](gomega.And(
						gomega.HaveKeyWithValue("helm.sh/hook", "pre-install,pre-upgrade,pre-rollback"),
						gomega.HaveKeyWithValue("helm.sh/hook-delete-policy", "before-hook-creation"),
						gomega.HaveKeyWithValue("helm.sh/hook-weight", "0"),
					)),
				},
			},
		},
		{
			name: "with-annotations",
			setValues: map[string]string{
				"serviceAccount.create": "true",
				"serviceAccount.annotations.eks\\.amazonaws\\.com/role-arn": "arn:aws:iam::123456789012:role/zitadel-role",
				"serviceAccount.annotations.owner":                          "platform-team",
			},
			zitadel: &assert.ServiceAccountAssertion{
				ObjectMeta: assert.ObjectMetaAssertion{
					Annotations: assert.Matching[map[string]string](gomega.And(
						gomega.HaveKeyWithValue("eks.amazonaws.com/role-arn", "arn:aws:iam::123456789012:role/zitadel-role"),
						gomega.HaveKeyWithValue("owner", "platform-team"),
					)),
				},
			},
		},
		{
			name: "custom-labels",
			setValues: map[string]string{
				"serviceAccount.create":      "true",
				"serviceAccount.labels.team": "platform",
			},
			zitadel: &assert.ServiceAccountAssertion{
				ObjectMeta: assert.ObjectMetaAssertion{
					Labels: assert.Matching[map[string]string](
						gomega.HaveKeyWithValue("team", "platform"),
					),
				},
			},
		},
		{
			name: "automount-enabled",
			setValues: map[string]string{
				"serviceAccount.create":                       "true",
				"serviceAccount.automountServiceAccountToken": "true",
			},
			zitadel: &assert.ServiceAccountAssertion{
				AutomountServiceAccountToken: assert.SomePtr(true),
			},
		},
		{
			name: "image-pull-secrets",
			setValues: map[string]string{
				"serviceAccount.create":                   "true",
				"serviceAccount.imagePullSecrets[0].name": "my-registry-secret",
			},
			zitadel: &assert.ServiceAccountAssertion{
				ImagePullSecrets: assert.Some([]assert.CoreLocalObjectReferenceAssertion{
					{
						Name: assert.Some("my-registry-secret"),
					},
				}),
			},
		},
		{
			name: "common-annotations",
			setValues: map[string]string{
				"serviceAccount.create":        "true",
				"commonAnnotations.managed-by": "terraform",
			},
			zitadel: &assert.ServiceAccountAssertion{
				ObjectMeta: assert.ObjectMetaAssertion{
					Annotations: assert.Matching[map[string]string](
						gomega.HaveKeyWithValue("managed-by", "terraform"),
					),
				},
			},
		},
		{
			name: "common-labels",
			setValues: map[string]string{
				"serviceAccount.create": "true",
				"commonLabels.team":     "platform",
			},
			zitadel: &assert.ServiceAccountAssertion{
				ObjectMeta: assert.ObjectMetaAssertion{
					Labels: assert.Matching[map[string]string](
						gomega.HaveKeyWithValue("team", "platform"),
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
					env.AssertPartial(t, releaseName, *tc.zitadel)
				}
			})
		})
	}
}
