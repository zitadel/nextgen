package smoke_test_test

import (
	"testing"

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
		zitadel   *assert.DeploymentAssertion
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
									Args:            assert.Some([]string{"server", "--config", "/etc/nextgen/nextgen.yaml", "--require-schema", "--seed=false"}),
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
				"podSecurityContext.runAsNonRoot":                   "true",
				"podSecurityContext.runAsUser":                      "2000",
				"podSecurityContext.fsGroup":                        "2000",
				"containerSecurityContext.runAsNonRoot":             "true",
				"containerSecurityContext.runAsUser":                "2000",
				"containerSecurityContext.readOnlyRootFilesystem":   "true",
				"containerSecurityContext.privileged":               "false",
				"containerSecurityContext.allowPrivilegeEscalation": "false",
				"containerSecurityContext.capabilities.drop[0]":     "ALL",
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
				"podSecurityContext.runAsGroup":       "0",
				"containerSecurityContext.runAsGroup": "0",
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
				"progressDeadlineSeconds": "600",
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
				"terminationGracePeriodSeconds": "0",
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
				"minReadySeconds": "5",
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
				"terminationMessagePolicy": "FallbackToLogsOnError",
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
				"revisionHistoryLimit": "5",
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
				"podLabels.team":                        "backend",
				"podAnnotations.prometheus\\.io/scrape": "true",
			},
			zitadel: &assert.DeploymentAssertion{
				Spec: assert.DeploymentSpecAssertion{
					Template: assert.PodTemplateSpecAssertion{
						ObjectMeta: assert.ObjectMetaAssertion{
							Labels: assert.Matching[map[string]string](
								gomega.HaveKeyWithValue("team", "backend"),
							),
							Annotations: assert.Matching[map[string]string](
								gomega.HaveKeyWithValue("prometheus.io/scrape", "true"),
							),
						},
					},
				},
			},
		},
		{
			name: "dns-policy",
			setValues: map[string]string{
				"dnsPolicy": "ClusterFirst",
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
				"annotations.owner": "platform-team",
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
			name: "image-pull-policy-always",
			setValues: map[string]string{
				"image.pullPolicy": "Always",
			},
			zitadel: &assert.DeploymentAssertion{
				Spec: assert.DeploymentSpecAssertion{
					Template: assert.PodTemplateSpecAssertion{
						Spec: assert.PodSpecAssertion{
							Containers: assert.Some([]assert.ContainerAssertion{
								{
									Name:            assert.Some("zitadel"),
									ImagePullPolicy: assert.Some(corev1.PullAlways),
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
				"automountServiceAccountToken": "true",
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
				"enableServiceLinks": "true",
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
				"tolerations[0].key":      "special-node",
				"tolerations[0].operator": "Equal",
				"tolerations[0].value":    "true",
				"tolerations[0].effect":   "NoSchedule",
			},
			zitadel: &assert.DeploymentAssertion{
				Spec: assert.DeploymentSpecAssertion{
					Template: assert.PodTemplateSpecAssertion{
						Spec: assert.PodSpecAssertion{
							Tolerations: assert.Matching[[]assert.TolerationAssertion](
								gomega.ContainElement(gomega.And(
									gomega.HaveField("Key", gomega.Equal("special-node")),
									gomega.HaveField("Operator", gomega.Equal(corev1.TolerationOpEqual)),
									gomega.HaveField("Value", gomega.Equal("true")),
									gomega.HaveField("Effect", gomega.Equal(corev1.TaintEffectNoSchedule)),
								)),
							),
						},
					},
				},
			},
		},
		{
			name: "extra-env-vars",
			setValues: map[string]string{
				"extraEnvVars[0].name":  "MY_CUSTOM_VAR",
				"extraEnvVars[0].value": "custom-value",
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
				"startupProbe.initialDelaySeconds": "5",
				"startupProbe.periodSeconds":       "2",
				"startupProbe.failureThreshold":    "60",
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
			name: "resources",
			setValues: map[string]string{
				"resources.requests.cpu":    "10m",
				"resources.requests.memory": "64Mi",
				"resources.limits.memory":   "2Gi",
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
				"extraVolumes[0].name":               "cache",
				"extraVolumes[0].emptyDir.sizeLimit": "100Mi",
				"extraVolumeMounts[0].name":          "cache",
				"extraVolumeMounts[0].mountPath":     "/tmp/cache",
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
				"podSecurityContext.seccompProfile.type": "RuntimeDefault",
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
				"labels.team": "platform",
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
			setValues: map[string]string{"paused": "true"},
			zitadel: &assert.DeploymentAssertion{
				Spec: assert.DeploymentSpecAssertion{
					Paused: assert.Some(true),
				},
			},
		},
		{
			name: "fs-group-change-policy",
			setValues: map[string]string{
				"podSecurityContext.fsGroupChangePolicy": "OnRootMismatch",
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
				"podSecurityContext.supplementalGroups[0]": "1001",
				"podSecurityContext.supplementalGroups[1]": "1002",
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
				"sidecars[0].name":       "sidecar",
				"sidecars[0].image":      "busybox:1.36",
				"sidecars[0].command[0]": "sleep",
				"sidecars[0].args[0]":    "infinity",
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
			name: "init-containers",
			setValues: map[string]string{
				"initContainers[0].name":       "setup",
				"initContainers[0].image":      "busybox:1.36",
				"initContainers[0].command[0]": "sh",
				"initContainers[0].args[0]":    "-c",
				"initContainers[0].args[1]":    "echo init",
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
				"lifecycleHooks.preStop.exec.command[0]": "sh",
				"lifecycleHooks.preStop.exec.command[1]": "-c",
				"lifecycleHooks.preStop.exec.command[2]": "sleep 15",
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
				"hostAliases[0].ip":           "127.0.0.1",
				"hostAliases[0].hostnames[0]": "my-host",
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
				"dnsConfig.nameservers[0]": "8.8.8.8",
				"dnsConfig.searches[0]":    "example.com",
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
				"topologySpreadConstraints[0].maxSkew":           "1",
				"topologySpreadConstraints[0].topologyKey":       "kubernetes.io/hostname",
				"topologySpreadConstraints[0].whenUnsatisfiable": "ScheduleAnyway",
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
				"containerPorts.http":    "9090",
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
			setValues: map[string]string{
				"zitadel.database.host":          "",
				"zitadel.userFiles.admin\\.json": `{"a":1}`,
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
			name: "postgres-dsn-ref",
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
									Args: assert.Some([]string{"server", "--config", "/etc/nextgen/nextgen.yaml", "--require-schema", "--seed=false"}),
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
				"updateStrategy.type": "Recreate",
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
			name: "name-override",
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
			name: "image-pull-secrets",
			setValues: map[string]string{
				"imagePullSecrets[0].name": "my-registry",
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
			name: "pod-security-context-sysctls",
			setValues: map[string]string{
				"podSecurityContext.sysctls[0].name":  "net.core.somaxconn",
				"podSecurityContext.sysctls[0].value": "1024",
			},
			zitadel: &assert.DeploymentAssertion{
				Spec: assert.DeploymentSpecAssertion{
					Template: assert.PodTemplateSpecAssertion{
						Spec: assert.PodSpecAssertion{
							SecurityContext: assert.PodSecurityContextAssertion{
								Sysctls: assert.Matching[[]assert.SysctlAssertion](
									gomega.ContainElement(gomega.HaveField("Name", gomega.Equal("net.core.somaxconn"))),
								),
							},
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
				}
			})
		})
	}
}
