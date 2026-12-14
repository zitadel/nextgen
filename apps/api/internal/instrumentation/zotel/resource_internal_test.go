package zotel

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/sdk/resource"
)

// The version is the one the deployment names, or else the release; a
// stamped commit links the signals to the source, an unstamped build names
// no commit.
func TestResourceAttributes(t *testing.T) {
	const commit = "0123456789abcdef0123456789abcdef01234567"
	for _, tt := range []struct {
		name           string
		serviceVersion string
		release        string
		commit         string
		want           []attribute.KeyValue
	}{
		{
			name:    "a stamped release",
			release: "0.10.0+cloud",
			commit:  commit,
			want: []attribute.KeyValue{
				attribute.String("service.name", "nextgen-cloud"),
				attribute.String("service.version", "0.10.0+cloud"),
				attribute.String("vcs.ref.head.revision", commit),
				attribute.String("vcs.repository.url.full", "https://github.com/zitadel/nextgen"),
			},
		},
		{
			name:           "a version of the deployment's own",
			serviceVersion: "0123456789ab",
			release:        "0.10.0+cloud",
			commit:         "none",
			want: []attribute.KeyValue{
				attribute.String("service.name", "nextgen-cloud"),
				attribute.String("service.version", "0123456789ab"),
			},
		},
		{
			name:   "an unstamped build",
			commit: "unknown",
			want:   []attribute.KeyValue{attribute.String("service.name", "nextgen-cloud")},
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.want, resourceAttributes("nextgen-cloud", tt.serviceVersion, tt.release, tt.commit))
		})
	}
}

// Metrics leave the version and the commit out, so a deployment does not
// start new series of every instrument; everything else on the resource stays.
func TestMetricResource(t *testing.T) {
	const commit = "0123456789abcdef0123456789abcdef01234567"
	res := resource.NewWithAttributes("https://opentelemetry.io/schemas/1.39.0",
		append(resourceAttributes("nextgen-cloud", "0123456789ab", "0.10.0+cloud", commit),
			attribute.String("deployment.environment.name", "preview"))...)

	got := MetricResource(res)

	assert.Equal(t, res.SchemaURL(), got.SchemaURL())
	for _, key := range []attribute.Key{"service.version", "vcs.ref.head.revision"} {
		_, has := got.Set().Value(key)
		assert.False(t, has, "metrics carry no %s", key)
	}
	for _, key := range []attribute.Key{"service.name", "deployment.environment.name", "vcs.repository.url.full"} {
		want, _ := res.Set().Value(key)
		value, ok := got.Set().Value(key)
		assert.True(t, ok, "metrics keep %s", key)
		assert.Equal(t, want, value, key)
	}
	assert.Nil(t, MetricResource(nil))
}
