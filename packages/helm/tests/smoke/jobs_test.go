package smoke_test_test

import (
	"regexp"
	"strings"
	"testing"

	"github.com/gruntwork-io/terratest/modules/helm"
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
			name:      "migrate-defaults",
			setValues: map[string]string{"migrationMode": "job"},
			zitadel: &assert.JobAssertion{
				ObjectMeta: assert.ObjectMetaAssertion{
					Labels: assert.Matching[map[string]string](gomega.And(
						gomega.HaveKeyWithValue("app.kubernetes.io/name", "zitadel"),
						gomega.HaveKeyWithValue("app.kubernetes.io/managed-by", "Helm"),
						gomega.HaveKeyWithValue("app.kubernetes.io/component", "migrate"),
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
									Name: assert.Some("migrate"),
									Args: assert.Some([]string{"migrate", "--config", "/etc/nextgen/nextgen.yaml"}),
									Env: assert.Matching[[]assert.EnvVarAssertion](
										gomega.ContainElement(gomega.HaveField("Name", gomega.Equal("NEXTGEN_DATABASE_POSTGRES"))),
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
			name: "migrate-node-affinity-preset",
			setValues: map[string]string{
				"migrationMode":                    "job",
				"pod.nodeAffinityPreset.type":      "soft",
				"pod.nodeAffinityPreset.key":       "kubernetes.io/os",
				"pod.nodeAffinityPreset.values[0]": "linux",
				"pod.podAntiAffinityPreset":        "hard",
			},
			zitadel: &assert.JobAssertion{
				Spec: assert.JobSpecAssertion{
					Template: assert.PodTemplateSpecAssertion{
						Spec: assert.PodSpecAssertion{
							Affinity: assert.AffinityAssertion{
								NodeAffinity: assert.NodeAffinityAssertion{
									PreferredDuringSchedulingIgnoredDuringExecution: assert.Matching[[]assert.PreferredSchedulingTermAssertion](gomega.HaveLen(1)),
								},
							},
						},
					},
				},
			},
		},
		{
			name: "migrate-custom-pod-labels",
			setValues: map[string]string{
				"migrationMode":              "job",
				"migrateJob.pod.labels.team": "platform",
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
			name: "migrate-custom-pod-annotations",
			setValues: map[string]string{
				"migrationMode": "job",
				"migrateJob.pod.annotations.prometheus\\.io/scrape": "enabled",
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
			name: "migrate-ttl-seconds",
			setValues: map[string]string{
				"migrationMode":                      "job",
				"migrateJob.ttlSecondsAfterFinished": "120",
			},
			zitadel: &assert.JobAssertion{
				Spec: assert.JobSpecAssertion{
					TTLSecondsAfterFinished: assert.SomePtr(int32(120)),
				},
			},
		},
		{
			name: "migrate-completions-and-parallelism",
			setValues: map[string]string{
				"migrationMode":             "job",
				"migrateJob.completions":    "1",
				"migrateJob.parallelism":    "1",
				"migrateJob.completionMode": "NonIndexed",
			},
			zitadel: &assert.JobAssertion{
				Spec: assert.JobSpecAssertion{
					Completions: assert.SomePtr(int32(1)),
					Parallelism: assert.SomePtr(int32(1)),
				},
			},
		},
		{
			name: "migrate-resources",
			setValues: map[string]string{
				"migrationMode":                        "job",
				"migrateJob.resources.requests.cpu":    "50m",
				"migrateJob.resources.requests.memory": "64Mi",
			},
			zitadel: &assert.JobAssertion{
				Spec: assert.JobSpecAssertion{
					Template: assert.PodTemplateSpecAssertion{
						Spec: assert.PodSpecAssertion{
							Containers: assert.Some([]assert.ContainerAssertion{
								{
									Name: assert.Some("migrate"),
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
			name: "migrate-common-annotations",
			setValues: map[string]string{
				"migrationMode":                "job",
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
					env.AssertPartial(t, releaseName+"-migrate", *tc.zitadel)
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
			name:      "seed-defaults",
			setValues: map[string]string{"migrationMode": "job"},
			zitadel: &assert.JobAssertion{
				ObjectMeta: assert.ObjectMetaAssertion{
					Labels: assert.Matching[map[string]string](gomega.And(
						gomega.HaveKeyWithValue("app.kubernetes.io/name", "zitadel"),
						gomega.HaveKeyWithValue("app.kubernetes.io/managed-by", "Helm"),
						gomega.HaveKeyWithValue("app.kubernetes.io/component", "seed"),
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
									Name: assert.Some("seed"),
									Args: assert.Some([]string{"seed", "--config", "/etc/nextgen/nextgen.yaml"}),
									Env: assert.Matching[[]assert.EnvVarAssertion](
										gomega.ContainElement(gomega.HaveField("Name", gomega.Equal("NEXTGEN_DATABASE_POSTGRES"))),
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
			name: "seed-node-affinity-preset",
			setValues: map[string]string{
				"migrationMode":                    "job",
				"pod.nodeAffinityPreset.type":      "soft",
				"pod.nodeAffinityPreset.key":       "kubernetes.io/os",
				"pod.nodeAffinityPreset.values[0]": "linux",
				"pod.podAntiAffinityPreset":        "hard",
			},
			zitadel: &assert.JobAssertion{
				Spec: assert.JobSpecAssertion{
					Template: assert.PodTemplateSpecAssertion{
						Spec: assert.PodSpecAssertion{
							Affinity: assert.AffinityAssertion{
								NodeAffinity: assert.NodeAffinityAssertion{
									PreferredDuringSchedulingIgnoredDuringExecution: assert.Matching[[]assert.PreferredSchedulingTermAssertion](gomega.HaveLen(1)),
								},
							},
						},
					},
				},
			},
		},
		{
			name: "seed-custom-pod-labels",
			setValues: map[string]string{
				"migrationMode":           "job",
				"seedJob.pod.labels.team": "platform",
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
			name: "seed-custom-pod-annotations",
			setValues: map[string]string{
				"migrationMode": "job",
				"seedJob.pod.annotations.prometheus\\.io/scrape": "enabled",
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
			name: "seed-ttl-seconds",
			setValues: map[string]string{
				"migrationMode":                   "job",
				"seedJob.ttlSecondsAfterFinished": "60",
			},
			zitadel: &assert.JobAssertion{
				Spec: assert.JobSpecAssertion{
					TTLSecondsAfterFinished: assert.SomePtr(int32(60)),
				},
			},
		},
		{
			name: "seed-resources",
			setValues: map[string]string{
				"migrationMode":                     "job",
				"seedJob.resources.requests.cpu":    "100m",
				"seedJob.resources.requests.memory": "128Mi",
			},
			zitadel: &assert.JobAssertion{
				Spec: assert.JobSpecAssertion{
					Template: assert.PodTemplateSpecAssertion{
						Spec: assert.PodSpecAssertion{
							Containers: assert.Some([]assert.ContainerAssertion{
								{
									Name: assert.Some("seed"),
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
			name: "seed-common-annotations",
			setValues: map[string]string{
				"migrationMode":                "job",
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
					env.AssertPartial(t, releaseName+"-seed", *tc.zitadel)
				}
			})
		})
	}
}

func TestJobNamesFitTheLimit(t *testing.T) {
	t.Parallel()

	out := helm.RenderTemplate(
		t,
		&helm.Options{SetValues: map[string]string{
			"migrationMode":         "job",
			"zitadel.database.host": "db",
		}},
		setup.ChartPath(t),
		strings.Repeat("a", 53),
		[]string{"templates/job_migrate.yaml", "templates/job_seed.yaml"},
	)

	names := regexp.MustCompile(`(?m)^  name: (\S+)$`).FindAllStringSubmatch(out, -1)

	g := gomega.NewWithT(t)
	g.Expect(names).To(gomega.HaveLen(2))
	for _, name := range names {
		g.Expect(len(name[1])).To(gomega.BeNumerically("<=", 63))
	}
}
