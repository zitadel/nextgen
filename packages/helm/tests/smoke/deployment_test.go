package smoke_test_test

import (
	"testing"

	"github.com/gruntwork-io/terratest/modules/helm"

	"github.com/onsi/gomega"
	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"

	"github.com/zitadel/nextgen/packages/helm/tests/assert"
	setup "github.com/zitadel/nextgen/packages/helm/tests/smoke/support"
	"github.com/zitadel/nextgen/packages/helm/tests/support"
)

//goland:noinspection ALL
func TestDeploymentMatrix(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		name      string
		setValues map[string]string
		noWait    bool
		// nameSuffix is what the chart adds to the release name in resource names.
		nameSuffix string
		zitadel    *assert.DeploymentAssertion
	}{
		{
			name:      "defaults",
			setValues: map[string]string{},
			zitadel: &assert.DeploymentAssertion{
				ObjectMeta: assert.ObjectMetaAssertion{
					Labels: assert.Matching[map[string]string](gomega.And(
						gomega.HaveKeyWithValue("app.kubernetes.io/name", "zitadel"),
						gomega.HaveKeyWithValue("app.kubernetes.io/managed-by", "Helm"),
						gomega.HaveKeyWithValue("app.kubernetes.io/component", "server"),
						gomega.HaveKeyWithValue("app.kubernetes.io/version", gomega.MatchRegexp(`^v?\d+\.\d+\.\d+`)),
					)),
				},
				Spec: assert.DeploymentSpecAssertion{
					Replicas:             assert.SomePtr(int32(1)),
					RevisionHistoryLimit: assert.SomePtr(int32(10)),
					Strategy: assert.DeploymentStrategyAssertion{
						Type: assert.Some(appsv1.RollingUpdateDeploymentStrategyType),
					},
					Selector: assert.LabelSelectorAssertion{
						MatchLabels: assert.Some(map[string]string{
							"app.kubernetes.io/name":      "zitadel",
							"app.kubernetes.io/component": "server",
						}),
					},
					Template: assert.PodTemplateSpecAssertion{
						ObjectMeta: assert.ObjectMetaAssertion{
							Labels: assert.Matching[map[string]string](gomega.And(
								gomega.HaveKeyWithValue("app.kubernetes.io/name", "zitadel"),
								gomega.HaveKeyWithValue("app.kubernetes.io/managed-by", "Helm"),
								gomega.HaveKeyWithValue("app.kubernetes.io/component", "server"),
								gomega.HaveKeyWithValue("app.kubernetes.io/version", gomega.MatchRegexp(`^v?\d+\.\d+\.\d+`)),
							)),
							Annotations: assert.Matching[map[string]string](
								gomega.HaveKey("checksum/configmap"),
							),
						},
						Spec: assert.PodSpecAssertion{
							AutomountServiceAccountToken: assert.SomePtr(false),
							EnableServiceLinks:           assert.SomePtr(false),
							SecurityContext: assert.PodSecurityContextAssertion{
								RunAsNonRoot: assert.SomePtr(true),
								RunAsUser:    assert.SomePtr(int64(1000)),
								RunAsGroup:   assert.SomePtr(int64(0)),
								FSGroup:      assert.SomePtr(int64(1000)),
							},
							Containers: assert.Some([]assert.ContainerAssertion{
								{
									Name:            assert.Some("zitadel"),
									ImagePullPolicy: assert.Some(corev1.PullIfNotPresent),
									Args:            assert.Some([]string{"server", "--config", "/etc/nextgen/nextgen.yaml", "--require-schema"}),
									Ports: assert.Some([]assert.ContainerPortAssertion{
										{
											Name:          assert.Some("http"),
											ContainerPort: assert.Some(int32(8080)),
											Protocol:      assert.Some(corev1.ProtocolTCP),
										},
									}),
									SecurityContext: assert.SecurityContextAssertion{
										RunAsNonRoot:             assert.SomePtr(true),
										RunAsUser:                assert.SomePtr(int64(1000)),
										RunAsGroup:               assert.SomePtr(int64(0)),
										ReadOnlyRootFilesystem:   assert.SomePtr(true),
										Privileged:               assert.SomePtr(false),
										AllowPrivilegeEscalation: assert.SomePtr(false),
										Capabilities: assert.CapabilitiesAssertion{
											Drop: assert.Some([]corev1.Capability{"ALL"}),
										},
										SeccompProfile: assert.SeccompProfileAssertion{
											Type: assert.Some(corev1.SeccompProfileTypeRuntimeDefault),
										},
									},
									Env: assert.Matching[[]assert.EnvVarAssertion](gomega.And(
										gomega.ContainElement(gomega.HaveField("Name", gomega.Equal("NEXTGEN_DATABASE_POSTGRES"))),
									)),
									LivenessProbe: assert.CoreProbeAssertion{
										ProbeHandler: assert.ProbeHandlerAssertion{
											HTTPGet: assert.HTTPGetActionAssertion{
												Path: assert.Some("/livez"),
											},
										},
										InitialDelaySeconds: assert.Some(int32(0)),
										PeriodSeconds:       assert.Some(int32(5)),
										TimeoutSeconds:      assert.Some(int32(5)),
										FailureThreshold:    assert.Some(int32(3)),
										SuccessThreshold:    assert.Some(int32(1)),
									},
									ReadinessProbe: assert.CoreProbeAssertion{
										ProbeHandler: assert.ProbeHandlerAssertion{
											HTTPGet: assert.HTTPGetActionAssertion{
												Path: assert.Some("/readyz"),
											},
										},
										InitialDelaySeconds: assert.Some(int32(0)),
										PeriodSeconds:       assert.Some(int32(5)),
										TimeoutSeconds:      assert.Some(int32(5)),
										FailureThreshold:    assert.Some(int32(3)),
										SuccessThreshold:    assert.Some(int32(1)),
									},
									StartupProbe: assert.CoreProbeAssertion{
										ProbeHandler: assert.ProbeHandlerAssertion{
											HTTPGet: assert.HTTPGetActionAssertion{
												Path: assert.Some("/readyz"),
											},
										},
										InitialDelaySeconds: assert.Some(int32(0)),
										PeriodSeconds:       assert.Some(int32(1)),
										TimeoutSeconds:      assert.Some(int32(5)),
										FailureThreshold:    assert.Some(int32(30)),
										SuccessThreshold:    assert.Some(int32(1)),
									},
									VolumeMounts: assert.Matching[[]assert.VolumeMountAssertion](gomega.And(
										gomega.ContainElement(gomega.And(
											gomega.HaveField("Name", gomega.Equal("config")),
											gomega.HaveField("MountPath", gomega.Equal("/etc/nextgen")),
											gomega.HaveField("ReadOnly", gomega.BeTrue()),
										)),
										gomega.ContainElement(gomega.And(
											gomega.HaveField("Name", gomega.Equal("masterkey")),
											gomega.HaveField("MountPath", gomega.Equal("/var/lib/zitadel/nextgen-data/master-keys")),
											gomega.HaveField("ReadOnly", gomega.BeTrue()),
										)),
									)),
								},
							}),
							Volumes: assert.Matching[[]assert.VolumeAssertion](
								gomega.ContainElement(gomega.HaveField("Name", gomega.Equal("config"))),
							),
						},
					},
				},
			},
		},
		{
			name: "component-overrides",
			setValues: map[string]string{
				"pod.securityContext.runAsNonRoot":                   "true",
				"pod.securityContext.runAsUser":                      "2000",
				"pod.securityContext.fsGroup":                        "2000",
				"container.securityContext.runAsNonRoot":             "true",
				"container.securityContext.runAsUser":                "2000",
				"container.securityContext.readOnlyRootFilesystem":   "true",
				"container.securityContext.privileged":               "false",
				"container.securityContext.allowPrivilegeEscalation": "false",
				"container.securityContext.capabilities.drop[0]":     "ALL",
			},
			zitadel: &assert.DeploymentAssertion{
				Spec: assert.DeploymentSpecAssertion{
					Template: assert.PodTemplateSpecAssertion{
						Spec: assert.PodSpecAssertion{
							SecurityContext: assert.PodSecurityContextAssertion{
								RunAsNonRoot: assert.SomePtr(true),
								RunAsUser:    assert.SomePtr(int64(2000)),
								FSGroup:      assert.SomePtr(int64(2000)),
							},
							Containers: assert.Some([]assert.ContainerAssertion{
								{
									Name: assert.Some("zitadel"),
									SecurityContext: assert.SecurityContextAssertion{
										RunAsNonRoot:             assert.SomePtr(true),
										RunAsUser:                assert.SomePtr(int64(2000)),
										ReadOnlyRootFilesystem:   assert.SomePtr(true),
										Privileged:               assert.SomePtr(false),
										AllowPrivilegeEscalation: assert.SomePtr(false),
										Capabilities: assert.CapabilitiesAssertion{
											Drop: assert.Some([]corev1.Capability{"ALL"}),
										},
									},
								},
							}),
						},
					},
				},
			},
		},
		{
			name: "runAsGroup-zero",
			setValues: map[string]string{
				"pod.securityContext.runAsGroup":       "0",
				"container.securityContext.runAsGroup": "0",
			},
			zitadel: &assert.DeploymentAssertion{
				Spec: assert.DeploymentSpecAssertion{
					Template: assert.PodTemplateSpecAssertion{
						Spec: assert.PodSpecAssertion{
							SecurityContext: assert.PodSecurityContextAssertion{
								RunAsGroup: assert.SomePtr(int64(0)),
							},
							Containers: assert.Some([]assert.ContainerAssertion{
								{
									Name: assert.Some("zitadel"),
									SecurityContext: assert.SecurityContextAssertion{
										RunAsGroup: assert.SomePtr(int64(0)),
									},
								},
							}),
						},
					},
				},
			},
		},
		{
			name: "progress-deadline-seconds",
			setValues: map[string]string{
				"deployment.progressDeadlineSeconds": "600",
			},
			zitadel: &assert.DeploymentAssertion{
				Spec: assert.DeploymentSpecAssertion{
					ProgressDeadlineSeconds: assert.SomePtr(int32(600)),
				},
			},
		},
		{
			name: "termination-grace-period-zero",
			setValues: map[string]string{
				"pod.terminationGracePeriodSeconds": "0",
			},
			zitadel: &assert.DeploymentAssertion{
				Spec: assert.DeploymentSpecAssertion{
					Template: assert.PodTemplateSpecAssertion{
						Spec: assert.PodSpecAssertion{
							TerminationGracePeriodSeconds: assert.SomePtr(int64(0)),
						},
					},
				},
			},
		},
		{
			name: "min-ready-seconds",
			setValues: map[string]string{
				"deployment.minReadySeconds": "5",
			},
			zitadel: &assert.DeploymentAssertion{
				Spec: assert.DeploymentSpecAssertion{
					MinReadySeconds: assert.Some(int32(5)),
				},
			},
		},
		{
			name: "termination-message-policy",
			setValues: map[string]string{
				"container.terminationMessagePolicy": "FallbackToLogsOnError",
			},
			zitadel: &assert.DeploymentAssertion{
				Spec: assert.DeploymentSpecAssertion{
					Template: assert.PodTemplateSpecAssertion{
						Spec: assert.PodSpecAssertion{
							Containers: assert.Some([]assert.ContainerAssertion{
								{
									Name:                     assert.Some("zitadel"),
									TerminationMessagePolicy: assert.Some(corev1.TerminationMessageFallbackToLogsOnError),
								},
							}),
						},
					},
				},
			},
		},
		{
			name: "revision-history-limit",
			setValues: map[string]string{
				"deployment.revisionHistoryLimit": "5",
			},
			zitadel: &assert.DeploymentAssertion{
				Spec: assert.DeploymentSpecAssertion{
					RevisionHistoryLimit: assert.SomePtr(int32(5)),
				},
			},
		},
		{
			name: "common-labels",
			setValues: map[string]string{
				"commonLabels.team": "platform",
				"commonLabels.env":  "staging",
			},
			zitadel: &assert.DeploymentAssertion{
				ObjectMeta: assert.ObjectMetaAssertion{
					Labels: assert.Matching[map[string]string](gomega.And(
						gomega.HaveKeyWithValue("team", "platform"),
						gomega.HaveKeyWithValue("env", "staging"),
					)),
				},
			},
		},
		{
			name: "pod-labels-and-annotations",
			setValues: map[string]string{
				"pod.labels.team":                        "backend",
				"pod.annotations.prometheus\\.io/scrape": "yes",
			},
			zitadel: &assert.DeploymentAssertion{
				Spec: assert.DeploymentSpecAssertion{
					Template: assert.PodTemplateSpecAssertion{
						ObjectMeta: assert.ObjectMetaAssertion{
							Labels: assert.Matching[map[string]string](
								gomega.HaveKeyWithValue("team", "backend"),
							),
							Annotations: assert.Matching[map[string]string](
								gomega.HaveKeyWithValue("prometheus.io/scrape", "yes"),
							),
						},
					},
				},
			},
		},
		{
			name: "dns-policy",
			setValues: map[string]string{
				"pod.dnsPolicy": "ClusterFirst",
			},
			zitadel: &assert.DeploymentAssertion{
				Spec: assert.DeploymentSpecAssertion{
					Template: assert.PodTemplateSpecAssertion{
						Spec: assert.PodSpecAssertion{
							DNSPolicy: assert.Some(corev1.DNSClusterFirst),
						},
					},
				},
			},
		},
		{
			name: "deployment-annotations",
			setValues: map[string]string{
				"deployment.annotations.owner": "platform-team",
			},
			zitadel: &assert.DeploymentAssertion{
				ObjectMeta: assert.ObjectMetaAssertion{
					Annotations: assert.Matching[map[string]string](
						gomega.HaveKeyWithValue("owner", "platform-team"),
					),
				},
			},
		},
		{
			name: "common-annotations",
			setValues: map[string]string{
				"commonAnnotations.managed-by": "terraform",
			},
			zitadel: &assert.DeploymentAssertion{
				ObjectMeta: assert.ObjectMetaAssertion{
					Annotations: assert.Matching[map[string]string](
						gomega.HaveKeyWithValue("managed-by", "terraform"),
					),
				},
			},
		},
		{
			name: "image-pull-policy-never",
			setValues: map[string]string{
				"image.pullPolicy": "Never",
			},
			zitadel: &assert.DeploymentAssertion{
				Spec: assert.DeploymentSpecAssertion{
					Template: assert.PodTemplateSpecAssertion{
						Spec: assert.PodSpecAssertion{
							Containers: assert.Some([]assert.ContainerAssertion{
								{
									Name:            assert.Some("zitadel"),
									ImagePullPolicy: assert.Some(corev1.PullNever),
								},
							}),
						},
					},
				},
			},
		},
		{
			name: "automount-service-account-token",
			setValues: map[string]string{
				"pod.automountServiceAccountToken": "true",
			},
			zitadel: &assert.DeploymentAssertion{
				Spec: assert.DeploymentSpecAssertion{
					Template: assert.PodTemplateSpecAssertion{
						Spec: assert.PodSpecAssertion{
							AutomountServiceAccountToken: assert.SomePtr(true),
						},
					},
				},
			},
		},
		{
			name: "enable-service-links-true",
			setValues: map[string]string{
				"pod.enableServiceLinks": "true",
			},
			zitadel: &assert.DeploymentAssertion{
				Spec: assert.DeploymentSpecAssertion{
					Template: assert.PodTemplateSpecAssertion{
						Spec: assert.PodSpecAssertion{
							EnableServiceLinks: assert.SomePtr(true),
						},
					},
				},
			},
		},
		{
			name: "tolerations",
			setValues: map[string]string{
				"pod.tolerations[0].key":      "special-node",
				"pod.tolerations[0].operator": "Equal",
				"pod.tolerations[0].value":    "reserved",
				"pod.tolerations[0].effect":   "NoSchedule",
			},
			zitadel: &assert.DeploymentAssertion{
				Spec: assert.DeploymentSpecAssertion{
					Template: assert.PodTemplateSpecAssertion{
						Spec: assert.PodSpecAssertion{
							Tolerations: assert.Matching[[]assert.TolerationAssertion](
								gomega.ContainElement(gomega.And(
									gomega.HaveField("Key", gomega.Equal("special-node")),
									gomega.HaveField("Operator", gomega.Equal(corev1.TolerationOpEqual)),
									gomega.HaveField("Value", gomega.Equal("reserved")),
									gomega.HaveField("Effect", gomega.Equal(corev1.TaintEffectNoSchedule)),
								)),
							),
						},
					},
				},
			},
		},
		{
			name:      "pod-identity-env-default",
			setValues: map[string]string{},
			zitadel: &assert.DeploymentAssertion{
				Spec: assert.DeploymentSpecAssertion{
					Template: assert.PodTemplateSpecAssertion{
						Spec: assert.PodSpecAssertion{
							Containers: assert.Some([]assert.ContainerAssertion{
								{
									Name: assert.Some("zitadel"),
									Env: assert.Matching[[]assert.EnvVarAssertion](
										gomega.And(
											gomega.ContainElement(gomega.HaveField("Name", gomega.Equal("POD_NAME"))),
											gomega.ContainElement(gomega.HaveField("Name", gomega.Equal("POD_NAMESPACE"))),
											gomega.ContainElement(gomega.HaveField("Name", gomega.Equal("POD_IP"))),
											gomega.ContainElement(gomega.HaveField("Name", gomega.Equal("NODE_NAME"))),
										),
									),
								},
							}),
						},
					},
				},
			},
		},
		{
			name:   "proxy-timezone-trusted-ca",
			noWait: true,
			setValues: map[string]string{
				"zitadel.proxy.https":          "http://proxy:3128",
				"zitadel.timezone":             "Europe/Berlin",
				"zitadel.trustedCA.secretName": "corp-ca",
			},
			zitadel: &assert.DeploymentAssertion{
				Spec: assert.DeploymentSpecAssertion{
					Template: assert.PodTemplateSpecAssertion{
						Spec: assert.PodSpecAssertion{
							Containers: assert.Some([]assert.ContainerAssertion{
								{
									Name: assert.Some("zitadel"),
									Env: assert.Matching[[]assert.EnvVarAssertion](
										gomega.And(
											gomega.ContainElement(gomega.HaveField("Name", gomega.Equal("HTTPS_PROXY"))),
											gomega.ContainElement(gomega.HaveField("Name", gomega.Equal("NO_PROXY"))),
											gomega.ContainElement(gomega.HaveField("Name", gomega.Equal("TZ"))),
											gomega.ContainElement(gomega.HaveField("Name", gomega.Equal("SSL_CERT_DIR"))),
										),
									),
								},
							}),
						},
					},
				},
			},
		},
		{
			name: "extra-env-vars",
			setValues: map[string]string{
				"container.extraEnvVars[0].name":  "MY_CUSTOM_VAR",
				"container.extraEnvVars[0].value": "custom-value",
			},
			zitadel: &assert.DeploymentAssertion{
				Spec: assert.DeploymentSpecAssertion{
					Template: assert.PodTemplateSpecAssertion{
						Spec: assert.PodSpecAssertion{
							Containers: assert.Some([]assert.ContainerAssertion{
								{
									Name: assert.Some("zitadel"),
									Env: assert.Matching[[]assert.EnvVarAssertion](
										gomega.ContainElement(gomega.And(
											gomega.HaveField("Name", gomega.Equal("MY_CUSTOM_VAR")),
											gomega.HaveField("Value", gomega.Equal("custom-value")),
										)),
									),
								},
							}),
						},
					},
				},
			},
		},
		{
			name: "startup-probe-override",
			setValues: map[string]string{
				"container.startupProbe.initialDelaySeconds": "5",
				"container.startupProbe.periodSeconds":       "2",
				"container.startupProbe.failureThreshold":    "60",
			},
			zitadel: &assert.DeploymentAssertion{
				Spec: assert.DeploymentSpecAssertion{
					Template: assert.PodTemplateSpecAssertion{
						Spec: assert.PodSpecAssertion{
							Containers: assert.Some([]assert.ContainerAssertion{
								{
									Name: assert.Some("zitadel"),
									StartupProbe: assert.CoreProbeAssertion{
										InitialDelaySeconds: assert.Some(int32(5)),
										PeriodSeconds:       assert.Some(int32(2)),
										FailureThreshold:    assert.Some(int32(60)),
									},
								},
							}),
						},
					},
				},
			},
		},
		{
			name: "migrate-init-container-resources",
			setValues: map[string]string{
				"container.resources.requests.cpu":    "10m",
				"container.resources.requests.memory": "64Mi",
				"container.resources.limits.memory":   "64Mi",
			},
			zitadel: &assert.DeploymentAssertion{
				Spec: assert.DeploymentSpecAssertion{
					Template: assert.PodTemplateSpecAssertion{
						Spec: assert.PodSpecAssertion{
							InitContainers: assert.Matching[[]assert.ContainerAssertion](
								gomega.ConsistOf(
									gomega.HaveField("Resources.Limits", gomega.HaveKey(corev1.ResourceMemory)),
								),
							),
						},
					},
				},
			},
		},
		{
			name: "resources",
			setValues: map[string]string{
				"container.resources.requests.cpu":    "10m",
				"container.resources.requests.memory": "64Mi",
				"container.resources.limits.memory":   "2Gi",
			},
			zitadel: &assert.DeploymentAssertion{
				Spec: assert.DeploymentSpecAssertion{
					Template: assert.PodTemplateSpecAssertion{
						Spec: assert.PodSpecAssertion{
							Containers: assert.Some([]assert.ContainerAssertion{
								{
									Name: assert.Some("zitadel"),
									Resources: assert.ResourceRequirementsAssertion{
										Requests: assert.Matching[corev1.ResourceList](gomega.And(
											gomega.HaveKey(corev1.ResourceCPU),
											gomega.HaveKey(corev1.ResourceMemory),
										)),
										Limits: assert.Matching[corev1.ResourceList](
											gomega.HaveKey(corev1.ResourceMemory),
										),
									},
								},
							}),
						},
					},
				},
			},
		},
		{
			name: "extra-volumes-and-mounts",
			setValues: map[string]string{
				"pod.extraVolumes[0].name":                 "cache",
				"pod.extraVolumes[0].emptyDir.sizeLimit":   "100Mi",
				"container.extraVolumeMounts[0].name":      "cache",
				"container.extraVolumeMounts[0].mountPath": "/tmp/cache",
			},
			zitadel: &assert.DeploymentAssertion{
				Spec: assert.DeploymentSpecAssertion{
					Template: assert.PodTemplateSpecAssertion{
						Spec: assert.PodSpecAssertion{
							Containers: assert.Some([]assert.ContainerAssertion{
								{
									Name: assert.Some("zitadel"),
									VolumeMounts: assert.Matching[[]assert.VolumeMountAssertion](
										gomega.ContainElement(gomega.And(
											gomega.HaveField("Name", gomega.Equal("cache")),
											gomega.HaveField("MountPath", gomega.Equal("/tmp/cache")),
										)),
									),
								},
							}),
							Volumes: assert.Matching[[]assert.VolumeAssertion](
								gomega.ContainElement(gomega.HaveField("Name", gomega.Equal("cache"))),
							),
						},
					},
				},
			},
		},
		{
			name: "pod-security-context-seccomp-profile",
			setValues: map[string]string{
				"pod.securityContext.seccompProfile.type": "RuntimeDefault",
			},
			zitadel: &assert.DeploymentAssertion{
				Spec: assert.DeploymentSpecAssertion{
					Template: assert.PodTemplateSpecAssertion{
						Spec: assert.PodSpecAssertion{
							SecurityContext: assert.PodSecurityContextAssertion{
								SeccompProfile: assert.SeccompProfileAssertion{
									Type: assert.Some(corev1.SeccompProfileTypeRuntimeDefault),
								},
							},
						},
					},
				},
			},
		},
		{
			name: "deployment-labels",
			setValues: map[string]string{
				"deployment.labels.team": "platform",
			},
			zitadel: &assert.DeploymentAssertion{
				ObjectMeta: assert.ObjectMetaAssertion{
					Labels: assert.Matching[map[string]string](
						gomega.HaveKeyWithValue("team", "platform"),
					),
				},
			},
		},
		{
			name:      "paused",
			setValues: map[string]string{"deployment.paused": "true"},
			zitadel: &assert.DeploymentAssertion{
				Spec: assert.DeploymentSpecAssertion{
					Paused: assert.Some(true),
				},
			},
		},
		{
			name: "fs-group-change-policy",
			setValues: map[string]string{
				"pod.securityContext.fsGroupChangePolicy": "OnRootMismatch",
			},
			zitadel: &assert.DeploymentAssertion{
				Spec: assert.DeploymentSpecAssertion{
					Template: assert.PodTemplateSpecAssertion{
						Spec: assert.PodSpecAssertion{
							SecurityContext: assert.PodSecurityContextAssertion{
								FSGroupChangePolicy: assert.SomePtr(corev1.FSGroupChangeOnRootMismatch),
							},
						},
					},
				},
			},
		},
		{
			name: "supplemental-groups",
			setValues: map[string]string{
				"pod.securityContext.supplementalGroups[0]": "1001",
				"pod.securityContext.supplementalGroups[1]": "1002",
			},
			zitadel: &assert.DeploymentAssertion{
				Spec: assert.DeploymentSpecAssertion{
					Template: assert.PodTemplateSpecAssertion{
						Spec: assert.PodSpecAssertion{
							SecurityContext: assert.PodSecurityContextAssertion{
								SupplementalGroups: assert.Some([]int64{1001, 1002}),
							},
						},
					},
				},
			},
		},
		{
			name: "sidecars",
			setValues: map[string]string{
				"pod.sidecars[0].name":       "sidecar",
				"pod.sidecars[0].image":      "busybox:1.36",
				"pod.sidecars[0].command[0]": "sleep",
				"pod.sidecars[0].args[0]":    "infinity",
			},
			zitadel: &assert.DeploymentAssertion{
				Spec: assert.DeploymentSpecAssertion{
					Template: assert.PodTemplateSpecAssertion{
						Spec: assert.PodSpecAssertion{
							Containers: assert.Matching[[]assert.ContainerAssertion](gomega.HaveLen(2)),
						},
					},
				},
			},
		},
		{
			name:      "migrate-init-container",
			setValues: map[string]string{},
			zitadel: &assert.DeploymentAssertion{
				Spec: assert.DeploymentSpecAssertion{
					Template: assert.PodTemplateSpecAssertion{
						Spec: assert.PodSpecAssertion{
							InitContainers: assert.Matching[[]assert.ContainerAssertion](
								gomega.ConsistOf(gomega.And(
									gomega.HaveField("Name", gomega.Equal("migrate")),
									gomega.HaveField("Args", gomega.Equal([]string{"migrate", "--config", "/etc/nextgen/nextgen.yaml"})),
								)),
							),
						},
					},
				},
			},
		},
		{
			name:   "migrate-init-container-database-tls",
			noWait: true,
			setValues: map[string]string{
				"zitadel.database.host":               "db.example.com",
				"zitadel.database.sslmode":            "verify-ca",
				"zitadel.database.tls.caCertRef.name": "pg-ca",
			},
			zitadel: &assert.DeploymentAssertion{
				Spec: assert.DeploymentSpecAssertion{
					Template: assert.PodTemplateSpecAssertion{
						Spec: assert.PodSpecAssertion{
							InitContainers: assert.Matching[[]assert.ContainerAssertion](
								gomega.ConsistOf(gomega.And(
									gomega.HaveField("Name", gomega.Equal("migrate")),
									gomega.HaveField("Env", gomega.ContainElement(gomega.And(
										gomega.HaveField("Name", gomega.Equal("PGSSLROOTCERT")),
										gomega.HaveField("Value", gomega.Equal("/etc/zitadel/db-certs/ca.crt")),
									))),
									gomega.HaveField("VolumeMounts", gomega.ContainElement(
										gomega.HaveField("MountPath", gomega.Equal("/etc/zitadel/db-certs")),
									)),
								)),
							),
						},
					},
				},
			},
		},
		{
			name:      "migration-mode-job",
			setValues: map[string]string{"migrationMode": "job"},
			zitadel: &assert.DeploymentAssertion{
				Spec: assert.DeploymentSpecAssertion{
					Template: assert.PodTemplateSpecAssertion{
						Spec: assert.PodSpecAssertion{
							InitContainers: assert.Matching[[]assert.ContainerAssertion](gomega.BeEmpty()),
							Containers: assert.Some([]assert.ContainerAssertion{
								{
									Name: assert.Some("zitadel"),
									Args: assert.Some([]string{"server", "--config", "/etc/nextgen/nextgen.yaml", "--require-schema", "--seed=false"}),
								},
							}),
						},
					},
				},
			},
		},
		{
			name:      "migration-mode-server",
			setValues: map[string]string{"migrationMode": "server"},
			zitadel: &assert.DeploymentAssertion{
				Spec: assert.DeploymentSpecAssertion{
					Template: assert.PodTemplateSpecAssertion{
						Spec: assert.PodSpecAssertion{
							InitContainers: assert.Matching[[]assert.ContainerAssertion](gomega.BeEmpty()),
							Containers: assert.Some([]assert.ContainerAssertion{
								{
									Name: assert.Some("zitadel"),
									Args: assert.Some([]string{"server", "--config", "/etc/nextgen/nextgen.yaml", "--migrate"}),
								},
							}),
						},
					},
				},
			},
		},
		{
			name: "init-containers",
			setValues: map[string]string{
				"pod.initContainers[0].name":       "setup",
				"pod.initContainers[0].image":      "busybox:1.36",
				"pod.initContainers[0].command[0]": "sh",
				"pod.initContainers[0].args[0]":    "-c",
				"pod.initContainers[0].args[1]":    "echo init",
			},
			zitadel: &assert.DeploymentAssertion{
				Spec: assert.DeploymentSpecAssertion{
					Template: assert.PodTemplateSpecAssertion{
						Spec: assert.PodSpecAssertion{
							InitContainers: assert.Matching[[]assert.ContainerAssertion](
								gomega.ContainElement(gomega.HaveField("Name", gomega.Equal("setup"))),
							),
						},
					},
				},
			},
		},
		{
			name: "lifecycle-hooks",
			setValues: map[string]string{
				"container.lifecycle.preStop.exec.command[0]": "sh",
				"container.lifecycle.preStop.exec.command[1]": "-c",
				"container.lifecycle.preStop.exec.command[2]": "sleep 15",
			},
			zitadel: &assert.DeploymentAssertion{
				Spec: assert.DeploymentSpecAssertion{
					Template: assert.PodTemplateSpecAssertion{
						Spec: assert.PodSpecAssertion{
							Containers: assert.Some([]assert.ContainerAssertion{
								{
									Name: assert.Some("zitadel"),
									Lifecycle: assert.LifecycleAssertion{
										PreStop: assert.LifecycleHandlerAssertion{
											Exec: assert.ExecActionAssertion{
												Command: assert.Some([]string{"sh", "-c", "sleep 15"}),
											},
										},
									},
								},
							}),
						},
					},
				},
			},
		},
		{
			name: "host-aliases",
			setValues: map[string]string{
				"pod.hostAliases[0].ip":           "127.0.0.1",
				"pod.hostAliases[0].hostnames[0]": "my-host",
			},
			zitadel: &assert.DeploymentAssertion{
				Spec: assert.DeploymentSpecAssertion{
					Template: assert.PodTemplateSpecAssertion{
						Spec: assert.PodSpecAssertion{
							HostAliases: assert.Some([]assert.CoreHostAliasAssertion{
								{
									IP:        assert.Some("127.0.0.1"),
									Hostnames: assert.Some([]string{"my-host"}),
								},
							}),
						},
					},
				},
			},
		},
		{
			name: "dns-config",
			setValues: map[string]string{
				"pod.dnsConfig.nameservers[0]": "8.8.8.8",
				"pod.dnsConfig.searches[0]":    "example.com",
			},
			zitadel: &assert.DeploymentAssertion{
				Spec: assert.DeploymentSpecAssertion{
					Template: assert.PodTemplateSpecAssertion{
						Spec: assert.PodSpecAssertion{
							DNSConfig: assert.CorePodDNSConfigAssertion{
								Nameservers: assert.Some([]string{"8.8.8.8"}),
								Searches:    assert.Some([]string{"example.com"}),
							},
						},
					},
				},
			},
		},
		{
			name: "topology-spread-constraints",
			setValues: map[string]string{
				"pod.topologySpreadConstraints[0].maxSkew":           "1",
				"pod.topologySpreadConstraints[0].topologyKey":       "kubernetes.io/hostname",
				"pod.topologySpreadConstraints[0].whenUnsatisfiable": "ScheduleAnyway",
			},
			zitadel: &assert.DeploymentAssertion{
				Spec: assert.DeploymentSpecAssertion{
					Template: assert.PodTemplateSpecAssertion{
						Spec: assert.PodSpecAssertion{
							TopologySpreadConstraints: assert.Matching[[]assert.CoreTopologySpreadConstraintAssertion](
								gomega.ContainElement(gomega.And(
									gomega.HaveField("TopologyKey", gomega.Equal("kubernetes.io/hostname")),
									gomega.HaveField("MaxSkew", gomega.Equal(int32(1))),
								)),
							),
						},
					},
				},
			},
		},
		{
			name: "platform-env",
			setValues: map[string]string{
				"zitadel.logging.level":  "debug",
				"zitadel.logging.format": "json",
				"zitadel.idleTimeout":    "90s",
				"container.ports.http":   "9090",
			},
			zitadel: &assert.DeploymentAssertion{
				Spec: assert.DeploymentSpecAssertion{
					Template: assert.PodTemplateSpecAssertion{
						Spec: assert.PodSpecAssertion{
							Containers: assert.Some([]assert.ContainerAssertion{
								{
									Name: assert.Some("zitadel"),
									Env: assert.Matching[[]assert.EnvVarAssertion](gomega.And(
										gomega.ContainElement(gomega.And(
											gomega.HaveField("Name", gomega.Equal("NEXTGEN_INSTRUMENTATION_LOG_LEVEL")),
											gomega.HaveField("Value", gomega.Equal("debug")),
										)),
										gomega.ContainElement(gomega.And(
											gomega.HaveField("Name", gomega.Equal("NEXTGEN_INSTRUMENTATION_LOG_FORMAT")),
											gomega.HaveField("Value", gomega.Equal("json")),
										)),
										gomega.ContainElement(gomega.And(
											gomega.HaveField("Name", gomega.Equal("NEXTGEN_SERVER_IDLE_TIMEOUT")),
											gomega.HaveField("Value", gomega.Equal("90s")),
										)),
										gomega.ContainElement(gomega.And(
											gomega.HaveField("Name", gomega.Equal("NEXTGEN_SERVER_ADDRESS")),
											gomega.HaveField("Value", gomega.Equal(":9090")),
										)),
									)),
								},
							}),
						},
					},
				},
			},
		},
		{
			name: "standalone-sqlite",
			setValues: map[string]string{
				"zitadel.database.host": "",
			},
			zitadel: &assert.DeploymentAssertion{
				Spec: assert.DeploymentSpecAssertion{
					Strategy: assert.DeploymentStrategyAssertion{
						Type: assert.Some(appsv1.RecreateDeploymentStrategyType),
					},
					Template: assert.PodTemplateSpecAssertion{
						Spec: assert.PodSpecAssertion{
							Containers: assert.Some([]assert.ContainerAssertion{
								{
									Name: assert.Some("zitadel"),
									Args: assert.Some([]string{"server", "--config", "/etc/nextgen/nextgen.yaml", "--migrate"}),
									Env: assert.Matching[[]assert.EnvVarAssertion](
										gomega.Not(gomega.ContainElement(gomega.HaveField("Name", gomega.Equal("NEXTGEN_DATABASE_POSTGRES")))),
									),
									VolumeMounts: assert.Matching[[]assert.VolumeMountAssertion](
										gomega.ContainElement(gomega.And(
											gomega.HaveField("Name", gomega.Equal("data")),
											gomega.HaveField("MountPath", gomega.Equal("/var/lib/zitadel/nextgen-data")),
										)),
									),
								},
							}),
							Volumes: assert.Matching[[]assert.VolumeAssertion](
								gomega.ContainElement(gomega.And(
									gomega.HaveField("Name", gomega.Equal("data")),
									gomega.HaveField("PersistentVolumeClaim.ClaimName", gomega.HaveSuffix("-data")),
								)),
							),
						},
					},
				},
			},
		},
		{
			name: "standalone-user-files",
			// No server can import this made-up user file, so only the objects are checked.
			noWait: true,
			setValues: map[string]string{
				"zitadel.database.host":          "",
				"zitadel.userFiles.admin\\.json": `\{"a":1\}`,
			},
			zitadel: &assert.DeploymentAssertion{
				Spec: assert.DeploymentSpecAssertion{
					Template: assert.PodTemplateSpecAssertion{
						ObjectMeta: assert.ObjectMetaAssertion{
							Annotations: assert.Matching[map[string]string](
								gomega.HaveKey("checksum/users"),
							),
						},
						Spec: assert.PodSpecAssertion{
							Containers: assert.Some([]assert.ContainerAssertion{
								{
									Name: assert.Some("zitadel"),
									Args: assert.Some([]string{"server", "--config", "/etc/nextgen/nextgen.yaml", "--migrate", "--user-file", "/etc/nextgen-users/admin.json"}),
								},
							}),
						},
					},
				},
			},
		},
		{
			name:   "secret-refs-as-env",
			noWait: true,
			setValues: map[string]string{
				"zitadel.jobs.triggerSecretRef.name":        "job-secret",
				"zitadel.servicePing.mixpanelTokenRef.name": "mixpanel",
			},
			zitadel: &assert.DeploymentAssertion{
				Spec: assert.DeploymentSpecAssertion{
					Template: assert.PodTemplateSpecAssertion{
						Spec: assert.PodSpecAssertion{
							Containers: assert.Some([]assert.ContainerAssertion{
								{
									Name: assert.Some("zitadel"),
									Env: assert.Matching[[]assert.EnvVarAssertion](gomega.And(
										gomega.ContainElement(gomega.And(
											gomega.HaveField("Name", gomega.Equal("NEXTGEN_JOBS_TRIGGER_SECRET")),
											gomega.HaveField("ValueFrom.SecretKeyRef.Name", gomega.Equal("job-secret")),
										)),
										gomega.ContainElement(gomega.And(
											gomega.HaveField("Name", gomega.Equal("NEXTGEN_SERVICE_PING_MIXPANEL_TOKEN")),
											gomega.HaveField("ValueFrom.SecretKeyRef.Name", gomega.Equal("mixpanel")),
										)),
									)),
								},
							}),
						},
					},
				},
			},
		},
		{
			name: "pod-level-resources",
			setValues: map[string]string{
				"pod.resources.requests.cpu": "500m",
			},
			zitadel: &assert.DeploymentAssertion{
				Spec: assert.DeploymentSpecAssertion{
					Template: assert.PodTemplateSpecAssertion{
						Spec: assert.PodSpecAssertion{
							Resources: assert.ResourceRequirementsAssertion{
								Requests: assert.Matching[corev1.ResourceList](
									gomega.HaveKey(corev1.ResourceCPU),
								),
							},
						},
					},
				},
			},
		},
		{
			name: "extra-args",
			setValues: map[string]string{
				"container.extraArgs[0]": "--disable-master-key-generation=false",
			},
			zitadel: &assert.DeploymentAssertion{
				Spec: assert.DeploymentSpecAssertion{
					Template: assert.PodTemplateSpecAssertion{
						Spec: assert.PodSpecAssertion{
							Containers: assert.Some([]assert.ContainerAssertion{
								{
									Name: assert.Some("zitadel"),
									Args: assert.Matching[[]string](gomega.ContainElement("--disable-master-key-generation=false")),
								},
							}),
						},
					},
				},
			},
		},
		{
			name: "pod-anti-affinity-preset",
			setValues: map[string]string{
				"pod.podAntiAffinityPreset": "hard",
			},
			zitadel: &assert.DeploymentAssertion{
				Spec: assert.DeploymentSpecAssertion{
					Template: assert.PodTemplateSpecAssertion{
						Spec: assert.PodSpecAssertion{
							Affinity: assert.AffinityAssertion{
								PodAntiAffinity: assert.PodAntiAffinityAssertion{
									RequiredDuringSchedulingIgnoredDuringExecution: assert.Matching[[]assert.PodAffinityTermAssertion](gomega.HaveLen(1)),
								},
							},
						},
					},
				},
			},
		},
		{
			name:   "global-image-registry",
			noWait: true,
			setValues: map[string]string{
				"global.imageRegistry": "registry.example.com",
			},
			zitadel: &assert.DeploymentAssertion{
				Spec: assert.DeploymentSpecAssertion{
					Template: assert.PodTemplateSpecAssertion{
						Spec: assert.PodSpecAssertion{
							Containers: assert.Some([]assert.ContainerAssertion{
								{
									Name:  assert.Some("zitadel"),
									Image: assert.Matching[string](gomega.HavePrefix("registry.example.com/")),
								},
							}),
						},
					},
				},
			},
		},
		{
			name:   "postgres-dsn-ref",
			noWait: true,
			setValues: map[string]string{
				"zitadel.database.host":        "",
				"zitadel.database.dsnRef.name": "my-dsn",
			},
			zitadel: &assert.DeploymentAssertion{
				Spec: assert.DeploymentSpecAssertion{
					Template: assert.PodTemplateSpecAssertion{
						Spec: assert.PodSpecAssertion{
							Containers: assert.Some([]assert.ContainerAssertion{
								{
									Name: assert.Some("zitadel"),
									Args: assert.Some([]string{"server", "--config", "/etc/nextgen/nextgen.yaml", "--require-schema"}),
									Env: assert.Matching[[]assert.EnvVarAssertion](
										gomega.ContainElement(gomega.And(
											gomega.HaveField("Name", gomega.Equal("NEXTGEN_DATABASE_POSTGRES")),
											gomega.HaveField("ValueFrom.SecretKeyRef.Name", gomega.Equal("my-dsn")),
											gomega.HaveField("ValueFrom.SecretKeyRef.Key", gomega.Equal("dsn")),
										)),
									),
								},
							}),
						},
					},
				},
			},
		},
		{
			name: "update-strategy-recreate",
			setValues: map[string]string{
				"deployment.strategy.type": "Recreate",
			},
			zitadel: &assert.DeploymentAssertion{
				Spec: assert.DeploymentSpecAssertion{
					Strategy: assert.DeploymentStrategyAssertion{
						Type: assert.Some(appsv1.RecreateDeploymentStrategyType),
					},
				},
			},
		},
		{
			name:       "name-override",
			nameSuffix: "-myapp",
			setValues: map[string]string{
				"nameOverride": "myapp",
			},
			zitadel: &assert.DeploymentAssertion{
				ObjectMeta: assert.ObjectMetaAssertion{
					Labels: assert.Matching[map[string]string](
						gomega.HaveKeyWithValue("app.kubernetes.io/name", "myapp"),
					),
				},
			},
		},
		{
			name:   "image-pull-secrets",
			noWait: true,
			setValues: map[string]string{
				"pod.imagePullSecrets[0].name": "my-registry",
			},
			zitadel: &assert.DeploymentAssertion{
				Spec: assert.DeploymentSpecAssertion{
					Template: assert.PodTemplateSpecAssertion{
						Spec: assert.PodSpecAssertion{
							ImagePullSecrets: assert.Some([]assert.CoreLocalObjectReferenceAssertion{
								{
									Name: assert.Some("my-registry"),
								},
							}),
						},
					},
				},
			},
		},
		{
			name:   "pod-security-context-sysctls",
			noWait: true,
			setValues: map[string]string{
				"pod.securityContext.sysctls[0].name":  "net.ipv4.ping_group_range",
				"pod.securityContext.sysctls[0].value": "0 2147483647",
			},
			zitadel: &assert.DeploymentAssertion{
				Spec: assert.DeploymentSpecAssertion{
					Template: assert.PodTemplateSpecAssertion{
						Spec: assert.PodSpecAssertion{
							SecurityContext: assert.PodSecurityContextAssertion{
								Sysctls: assert.Matching[[]assert.SysctlAssertion](
									gomega.ContainElement(gomega.HaveField("Name", gomega.Equal("net.ipv4.ping_group_range"))),
								),
							},
						},
					},
				},
			},
		},
		{
			name: "args-without-command",
			setValues: map[string]string{
				"container.args[0]": "server",
				"container.args[1]": "--config",
				"container.args[2]": "/etc/nextgen/nextgen.yaml",
				"container.args[3]": "--migrate",
			},
			zitadel: &assert.DeploymentAssertion{
				Spec: assert.DeploymentSpecAssertion{
					Template: assert.PodTemplateSpecAssertion{
						Spec: assert.PodSpecAssertion{
							Containers: assert.Some([]assert.ContainerAssertion{
								{
									Args: assert.Matching[[]string](gomega.Equal([]string{"server", "--config", "/etc/nextgen/nextgen.yaml", "--migrate"})),
								},
							}),
						},
					},
				},
			},
		},
		{
			name: "pod-security-context-disabled",
			setValues: map[string]string{
				"pod.securityContext.enabled": "false",
			},
			zitadel: &assert.DeploymentAssertion{
				Spec: assert.DeploymentSpecAssertion{
					Template: assert.PodTemplateSpecAssertion{
						Spec: assert.PodSpecAssertion{
							Volumes: assert.Matching[[]assert.VolumeAssertion](gomega.ContainElement(gomega.SatisfyAll(
								gomega.HaveField("Name", gomega.Equal("masterkey")),
								gomega.HaveField("Secret.DefaultMode", gomega.HaveValue(gomega.Equal(int32(292)))),
							))),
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
				install := setup.InstallZitadel
				if tc.noWait {
					install = setup.InstallZitadelWithoutWait
				}
				releaseName := install(t, env, tc.name, tc.setValues)

				if tc.zitadel != nil {
					env.AssertPartial(t, releaseName+tc.nameSuffix, *tc.zitadel)
				}
			})
		})
	}
}

// The alias has to come after DATABASE_URL, or $(DATABASE_URL) stays literal.
func TestDatabaseURLReachesTheServer(t *testing.T) {
	t.Parallel()

	for _, template := range []string{"deployment.yaml", "job_migrate.yaml", "job_seed.yaml"} {
		t.Run(template, func(t *testing.T) {
			t.Parallel()

			out := helm.RenderTemplate(
				t,
				&helm.Options{SetValues: map[string]string{
					"migrationMode":                   "job",
					"container.extraEnvVars[0].name":  "DATABASE_URL",
					"container.extraEnvVars[0].value": "postgres://db/zitadel",
				}},
				setup.ChartPath(t),
				"r",
				[]string{"templates/" + template},
			)

			gomega.NewWithT(t).Expect(out).To(gomega.MatchRegexp(`(?s)name: DATABASE_URL.*name: NEXTGEN_DATABASE_POSTGRES\s+value: "\$\(DATABASE_URL\)"`))
		})
	}
}
