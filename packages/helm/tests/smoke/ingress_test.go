package smoke_test_test

import (
	"testing"

	"github.com/onsi/gomega"
	networkingv1 "k8s.io/api/networking/v1"

	"github.com/zitadel/nextgen/packages/helm/tests/assert"
	setup "github.com/zitadel/nextgen/packages/helm/tests/smoke/support"
	"github.com/zitadel/nextgen/packages/helm/tests/support"
)

//goland:noinspection DuplicatedCode
func TestIngressMatrix(t *testing.T) {
	t.Parallel()

	pathPrefix := networkingv1.PathTypePrefix

	testCases := []struct {
		name      string
		setValues map[string]string
		zitadel   *assert.IngressAssertion
	}{
		{
			name: "default-labels",
			setValues: map[string]string{
				"ingress.enabled":  "true",
				"ingress.hostname": "zitadel.example.local",
			},
			zitadel: &assert.IngressAssertion{
				ObjectMeta: assert.ObjectMetaAssertion{
					Labels: assert.Matching[map[string]string](
						gomega.And(
							gomega.HaveKeyWithValue("app.kubernetes.io/name", "zitadel"),
							gomega.HaveKey("app.kubernetes.io/version"),
							gomega.HaveKeyWithValue("app.kubernetes.io/managed-by", "Helm"),
						),
					),
				},
			},
		},
		{
			name: "ingress-class-name",
			setValues: map[string]string{
				"ingress.enabled":          "true",
				"ingress.hostname":         "zitadel.example.local",
				"ingress.ingressClassName": "nginx",
			},
			zitadel: &assert.IngressAssertion{
				Spec: assert.IngressSpecAssertion{
					IngressClassName: assert.SomePtr("nginx"),
				},
			},
		},
		{
			name: "tls-with-hostname",
			setValues: map[string]string{
				"ingress.enabled":  "true",
				"ingress.hostname": "zitadel.example.local",
				"ingress.tls":      "true",
			},
			zitadel: &assert.IngressAssertion{
				Spec: assert.IngressSpecAssertion{
					TLS: assert.Some([]assert.IngressTLSAssertion{
						{
							Hosts: assert.Some([]string{"zitadel.example.local"}),
						},
					}),
					Rules: assert.Some([]assert.IngressRuleAssertion{
						{
							Host: assert.Some("zitadel.example.local"),
						},
					}),
				},
			},
		},
		{
			name: "custom-annotations",
			setValues: map[string]string{
				"ingress.enabled":  "true",
				"ingress.hostname": "zitadel.example.local",
				"ingress.annotations.nginx\\.ingress\\.kubernetes\\.io/rewrite-target": "/",
			},
			zitadel: &assert.IngressAssertion{
				ObjectMeta: assert.ObjectMetaAssertion{
					Annotations: assert.Matching[map[string]string](
						gomega.HaveKeyWithValue("nginx.ingress.kubernetes.io/rewrite-target", "/"),
					),
				},
			},
		},
		{
			name: "custom-labels",
			setValues: map[string]string{
				"ingress.enabled":    "true",
				"ingress.hostname":   "zitadel.example.local",
				"ingress.labels.env": "production",
			},
			zitadel: &assert.IngressAssertion{
				ObjectMeta: assert.ObjectMetaAssertion{
					Labels: assert.Matching[map[string]string](
						gomega.HaveKeyWithValue("env", "production"),
					),
				},
			},
		},
		{
			name: "extra-hosts",
			setValues: map[string]string{
				"ingress.enabled":            "true",
				"ingress.hostname":           "zitadel.example.local",
				"ingress.extraHosts[0].name": "api.example.local",
			},
			zitadel: &assert.IngressAssertion{
				Spec: assert.IngressSpecAssertion{
					Rules: assert.Matching[[]assert.IngressRuleAssertion](
						gomega.HaveLen(2),
					),
				},
			},
		},
		{
			name: "path-and-pathtype",
			setValues: map[string]string{
				"ingress.enabled":  "true",
				"ingress.hostname": "zitadel.example.local",
				"ingress.path":     "/api",
				"ingress.pathType": "Prefix",
			},
			zitadel: &assert.IngressAssertion{
				Spec: assert.IngressSpecAssertion{
					Rules: assert.Some([]assert.IngressRuleAssertion{
						{
							Host: assert.Some("zitadel.example.local"),
							IngressRuleValue: assert.IngressRuleValueAssertion{
								HTTP: assert.HTTPIngressRuleValueAssertion{
									Paths: assert.Some([]assert.HTTPIngressPathAssertion{
										{
											Path:     assert.Some("/api"),
											PathType: assert.Some(&pathPrefix),
										},
									}),
								},
							},
						},
					}),
				},
			},
		},
		{
			name: "tls-secret-name",
			setValues: map[string]string{
				"ingress.enabled":       "true",
				"ingress.hostname":      "zitadel.example.local",
				"ingress.tls":           "true",
				"ingress.tlsSecretName": "my-tls-secret",
			},
			zitadel: &assert.IngressAssertion{
				Spec: assert.IngressSpecAssertion{
					TLS: assert.Some([]assert.IngressTLSAssertion{
						{
							Hosts:      assert.Some([]string{"zitadel.example.local"}),
							SecretName: assert.Some("my-tls-secret"),
						},
					}),
				},
			},
		},
		{
			name: "extra-tls",
			setValues: map[string]string{
				"ingress.enabled":                "true",
				"ingress.hostname":               "zitadel.example.local",
				"ingress.extraTls[0].hosts[0]":   "api.example.local",
				"ingress.extraTls[0].secretName": "api-tls",
			},
			zitadel: &assert.IngressAssertion{
				Spec: assert.IngressSpecAssertion{
					TLS: assert.Matching[[]assert.IngressTLSAssertion](
						gomega.ContainElement(gomega.HaveField("SecretName", gomega.Equal("api-tls"))),
					),
				},
			},
		},
		{
			name: "common-annotations",
			setValues: map[string]string{
				"ingress.enabled":              "true",
				"ingress.hostname":             "zitadel.example.local",
				"commonAnnotations.managed-by": "terraform",
			},
			zitadel: &assert.IngressAssertion{
				ObjectMeta: assert.ObjectMetaAssertion{
					Annotations: assert.Matching[map[string]string](
						gomega.HaveKeyWithValue("managed-by", "terraform"),
					),
				},
			},
		},
		{
			name: "default-backend",
			setValues: map[string]string{
				"ingress.enabled":                            "true",
				"ingress.hostname":                           "zitadel.example.local",
				"ingress.defaultBackend.service.name":        "fallback-svc",
				"ingress.defaultBackend.service.port.number": "8080",
			},
			zitadel: &assert.IngressAssertion{
				Spec: assert.IngressSpecAssertion{
					DefaultBackend: assert.IngressBackendAssertion{
						Service: assert.IngressServiceBackendAssertion{
							Name: assert.Some("fallback-svc"),
						},
					},
				},
			},
		},
		{
			name: "extra-rules",
			setValues: map[string]string{
				"ingress.enabled":            "true",
				"ingress.hostname":           "zitadel.example.local",
				"ingress.extraRules[0].host": "other.example.local",
			},
			zitadel: &assert.IngressAssertion{
				Spec: assert.IngressSpecAssertion{
					Rules: assert.Matching[[]assert.IngressRuleAssertion](
						gomega.HaveLen(2),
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
func TestIngressDisabledByDefault(t *testing.T) {
	t.Parallel()

	support.WithNamespace(t, func(env *support.Env) {
		releaseName := setup.InstallZitadel(t, env, "ing-disabled", nil)

		env.AssertNone(t, releaseName, assert.IngressAssertion{})
	})
}
