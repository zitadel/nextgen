package smoke_test_test

import (
	"testing"

	"github.com/onsi/gomega"
	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/util/intstr"

	"github.com/zitadel/nextgen/packages/helm/tests/assert"
	setup "github.com/zitadel/nextgen/packages/helm/tests/smoke/support"
	"github.com/zitadel/nextgen/packages/helm/tests/support"
)

//goland:noinspection DuplicatedCode
func TestServiceMatrix(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		name      string
		setValues map[string]string
		zitadel   *assert.ServiceAssertion
	}{
		{
			name:      "default-clusterip",
			setValues: map[string]string{},
			zitadel: &assert.ServiceAssertion{
				ObjectMeta: assert.ObjectMetaAssertion{
					Labels: assert.Matching[map[string]string](gomega.And(
						gomega.HaveKeyWithValue("app.kubernetes.io/name", "zitadel"),
						gomega.HaveKeyWithValue("app.kubernetes.io/managed-by", "Helm"),
						gomega.HaveKeyWithValue("app.kubernetes.io/component", "server"),
					)),
				},
				Spec: assert.ServiceSpecAssertion{
					Type:            assert.Some(corev1.ServiceTypeClusterIP),
					SessionAffinity: assert.Some(corev1.ServiceAffinityNone),
					Selector: assert.Matching[map[string]string](gomega.And(
						gomega.HaveKeyWithValue("app.kubernetes.io/name", "zitadel"),
						gomega.HaveKey("app.kubernetes.io/instance"),
						gomega.HaveKeyWithValue("app.kubernetes.io/component", "server"),
					)),
					Ports: assert.Some([]assert.ServicePortAssertion{
						{
							Name:     assert.Some("http"),
							Port:     assert.Some(int32(8080)),
							Protocol: assert.Some(corev1.ProtocolTCP),
							TargetPort: assert.IntOrStringAssertion{
								Type:   assert.Some(intstr.String),
								StrVal: assert.Some("http"),
							},
						},
					}),
				},
			},
		},
		{
			name: "custom-annotations",
			setValues: map[string]string{
				"service.annotations.cloud\\.google\\.com/load-balancer-type": "Internal",
				"service.annotations.owner":                                   "platform-team",
			},
			zitadel: &assert.ServiceAssertion{
				ObjectMeta: assert.ObjectMetaAssertion{
					Annotations: assert.Matching[map[string]string](gomega.And(
						gomega.HaveKeyWithValue("cloud.google.com/load-balancer-type", "Internal"),
						gomega.HaveKeyWithValue("owner", "platform-team"),
					)),
				},
			},
		},
		{
			name: "nodeport-type",
			setValues: map[string]string{
				"service.type":           "NodePort",
				"service.nodePorts.http": "30080",
			},
			zitadel: &assert.ServiceAssertion{
				Spec: assert.ServiceSpecAssertion{
					Type: assert.Some(corev1.ServiceTypeNodePort),
					Ports: assert.Some([]assert.ServicePortAssertion{
						{
							Port:     assert.Some(int32(8080)),
							NodePort: assert.Some(int32(30080)),
						},
					}),
				},
			},
		},
		{
			name: "session-affinity-clientip",
			setValues: map[string]string{
				"service.sessionAffinity": "ClientIP",
			},
			zitadel: &assert.ServiceAssertion{
				Spec: assert.ServiceSpecAssertion{
					SessionAffinity: assert.Some(corev1.ServiceAffinityClientIP),
				},
			},
		},
		{
			name: "app-protocol",
			setValues: map[string]string{
				"service.appProtocol": "h2c",
			},
			zitadel: &assert.ServiceAssertion{
				Spec: assert.ServiceSpecAssertion{
					Ports: assert.Some([]assert.ServicePortAssertion{
						{
							Port:        assert.Some(int32(8080)),
							AppProtocol: assert.SomePtr("h2c"),
						},
					}),
				},
			},
		},
		{
			name: "custom-labels",
			setValues: map[string]string{
				"service.labels.team": "platform",
			},
			zitadel: &assert.ServiceAssertion{
				ObjectMeta: assert.ObjectMetaAssertion{
					Labels: assert.Matching[map[string]string](
						gomega.HaveKeyWithValue("team", "platform"),
					),
				},
			},
		},
		{
			name: "custom-port",
			setValues: map[string]string{
				"service.ports.http": "9090",
			},
			zitadel: &assert.ServiceAssertion{
				Spec: assert.ServiceSpecAssertion{
					Ports: assert.Some([]assert.ServicePortAssertion{
						{
							Port: assert.Some(int32(9090)),
						},
					}),
				},
			},
		},
		{
			name: "external-ips",
			setValues: map[string]string{
				"service.externalIPs[0]": "192.0.2.10",
			},
			zitadel: &assert.ServiceAssertion{
				Spec: assert.ServiceSpecAssertion{
					ExternalIPs: assert.Some([]string{"192.0.2.10"}),
				},
			},
		},
		{
			name: "publish-not-ready-addresses",
			setValues: map[string]string{
				"service.publishNotReadyAddresses": "true",
			},
			zitadel: &assert.ServiceAssertion{
				Spec: assert.ServiceSpecAssertion{
					PublishNotReadyAddresses: assert.Some(true),
				},
			},
		},
		{
			name: "external-traffic-policy",
			setValues: map[string]string{
				"service.type":                  "NodePort",
				"service.externalTrafficPolicy": "Local",
			},
			zitadel: &assert.ServiceAssertion{
				Spec: assert.ServiceSpecAssertion{
					Type:                  assert.Some(corev1.ServiceTypeNodePort),
					ExternalTrafficPolicy: assert.Some(corev1.ServiceExternalTrafficPolicyLocal),
				},
			},
		},
		{
			name: "internal-traffic-policy",
			setValues: map[string]string{
				"service.internalTrafficPolicy": "Local",
			},
			zitadel: &assert.ServiceAssertion{
				Spec: assert.ServiceSpecAssertion{
					InternalTrafficPolicy: assert.SomePtr(corev1.ServiceInternalTrafficPolicyLocal),
				},
			},
		},
		{
			name: "common-annotations",
			setValues: map[string]string{
				"commonAnnotations.managed-by": "terraform",
			},
			zitadel: &assert.ServiceAssertion{
				ObjectMeta: assert.ObjectMetaAssertion{
					Annotations: assert.Matching[map[string]string](
						gomega.HaveKeyWithValue("managed-by", "terraform"),
					),
				},
			},
		},
		{
			name: "ip-family-policy",
			setValues: map[string]string{
				"service.ipFamilyPolicy": "PreferDualStack",
				"service.ipFamilies[0]":  "IPv4",
			},
			zitadel: &assert.ServiceAssertion{
				Spec: assert.ServiceSpecAssertion{
					IPFamilies: assert.Some([]corev1.IPFamily{corev1.IPv4Protocol}),
				},
			},
		},
		{
			name: "extra-ports",
			setValues: map[string]string{
				"service.extraPorts[0].name":       "metrics",
				"service.extraPorts[0].port":       "9090",
				"service.extraPorts[0].protocol":   "TCP",
				"service.extraPorts[0].targetPort": "9090",
			},
			zitadel: &assert.ServiceAssertion{
				Spec: assert.ServiceSpecAssertion{
					Ports: assert.Matching[[]assert.ServicePortAssertion](gomega.HaveLen(2)),
				},
			},
		},
		{
			name: "headless-service",
			setValues: map[string]string{
				"service.clusterIP": "None",
			},
			zitadel: &assert.ServiceAssertion{
				Spec: assert.ServiceSpecAssertion{
					ClusterIP: assert.Some("None"),
				},
			},
		},
		{
			name: "traffic-distribution",
			setValues: map[string]string{
				"service.trafficDistribution": "PreferClose",
			},
			zitadel: &assert.ServiceAssertion{
				Spec: assert.ServiceSpecAssertion{
					TrafficDistribution: assert.SomePtr("PreferClose"),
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
