package smoke_test_test

import (
	"testing"

	"github.com/onsi/gomega"
	corev1 "k8s.io/api/core/v1"

	"github.com/zitadel/nextgen/packages/helm/tests/assert"
	setup "github.com/zitadel/nextgen/packages/helm/tests/smoke/support"
	"github.com/zitadel/nextgen/packages/helm/tests/support"
)

//goland:noinspection DuplicatedCode
func TestInitJobMatrix(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		name      string
		setValues map[string]string
		zitadel   *assert.JobAssertion
	}{
		{
			name:      "init-defaults",
			setValues: map[string]string{},
			zitadel: &assert.JobAssertion{
				ObjectMeta: assert.ObjectMetaAssertion{
					Labels: assert.Matching[map[string]string](gomega.And(
						gomega.HaveKeyWithValue("app.kubernetes.io/name", "zitadel"),
						gomega.HaveKeyWithValue("app.kubernetes.io/managed-by", "Helm"),
						gomega.HaveKeyWithValue("app.kubernetes.io/component", "init"),
					)),
					Annotations: assert.Matching[map[string]string](gomega.And(
						gomega.HaveKeyWithValue("helm.sh/hook", "pre-install,pre-upgrade"),
						gomega.HaveKeyWithValue("helm.sh/hook-weight", "1"),
					)),
				},
				Spec: assert.JobSpecAssertion{
					BackoffLimit:          assert.SomePtr(int32(5)),
					ActiveDeadlineSeconds: assert.SomePtr(int64(300)),
					Template: assert.PodTemplateSpecAssertion{
						Spec: assert.PodSpecAssertion{
							RestartPolicy: assert.Some(corev1.RestartPolicyNever),
							SecurityContext: assert.PodSecurityContextAssertion{
								RunAsNonRoot: assert.SomePtr(true),
								RunAsUser:    assert.SomePtr(int64(1000)),
								RunAsGroup:   assert.SomePtr(int64(0)),
								FSGroup:      assert.SomePtr(int64(1000)),
							},
							AutomountServiceAccountToken: assert.SomePtr(false),
							EnableServiceLinks:           assert.SomePtr(false),
							Containers: assert.Some([]assert.ContainerAssertion{
								{
									Name: assert.Some("init"),
									Args: assert.Some([]string{"init", "--config", "/etc/nextgen/nextgen.yaml"}),
									Env: assert.Matching[[]assert.EnvVarAssertion](
										gomega.ContainElement(gomega.HaveField("Name", gomega.Equal("NEXTGEN_MASTERKEY"))),
									),
									VolumeMounts: assert.Matching[[]assert.VolumeMountAssertion](
										gomega.ContainElement(gomega.And(
											gomega.HaveField("Name", gomega.Equal("config")),
											gomega.HaveField("MountPath", gomega.Equal("/etc/nextgen")),
										)),
									),
									SecurityContext: assert.SecurityContextAssertion{
										RunAsNonRoot:             assert.SomePtr(true),
										ReadOnlyRootFilesystem:   assert.SomePtr(true),
										AllowPrivilegeEscalation: assert.SomePtr(false),
									},
								},
							}),
						},
					},
				},
			},
		},
		{
			name: "init-custom-pod-labels",
			setValues: map[string]string{
				"initJob.podLabels.team": "platform",
			},
			zitadel: &assert.JobAssertion{
				Spec: assert.JobSpecAssertion{
					Template: assert.PodTemplateSpecAssertion{
						ObjectMeta: assert.ObjectMetaAssertion{
							Labels: assert.Matching[map[string]string](
								gomega.HaveKeyWithValue("team", "platform"),
							),
						},
					},
				},
			},
		},
		{
			name: "init-custom-pod-annotations",
			setValues: map[string]string{
				"initJob.podAnnotations.prometheus\\.io/scrape": "enabled",
			},
			zitadel: &assert.JobAssertion{
				Spec: assert.JobSpecAssertion{
					Template: assert.PodTemplateSpecAssertion{
						ObjectMeta: assert.ObjectMetaAssertion{
							Annotations: assert.Matching[map[string]string](
								gomega.HaveKeyWithValue("prometheus.io/scrape", "enabled"),
							),
						},
					},
				},
			},
		},
		{
			name: "init-ttl-seconds",
			setValues: map[string]string{
				"initJob.ttlSecondsAfterFinished": "120",
			},
			zitadel: &assert.JobAssertion{
				Spec: assert.JobSpecAssertion{
					TTLSecondsAfterFinished: assert.SomePtr(int32(120)),
				},
			},
		},
		{
			name: "init-resources",
			setValues: map[string]string{
				"initJob.resources.requests.cpu":    "50m",
				"initJob.resources.requests.memory": "64Mi",
			},
			zitadel: &assert.JobAssertion{
				Spec: assert.JobSpecAssertion{
					Template: assert.PodTemplateSpecAssertion{
						Spec: assert.PodSpecAssertion{
							Containers: assert.Some([]assert.ContainerAssertion{
								{
									Name: assert.Some("init"),
									Resources: assert.ResourceRequirementsAssertion{
										Requests: assert.Matching[corev1.ResourceList](gomega.And(
											gomega.HaveKey(corev1.ResourceCPU),
											gomega.HaveKey(corev1.ResourceMemory),
										)),
									},
								},
							}),
						},
					},
				},
			},
		},
		{
			name: "init-common-annotations",
			setValues: map[string]string{
				"commonAnnotations.managed-by": "terraform",
			},
			zitadel: &assert.JobAssertion{
				ObjectMeta: assert.ObjectMetaAssertion{
					Annotations: assert.Matching[map[string]string](
						gomega.HaveKeyWithValue("managed-by", "terraform"),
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
					env.AssertPartial(t, releaseName+"-init", *tc.zitadel)
				}
			})
		})
	}
}

//goland:noinspection DuplicatedCode
func TestSetupJobMatrix(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		name      string
		setValues map[string]string
		zitadel   *assert.JobAssertion
	}{
		{
			name:      "setup-defaults",
			setValues: map[string]string{},
			zitadel: &assert.JobAssertion{
				ObjectMeta: assert.ObjectMetaAssertion{
					Labels: assert.Matching[map[string]string](gomega.And(
						gomega.HaveKeyWithValue("app.kubernetes.io/name", "zitadel"),
						gomega.HaveKeyWithValue("app.kubernetes.io/managed-by", "Helm"),
						gomega.HaveKeyWithValue("app.kubernetes.io/component", "setup"),
					)),
					Annotations: assert.Matching[map[string]string](gomega.And(
						gomega.HaveKeyWithValue("helm.sh/hook", "pre-install,pre-upgrade"),
						gomega.HaveKeyWithValue("helm.sh/hook-weight", "2"),
					)),
				},
				Spec: assert.JobSpecAssertion{
					BackoffLimit:          assert.SomePtr(int32(5)),
					ActiveDeadlineSeconds: assert.SomePtr(int64(300)),
					Template: assert.PodTemplateSpecAssertion{
						Spec: assert.PodSpecAssertion{
							RestartPolicy: assert.Some(corev1.RestartPolicyNever),
							SecurityContext: assert.PodSecurityContextAssertion{
								RunAsNonRoot: assert.SomePtr(true),
								RunAsUser:    assert.SomePtr(int64(1000)),
								RunAsGroup:   assert.SomePtr(int64(0)),
								FSGroup:      assert.SomePtr(int64(1000)),
							},
							AutomountServiceAccountToken: assert.SomePtr(false),
							EnableServiceLinks:           assert.SomePtr(false),
							Containers: assert.Some([]assert.ContainerAssertion{
								{
									Name: assert.Some("setup"),
									Args: assert.Some([]string{"setup", "--config", "/etc/nextgen/nextgen.yaml"}),
									Env: assert.Matching[[]assert.EnvVarAssertion](
										gomega.ContainElement(gomega.HaveField("Name", gomega.Equal("NEXTGEN_MASTERKEY"))),
									),
									VolumeMounts: assert.Matching[[]assert.VolumeMountAssertion](
										gomega.ContainElement(gomega.And(
											gomega.HaveField("Name", gomega.Equal("config")),
											gomega.HaveField("MountPath", gomega.Equal("/etc/nextgen")),
										)),
									),
									SecurityContext: assert.SecurityContextAssertion{
										RunAsNonRoot:             assert.SomePtr(true),
										ReadOnlyRootFilesystem:   assert.SomePtr(true),
										AllowPrivilegeEscalation: assert.SomePtr(false),
									},
								},
							}),
						},
					},
				},
			},
		},
		{
			name: "setup-custom-pod-labels",
			setValues: map[string]string{
				"setupJob.podLabels.team": "platform",
			},
			zitadel: &assert.JobAssertion{
				Spec: assert.JobSpecAssertion{
					Template: assert.PodTemplateSpecAssertion{
						ObjectMeta: assert.ObjectMetaAssertion{
							Labels: assert.Matching[map[string]string](
								gomega.HaveKeyWithValue("team", "platform"),
							),
						},
					},
				},
			},
		},
		{
			name: "setup-custom-pod-annotations",
			setValues: map[string]string{
				"setupJob.podAnnotations.prometheus\\.io/scrape": "enabled",
			},
			zitadel: &assert.JobAssertion{
				Spec: assert.JobSpecAssertion{
					Template: assert.PodTemplateSpecAssertion{
						ObjectMeta: assert.ObjectMetaAssertion{
							Annotations: assert.Matching[map[string]string](
								gomega.HaveKeyWithValue("prometheus.io/scrape", "enabled"),
							),
						},
					},
				},
			},
		},
		{
			name: "setup-ttl-seconds",
			setValues: map[string]string{
				"setupJob.ttlSecondsAfterFinished": "60",
			},
			zitadel: &assert.JobAssertion{
				Spec: assert.JobSpecAssertion{
					TTLSecondsAfterFinished: assert.SomePtr(int32(60)),
				},
			},
		},
		{
			name: "setup-resources",
			setValues: map[string]string{
				"setupJob.resources.requests.cpu":    "100m",
				"setupJob.resources.requests.memory": "128Mi",
			},
			zitadel: &assert.JobAssertion{
				Spec: assert.JobSpecAssertion{
					Template: assert.PodTemplateSpecAssertion{
						Spec: assert.PodSpecAssertion{
							Containers: assert.Some([]assert.ContainerAssertion{
								{
									Name: assert.Some("setup"),
									Resources: assert.ResourceRequirementsAssertion{
										Requests: assert.Matching[corev1.ResourceList](gomega.And(
											gomega.HaveKey(corev1.ResourceCPU),
											gomega.HaveKey(corev1.ResourceMemory),
										)),
									},
								},
							}),
						},
					},
				},
			},
		},
		{
			name: "setup-common-annotations",
			setValues: map[string]string{
				"commonAnnotations.managed-by": "terraform",
			},
			zitadel: &assert.JobAssertion{
				ObjectMeta: assert.ObjectMetaAssertion{
					Annotations: assert.Matching[map[string]string](
						gomega.HaveKeyWithValue("managed-by", "terraform"),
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
					env.AssertPartial(t, releaseName+"-setup", *tc.zitadel)
				}
			})
		})
	}
}
