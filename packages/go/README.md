# Zitadel Go client

The Go client for the Zitadel API: `go.zitadel.com/zitadel/v5`. The root
package `zitadel` is Zitadel as a person signed in to it calls it. The `api`
package is the generated client for every operation of the API, with the
request and response types; `ogenx` holds the few hand-written types the
wire format needs (an ISO 8601 duration).

## When someone signs up

This is for the people of Zitadel itself: those who have teams and projects, as
in its console. The users of your own app live inside one of those projects, and
can't sign up this way.

`zitadel.OnSignup` holds what a new person starts with. It returns a function to
call after every sign-in: it runs your code for a person who was never on a
team, once, however many requests they send at once, and does nothing for
anyone else.

```go
import "go.zitadel.com/zitadel/v5"

var welcome = zitadel.OnSignup(func(ctx context.Context, s *zitadel.Signup) error {
	team, err := s.Teams.Create(ctx, zitadel.NewTeam{Name: s.Person.Name + "'s team"})
	if err != nil {
		return err
	}
	_, err = s.Projects.Create(ctx, zitadel.NewProject{Name: "My first project", Team: team})
	return err
})

// After every sign-in, with the person's access token:
func afterSignIn(ctx context.Context, token string) error {
	client, err := zitadel.New("https://zitadel.example.com", token)
	if err != nil {
		return err
	}
	return welcome(ctx, client)
}
```

Create the person's team first: it is what lets only one run through. For every
other request, and for anyone who signed up before, `welcome` returns nil without
waiting. If your code fails after the team is made, `welcome` returns the error
and is not run for that person again, so let them create what is missing.

Whoever creates a team is its admin. `Person.Name` is never empty. The token
needs the scopes `user.read`, `team.read`, `team.write` and `project.write`.

## What sign-up asks for

`Client.Signup` changes what people are asked for when they sign up to a
project, and its password rules. The project is one of your own, whose app has
users, or any other you are an admin of. The change is live when `Update`
returns: the sign-up form shows the new field at once, and nothing has to be
restarted.

```go
client, err := zitadel.New("https://zitadel.example.com", token)
if err != nil {
	return err
}
project := zitadel.Project{ID: "proj_123"}

err = client.Signup.Update(ctx, project, zitadel.SignupRules{
	Ask:      map[string]*zitadel.SignupField{"company_name": {Type: "string", Required: true}},
	Password: zitadel.PasswordRules{MinLength: 12},
})
if err != nil {
	return err
}

rules, err := client.Signup.Get(ctx, project)
```

A `SignupField` has:

| Field | Meaning |
| --- | --- |
| `Type` | `"string"`, `"number"`, `"integer"` or `"boolean"` |
| `Title` | The label on the form. Empty, it is made from the name: "Company name" |
| `Required` | Whether nobody can sign up without it |
| `Enum` | The values to choose from, such as `[]any{"1-10", "11-50"}` |
| `Format` | A stricter text: `"email"`, `"uri"` or `"date"` |

Only what you name changes. A field you name is replaced as a whole, and `nil`
stops asking for it, also when nobody was asked. What people sign in with, such
as `email`, can't be taken away. Fields inside an object, such as
`address.city`, change with `zitadel deploy`. `Get` returns every other field
the form asks for, the ones a new project starts with included. Answers are
stored on the user under the field's name, and stay when you stop asking. People
who signed up before are not asked again.

`PasswordRules` has `MinLength`, and `HistoryDepth`: how many of the person's
last passwords a new one can't repeat. In an update, 0 leaves a rule as it is.

A refused call returns a `*zitadel.Error`, whose `Code` says why, such as
`auth.permission_denied`, and leaves what is live as it was. When someone else
changes the project at the same time, `Update` starts over on top of their
change, so both stay, and for the same field the later one does. After three
tries it gives up with `dep.conflict`.

`token` is an access token of an admin of the project, or the project secret. An
access token needs the scopes `deployment.read`, `schema.read` and `policy.read`,
and to change something `release.write`, `deployment.write`, and `schema.write`
for fields or `policy.write` for the password.

The project needs a first `zitadel deploy`, with one user schema. When its configuration is kept as
files in `.zitadel/`, change the files instead: the next `zitadel deploy` puts
back what they say.

## Your own login page

`<ZitadelLogin/>` is a finished login for the browser. To draw the page yourself,
call `Client.SignIn` on your server with what the person typed. It checks the
password and the project's rules, and answers with a session or with what is
still missing.

```go
client, err := zitadel.New("https://zitadel.example.com", projectSecret)
if err != nil {
	return err
}
project := zitadel.Project{ID: "proj_123"}

result, err := client.SignIn(ctx, project, zitadel.SignInInput{
	Origin:     "https://shop.example.com", // where your login page runs
	Identifier: email,
	Password:   password,
})
if err != nil {
	return err
}
if result.SessionToken != "" {
	// result.UserID says who signed in
	setSessionCookie(w, result.SessionToken) // HttpOnly, and Secure over https
}
```

[Sessions](https://preview.zitadel.com/docs/reference/api/sessions) shows how to read
and end the session later.

`SessionToken` is empty when the project asks for more, such as a second factor.
Then `Actions` lists what the person can do, and any one of them is enough. Send
the answer with the `Attempt` of the last result, until there is a session:

```go
next, err := client.SignIn(ctx, project, zitadel.SignInInput{Origin: origin, Attempt: result.Attempt, Passkey: passkey})
```

| `Type` of an action | What your page does |
| --- | --- |
| `password` | Asks for the password, and for the identifier when the action has an `identifier` |
| `passkey` | Asks for a passkey: `navigator.credentials.get({ publicKey: PublicKeyCredential.parseRequestOptionsFromJSON(options) })` |
| `passkey_register` | Sets up a new passkey: `navigator.credentials.create({ publicKey: PublicKeyCredential.parseCreationOptionsFromJSON(options) })` |

Send `Actions` to the page as JSON: it gets `type`, `options` and `identifier`. `Passkey` in
your call is what the browser returned, the JSON of `credential.toJSON()`. To
sign in with a passkey alone, start with only an `Origin`: the `passkey` action
has the `Options`. Passkeys work on `localhost` and over HTTPS.

A refused call returns a `*zitadel.Error`, whose `Code` says why. A wrong password
and an unknown person are both `sign_in.refused`, so your page can't tell
strangers who has an account. Keep `Attempt` on your server or in an `HttpOnly`
cookie.

Send `VisitorIP` and `VisitorUserAgent` along, so that the project's events show
the person's address and browser instead of your server's.

`Origin` has to be one of the project's origins: `zitadel origin add` adds one.
The project secret stays on your server. The project needs a first `zitadel deploy`. For providers such as Google,
use `<ZitadelLogin/>` or the
[sign-in calls](https://preview.zitadel.com/docs/reference/api/sign-in).

## Who did what

`Client.Audit` says who changed what in a project and which way they came in, newest
first, and what someone tried and was refused. Sign-ins aren't in it: the project's
[events](https://preview.zitadel.com/docs/reference/api/events) hold those.

```go
client, err := zitadel.New("https://zitadel.example.com", token)
if err != nil {
	return err
}
project := zitadel.Project{ID: "proj_123"}

entries, err := client.Audit.List(ctx, project, 20)
if err != nil {
	return err
}
for _, entry := range entries {
	did := "did"
	if entry.Denied {
		did = "was refused"
	}
	// user_123 did project.updated via console
	// user_456 was refused updateProject via mcp
	fmt.Println(entry.Who, did, entry.Action, "via", entry.Via)
}
```

| Field | Meaning |
| --- | --- |
| `At` | When, as a `time.Time` |
| `Who` | The id of the user. Empty when nobody was signed in, as with the project secret |
| `Via` | `"console"`, `"cli"`, `"mcp"` for an agent, or `"api"` for any other call, this SDK's included. Empty for what Zitadel did on its own |
| `Action` | What happened, such as `project.updated` ([every type](https://preview.zitadel.com/docs/reference/api/event-webhooks)). When `Denied`, the operation that was tried, such as `updateProject` |
| `Target` | What it happened to: its `Type`, such as `project`, and its `ID`. Both are empty when it is about nothing in particular |
| `Denied` | `true` when the person wasn't allowed to. Then nothing changed |

What a person may do is the same whichever way they come in, and so is the error
when they may not: its `Code` is `auth.permission_denied`. A project they may not
even know about answers as if it didn't exist, `Audit.List` with `evt.not_found`,
and that try is not in its log.

The last argument is how many entries to read at most, any number. A project no team owns yet
answers with an empty list. A refused try shows up within a few seconds, and can be
missing when the server is overloaded. `cli` is the CLI's own word, which nothing
checks.

`token` needs the scope `events.read`, and is refused with `auth.scope_insufficient`
without it. It may also be the project secret, on your server only.

## Every operation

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
successful one, or the error response for an HTTP status code the operation
documents, such as `GetProjectNotFound`, which is why the example asserts the
type. Each error response holds the errors that status can carry, told apart by
their code. A status the operation does not document comes back as `err`, an
`*api.ErrorDetailsStatusCode` with the status and the error body. The same
code runs as `api/example_test.go` against a test server.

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
