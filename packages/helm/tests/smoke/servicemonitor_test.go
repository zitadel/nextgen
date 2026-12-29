package smoke_test_test

import (
	"testing"

	"github.com/onsi/gomega"
	monitoringv1 "github.com/prometheus-operator/prometheus-operator/pkg/apis/monitoring/v1"

	"github.com/zitadel/nextgen/packages/helm/tests/assert"
	setup "github.com/zitadel/nextgen/packages/helm/tests/smoke/support"
	"github.com/zitadel/nextgen/packages/helm/tests/support"
)

//goland:noinspection ALL
func TestServiceMonitorDisabledByDefault(t *testing.T) {
	t.Parallel()

	support.WithNamespace(t, func(env *support.Env) {
		releaseName := setup.InstallZitadel(t, env, "sm-disabled", nil)

		env.AssertNone(t, releaseName, assert.ServiceMonitorAssertion{})
	})
}

//goland:noinspection ALL
func TestServiceMonitorMatrix(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		name      string
		setValues map[string]string
		zitadel   *assert.ServiceMonitorAssertion
	}{
		{
			name: "enabled",
			setValues: map[string]string{
				"metrics.enabled":                "true",
				"metrics.serviceMonitor.enabled": "true",
			},
			zitadel: &assert.ServiceMonitorAssertion{
				ObjectMeta: assert.ObjectMetaAssertion{
					Labels: assert.Matching[map[string]string](gomega.And(
						gomega.HaveKeyWithValue("app.kubernetes.io/name", "zitadel"),
						gomega.HaveKeyWithValue("app.kubernetes.io/managed-by", "Helm"),
					)),
				},
				Spec: assert.ServiceMonitorSpecAssertion{
					Endpoints: assert.Some([]assert.EndpointAssertion{
						{
							Port:        assert.Some("http"),
							Path:        assert.Some("/metrics"),
							HonorLabels: assert.Some(false),
						},
					}),
					Selector: assert.LabelSelectorAssertion{
						MatchLabels: assert.Matching[map[string]string](gomega.And(
							gomega.HaveKeyWithValue("app.kubernetes.io/name", "zitadel"),
							gomega.HaveKeyWithValue("app.kubernetes.io/component", "server"),
							gomega.HaveKey("app.kubernetes.io/instance"),
						)),
					},
					NamespaceSelector: assert.NamespaceSelectorAssertion{
						MatchNames: assert.Matching[[]string](gomega.HaveLen(1)),
					},
				},
			},
		},
		{
			name: "custom-annotations",
			setValues: map[string]string{
				"metrics.enabled":                          "true",
				"metrics.serviceMonitor.enabled":           "true",
				"metrics.serviceMonitor.annotations.owner": "observability-team",
			},
			zitadel: &assert.ServiceMonitorAssertion{
				ObjectMeta: assert.ObjectMetaAssertion{
					Annotations: assert.Matching[map[string]string](
						gomega.HaveKeyWithValue("owner", "observability-team"),
					),
				},
			},
		},
		{
			name: "custom-labels",
			setValues: map[string]string{
				"metrics.enabled":                       "true",
				"metrics.serviceMonitor.enabled":        "true",
				"metrics.serviceMonitor.labels.release": "prometheus",
			},
			zitadel: &assert.ServiceMonitorAssertion{
				ObjectMeta: assert.ObjectMetaAssertion{
					Labels: assert.Matching[map[string]string](
						gomega.HaveKeyWithValue("release", "prometheus"),
					),
				},
			},
		},
		{
			name: "custom-interval",
			setValues: map[string]string{
				"metrics.enabled":                 "true",
				"metrics.serviceMonitor.enabled":  "true",
				"metrics.serviceMonitor.interval": "30s",
			},
			zitadel: &assert.ServiceMonitorAssertion{
				Spec: assert.ServiceMonitorSpecAssertion{
					Endpoints: assert.Some([]assert.EndpointAssertion{
						{
							Port:     assert.Some("http"),
							Path:     assert.Some("/metrics"),
							Interval: assert.Some(monitoringv1.Duration("30s")),
						},
					}),
				},
			},
		},
		{
			name: "honor-labels-true",
			setValues: map[string]string{
				"metrics.enabled":                    "true",
				"metrics.serviceMonitor.enabled":     "true",
				"metrics.serviceMonitor.honorLabels": "true",
			},
			zitadel: &assert.ServiceMonitorAssertion{
				Spec: assert.ServiceMonitorSpecAssertion{
					Endpoints: assert.Some([]assert.EndpointAssertion{
						{
							Port:        assert.Some("http"),
							Path:        assert.Some("/metrics"),
							HonorLabels: assert.Some(true),
						},
					}),
				},
			},
		},
		{
			name: "job-label",
			setValues: map[string]string{
				"metrics.enabled":                 "true",
				"metrics.serviceMonitor.enabled":  "true",
				"metrics.serviceMonitor.jobLabel": "zitadel",
			},
			zitadel: &assert.ServiceMonitorAssertion{
				Spec: assert.ServiceMonitorSpecAssertion{
					JobLabel: assert.Some("zitadel"),
				},
			},
		},
		{
			name: "scrape-timeout",
			setValues: map[string]string{
				"metrics.enabled":                      "true",
				"metrics.serviceMonitor.enabled":       "true",
				"metrics.serviceMonitor.scrapeTimeout": "10s",
			},
			zitadel: &assert.ServiceMonitorAssertion{
				Spec: assert.ServiceMonitorSpecAssertion{
					Endpoints: assert.Some([]assert.EndpointAssertion{
						{
							Port:          assert.Some("http"),
							Path:          assert.Some("/metrics"),
							ScrapeTimeout: assert.Some(monitoringv1.Duration("10s")),
						},
					}),
				},
			},
		},
		{
			name: "target-labels",
			setValues: map[string]string{
				"metrics.enabled":                        "true",
				"metrics.serviceMonitor.enabled":         "true",
				"metrics.serviceMonitor.targetLabels[0]": "app.kubernetes.io/name",
			},
			zitadel: &assert.ServiceMonitorAssertion{
				Spec: assert.ServiceMonitorSpecAssertion{
					TargetLabels: assert.Some([]string{"app.kubernetes.io/name"}),
				},
			},
		},
		{
			name: "pod-target-labels",
			setValues: map[string]string{
				"metrics.enabled":                           "true",
				"metrics.serviceMonitor.enabled":            "true",
				"metrics.serviceMonitor.podTargetLabels[0]": "app.kubernetes.io/component",
			},
			zitadel: &assert.ServiceMonitorAssertion{
				Spec: assert.ServiceMonitorSpecAssertion{
					PodTargetLabels: assert.Some([]string{"app.kubernetes.io/component"}),
				},
			},
		},
		{
			name: "sample-limit",
			setValues: map[string]string{
				"metrics.enabled":                    "true",
				"metrics.serviceMonitor.enabled":     "true",
				"metrics.serviceMonitor.sampleLimit": "5000",
			},
			zitadel: &assert.ServiceMonitorAssertion{
				Spec: assert.ServiceMonitorSpecAssertion{
					SampleLimit: assert.SomePtr(uint64(5000)),
				},
			},
		},
		{
			name: "target-limit",
			setValues: map[string]string{
				"metrics.enabled":                    "true",
				"metrics.serviceMonitor.enabled":     "true",
				"metrics.serviceMonitor.targetLimit": "100",
			},
			zitadel: &assert.ServiceMonitorAssertion{
				Spec: assert.ServiceMonitorSpecAssertion{
					TargetLimit: assert.SomePtr(uint64(100)),
				},
			},
		},
		{
			name: "honor-timestamps-false",
			setValues: map[string]string{
				"metrics.enabled":                        "true",
				"metrics.serviceMonitor.enabled":         "true",
				"metrics.serviceMonitor.honorTimestamps": "false",
			},
			zitadel: &assert.ServiceMonitorAssertion{
				Spec: assert.ServiceMonitorSpecAssertion{
					Endpoints: assert.Some([]assert.EndpointAssertion{
						{
							Port:            assert.Some("http"),
							HonorTimestamps: assert.SomePtr(false),
						},
					}),
				},
			},
		},
		{
			name: "common-annotations",
			setValues: map[string]string{
				"metrics.enabled":                "true",
				"metrics.serviceMonitor.enabled": "true",
				"commonAnnotations.managed-by":   "terraform",
			},
			zitadel: &assert.ServiceMonitorAssertion{
				ObjectMeta: assert.ObjectMetaAssertion{
					Annotations: assert.Matching[map[string]string](
						gomega.HaveKeyWithValue("managed-by", "terraform"),
					),
				},
			},
		},
		{
			name: "custom-port-and-path",
			setValues: map[string]string{
				"metrics.enabled":                "true",
				"metrics.serviceMonitor.enabled": "true",
				"metrics.serviceMonitor.port":    "metrics",
				"metrics.serviceMonitor.path":    "/custom-metrics",
			},
			zitadel: &assert.ServiceMonitorAssertion{
				Spec: assert.ServiceMonitorSpecAssertion{
					Endpoints: assert.Some([]assert.EndpointAssertion{
						{
							Port: assert.Some("metrics"),
							Path: assert.Some("/custom-metrics"),
						},
					}),
				},
			},
		},
		{
			name: "relabelings",
			setValues: map[string]string{
				"metrics.enabled":                                       "true",
				"metrics.serviceMonitor.enabled":                        "true",
				"metrics.serviceMonitor.relabelings[0].sourceLabels[0]": "__name__",
				"metrics.serviceMonitor.relabelings[0].action":          "keep",
				"metrics.serviceMonitor.relabelings[0].regex":           "zitadel_.*",
			},
			zitadel: &assert.ServiceMonitorAssertion{
				Spec: assert.ServiceMonitorSpecAssertion{
					Endpoints: assert.Some([]assert.EndpointAssertion{
						{
							Port: assert.Some("http"),
							RelabelConfigs: assert.Matching[[]assert.RelabelConfigAssertion](
								gomega.Not(gomega.BeEmpty()),
							),
						},
					}),
				},
			},
		},
		{
			name: "metric-relabelings",
			setValues: map[string]string{
				"metrics.enabled":                                             "true",
				"metrics.serviceMonitor.enabled":                              "true",
				"metrics.serviceMonitor.metricRelabelings[0].sourceLabels[0]": "__name__",
				"metrics.serviceMonitor.metricRelabelings[0].action":          "drop",
				"metrics.serviceMonitor.metricRelabelings[0].regex":           "go_.*",
			},
			zitadel: &assert.ServiceMonitorAssertion{
				Spec: assert.ServiceMonitorSpecAssertion{
					Endpoints: assert.Some([]assert.EndpointAssertion{
						{
							Port: assert.Some("http"),
							MetricRelabelConfigs: assert.Matching[[]assert.RelabelConfigAssertion](
								gomega.Not(gomega.BeEmpty()),
							),
						},
					}),
				},
			},
		},
		{
			name: "body-size-limit",
			setValues: map[string]string{
				"metrics.enabled":                      "true",
				"metrics.serviceMonitor.enabled":       "true",
				"metrics.serviceMonitor.bodySizeLimit": "50MB",
			},
			zitadel: &assert.ServiceMonitorAssertion{
				Spec: assert.ServiceMonitorSpecAssertion{
					BodySizeLimit: assert.SomePtr(monitoringv1.ByteSize("50MB")),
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
