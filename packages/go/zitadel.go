// Package zitadel is Zitadel as a person who signed in to it calls it: who
// they are, their teams and projects, and the code that runs when they sign
// up.
//
// It covers the people, teams and projects of Zitadel itself, the ones the
// console shows. The users of your own app live inside one of those projects:
// Client.Signup sets what they are asked for when they sign up to it,
// Client.SignIn signs them in from a login page of your own, and Client.Audit
// says who did what. Package api is the client for every operation.
package zitadel

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sync/atomic"

	"github.com/ogen-go/ogen/ogenerrors"

	"go.zitadel.com/zitadel/v5/api"
)

// Person is the person who is signed in.
type Person struct {
	ID string
	// Name is what to call them: their display name, else what they sign in
	// with, such as their email address. It is never empty.
	Name string
}

// Team is a team the person is on.
type Team struct {
	ID   string
	Name string
	// Role is the person's role on the team, "admin", "editor" or "viewer",
	// empty while they hold none. An admin gives the team its projects,
	// members and roles.
	Role string
}

// Project is a project a team owns.
type Project struct {
	ID   string
	Name string
}

// NewTeam is a team to create.
type NewTeam struct {
	Name string
	// OnlyIfNone creates the team only when the person was never on one, and
	// is refused with CodeTeamNotFirst otherwise. OnSignup sets it for you.
	OnlyIfNone bool
}

// NewProject is a project to create.
type NewProject struct {
	Name string
	// Team owns the project. The person must be an admin of it.
	Team Team
}

// CodeTeamNotFirst is the Error code for a first team asked for by a person
// who was on a team before.
const CodeTeamNotFirst = "team.not_first"

// Error is a refusal by the server.
type Error struct {
	// Code says which refusal it is, such as "auth.permission_denied".
	Code    string `json:"code"`
	Message string `json:"message"`
}

func (e *Error) Error() string { return e.Code + ": " + e.Message }

// Client calls Zitadel as the signed-in person. A method the server refuses
// returns an *Error.
type Client struct {
	Teams    *Teams
	Projects *Projects
	Signup   *SignupSettings
	Audit    *Audit
	api      *api.Client
}

// New connects to the Zitadel server at url, such as
// "https://auth.example.com", as the person token was issued for: their
// access token or one of their personal access tokens. For SignIn, Signup
// and Audit it may be the project secret, on your server only.
func New(url, token string) (*Client, error) {
	client, err := api.New(url, personToken(token))
	if err != nil {
		return nil, err
	}
	return &Client{Teams: &Teams{api: client}, Projects: &Projects{api: client}, Signup: &SignupSettings{api: client}, Audit: &Audit{api: client}, api: client}, nil
}

type personToken string

func (t personToken) OAuth2(context.Context, api.OperationName) (api.OAuth2, error) {
	return api.OAuth2{Token: string(t)}, nil
}

func (personToken) SessionCookie(context.Context, api.OperationName) (api.SessionCookie, error) {
	return api.SessionCookie{}, ogenerrors.ErrSkipClientSecurity
}

// Me reads who is signed in.
func (c *Client) Me(ctx context.Context) (*Person, error) {
	res, err := c.api.GetMyPlatformUser(ctx)
	me, err := answer[*api.User](res, err)
	if err != nil {
		return nil, err
	}
	name := me.Display.Or("")
	if name == "" {
		name = me.Identifier.Or(string(me.ID))
	}
	return &Person{ID: string(me.ID), Name: name}, nil
}

// Teams are the person's teams.
type Teams struct {
	api       *api.Client
	signingUp bool
	signedUp  atomic.Bool
}

// List lists the teams the person is on, ordered by name.
func (t *Teams) List(ctx context.Context) ([]Team, error) {
	var teams []Team
	params := api.ListMyPlatformTeamsParams{Limit: api.NewOptLimit(100)}
	for {
		res, err := t.api.ListMyPlatformTeams(ctx, params)
		headers, err := answer[*api.ListUserTeamsResponseHeaders](res, err)
		if err != nil {
			return nil, err
		}
		page := headers.Response
		for _, team := range page.Teams {
			teams = append(teams, Team{ID: string(team.ID), Name: team.Name, Role: string(team.Role.Or(""))})
		}
		next := page.NextPageToken.Or("")
		if next == "" {
			return teams, nil
		}
		params.PageToken = api.NewOptPageToken(next)
	}
}

// Create creates a team. The person becomes its first member and its admin.
func (t *Teams) Create(ctx context.Context, team NewTeam) (Team, error) {
	first := t.signingUp && !t.signedUp.Load()
	res, err := t.api.CreatePlatformTeam(ctx, &api.CreateTeamRequest{
		Name:       team.Name,
		OnlyIfNone: api.NewOptBool(team.OnlyIfNone || first),
	})
	created, err := answer[*api.TeamResponse](res, err)
	if err != nil {
		return Team{}, err
	}
	t.signedUp.Store(true)
	return Team{ID: string(created.ID), Name: created.Name, Role: "admin"}, nil
}

// Projects are the projects of the person's teams.
type Projects struct {
	api *api.Client
}

// Create creates a project that a team owns.
func (p *Projects) Create(ctx context.Context, project NewProject) (Project, error) {
	res, err := p.api.CreateProject(ctx, &api.CreateProjectRequest{
		Name:   project.Name,
		TeamID: api.NewOptTeamID(api.TeamID(project.Team.ID)),
	})
	created, err := answer[*api.CreateProjectResponse](res, err)
	if err != nil {
		return Project{}, err
	}
	return Project{ID: created.ID, Name: created.Name}, nil
}

// Signup is a person signing up, and Zitadel called as them.
type Signup struct {
	Person Person
	*Client
}

// OnSignup says what happens when a person signs up. Call the function it
// returns after every sign-in: it runs handler for a person who was never on a
// team, and does nothing for anyone else.
//
// It is safe to call twice, in two requests at once or after a failure of the
// caller. The server lets only one first team through, so create the person's
// team first: when another run was faster, Create returns an error, handler
// returns it, and the function returns nil.
//
// What handler did before it failed stays. A person whose team was made has
// signed up, so a later step that failed is not run again.
func OnSignup(handler func(ctx context.Context, s *Signup) error) func(ctx context.Context, c *Client) error {
	return func(ctx context.Context, c *Client) error {
		teams, err := c.Teams.List(ctx)
		if err != nil || len(teams) > 0 {
			return err
		}
		person, err := c.Me(ctx)
		if err != nil {
			return err
		}
		client := &Client{Teams: &Teams{api: c.api, signingUp: true}, Projects: c.Projects, Signup: c.Signup, Audit: c.Audit, api: c.api}
		err = handler(ctx, &Signup{Person: *person, Client: client})
		if refused, ok := errors.AsType[*Error](err); ok && refused.Code == CodeTeamNotFirst {
			return nil
		}
		return err
	}
}

// answer is an operation's successful response, or the *Error it was refused
// with.
func answer[T any](res any, err error) (ok T, _ error) {
	if err != nil {
		if status, is := errors.AsType[*api.ErrorDetailsStatusCode](err); is {
			res = &status.Response
		} else {
			return ok, err
		}
	}
	if ok, is := res.(T); is {
		return ok, nil
	}
	refused := &Error{}
	body, err := json.Marshal(res)
	if err == nil {
		err = json.Unmarshal(body, refused)
	}
	if err != nil || refused.Code == "" {
		return ok, fmt.Errorf("zitadel: unexpected answer %T", res)
	}
	return ok, refused
}
