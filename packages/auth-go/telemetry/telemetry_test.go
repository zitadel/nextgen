package telemetry_test

import (
	"strings"
	"testing"

	"go.zitadel.com/auth/telemetry"
)

func TestMetricNames(t *testing.T) {
	t.Parallel()
	seen := map[string]bool{}
	for _, name := range []string{telemetry.MetricDuration, telemetry.MetricTokenRequests, telemetry.MetricSessionRenewals,
		telemetry.MetricGuardResults, telemetry.MetricKeysFetches, telemetry.MetricCacheLookups, telemetry.MetricProofsRepeated} {
		if seen[name] || !strings.HasPrefix(name, "zitadel.auth.") {
			t.Error(name)
		}
		seen[name] = true
	}
}
