package smoke_test_test

import (
	"strings"
	"testing"

	"github.com/gruntwork-io/terratest/modules/helm"
	"github.com/onsi/gomega"

	"github.com/zitadel/nextgen/packages/helm/tests/assert"
	setup "github.com/zitadel/nextgen/packages/helm/tests/smoke/support"
	"github.com/zitadel/nextgen/packages/helm/tests/support"
)

func TestConfigMapRefusals(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		name      string
		setValues map[string]string
		message   string
	}{
		{
			name: "password-with-dsn-ref",
			setValues: map[string]string{
				"zitadel.database.password":    "pw",
				"zitadel.database.dsnRef.name": "dsn",
			},
			message: "zitadel.database.password has no effect with zitadel.database.dsnRef",
		},
		{
			name: "password-without-host",
			setValues: map[string]string{
				"zitadel.database.password": "pw",
			},
			message: "zitadel.database.password needs zitadel.database.host",
		},
		{
			name: "client-cert-without-key",
			setValues: map[string]string{
				"zitadel.database.host":                   "db",
				"zitadel.database.tls.clientCertRef.name": "certs",
			},
			message: "a client certificate needs its key",
		},
		{
			name: "ca-cert-with-ignoring-sslmode",
			setValues: map[string]string{
				"zitadel.database.host":               "db",
				"zitadel.database.tls.caCertRef.name": "ca",
				"zitadel.database.sslmode":            "prefer",
			},
			message: "never checks the database certificates you set",
		},
		{
			name: "misspelled-database-key",
			setValues: map[string]string{
				"zitadel.database.hots": "db",
			},
			message: "additional properties",
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			_, err := helm.RenderTemplateE(
				t,
				&helm.Options{SetValues: tc.setValues},
				setup.ChartPath(t),
				"refusal",
				[]string{"templates/configmap.yaml"},
			)

			gomega.NewWithT(t).Expect(err).To(gomega.MatchError(gomega.ContainSubstring(tc.message)))
		})
	}
}

func TestConfigMapPublicBase(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		name      string
		setValues map[string]string
		want      string
	}{
		{
			name: "from-http-route",
			setValues: map[string]string{
				"httpRoute.enabled":      "true",
				"httpRoute.hostnames[0]": "id.example.com",
			},
			want: "public_base: https://id.example.com",
		},
		{
			name: "from-route-with-tls",
			setValues: map[string]string{
				"route.enabled":         "true",
				"route.host":            "id.example.com",
				"route.tls.termination": "edge",
			},
			want: "public_base: https://id.example.com",
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			out := helm.RenderTemplate(
				t,
				&helm.Options{SetValues: tc.setValues},
				setup.ChartPath(t),
				"publicbase",
				[]string{"templates/configmap.yaml"},
			)

			gomega.NewWithT(t).Expect(out).To(gomega.ContainSubstring(tc.want))
		})
	}
}

func TestConfigMapMatrix(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		name      string
		setValues map[string]string
		zitadel   *assert.ConfigMapAssertion
	}{
		{
			name:      "job-mode-hooks",
			setValues: map[string]string{"migrationMode": "job"},
			zitadel: &assert.ConfigMapAssertion{
				ObjectMeta: assert.ObjectMetaAssertion{
					Annotations: assert.Matching[map[string]string](gomega.And(
						gomega.HaveKeyWithValue("helm.sh/hook", "pre-install,pre-upgrade,pre-rollback"),
						gomega.HaveKeyWithValue("helm.sh/hook-delete-policy", "before-hook-creation"),
						gomega.HaveKeyWithValue("helm.sh/hook-weight", "0"),
					)),
				},
			},
		},
		{
			name:      "default-config",
			setValues: map[string]string{},
			zitadel: &assert.ConfigMapAssertion{
				ObjectMeta: assert.ObjectMetaAssertion{
					Labels: assert.Matching[map[string]string](gomega.And(
						gomega.HaveKeyWithValue("app.kubernetes.io/name", "zitadel"),
						gomega.HaveKeyWithValue("app.kubernetes.io/managed-by", "Helm"),
					)),
					Annotations: assert.Matching[map[string]string](
						gomega.Not(gomega.HaveKey("helm.sh/hook")),
					),
				},
				Data: assert.Matching[map[string]string](
					gomega.HaveKey("nextgen.yaml"),
				),
			},
		},
		{
			name: "custom-config-content",
			setValues: map[string]string{
				"zitadel.config.events.retention.window": "48h",
			},
			zitadel: &assert.ConfigMapAssertion{
				Data: assert.Matching[map[string]string](
					gomega.HaveKeyWithValue("nextgen.yaml", gomega.ContainSubstring("window: 48h")),
				),
			},
		},
		{
			name: "named-server-settings",
			setValues: map[string]string{
				"zitadel.jobs.maxAttempts":               "3",
				"zitadel.httpclient.allowHttpsDowngrade": "true",
				"zitadel.session.gc.enabled":             "false",
				"zitadel.passwordHasher.hasher.memory":   "32768",
			},
			zitadel: &assert.ConfigMapAssertion{
				Data: assert.Matching[map[string]string](gomega.And(
					gomega.HaveKeyWithValue("nextgen.yaml", gomega.ContainSubstring("max_attempts: 3")),
					gomega.HaveKeyWithValue("nextgen.yaml", gomega.ContainSubstring("allow_https_downgrade: true")),
					gomega.HaveKeyWithValue("nextgen.yaml", gomega.ContainSubstring("memory: 32768")),
					gomega.HaveKeyWithValue("nextgen.yaml", gomega.ContainSubstring("enabled: false")),
				)),
			},
		},
		{
			name: "common-labels",
			setValues: map[string]string{
				"commonLabels.team": "platform",
			},
			zitadel: &assert.ConfigMapAssertion{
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
				"commonAnnotations.managed-by": "terraform",
			},
			zitadel: &assert.ConfigMapAssertion{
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
					env.AssertPartial(t, releaseName+"-config", *tc.zitadel)
				}
			})
		})
	}
}

func TestImmutableObjectNames(t *testing.T) {
	t.Parallel()

	render := func(t *testing.T, template string, values map[string]string) string {
		t.Helper()

		return helm.RenderTemplate(
			t,
			&helm.Options{SetValues: values},
			setup.ChartPath(t),
			"immutable",
			[]string{template},
		)
	}

	testCases := []struct {
		name     string
		template string
		prefix   string
		base     map[string]string
		changed  map[string]string
	}{
		{
			name:     "config-map",
			template: "templates/configmap.yaml",
			prefix:   "name: immutable-zitadel-config-",
			base: map[string]string{
				"configMap.immutable": "true",
				"zitadel.publicBase":  "http://a.test",
			},
			changed: map[string]string{
				"configMap.immutable": "true",
				"zitadel.publicBase":  "http://b.test",
			},
		},
		{
			name:     "database-secret",
			template: "templates/secret_db.yaml",
			prefix:   "name: immutable-zitadel-db-",
			base: map[string]string{
				"databaseSecret.immutable":  "true",
				"zitadel.database.host":     "db",
				"zitadel.database.password": "one",
			},
			changed: map[string]string{
				"databaseSecret.immutable":  "true",
				"zitadel.database.host":     "db",
				"zitadel.database.password": "two",
			},
		},
		{
			name:     "user-files-secret",
			template: "templates/secret_users.yaml",
			prefix:   "name: immutable-zitadel-users-",
			base: map[string]string{
				"userFilesSecret.immutable": "true",
				"zitadel.userFiles.a":       "one",
			},
			changed: map[string]string{
				"userFilesSecret.immutable": "true",
				"zitadel.userFiles.a":       "two",
			},
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			name := func(out string) string {
				for line := range strings.SplitSeq(out, "\n") {
					if strings.Contains(line, tc.prefix) {
						return strings.TrimSpace(line)
					}
				}

				return ""
			}

			first := name(render(t, tc.template, tc.base))
			again := name(render(t, tc.template, tc.base))
			second := name(render(t, tc.template, tc.changed))

			g := gomega.NewWithT(t)
			g.Expect(first).To(gomega.HavePrefix(tc.prefix))
			g.Expect(again).To(gomega.Equal(first))
			g.Expect(second).To(gomega.HavePrefix(tc.prefix))
			g.Expect(second).NotTo(gomega.Equal(first))
		})
	}
}

func TestKeyFilesAreReadableWithoutFsGroup(t *testing.T) {
	t.Parallel()

	// Without fsGroup the server can only read a world-readable file.
	for name, value := range map[string]string{
		"pod.securityContext.enabled":                         "true",
		"global.compatibility.openshift.adaptSecurityContext": "force",
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			out := helm.RenderTemplate(
				t,
				&helm.Options{SetValues: map[string]string{
					name:                       value,
					"zitadel.database.host":    "db",
					"zitadel.database.sslmode": "require",
					"zitadel.database.tls.clientCertRef.name": "certs",
					"zitadel.database.tls.clientKeyRef.name":  "certs",
				}},
				setup.ChartPath(t),
				"keys",
				[]string{"templates/deployment.yaml"},
			)

			g := gomega.NewWithT(t)
			g.Expect(out).To(gomega.MatchRegexp(`path: tls\.key\s+mode: 292`))
			g.Expect(out).To(gomega.ContainSubstring("defaultMode: 292"))
		})
	}
}

func TestPublicBaseDefaultsToThePortForward(t *testing.T) {
	t.Parallel()

	out := helm.RenderTemplate(
		t,
		&helm.Options{SetValues: map[string]string{}},
		setup.ChartPath(t),
		"r",
		[]string{"templates/configmap.yaml"},
	)

	gomega.NewWithT(t).Expect(out).To(gomega.ContainSubstring(`public_base: http://localhost:`))
}
