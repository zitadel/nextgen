package support

import (
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/zitadel/nextgen/packages/helm/tests/assert"
	"k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/schema"
	gatewayv1 "sigs.k8s.io/gateway-api/apis/v1"
)

var httpRouteGVR = schema.GroupVersionResource{
	Group:    "gateway.networking.k8s.io",
	Version:  "v1",
	Resource: "httproutes",
}

// GetHTTPRoute fetches an HTTPRoute by name, failing the test on error.
func (env *Env) GetHTTPRoute(t *testing.T, name string) *gatewayv1.HTTPRoute {
	t.Helper()
	obj, err := env.DynamicClient.Resource(httpRouteGVR).Namespace(env.Namespace).Get(env.Ctx, name, metav1.GetOptions{})
	require.NoError(t, err, "failed to get HTTPRoute %s", name)
	var route gatewayv1.HTTPRoute
	require.NoError(t, runtime.DefaultUnstructuredConverter.FromUnstructured(obj.Object, &route))
	return &route
}

// GetHTTPRouteE fetches an HTTPRoute by name, returning the error for non-existence checks.
func (env *Env) GetHTTPRouteE(t *testing.T, name string) (*gatewayv1.HTTPRoute, error) {
	t.Helper()
	obj, err := env.DynamicClient.Resource(httpRouteGVR).Namespace(env.Namespace).Get(env.Ctx, name, metav1.GetOptions{})
	if err != nil {
		return nil, err
	}
	var route gatewayv1.HTTPRoute
	if convErr := runtime.DefaultUnstructuredConverter.FromUnstructured(obj.Object, &route); convErr != nil {
		return nil, convErr
	}
	return &route, nil
}

// assertPartialFallback handles assertion types not covered by the generated
// type switch in zz_generated.go. Gateway API types live outside
// kubernetes.Interface so supportgen cannot auto-generate cases for them.
func (env *Env) assertPartialFallback(t *testing.T, name string, assertion assert.Assertable) {
	t.Helper()
	switch a := assertion.(type) {
	case assert.HTTPRouteAssertion:
		assert.AssertPartial(t, env.GetHTTPRoute(t, name), a, name)
	case *assert.HTTPRouteAssertion:
		assert.AssertPartial(t, env.GetHTTPRoute(t, name), *a, name)
	case assert.ServiceMonitorAssertion:
		assert.AssertPartial(t, env.GetServiceMonitor(t, name), a, name)
	case *assert.ServiceMonitorAssertion:
		assert.AssertPartial(t, env.GetServiceMonitor(t, name), *a, name)
	default:
		t.Fatalf("env.AssertPartial: unsupported assertion type %T", assertion)
	}
}

// assertNoneFallback handles assertion types not covered by the generated
// type switch in zz_generated.go.
func (env *Env) assertNoneFallback(t *testing.T, name string, assertion assert.Assertable) {
	t.Helper()
	switch assertion.(type) {
	case assert.HTTPRouteAssertion, *assert.HTTPRouteAssertion:
		_, err := env.GetHTTPRouteE(t, name)
		require.True(t, errors.IsNotFound(err), "HTTPRoute %q should not exist (err: %v)", name, err)
	case assert.ServiceMonitorAssertion, *assert.ServiceMonitorAssertion:
		_, err := env.GetServiceMonitorE(t, name)
		require.True(t, errors.IsNotFound(err), "ServiceMonitor %q should not exist (err: %v)", name, err)
	default:
		t.Fatalf("env.AssertNone: unsupported assertion type %T", assertion)
	}
}
