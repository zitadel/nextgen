package smoke_test_test

import (
	"testing"

	"github.com/gruntwork-io/terratest/modules/helm"

	"github.com/onsi/gomega"
	policyv1 "k8s.io/api/policy/v1"
	"k8s.io/apimachinery/pkg/util/intstr"

	"github.com/zitadel/nextgen/packages/helm/tests/assert"
	setup "github.com/zitadel/nextgen/packages/helm/tests/smoke/support"
	"github.com/zitadel/nextgen/packages/helm/tests/support"
)

//goland:noinspection DuplicatedCode
func TestPodDisruptionBudgetMatrix(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		name      string
		setValues map[string]string
		zitadel   *assert.PodDisruptionBudgetAssertion
	}{
		{
			name: "minAvailable-int",
			setValues: map[string]string{
				"pdb.create":       "true",
				"pdb.minAvailable": "2",
			},
			zitadel: &assert.PodDisruptionBudgetAssertion{
				Spec: assert.PodDisruptionBudgetSpecAssertion{
					MinAvailable: assert.IntOrStringAssertion{
						Type:   assert.Some(intstr.Int),
						IntVal: assert.Some(int32(2)),
					},
				},
			},
		},
		{
			name: "maxUnavailable-percentage",
			setValues: map[string]string{
				"pdb.create":         "true",
				"pdb.maxUnavailable": "25%",
			},
			zitadel: &assert.PodDisruptionBudgetAssertion{
				Spec: assert.PodDisruptionBudgetSpecAssertion{
					MaxUnavailable: assert.IntOrStringAssertion{
						Type:   assert.Some(intstr.String),
						StrVal: assert.Some("25%"),
					},
				},
			},
		},
		{
			name: "minAvailable-zero",
			setValues: map[string]string{
				"pdb.create":       "true",
				"pdb.minAvailable": "0",
			},
			zitadel: &assert.PodDisruptionBudgetAssertion{
				Spec: assert.PodDisruptionBudgetSpecAssertion{
					MinAvailable: assert.IntOrStringAssertion{
						Type:   assert.Some(intstr.Int),
						IntVal: assert.Some(int32(0)),
					},
				},
			},
		},
		{
			name: "maxUnavailable-zero",
			setValues: map[string]string{
				"pdb.create":         "true",
				"pdb.maxUnavailable": "0",
			},
			zitadel: &assert.PodDisruptionBudgetAssertion{
				Spec: assert.PodDisruptionBudgetSpecAssertion{
					MaxUnavailable: assert.IntOrStringAssertion{
						Type:   assert.Some(intstr.Int),
						IntVal: assert.Some(int32(0)),
					},
				},
			},
		},
		{
			name: "custom-labels-annotations",
			setValues: map[string]string{
				"pdb.create":            "true",
				"pdb.minAvailable":      "1",
				"pdb.labels.team":       "sre",
				"pdb.annotations.owner": "platform-team",
			},
			zitadel: &assert.PodDisruptionBudgetAssertion{
				ObjectMeta: assert.ObjectMetaAssertion{
					Labels: assert.Matching[map[string]string](
						gomega.HaveKeyWithValue("team", "sre"),
					),
					Annotations: assert.Matching[map[string]string](
						gomega.HaveKeyWithValue("owner", "platform-team"),
					),
				},
			},
		},
		{
			name: "unhealthy-pod-eviction-policy",
			setValues: map[string]string{
				"pdb.create":                     "true",
				"pdb.minAvailable":               "1",
				"pdb.unhealthyPodEvictionPolicy": "AlwaysAllow",
			},
			zitadel: &assert.PodDisruptionBudgetAssertion{
				Spec: assert.PodDisruptionBudgetSpecAssertion{
					MinAvailable: assert.IntOrStringAssertion{
						Type:   assert.Some(intstr.Int),
						IntVal: assert.Some(int32(1)),
					},
					UnhealthyPodEvictionPolicy: assert.SomePtr(policyv1.AlwaysAllow),
				},
			},
		},
		{
			name: "common-annotations",
			setValues: map[string]string{
				"pdb.create":                   "true",
				"pdb.minAvailable":             "1",
				"commonAnnotations.managed-by": "terraform",
			},
			zitadel: &assert.PodDisruptionBudgetAssertion{
				ObjectMeta: assert.ObjectMetaAssertion{
					Annotations: assert.Matching[map[string]string](
						gomega.HaveKeyWithValue("managed-by", "terraform"),
					),
				},
			},
		},
		{
			name: "selector-labels",
			setValues: map[string]string{
				"pdb.create":       "true",
				"pdb.minAvailable": "1",
			},
			zitadel: &assert.PodDisruptionBudgetAssertion{
				Spec: assert.PodDisruptionBudgetSpecAssertion{
					Selector: assert.LabelSelectorAssertion{
						MatchLabels: assert.Matching[map[string]string](gomega.And(
							gomega.HaveKeyWithValue("app.kubernetes.io/name", "zitadel"),
							gomega.HaveKeyWithValue("app.kubernetes.io/component", "server"),
						)),
					},
				},
			},
		},
		{
			name: "disabled",
			setValues: map[string]string{
				"pdb.create": "false",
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

//goland:noinspection ALL
func TestPodDisruptionBudgetDisabledByDefault(t *testing.T) {
	t.Parallel()

	support.WithNamespace(t, func(env *support.Env) {
		releaseName := setup.InstallZitadel(t, env, "pdb-disabled", nil)

		env.AssertNone(t, releaseName, assert.PodDisruptionBudgetAssertion{})
	})
}

func TestPodDisruptionBudgetLetsOnePodGoByDefault(t *testing.T) {
	t.Parallel()

	out := helm.RenderTemplate(
		t,
		&helm.Options{SetValues: map[string]string{
			"pdb.create": "true",
		}},
		setup.ChartPath(t),
		"r",
		[]string{"templates/pdb.yaml"},
	)

	gomega.NewWithT(t).Expect(out).To(gomega.ContainSubstring(`maxUnavailable: 1`))
}
