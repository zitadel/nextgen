package middleware

import (
	"bytes"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync/atomic"
	"testing"

	ogenmiddleware "github.com/ogen-go/ogen/middleware"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/propagation"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"

	oasapi "github.com/zitadel/nextgen/internal/api/generated"
	"github.com/zitadel/nextgen/internal/region"
)

func TestRegionForwardHopSignature(t *testing.T) {
	f := &regionForwarder{local: "N", secret: []byte("k")}
	out := httptest.NewRequest("POST", "https://x.example/api/v1/sessions/exchange?project_id=p", nil)
	hop := f.signHop(out, "203.0.113.7")

	in := httptest.NewRequest("POST", "/api/v1/sessions/exchange?project_id=p", nil)
	from, ip, ok := (&regionForwarder{local: "E", secret: []byte("k")}).verifyHop(in, hop)
	assert.True(t, ok)
	assert.Equal(t, "N", from)
	assert.Equal(t, "203.0.113.7", ip)

	_, _, ok = (&regionForwarder{local: "E", secret: []byte("other")}).verifyHop(in, hop)
	assert.False(t, ok, "a hop signed with another key is not trusted")
	other := httptest.NewRequest("POST", "/api/v1/sessions/exchange?project_id=q", nil)
	_, _, ok = (&regionForwarder{local: "E", secret: []byte("k")}).verifyHop(other, hop)
	assert.False(t, ok, "a hop is bound to its request")
}

// projectIn returns a project id homed in the region of code.
func projectIn(code string) string {
	id := []byte("01M8YXXEYM0000000000000000")
	id[10] = code[0]
	return "proj_" + string(id)
}

// regionEnv configures two regions, E and N, with a server in each, and
// forwarding on with a signing key. The server under test runs in local.
func regionEnv(t *testing.T, local string) {
	t.Setenv(region.Env, "E=aws-eu-central-1,N=aws-us-east-1")
	t.Setenv("ZITADEL_ID_REGION", local)
	t.Setenv(regionServersEnv, "fra1=E,iad1=N")
	t.Setenv(regionForwardEnv, "1")
	t.Setenv(regionForwardSecretEnv, "test-key")
	for _, env := range []string{"VERCEL_URL", "VERCEL_BRANCH_URL", "VERCEL_PROJECT_PRODUCTION_URL", vercelBypassEnv} {
		t.Setenv(env, "")
	}
	region.Reload()
	t.Cleanup(region.Reload)
}

func routeAll(readOnly ...string) func(string, *url.URL) (RegionRoute, bool) {
	return func(_ string, u *url.URL) (RegionRoute, bool) {
		for _, p := range readOnly {
			if strings.HasSuffix(u.Path, p) {
				return RegionRoute{Pattern: p, OperationID: "op", ReadOnly: true}, true
			}
		}
		return RegionRoute{Pattern: "/projects/{project_id}/claim/init", OperationID: "initClaim"}, true
	}
}

// regionServer is one region's server: the middleware in front of handler,
// behind a server span, recording spans.
type regionServer struct {
	handler  http.Handler
	exporter *tracetest.InMemoryExporter
	calls    atomic.Int32
	body     atomic.Value
}

func newRegionServer(t *testing.T, local string, origins []string, answer func(w http.ResponseWriter, r *http.Request)) *regionServer {
	t.Helper()
	regionEnv(t, local)
	exporter := tracetest.NewInMemoryExporter()
	provider := sdktrace.NewTracerProvider(sdktrace.WithSyncer(exporter))
	s := &regionServer{exporter: exporter}
	inner := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		s.calls.Add(1)
		b, _ := io.ReadAll(r.Body)
		s.body.Store(b)
		answer(w, r)
	})
	s.handler = WithServerSpan(provider)(WithRegionForward(RegionForwardConfig{
		Provider:   provider,
		Propagator: propagation.TraceContext{},
		Route:      routeAll("/query"),
		Origins:    origins,
	})(inner))
	return s
}

func (s *regionServer) serverAttrs(t *testing.T) map[attribute.Key]attribute.Value {
	t.Helper()
	for _, span := range s.exporter.GetSpans() {
		if span.SpanKind.String() == "server" {
			out := map[attribute.Key]attribute.Value{}
			for _, a := range span.Attributes {
				out[a.Key] = a.Value
			}
			return out
		}
	}
	t.Fatal("no server span")
	return nil
}

func ok(w http.ResponseWriter, _ *http.Request) {
	w.WriteHeader(http.StatusCreated)
	_, _ = io.WriteString(w, "done")
}

// A write for a project homed elsewhere runs once, in its home region, with
// the client's IP; the trace of both sides says what happened.
func TestRegionForwardOnce(t *testing.T) {
	var gotIP, gotHop string
	home := newRegionServer(t, "E", nil, func(w http.ResponseWriter, r *http.Request) {
		gotIP, gotHop = r.Header.Get("X-Forwarded-For"), r.Header.Get(hopHeader)
		ok(w, r)
	})
	homeSrv := httptest.NewServer(home.handler)
	t.Cleanup(homeSrv.Close)
	homeURL, _ := url.Parse(homeSrv.URL)

	here := newRegionServer(t, "N", []string{homeSrv.URL}, ok)
	req := httptest.NewRequest(http.MethodPost, "/api/v1/projects/"+projectIn("E")+"/claim/init", strings.NewReader(`{"a":1}`))
	req.Host = homeURL.Host
	req.Header.Set("X-Forwarded-For", "203.0.113.7")
	rec := httptest.NewRecorder()
	here.handler.ServeHTTP(rec, req)

	assert.Equal(t, http.StatusCreated, rec.Code)
	assert.Equal(t, "done", rec.Body.String())
	assert.Equal(t, "E", rec.Header().Get(ServedRegionHeader))
	assert.Equal(t, "N", rec.Header().Get(forwardedByHeader))
	assert.EqualValues(t, 0, here.calls.Load(), "not served where it landed")
	assert.EqualValues(t, 1, home.calls.Load())
	assert.Equal(t, `{"a":1}`, string(home.body.Load().([]byte)))
	assert.Equal(t, "203.0.113.7", gotIP, "the hop restores the client's IP")
	assert.Empty(t, gotHop, "the hop header does not reach the handler")

	landed := here.serverAttrs(t)
	assert.Equal(t, "forward", landed[attrRegionDecision].AsString())
	assert.Equal(t, "E", landed[attrRegionHome].AsString())
	assert.Equal(t, "path:proj", landed[attrRegionHomeSource].AsString())
	assert.Equal(t, "E", landed[attrRegionForwardedTo].AsString())
	assert.Equal(t, "/projects/{project_id}/claim/init", landed["http.route"].AsString())

	served := home.serverAttrs(t)
	assert.Equal(t, "local:hop", served[attrRegionDecision].AsString())
	assert.Equal(t, "N", served[attrRegionFrom].AsString())
	assert.True(t, served[attrRegionHopValid].AsBool())
	assert.True(t, served[attrRegionForwarded].AsBool(), "both halves say the request was forwarded")
}

// A hop is never forwarded again, even when it names a project homed
// elsewhere, and an unsigned one does not set the client's IP.
func TestRegionForwardHopNeverForwardedAgain(t *testing.T) {
	var gotIP string
	s := newRegionServer(t, "N", []string{"http://example.test"}, func(w http.ResponseWriter, r *http.Request) {
		gotIP = r.Header.Get("X-Forwarded-For")
		ok(w, r)
	})
	req := httptest.NewRequest(http.MethodPost, "http://example.test/api/v1/projects/"+projectIn("E")+"/claim/init", nil)
	req.Header.Set(hopHeader, "E;1;198.51.100.1;bad")
	req.Header.Set("X-Forwarded-For", "192.0.2.1")
	s.handler.ServeHTTP(httptest.NewRecorder(), req)

	assert.EqualValues(t, 1, s.calls.Load())
	assert.Equal(t, "192.0.2.1", gotIP)
	attrs := s.serverAttrs(t)
	assert.Equal(t, "local:invalid_hop", attrs[attrRegionDecision].AsString())
	assert.False(t, attrs[attrRegionHopValid].AsBool())
}

// Requests that stay say why, and still name the project's home region.
func TestRegionForwardStaysLocal(t *testing.T) {
	for _, tt := range []struct {
		name, method, path, origin, decision, home string
	}{
		{"read", http.MethodGet, "/api/v1/projects/" + projectIn("E"), "http://example.test", "local:read", "E"},
		{"read-only POST", http.MethodPost, "/api/v1/teams/query?project_id=" + projectIn("E"), "http://example.test", "local:read", "E"},
		{"homed here", http.MethodPost, "/api/v1/projects/" + projectIn("N") + "/claim/init", "http://example.test", "local:home", "N"},
		{"no project", http.MethodPost, "/api/v1/projects", "http://example.test", "local:no_project", ""},
		{"foreign origin", http.MethodPost, "/api/v1/projects/" + projectIn("E") + "/claim/init", "http://elsewhere.test", "local:origin", "E"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			s := newRegionServer(t, "N", []string{"http://example.test"}, ok)
			req := httptest.NewRequest(tt.method, tt.origin+tt.path, nil)
			s.handler.ServeHTTP(httptest.NewRecorder(), req)
			assert.EqualValues(t, 1, s.calls.Load())
			attrs := s.serverAttrs(t)
			assert.Equal(t, tt.decision, attrs[attrRegionDecision].AsString())
			assert.Equal(t, "N", attrs[attrRegionServed].AsString())
			assert.Equal(t, tt.home, attrs[attrRegionHome].AsString())
			assert.False(t, attrs[attrRegionForwarded].AsBool())
		})
	}
}

// A region without a server, or forwarding without a signing key, keeps the
// request where it landed.
func TestRegionForwardNoServerNoSecret(t *testing.T) {
	req := func() *http.Request {
		return httptest.NewRequest(http.MethodPost, "http://example.test/api/v1/projects/"+projectIn("E")+"/claim/init", nil)
	}
	serve := func() (string, bool) {
		exporter := tracetest.NewInMemoryExporter()
		provider := sdktrace.NewTracerProvider(sdktrace.WithSyncer(exporter))
		called := false
		h := WithServerSpan(provider)(WithRegionForward(RegionForwardConfig{
			Provider: provider, Propagator: propagation.TraceContext{}, Route: routeAll(), Origins: []string{"http://example.test"},
		})(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { called = true })))
		h.ServeHTTP(httptest.NewRecorder(), req())
		for _, a := range exporter.GetSpans()[0].Attributes {
			if a.Key == attrRegionDecision {
				return a.Value.AsString(), called
			}
		}
		return "", called
	}

	regionEnv(t, "N")
	t.Setenv(regionServersEnv, "iad1=N")
	decision, called := serve()
	assert.True(t, called)
	assert.Equal(t, "local:no_server", decision)

	regionEnv(t, "N")
	t.Setenv(regionForwardSecretEnv, "")
	decision, called = serve()
	assert.True(t, called, "without a key nothing is forwarded")
	assert.Equal(t, "local:off", decision)
}

// A hop the platform refuses before the request runs is served here; one that
// fails after the request was sent is not run a second time.
func TestRegionForwardFallback(t *testing.T) {
	t.Run("refused", func(t *testing.T) {
		refuser := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusForbidden)
		}))
		t.Cleanup(refuser.Close)
		u, _ := url.Parse(refuser.URL)
		s := newRegionServer(t, "N", []string{refuser.URL}, ok)
		req := httptest.NewRequest(http.MethodPost, "/api/v1/projects/"+projectIn("E")+"/claim/init", strings.NewReader("body"))
		req.Host = u.Host
		rec := httptest.NewRecorder()
		s.handler.ServeHTTP(rec, req)
		assert.Equal(t, http.StatusCreated, rec.Code)
		assert.EqualValues(t, 1, s.calls.Load())
		assert.Equal(t, "body", string(s.body.Load().([]byte)))
		assert.Equal(t, "N", rec.Header().Get(ServedRegionHeader))
		assert.Equal(t, "local:fallback", s.serverAttrs(t)[attrRegionDecision].AsString())
	})
	t.Run("platform error before the function", func(t *testing.T) {
		down := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set(vercelErrorHeader, "INTERNAL_FUNCTION_UNAVAILABLE")
			w.WriteHeader(http.StatusServiceUnavailable)
		}))
		t.Cleanup(down.Close)
		u, _ := url.Parse(down.URL)
		s := newRegionServer(t, "N", []string{down.URL}, ok)
		req := httptest.NewRequest(http.MethodPost, "/api/v1/projects/"+projectIn("E")+"/claim/init", strings.NewReader("body"))
		req.Host = u.Host
		rec := httptest.NewRecorder()
		s.handler.ServeHTTP(rec, req)
		assert.Equal(t, http.StatusCreated, rec.Code)
		assert.Equal(t, "local:fallback", s.serverAttrs(t)[attrRegionDecision].AsString())
	})
	t.Run("function crashed", func(t *testing.T) {
		crashed := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set(vercelErrorHeader, "FUNCTION_INVOCATION_FAILED")
			w.WriteHeader(http.StatusInternalServerError)
		}))
		t.Cleanup(crashed.Close)
		u, _ := url.Parse(crashed.URL)
		s := newRegionServer(t, "N", []string{crashed.URL}, ok)
		req := httptest.NewRequest(http.MethodPost, "/api/v1/projects/"+projectIn("E")+"/claim/init", strings.NewReader("body"))
		req.Host = u.Host
		rec := httptest.NewRecorder()
		s.handler.ServeHTTP(rec, req)
		assert.Equal(t, http.StatusInternalServerError, rec.Code, "a function that started may have written")
		assert.EqualValues(t, 0, s.calls.Load())
	})
	t.Run("failed after sent", func(t *testing.T) {
		ln, err := net.Listen("tcp", "127.0.0.1:0")
		require.NoError(t, err)
		t.Cleanup(func() { _ = ln.Close() })
		go func() {
			for {
				c, err := ln.Accept()
				if err != nil {
					return
				}
				buf := make([]byte, 4096)
				_, _ = c.Read(buf) // the request arrived; the server dies
				_ = c.Close()
			}
		}()
		s := newRegionServer(t, "N", []string{"http://" + ln.Addr().String()}, ok)
		req := httptest.NewRequest(http.MethodPost, "/api/v1/projects/"+projectIn("E")+"/claim/init", strings.NewReader("body"))
		req.Host = ln.Addr().String()
		rec := httptest.NewRecorder()
		s.handler.ServeHTTP(rec, req)
		assert.Equal(t, http.StatusBadGateway, rec.Code)
		assert.EqualValues(t, 0, s.calls.Load(), "a write that may have run is not run again")
		assert.Equal(t, "failed", s.serverAttrs(t)[attrRegionDecision].AsString())
	})
}

// A body too large to replay is served here, whole.
func TestRegionForwardLargeBody(t *testing.T) {
	s := newRegionServer(t, "N", []string{"http://example.test"}, ok)
	big := bytes.Repeat([]byte("x"), maxForwardBody+10)
	req := httptest.NewRequest(http.MethodPost, "http://example.test/api/v1/projects/"+projectIn("E")+"/claim/init", io.NopCloser(bytes.NewReader(big)))
	req.ContentLength = -1 // unknown, as with a chunked body
	s.handler.ServeHTTP(httptest.NewRecorder(), req)
	assert.EqualValues(t, 1, s.calls.Load())
	assert.Len(t, s.body.Load().([]byte), len(big))
	assert.Equal(t, "local:body", s.serverAttrs(t)[attrRegionDecision].AsString())
}

func TestRegionForwardTargetsStayInTheSuperRegion(t *testing.T) {
	t.Setenv(region.Env, "E=aws-eu-central-1,K=aws-eu-west-2,D=aws-eu-west-1,N=aws-us-east-1,A=aws-ap-southeast-1,J=aws-ap-southeast-3")
	t.Setenv(region.SuperEnv, "eu=E+K+D,us=N,ap=A+J")
	t.Setenv("VERCEL_REGION", "sin1")
	t.Setenv(regionServersEnv, "fra1=E,lhr1=K,dub1=D,iad1=N,sin1=A,sin1=J")
	region.Reload()
	t.Cleanup(region.Reload)

	f := &regionForwarder{local: "A", localCodes: localRegionCodes("A"), servers: regionServerCodes()}
	assert.Equal(t, []string{"A", "J"}, f.localCodes)
	assert.Equal(t, []string{"E", "K", "D"}, f.targets("E"), "home first, then its siblings")
	assert.Equal(t, []string{"N"}, f.targets("N"))
	assert.Empty(t, f.targets("J"), "Jakarta is served by sin1 itself")
	assert.True(t, f.nearHome("J"), "a read inside the super region stays")
	assert.False(t, f.nearHome("E"), "a read of EU data in Singapore is forwarded")

	lhr := &regionForwarder{local: "K", localCodes: []string{"K"}, servers: f.servers}
	assert.Equal(t, []string{"E"}, lhr.targets("E"), "past its own region a sibling serves the request itself")
}

// credentialHandler stands for the API behind the middleware: it
// authenticates the request to a credential of project, which names the
// home region, then runs ogen's middleware chain with
// [ForwardByCredential] and, unless that forwarded the request, answers
// "local". A forwarded request's error is answered as the API's error
// handler does.
func credentialHandler(project string) func(w http.ResponseWriter, r *http.Request) {
	return func(w http.ResponseWriter, r *http.Request) {
		MarkHomeRegion(r.Context(), project, "credential")
		_, err := ForwardByCredential()(ogenmiddleware.Request{Context: r.Context(), Raw: r}, func(ogenmiddleware.Request) (ogenmiddleware.Response, error) {
			w.WriteHeader(http.StatusOK)
			_, _ = io.WriteString(w, "local")
			return ogenmiddleware.Response{}, nil
		})
		var forwarded *RegionForwardedError
		if errors.As(err, &forwarded) {
			w.WriteHeader(forwarded.Status)
			_, _ = io.WriteString(w, "dropped")
		}
	}
}

// A request that names no project goes to the home region its credential
// names, as one that names it would: a read outside that region's super
// region and a write, with its body. Homed here, or a read inside the super
// region, it stays.
func TestRegionForwardByCredential(t *testing.T) {
	for _, tt := range []struct {
		name, method, body, project, decision string
		forwarded                             bool
	}{
		{"read from the other super region", http.MethodGet, "", projectIn("E"), "forward", true},
		{"write", http.MethodPost, `{"a":1}`, projectIn("E"), "forward", true},
		{"homed here", http.MethodGet, "", projectIn("N"), "local:home", false},
		{"read inside the super region", http.MethodGet, "", projectIn("H"), "local:read", false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Setenv(region.SuperEnv, "eu=E,us=N+H")
			t.Setenv(region.Env, "E=aws-eu-central-1,N=aws-us-east-1,H=aws-us-east-2")
			home := newRegionServer(t, "E", nil, credentialHandler(tt.project))
			t.Setenv(region.Env, "E=aws-eu-central-1,N=aws-us-east-1,H=aws-us-east-2")
			region.Reload()
			homeSrv := httptest.NewServer(home.handler)
			t.Cleanup(homeSrv.Close)
			homeURL, _ := url.Parse(homeSrv.URL)

			here := newRegionServer(t, "N", []string{homeSrv.URL}, credentialHandler(tt.project))
			t.Setenv(region.Env, "E=aws-eu-central-1,N=aws-us-east-1,H=aws-us-east-2")
			region.Reload()
			var body io.Reader
			if tt.body != "" {
				body = strings.NewReader(tt.body)
			}
			req := httptest.NewRequest(tt.method, "/api/v1/users/me", body)
			req.Host = homeURL.Host
			rec := httptest.NewRecorder()
			here.handler.ServeHTTP(rec, req)

			assert.Equal(t, http.StatusOK, rec.Code)
			attrs := here.serverAttrs(t)
			assert.Equal(t, tt.decision, attrs[attrRegionDecision].AsString())
			assert.Equal(t, "credential", attrs[attrRegionHomeSource].AsString())
			if !tt.forwarded {
				assert.Equal(t, "local", rec.Body.String())
				assert.EqualValues(t, 0, home.calls.Load())
				return
			}
			assert.Equal(t, "local", rec.Body.String(), "the home server's answer, and nothing of the local one")
			assert.Equal(t, "E", rec.Header().Get(ServedRegionHeader))
			assert.EqualValues(t, 1, home.calls.Load())
			if tt.body != "" {
				assert.Equal(t, tt.body, string(home.body.Load().([]byte)))
			}
			assert.True(t, attrs[attrRegionForwarded].AsBool())
			assert.Equal(t, "E", attrs[attrRegionForwardedTo].AsString())
			assert.Equal(t, "local:hop", home.serverAttrs(t)[attrRegionDecision].AsString())
		})
	}
}

// bodyHandler is [credentialHandler] for an operation whose decoded body
// names the home region: ogen hands the body to the middleware chain. An
// empty credential project stands for a request without a credential.
func bodyHandler(credential string, body any) func(w http.ResponseWriter, r *http.Request) {
	return func(w http.ResponseWriter, r *http.Request) {
		MarkHomeRegion(r.Context(), credential, "credential")
		_, err := ForwardByCredential()(ogenmiddleware.Request{Context: r.Context(), Raw: r, Body: body}, func(ogenmiddleware.Request) (ogenmiddleware.Response, error) {
			w.WriteHeader(http.StatusOK)
			_, _ = io.WriteString(w, "local")
			return ogenmiddleware.Response{}, nil
		})
		var forwarded *RegionForwardedError
		if errors.As(err, &forwarded) {
			w.WriteHeader(forwarded.Status)
			_, _ = io.WriteString(w, "dropped")
		}
	}
}

// A sign-in flow goes to the region of the project its body names, and a
// project is created in the region its body names (the primary one when it
// names none), whatever region the credential's project is homed in.
func TestRegionForwardByBody(t *testing.T) {
	for _, tt := range []struct {
		name, credential, decision, source string
		body                               any
		forwarded                          bool
	}{
		{"flow of a project homed elsewhere", "", "forward", "body:project_id",
			&oasapi.CreateFlowRequest{ProjectID: oasapi.ProjectID(projectIn("E"))}, true},
		{"flow of a project homed here", "", "local:home", "body:project_id",
			&oasapi.CreateFlowRequest{ProjectID: oasapi.ProjectID(projectIn("N"))}, false},
		{"project goes to the primary region", projectIn("N"), "forward", "global_writes",
			&oasapi.CreateProjectRequest{Name: "p"}, true},
		{"project homed here still goes to the primary region", projectIn("N"), "forward", "global_writes",
			&oasapi.CreateProjectRequest{Name: "p", HomeRegion: oasapi.NewOptString("aws-us-east-1")}, true},
		{"unknown region goes to the primary region to be refused", "", "forward", "global_writes",
			&oasapi.CreateProjectRequest{Name: "p", HomeRegion: oasapi.NewOptString("mars-1")}, true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			regions := "E=aws-eu-central-1,N=aws-us-east-1,H=aws-us-east-2"
			t.Setenv(region.SuperEnv, "eu=E,us=N+H")
			t.Setenv(region.Env, regions)
			home := newRegionServer(t, "E", nil, bodyHandler(tt.credential, tt.body))
			t.Setenv(region.Env, regions)
			region.Reload()
			homeSrv := httptest.NewServer(home.handler)
			t.Cleanup(homeSrv.Close)
			homeURL, _ := url.Parse(homeSrv.URL)

			here := newRegionServer(t, "N", []string{homeSrv.URL}, bodyHandler(tt.credential, tt.body))
			t.Setenv(region.Env, regions)
			region.Reload()
			req := httptest.NewRequest(http.MethodPost, "/api/v1/flows", strings.NewReader(`{"a":1}`))
			req.Host = homeURL.Host
			rec := httptest.NewRecorder()
			here.handler.ServeHTTP(rec, req)

			assert.Equal(t, http.StatusOK, rec.Code)
			attrs := here.serverAttrs(t)
			assert.Equal(t, tt.decision, attrs[attrRegionDecision].AsString())
			if tt.source != "" {
				assert.Equal(t, tt.source, attrs[attrRegionHomeSource].AsString())
			}
			assert.Equal(t, "local", rec.Body.String())
			if !tt.forwarded {
				assert.EqualValues(t, 0, home.calls.Load())
				return
			}
			assert.Equal(t, "E", rec.Header().Get(ServedRegionHeader))
			assert.EqualValues(t, 1, home.calls.Load())
			assert.Equal(t, `{"a":1}`, string(home.body.Load().([]byte)))
		})
	}
}
