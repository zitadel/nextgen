package smoke_test_test

import (
	"testing"

	"github.com/onsi/gomega"
	networkingv1 "k8s.io/api/networking/v1"

	"github.com/zitadel/nextgen/packages/helm/tests/assert"
	setup "github.com/zitadel/nextgen/packages/helm/tests/smoke/support"
	"github.com/zitadel/nextgen/packages/helm/tests/support"
)

//goland:noinspection ALL
func TestNetworkPolicyDisabledByDefault(t *testing.T) {
	t.Parallel()

	support.WithNamespace(t, func(env *support.Env) {
		releaseName := setup.InstallZitadel(t, env, "np-disabled", nil)

		env.AssertNone(t, releaseName, assert.NetworkPolicyAssertion{})
	})
}

//goland:noinspection DuplicatedCode
func TestNetworkPolicyMatrix(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		name      string
		setValues map[string]string
		noWait    bool
		zitadel   *assert.NetworkPolicyAssertion
	}{
		{
			name: "enabled-default",
			setValues: map[string]string{
				"networkPolicy.enabled": "true",
			},
			zitadel: &assert.NetworkPolicyAssertion{
				ObjectMeta: assert.ObjectMetaAssertion{
					Labels: assert.Matching[map[string]string](gomega.And(
						gomega.HaveKeyWithValue("app.kubernetes.io/name", "zitadel"),
						gomega.HaveKeyWithValue("app.kubernetes.io/managed-by", "Helm"),
					)),
				},
				Spec: assert.NetworkPolicySpecAssertion{
					PolicyTypes: assert.Some([]networkingv1.PolicyType{
						networkingv1.PolicyTypeIngress,
						networkingv1.PolicyTypeEgress,
					}),
					PodSelector: assert.LabelSelectorAssertion{
						MatchLabels: assert.Matching[map[string]string](gomega.And(
							gomega.HaveKeyWithValue("app.kubernetes.io/name", "zitadel"),
							gomega.Not(gomega.HaveKey("app.kubernetes.io/component")),
						)),
					},
					Ingress: assert.Matching[[]assert.NetworkPolicyIngressRuleAssertion](
						gomega.Not(gomega.BeEmpty()),
					),
					Egress: assert.Matching[[]assert.NetworkPolicyEgressRuleAssertion](
						gomega.Not(gomega.BeEmpty()),
					),
				},
			},
		},
		{
			name: "custom-labels",
			setValues: map[string]string{
				"networkPolicy.enabled":     "true",
				"networkPolicy.labels.team": "security",
			},
			zitadel: &assert.NetworkPolicyAssertion{
				ObjectMeta: assert.ObjectMetaAssertion{
					Labels: assert.Matching[map[string]string](
						gomega.HaveKeyWithValue("team", "security"),
					),
				},
			},
		},
		{
			name: "custom-annotations",
			setValues: map[string]string{
				"networkPolicy.enabled":           "true",
				"networkPolicy.annotations.owner": "security-team",
			},
			zitadel: &assert.NetworkPolicyAssertion{
				ObjectMeta: assert.ObjectMetaAssertion{
					Annotations: assert.Matching[map[string]string](
						gomega.HaveKeyWithValue("owner", "security-team"),
					),
				},
			},
		},
		{
			name: "no-external-ingress",
			setValues: map[string]string{
				"networkPolicy.enabled":       "true",
				"networkPolicy.allowExternal": "false",
			},
			zitadel: &assert.NetworkPolicyAssertion{
				Spec: assert.NetworkPolicySpecAssertion{
					PolicyTypes: assert.Some([]networkingv1.PolicyType{
						networkingv1.PolicyTypeIngress,
						networkingv1.PolicyTypeEgress,
					}),
				},
			},
		},
		{
			name: "no-external-egress",
			setValues: map[string]string{
				"networkPolicy.enabled":             "true",
				"networkPolicy.allowExternalEgress": "false",
			},
			zitadel: &assert.NetworkPolicyAssertion{
				Spec: assert.NetworkPolicySpecAssertion{
					PolicyTypes: assert.Some([]networkingv1.PolicyType{
						networkingv1.PolicyTypeIngress,
						networkingv1.PolicyTypeEgress,
					}),
					Egress: assert.Matching[[]assert.NetworkPolicyEgressRuleAssertion](
						gomega.HaveLen(2),
					),
				},
			},
		},
		{
			name:   "no-external-egress-database-port",
			noWait: true,
			setValues: map[string]string{
				"networkPolicy.enabled":             "true",
				"networkPolicy.allowExternalEgress": "false",
				"zitadel.database.host":             "db.example.com",
			},
			zitadel: &assert.NetworkPolicyAssertion{
				Spec: assert.NetworkPolicySpecAssertion{
					Egress: assert.Matching[[]assert.NetworkPolicyEgressRuleAssertion](
						gomega.HaveLen(2),
					),
				},
			},
		},
		{
			name: "common-annotations",
			setValues: map[string]string{
				"networkPolicy.enabled":        "true",
				"commonAnnotations.managed-by": "terraform",
			},
			zitadel: &assert.NetworkPolicyAssertion{
				ObjectMeta: assert.ObjectMetaAssertion{
					Annotations: assert.Matching[map[string]string](
						gomega.HaveKeyWithValue("managed-by", "terraform"),
					),
				},
			},
		},
		{
			name: "extra-ingress",
			setValues: map[string]string{
				"networkPolicy.enabled":                           "true",
				"networkPolicy.extraIngress[0].ports[0].port":     "9090",
				"networkPolicy.extraIngress[0].ports[0].protocol": "TCP",
			},
			zitadel: &assert.NetworkPolicyAssertion{
				Spec: assert.NetworkPolicySpecAssertion{
					Ingress: assert.Matching[[]assert.NetworkPolicyIngressRuleAssertion](
						gomega.HaveLen(2),
					),
				},
			},
		},
		{
			name: "extra-egress",
			setValues: map[string]string{
				"networkPolicy.enabled":                          "true",
				"networkPolicy.allowExternalEgress":              "false",
				"networkPolicy.extraEgress[0].ports[0].port":     "5432",
				"networkPolicy.extraEgress[0].ports[0].protocol": "TCP",
			},
			zitadel: &assert.NetworkPolicyAssertion{
				Spec: assert.NetworkPolicySpecAssertion{
					Egress: assert.Matching[[]assert.NetworkPolicyEgressRuleAssertion](
						gomega.Not(gomega.BeEmpty()),
					),
				},
			},
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			support.WithNamespace(t, func(env *support.Env) {
				install := setup.InstallZitadel
				if tc.noWait {
					install = setup.InstallZitadelWithoutWait
				}
				releaseName := install(t, env, tc.name, tc.setValues)

				if tc.zitadel != nil {
					env.AssertPartial(t, releaseName, *tc.zitadel)
				}
			})
		})
	}
}
