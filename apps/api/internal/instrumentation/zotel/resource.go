package zotel

import (
	"github.com/zitadel/nextgen/internal/build"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/sdk/resource"
	semconv "go.opentelemetry.io/otel/semconv/v1.39.0"
)

// RepositoryURL is the repository the server is built from, which a backend
// links a commit to.
const RepositoryURL = "https://github.com/zitadel/nextgen"

// CreateResource describes the process every signal comes from: the service,
// its version, and the commit it was built from.
//
// serviceVersion is service.version, the release by default: a deployment
// that ships many builds of one release can name each build instead, so a
// backend tells its deployments apart. The commit goes on as
// vcs.ref.head.revision, with the repository as vcs.repository.url.full: the
// attributes a backend links a span or an error to its source code by. A binary
// built without a commit stamped in names neither.
func CreateResource(serviceName, serviceVersion string) (*resource.Resource, error) {
	return resource.Merge(
		resource.Default(),
		resource.NewWithAttributes("", resourceAttributes(serviceName, serviceVersion, build.Version(), build.Commit())...),
	)
}

func resourceAttributes(serviceName, serviceVersion, release, commit string) []attribute.KeyValue {
	attributes := []attribute.KeyValue{
		semconv.ServiceNameKey.String(serviceName),
	}
	if serviceVersion == "" {
		serviceVersion = release
	}
	if serviceVersion != "" {
		attributes = append(attributes, semconv.ServiceVersionKey.String(serviceVersion))
	}
	if build.Stamped(commit) {
		attributes = append(attributes,
			semconv.VCSRefHeadRevisionKey.String(commit),
			semconv.VCSRepositoryURLFullKey.String(RepositoryURL),
		)
	}
	return attributes
}

// MetricResource is res without service.version and vcs.ref.head.revision,
// the resource metrics are exported with. A backend that turns resource
// attributes into tags puts both on every metric, so each deployment would
// start a new series of every instrument: with one version per commit,
// previews alone made it ~95% of the series. Spans and logs keep both, which
// is where a backend compares one deployment with the one before it and
// links a signal to its source.
func MetricResource(res *resource.Resource) *resource.Resource {
	if res == nil {
		return nil
	}
	kept := make([]attribute.KeyValue, 0, res.Len())
	for _, kv := range res.Attributes() {
		if kv.Key != semconv.ServiceVersionKey && kv.Key != semconv.VCSRefHeadRevisionKey {
			kept = append(kept, kv)
		}
	}
	return resource.NewWithAttributes(res.SchemaURL(), kept...)
}
