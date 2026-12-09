# Zitadel Go client

The Go client for the Zitadel API: `go.zitadel.com/zitadel/v5`. The `api`
package is the generated client for every operation of the API, with the
request and response types; `ogenx` holds the few hand-written types the
wire format needs (an ISO 8601 duration).

```go
import (
	"context"
	"fmt"

	"github.com/ogen-go/ogen/ogenerrors"

	"go.zitadel.com/zitadel/v5/api"
)

// projectSecret authenticates every request with a project secret, the
// bearer token the API's OAuth2 scheme takes. The session cookie scheme is
// skipped: it is for a browser signed in through the login.
type projectSecret string

func (s projectSecret) OAuth2(context.Context, api.OperationName) (api.OAuth2, error) {
	return api.OAuth2{Token: string(s)}, nil
}

func (projectSecret) SessionCookie(context.Context, api.OperationName) (api.SessionCookie, error) {
	return api.SessionCookie{}, ogenerrors.ErrSkipClientSecurity
}

func main() {
	// The deployment's origin; api.New puts the API's path prefix after it.
	client, err := api.New("https://zitadel.example.com", projectSecret("zps_…"))
	if err != nil {
		panic(err)
	}
	res, err := client.GetProject(context.Background(), api.GetProjectParams{ProjectID: "proj_123"})
	if err != nil {
		panic(err)
	}
	project, ok := res.(*api.ProjectDetailResponse)
	if !ok {
		panic(fmt.Sprintf("not a project: %T", res))
	}
	fmt.Println(project.Name)
}
```

Every operation answers one of its response types (`res` above): the
successful one, or an error response the API documents, which is why the
example asserts the type.

An error the API documents is a response, not an `err`: a `503` (the service
could not complete the request right now) or a `502` (the region that holds
the project did not answer) comes back with `err == nil` as the operation's
`*api.<Operation>ErrorResponseStatusCodeWithHeaders`, with the code
`unavailable`. Both are worth retrying: wait the seconds in its `RetryAfter`,
the response's `Retry-After` header, then send a read again, and a write when
repeating it is safe. The client itself never retries.

Operations on a project take its ID as `ProjectID` in their params, and the
platform's own resources have their own methods (`GetPlatformUser`,
`QueryPlatformTeams`, …). A client made by `api.New` refuses a request whose
path would hold an empty ID, such as `api.GetUserParams{UserID: "usr_1"}`
without `ProjectID`, with an error wrapping `api.ErrEmptyPathParam`, before it
is sent: sent, it would reach no operation and come back as a typed NotFound,
which reads like a resource that is gone. The same code runs as `api/example_test.go` against a
test server.

The client is generated from the OpenAPI source in
[`apps/api/api/openapi`](../../apps/api/api/openapi) by `turbo run generate
--filter=@zitadel/server`, with ogen. Do not edit the `*_gen.go` files: change the
spec and regenerate.

Versions are tagged `packages/go/v5.x.y`. The module path resolves through the
vanity host: `go get` asks `https://go.zitadel.com/zitadel/v5/...?go-get=1`, and
the hosted cloud answers every path on that host with one page whose
`go-import` meta names this module's repository and its directory,
`packages/go` ([`apps/cloud/go-import`](../../apps/cloud/go-import),
[runbook](../../docs/runbooks/cloud.md#go-import-path)).
