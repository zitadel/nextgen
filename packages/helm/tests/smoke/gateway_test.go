package smoke_test_test

import (
	"testing"

	"github.com/onsi/gomega"
	gatewayv1 "sigs.k8s.io/gateway-api/apis/v1"

	"github.com/zitadel/nextgen/packages/helm/tests/assert"
	setup "github.com/zitadel/nextgen/packages/helm/tests/smoke/support"
	"github.com/zitadel/nextgen/packages/helm/tests/support"
)

//goland:noinspection ALL
func TestGatewayHTTPRouteMatrix(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		name      string
		setValues map[string]string
		zitadel   *assert.HTTPRouteAssertion
	}{
		{
			name: "labels",
			setValues: map[string]string{
				"gateway.httpRoute.enabled":            "true",
				"gateway.httpRoute.parentRefs[0].name": "my-gateway",
				"gateway.httpRoute.hostnames[0]":       "zitadel.example.local",
			},
			zitadel: &assert.HTTPRouteAssertion{
				ObjectMeta: assert.ObjectMetaAssertion{
					Labels: assert.Matching[map[string]string](gomega.And(
						gomega.HaveKeyWithValue("app.kubernetes.io/name", "zitadel"),
						gomega.HaveKeyWithValue("app.kubernetes.io/managed-by", "Helm"),
						gomega.HaveKeyWithValue("app.kubernetes.io/version", gomega.MatchRegexp(`^v?\d+\.\d+\.\d+`)),
					)),
				},
			},
		},
		{
			name: "parent-refs",
			setValues: map[string]string{
				"gateway.httpRoute.enabled":                   "true",
				"gateway.httpRoute.parentRefs[0].name":        "my-gateway",
				"gateway.httpRoute.parentRefs[0].namespace":   "gateway-ns",
				"gateway.httpRoute.parentRefs[0].sectionName": "https",
				"gateway.httpRoute.parentRefs[0].port":        "443",
			},
			zitadel: &assert.HTTPRouteAssertion{
				Spec: assert.HTTPRouteSpecAssertion{
					CommonRouteSpec: assert.CommonRouteSpecAssertion{
						ParentRefs: assert.Some([]assert.ApisParentReferenceAssertion{
							{
								Name:        assert.Some(gatewayv1.ObjectName("my-gateway")),
								Namespace:   assert.SomePtr(gatewayv1.Namespace("gateway-ns")),
								SectionName: assert.SomePtr(gatewayv1.SectionName("https")),
								Port:        assert.SomePtr(gatewayv1.PortNumber(443)),
							},
						}),
					},
				},
			},
		},
		{
			name: "hostnames",
			setValues: map[string]string{
				"gateway.httpRoute.enabled":            "true",
				"gateway.httpRoute.parentRefs[0].name": "my-gateway",
				"gateway.httpRoute.hostnames[0]":       "api.example.com",
				"gateway.httpRoute.hostnames[1]":       "auth.example.com",
			},
			zitadel: &assert.HTTPRouteAssertion{
				Spec: assert.HTTPRouteSpecAssertion{
					Hostnames: assert.Some([]gatewayv1.Hostname{
						"api.example.com",
						"auth.example.com",
					}),
				},
			},
		},
		{
			name: "custom-annotations",
			setValues: map[string]string{
				"gateway.httpRoute.enabled":            "true",
				"gateway.httpRoute.parentRefs[0].name": "my-gateway",
				"gateway.httpRoute.annotations.owner":  "platform-team",
			},
			zitadel: &assert.HTTPRouteAssertion{
				ObjectMeta: assert.ObjectMetaAssertion{
					Annotations: assert.Matching[map[string]string](
						gomega.HaveKeyWithValue("owner", "platform-team"),
					),
				},
			},
		},
		{
			name: "custom-labels",
			setValues: map[string]string{
				"gateway.httpRoute.enabled":            "true",
				"gateway.httpRoute.parentRefs[0].name": "my-gateway",
				"gateway.httpRoute.labels.team":        "platform",
			},
			zitadel: &assert.HTTPRouteAssertion{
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
				"gateway.httpRoute.enabled":            "true",
				"gateway.httpRoute.parentRefs[0].name": "my-gateway",
				"commonAnnotations.managed-by":         "terraform",
			},
			zitadel: &assert.HTTPRouteAssertion{
				ObjectMeta: assert.ObjectMetaAssertion{
					Annotations: assert.Matching[map[string]string](
						gomega.HaveKeyWithValue("managed-by", "terraform"),
					),
				},
			},
		},
		{
			name: "timeouts",
			setValues: map[string]string{
				"gateway.httpRoute.enabled":            "true",
				"gateway.httpRoute.parentRefs[0].name": "my-gateway",
				"gateway.httpRoute.timeouts.request":   "30s",
			},
			zitadel: &assert.HTTPRouteAssertion{
				Spec: assert.HTTPRouteSpecAssertion{
					Rules: assert.Matching[[]assert.HTTPRouteRuleAssertion](
						gomega.ContainElement(gomega.HaveField("Timeouts", gomega.Not(gomega.BeZero()))),
					),
				},
			},
		},
		{
			name: "custom-path",
			setValues: map[string]string{
				"gateway.httpRoute.enabled":            "true",
				"gateway.httpRoute.parentRefs[0].name": "my-gateway",
				"gateway.httpRoute.paths[0].path":      "/api",
				"gateway.httpRoute.paths[0].pathType":  "PathPrefix",
			},
			zitadel: &assert.HTTPRouteAssertion{
				Spec: assert.HTTPRouteSpecAssertion{
					Rules: assert.Matching[[]assert.HTTPRouteRuleAssertion](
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
				releaseName := setup.InstallZitadel(t, env, tc.name, tc.setValues)

				if tc.zitadel != nil {
					env.AssertPartial(t, releaseName, *tc.zitadel)
				}
			})
		})
	}
}

//goland:noinspection ALL
func TestGatewayRoutesDisabledByDefault(t *testing.T) {
	t.Parallel()

	support.WithNamespace(t, func(env *support.Env) {
		releaseName := setup.InstallZitadel(t, env, "gw-disabled", nil)

		env.AssertNone(t, releaseName, assert.HTTPRouteAssertion{})
	})
}
