package smoke_test_test

import (
	"testing"

	"github.com/onsi/gomega"
	autoscalingv2 "k8s.io/api/autoscaling/v2"
	corev1 "k8s.io/api/core/v1"

	"github.com/zitadel/nextgen/packages/helm/tests/assert"
	setup "github.com/zitadel/nextgen/packages/helm/tests/smoke/support"
	"github.com/zitadel/nextgen/packages/helm/tests/support"
)

//goland:noinspection DuplicatedCode
func TestAutoscalingMatrix(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		name              string
		setValues         map[string]string
		zitadel           *assert.HorizontalPodAutoscalerAssertion
		zitadelDeployment *assert.DeploymentAssertion
	}{
		{
			name: "cpu-only",
			setValues: map[string]string{
				"autoscaling.enabled":   "true",
				"autoscaling.targetCPU": "60",
			},
			zitadel: &assert.HorizontalPodAutoscalerAssertion{
				Spec: assert.HorizontalPodAutoscalerSpecAssertion{
					ScaleTargetRef: assert.CrossVersionObjectReferenceAssertion{
						Kind:       assert.Some("Deployment"),
						APIVersion: assert.Some("apps/v1"),
					},
					MinReplicas: assert.SomePtr(int32(3)),
					MaxReplicas: assert.Some(int32(10)),
					Metrics: assert.Some([]assert.MetricSpecAssertion{
						{
							Type: assert.Some(autoscalingv2.ResourceMetricSourceType),
							Resource: assert.ResourceMetricSourceAssertion{
								Name: assert.Some(corev1.ResourceName("cpu")),
								Target: assert.MetricTargetAssertion{
									Type:               assert.Some(autoscalingv2.UtilizationMetricType),
									AverageUtilization: assert.SomePtr(int32(60)),
								},
							},
						},
					}),
				},
			},
		},
		{
			name: "memory-only",
			setValues: map[string]string{
				"autoscaling.enabled":      "true",
				"autoscaling.targetMemory": "75",
			},
			zitadel: &assert.HorizontalPodAutoscalerAssertion{
				Spec: assert.HorizontalPodAutoscalerSpecAssertion{
					Metrics: assert.Some([]assert.MetricSpecAssertion{
						{
							Type: assert.Some(autoscalingv2.ResourceMetricSourceType),
							Resource: assert.ResourceMetricSourceAssertion{
								Name: assert.Some(corev1.ResourceName("memory")),
								Target: assert.MetricTargetAssertion{
									Type:               assert.Some(autoscalingv2.UtilizationMetricType),
									AverageUtilization: assert.SomePtr(int32(75)),
								},
							},
						},
					}),
				},
			},
		},
		{
			name: "cpu-and-memory",
			setValues: map[string]string{
				"autoscaling.enabled":      "true",
				"autoscaling.targetCPU":    "60",
				"autoscaling.targetMemory": "80",
			},
			zitadel: &assert.HorizontalPodAutoscalerAssertion{
				Spec: assert.HorizontalPodAutoscalerSpecAssertion{
					Metrics: assert.Matching[[]assert.MetricSpecAssertion](
						gomega.HaveLen(2),
					),
				},
			},
		},
		{
			name: "custom-labels",
			setValues: map[string]string{
				"autoscaling.enabled":     "true",
				"autoscaling.targetCPU":   "60",
				"autoscaling.labels.team": "sre",
			},
			zitadel: &assert.HorizontalPodAutoscalerAssertion{
				ObjectMeta: assert.ObjectMetaAssertion{
					Labels: assert.Matching[map[string]string](
						gomega.HaveKeyWithValue("team", "sre"),
					),
				},
			},
		},
		{
			name: "custom-annotations",
			setValues: map[string]string{
				"autoscaling.enabled":           "true",
				"autoscaling.targetCPU":         "60",
				"autoscaling.annotations.owner": "platform-team",
			},
			zitadel: &assert.HorizontalPodAutoscalerAssertion{
				ObjectMeta: assert.ObjectMetaAssertion{
					Annotations: assert.Matching[map[string]string](
						gomega.HaveKeyWithValue("owner", "platform-team"),
					),
				},
			},
		},
		{
			name: "custom-min-max-replicas",
			setValues: map[string]string{
				"autoscaling.enabled":     "true",
				"autoscaling.targetCPU":   "60",
				"autoscaling.minReplicas": "5",
				"autoscaling.maxReplicas": "20",
			},
			zitadel: &assert.HorizontalPodAutoscalerAssertion{
				Spec: assert.HorizontalPodAutoscalerSpecAssertion{
					MinReplicas: assert.SomePtr(int32(5)),
					MaxReplicas: assert.Some(int32(20)),
				},
			},
		},
		{
			name: "disabled-with-replicas",
			setValues: map[string]string{
				"autoscaling.enabled": "false",
				"deployment.replicas": "2",
			},
			zitadelDeployment: &assert.DeploymentAssertion{
				Spec: assert.DeploymentSpecAssertion{
					Replicas: assert.SomePtr(int32(2)),
				},
			},
		},
		{
			name: "common-annotations-on-hpa",
			setValues: map[string]string{
				"autoscaling.enabled":          "true",
				"autoscaling.targetCPU":        "60",
				"commonAnnotations.managed-by": "terraform",
			},
			zitadel: &assert.HorizontalPodAutoscalerAssertion{
				ObjectMeta: assert.ObjectMetaAssertion{
					Annotations: assert.Matching[map[string]string](
						gomega.HaveKeyWithValue("managed-by", "terraform"),
					),
				},
			},
		},
		{
			name: "behavior",
			setValues: map[string]string{
				"autoscaling.enabled":   "true",
				"autoscaling.targetCPU": "60",
				"autoscaling.behavior.scaleDown.stabilizationWindowSeconds": "300",
			},
			zitadel: &assert.HorizontalPodAutoscalerAssertion{
				Spec: assert.HorizontalPodAutoscalerSpecAssertion{
					Behavior: assert.HorizontalPodAutoscalerBehaviorAssertion{
						ScaleDown: assert.HPAScalingRulesAssertion{
							StabilizationWindowSeconds: assert.SomePtr(int32(300)),
						},
					},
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
				} else if tc.zitadelDeployment != nil {
					env.AssertPartial(t, releaseName, *tc.zitadelDeployment)
				}
			})
		})
	}
}
