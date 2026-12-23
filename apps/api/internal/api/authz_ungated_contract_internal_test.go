package api

import (
	"context"
	"errors"
	"maps"
	"slices"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"

	api "github.com/zitadel/nextgen/internal/api/generated"
	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/service"
)

// The operations that ask no gate, each in exactly one class
// (TestGateContractCoversEveryOperation). The runtime plane and self-service
// confine a caller by something other than a grant, so each has a test of
// that confinement; the other classes keep a reason only.

// runtimeRow is an operation of the runtime plane: a project secret acting on
// its own project's attempts and sessions, with no grant asked.
type runtimeRow struct {
	op string
	// browser marks an operation the login page calls as well, with no
	// credential: its origin and its cookie confine it (ADR 104 §2,
	// TestBrowserSignIn).
	browser bool
	// adjust fills what the zero request needs to get to the service.
	adjust func(*testing.T, opArgs)
	// serve wires the service the request reaches, recording the project it
	// is asked for into asked, when that is not the recording auth attempt
	// service.
	serve func(f *gateFixture, asked *[]string)
}

var runtimePlaneOperations = []runtimeRow{
	{op: "CreateAuthAttempt"},
	{op: "GetAuthAttempt"},
	{op: "CreateAuthAttemptChallenge", adjust: func(t *testing.T, a opArgs) {
		argOf[api.IssueChallengeRequest](t, a).Method = api.ChallengeMethodIdentifier
	}},
	{op: "VerifyAuthAttemptChallenge", adjust: func(t *testing.T, a opArgs) {
		argOf[api.VerifyChallengeRequest](t, a).OneOf = api.NewIdentifierProofVerifyChallengeRequestSum(api.IdentifierProof{LoginName: "alice"})
	}},
	{op: "CreateAuthAttemptHandoff"},
	{op: "CreateSignIn", browser: true, adjust: func(t *testing.T, a opArgs) {
		argOf[api.CreateSignInRequest](t, a).Origin = api.NewOptAppOrigin("https://app.example.com")
	}, serve: serveSignIns},
	{op: "VerifySignIn", browser: true, adjust: func(t *testing.T, a opArgs) {
		argOf[api.VerifySignInRequest](t, a).Origin = api.NewOptAppOrigin("https://app.example.com")
	}, serve: serveSignIns},
	{op: "CreateSignUp", browser: true, adjust: func(t *testing.T, a opArgs) {
		argOf[api.CreateSignUpRequest](t, a).Origin = api.NewOptAppOrigin("https://app.example.com")
	}, serve: serveSignIns},
	{op: "CreateSession", serve: func(f *gateFixture, asked *[]string) {
		f.sessions.EXPECT().Create(gomock.Any(), gomock.Any()).DoAndReturn(func(_ context.Context, in service.CreateSessionInput) (*domain.Session, error) {
			*asked = append(*asked, in.ProjectID)
			return nil, errReachedService
		})
	}},
	{op: "ExchangeHandoff", serve: func(f *gateFixture, asked *[]string) {
		f.sessions.EXPECT().Exchange(gomock.Any(), gomock.Any()).DoAndReturn(func(_ context.Context, in service.ExchangeInput) (*domain.Session, error) {
			*asked = append(*asked, in.ProjectID)
			return nil, errReachedService
		})
	}},
}

// selfServiceOperations are the session cookie acting on itself or its own
// user (requireSelf), with no grant asked. A person's own reads
// (personOwnOperations) take a token issued for the person as well. Each takes
// project_id, and a session or a token of another project is refused before
// anything is looked up.
//
// Open decision, without a test: after DeactivateUser, the user's session
// still answers 200 on GET and PATCH /users/me, GET /sessions/me and
// GET /users/me/passkeys, while GET /users/me/projects answers 401 and the
// management paths 404 (seen with a probe on SQLite). Whether self-service
// should end with the user is undecided.
var selfServiceOperations = []string{
	"DeleteMyIdentityLink",
	"DeleteMyPasskey",
	"CreateMyPasskeyRegistration",
	"CompleteMyPasskeyRegistration",
	"UpdateMyPasskey",
	"GetMySession",
	"GetMySessionCsrfToken",
	"RevokeMySession",
	"GetMyUser",
	"UpdateMyUser",
	"GetMyUserSchema",
	"GetMyPasswordState",
	"ListMyIdentityLinks",
	"ListMyPasskeys",
	"ListMyConsents",
	"RevokeMyConsent",
	"RevokeMyConsents",
	"ListMyTeams",
	"ListMySessions",
	// Also asks the platform admin question, pinned with its exact params
	// by TestListMyProjects_PlatformAdmin; a "no" still lists the caller's
	// own projects.
	"ListMyProjects",
}

// The classes that keep a reason only.
const (
	classPublic = "public"
	// classPublicOrPerson takes no credential or a person's token, which
	// decides what the operation does for them (personOrNobodyOperations).
	classPublicOrPerson  = "public or a person's"
	classTokenCredential = "token credential"
	classNotImplemented  = "not implemented"
	classOwnCredentials  = "own credentials"
	// classPlatformAdmin asks whether the caller is a platform admin
	// (requirePlatformAdmin), not a role on a project; TestPlatformAdminsThroughTheAPI
	// pins it.
	classPlatformAdmin = "platform admin"
)

type reasonOnly struct{ class, reason string }

var reasonOnlyOperations = map[string]reasonOnly{
	"GetLive":               {classPublic, "health probe"},
	"GetReady":              {classPublic, "health probe"},
	"CreateFlow":            {classPublic, "the login flow engine a browser drives before anyone signs in"},
	"GetFlowStep":           {classPublic, "the login flow engine a browser drives before anyone signs in"},
	"SubmitFlowStep":        {classPublic, "the login flow engine a browser drives before anyone signs in"},
	"CreateProject":         {classPublicOrPerson, "anonymous bootstrap, which the claim flow gives an owner; a person's token makes their personal team the owner at once (ADR 094 §5)"},
	"GetProjectClaimWindow": {classPublic, "tells a claim link's holder whether it expired"},

	"AcceptInvitation":     {classTokenCredential, "the invitation token is the credential"},
	"LookupInvitation":     {classTokenCredential, "the invitation token is the credential"},
	"RejectInvitation":     {classTokenCredential, "the invitation token is the credential"},
	"CompleteProjectClaim": {classTokenCredential, "the claim challenge and the platform session are the credential (verifyClaimSession)"},

	"CreateMyPersonalAccessToken": {classOwnCredentials, "a Console session creates a PAT for its own person; the session is the authorization (ADR 095 §5)"},
	"ListMyPersonalAccessTokens":  {classOwnCredentials, "a person lists their own PATs with any credential of theirs (ADR 095 §5)"},
	"RevokeMyPersonalAccessToken": {classOwnCredentials, "a person revokes their own PATs with any credential of theirs (ADR 095 §5)"},

	"ListPlatformAdmins":  {classPlatformAdmin, "only a platform admin lists the platform admins (ADR 098 §3)"},
	"CreatePlatformAdmin": {classPlatformAdmin, "only a platform admin, from their own console session signed in within 15 minutes, makes another (ADR 098 §3)"},
	"DeletePlatformAdmin": {classPlatformAdmin, "only a platform admin, from their own console session signed in within 15 minutes, ends one (ADR 098 §3)"},

	"PublishApplication": {classNotImplemented, "answers 501"},
	"GetApplication":     {classNotImplemented, "answers 501"},
}

// ungatedClasses maps each ungated operation to the classes it is listed in.
func ungatedClasses() map[string][]string {
	classes := map[string][]string{}
	for _, row := range runtimePlaneOperations {
		classes[row.op] = append(classes[row.op], "runtime plane")
	}
	for _, op := range selfServiceOperations {
		classes[op] = append(classes[op], "self-service")
	}
	for op, entry := range reasonOnlyOperations {
		classes[op] = append(classes[op], entry.class)
	}
	return classes
}

// recordingSignIns records the project each sign-in method is asked for.
type recordingSignIns struct{ asked *[]string }

func (s recordingSignIns) Start(_ context.Context, in service.SignInInput) (*service.SignInResult, error) {
	*s.asked = append(*s.asked, in.ProjectID)
	return nil, errReachedService
}

func (s recordingSignIns) Verify(_ context.Context, _ string, in service.SignInInput) (*service.SignInResult, error) {
	*s.asked = append(*s.asked, in.ProjectID)
	return nil, errReachedService
}

func (s recordingSignIns) SignUp(_ context.Context, in service.SignUpInput) (*service.SignInResult, error) {
	*s.asked = append(*s.asked, in.ProjectID)
	return nil, errReachedService
}

func serveSignIns(f *gateFixture, asked *[]string) {
	f.handler.WithSignInService(recordingSignIns{asked})
}

// recordingAuthAttempts records the project each auth attempt method is asked
// for and stops the request there. Any other method panics.
type recordingAuthAttempts struct {
	service.AuthAttemptService
	projects []string
}

func (s *recordingAuthAttempts) Create(_ context.Context, in service.CreateAuthAttemptInput) (*domain.AuthAttempt, error) {
	s.projects = append(s.projects, in.ProjectID)
	return nil, errReachedService
}

func (s *recordingAuthAttempts) GetByID(_ context.Context, projectID, _ string) (*domain.AuthAttempt, error) {
	s.projects = append(s.projects, projectID)
	return nil, errReachedService
}

func (s *recordingAuthAttempts) IssueChallenge(_ context.Context, in service.IssueChallengeInput) (*domain.AuthAttempt, error) {
	s.projects = append(s.projects, in.ProjectID)
	return nil, errReachedService
}

func (s *recordingAuthAttempts) VerifyProof(_ context.Context, in service.VerifyProofInput) (*domain.AuthAttempt, error) {
	s.projects = append(s.projects, in.ProjectID)
	return nil, errReachedService
}

func (s *recordingAuthAttempts) Handoff(_ context.Context, in service.HandoffInput) (*domain.AuthAttempt, error) {
	s.projects = append(s.projects, in.ProjectID)
	return nil, errReachedService
}

// TestRuntimePlaneStaysInTheSecretsProject: a runtime operation acts on the
// calling secret's own project. A path naming another one answers
// proj.mismatch before any service is asked; otherwise the service is asked
// for the credential's project.
func TestRuntimePlaneStaysInTheSecretsProject(t *testing.T) {
	t.Parallel()
	ops := bundledOperations(t)
	mismatch := domain.ErrProjectMismatch().Code

	for _, row := range runtimePlaneOperations {
		spec, ok := ops[row.op]
		require.True(t, ok, "%s is not in the spec", row.op)
		assert.Equal(t, map[string]bool{"oauth2": true}, spec.schemes, "%s: the runtime plane takes a project secret only", row.op)

		type run struct {
			name, project string
			refused       bool
		}
		// Every runtime operation names its project in the path; the secret
		// must be that project's.
		runs := []run{
			{name: "own project", project: contractHome},
			{name: "another project", project: contractTarget, refused: true},
			{name: "no project", project: "", refused: true},
		}
		for _, r := range runs {
			t.Run(row.op+"/"+r.name, func(t *testing.T) {
				t.Parallel()
				f := newGateFixture(t, false)
				args := buildOpArgs(t, row.op, "", gateCall{project: r.project, id: contractPathID})
				require.True(t, args.namedProject, "%s: the path no longer names the project", row.op)
				if row.adjust != nil {
					row.adjust(t, args)
				}
				var asked []string
				if row.serve != nil && !r.refused {
					row.serve(f, &asked)
				}

				err := callOperation(t, f.handler, row.op, args, secretPrincipal.scope, nil)

				asked = append(slices.Clone(f.attempts.projects), asked...)
				assert.Empty(t, f.stmts.recordedChecks(), "the runtime plane asks no Check")
				if r.refused {
					assertDomainCode(t, err, mismatch)
					assert.Empty(t, asked, "a refused request reaches no service")
					return
				}
				assert.Equal(t, []string{contractHome}, asked, "the service is asked for the credential's project")
				assert.True(t, errors.Is(err, errReachedService), "the request stops at the service: %v", err)
			})
		}
	}
}

// TestSelfServiceHoldsTheSessionToItsProject: a self-service operation that
// names a project refuses a session of another one (requireSelf,
// holdSessionToProject) before it asks anything, and a person's own read
// refuses a token issued in such a session the same way.
func TestSelfServiceHoldsTheSessionToItsProject(t *testing.T) {
	t.Parallel()
	ops := bundledOperations(t)
	token := &domain.Token{
		Type:      domain.TokenTypeSessionToken,
		ProjectID: contractHome,
		UserID:    sessionPrincipal.scope.PrincipalID,
		SessionID: new("sess_1"),
		TokenID:   "tkn_1",
	}

	for _, op := range selfServiceOperations {
		spec, ok := ops[op]
		require.True(t, ok, "%s is not in the spec", op)
		callers := []gatePrincipal{sessionPrincipal}
		if personOwnOperations[api.OperationName(op)] {
			assert.Equal(t, map[string]bool{"sessionCookie": true, "oauth2": true}, spec.schemes, "%s: a person's own read takes the session cookie or a person's token", op)
			assert.True(t, userBoundSessionOperations[api.OperationName(op)], "%s: a person's token is taken on it", op)
			person := sessionPrincipal
			person.name, person.scheme = "person's token", "oauth2"
			person.scope.Ceiling, person.scope.Limited = spec.scopes, true
			callers = append(callers, person)
		} else {
			assert.Equal(t, map[string]bool{"sessionCookie": true}, spec.schemes, "%s: self-service takes the session cookie only", op)
		}

		for _, caller := range callers {
			t.Run(op+"/"+caller.name, func(t *testing.T) {
				t.Parallel()
				f := newGateFixture(t, false)
				args := buildOpArgs(t, op, "", gateCall{project: contractTarget})
				if op == "ListMyProjects" {
					// The platform's own read: held to the platform project,
					// which the path does not name.
					f.handler.platformProjectID = contractTarget
				} else {
					require.True(t, args.namedProject, "%s takes no project_id: nothing holds its session to a project", op)
				}

				err := callOperation(t, f.handler, op, args, caller.scope, token)

				assertDomainCode(t, err, domain.ErrSessionProjectMismatch().Code)
				assert.Empty(t, f.stmts.recordedChecks(), "self-service asks no Check")
				assert.Empty(t, f.stmts.operators, "a refused session is not asked the operator question")
				f.assertNoFakeReached(t)
			})
		}
	}
}

// The spec marks a person's own operations x-zitadel-self, which the CLI and
// the docs read: the self-service class is exactly those, and the ones of them
// a bearer may call are exactly a person's own reads, which a project secret
// is never taken on. The ones that act on the browser's session, and the
// updates, stay with the cookie.
func TestPersonOwnOperationsAreSelfService(t *testing.T) {
	t.Parallel()
	var marked []string
	bearer := map[api.OperationName]bool{}
	for name, spec := range bundledOperations(t) {
		if !spec.self {
			continue
		}
		marked = append(marked, name)
		if spec.schemes["oauth2"] {
			bearer[api.OperationName(name)] = true
		}
	}
	// A person's own personal access tokens are marked too. They are a class
	// of their own (classOwnCredentials): they name no project, since only the
	// platform project's people hold one (ADR 095 §5).
	// So are the answers to an invitation, which name no project either: the
	// link's token names the invitation (invitationRedeemer).
	own, takeABearer := slices.Clone(selfServiceOperations), maps.Clone(personOwnOperations)
	for _, class := range []map[api.OperationName]bool{personalAccessTokenOperations, invitationAnswerOperations} {
		for operation := range class {
			own = append(own, string(operation))
			takeABearer[operation] = true
		}
	}
	assert.ElementsMatch(t, own, marked, "the spec marks x-zitadel-self the self-service class, a person's own personal access tokens and the answers to an invitation")
	assert.Equal(t, bearer, takeABearer, "a bearer reaches a marked operation only as a person's token")
}

// An operation classed public or a person's takes a request without a
// credential and a person's token, and nothing else: a secret is taken as no
// credential (takesNoSecret), and a person's token reaches it. Every
// operation the spec lets through without a credential beside a scheme is
// classed so, but for those a login page calls (runtimeRow.browser).
func TestPublicOrPersonOperationsTakeNoCredentialOrAPersonsToken(t *testing.T) {
	t.Parallel()
	ops := bundledOperations(t)
	classed := map[string]bool{}
	for op, entry := range reasonOnlyOperations {
		if entry.class != classPublicOrPerson {
			continue
		}
		classed[op] = true
		spec, ok := ops[op]
		if !assert.True(t, ok, "%s is not in the spec", op) {
			continue
		}
		assert.True(t, spec.anonymous, "%s %s takes no request without a credential", spec.method, spec.path)
		assert.Equal(t, map[string]bool{"oauth2": true}, spec.schemes, "%s %s takes a scheme other than a bearer", spec.method, spec.path)
		assert.True(t, personOrNobodyOperations[api.OperationName(op)], "%s takes a secret as a credential", op)
		assert.True(t, userBoundSessionOperations[api.OperationName(op)], "%s takes no person's token", op)
	}
	browser := map[string]bool{}
	for _, row := range runtimePlaneOperations {
		if row.browser {
			browser[row.op] = true
			assert.True(t, ops[row.op].anonymous, "%s takes no request without a credential", row.op)
		}
	}
	for op, spec := range ops {
		if spec.anonymous && len(spec.schemes) > 0 && !browser[op] {
			assert.True(t, classed[op], "%s %s takes no credential or a credential, and is not classed %q", spec.method, spec.path, classPublicOrPerson)
		}
	}
	for op := range personOrNobodyOperations {
		assert.True(t, classed[string(op)], "%s is a person's or nobody's, and is not classed so", op)
	}
}

// TestPublicOperationsAskForNoCredential: an operation classed public has no
// security requirement in the spec.
func TestPublicOperationsAskForNoCredential(t *testing.T) {
	t.Parallel()
	ops := bundledOperations(t)
	for op, entry := range reasonOnlyOperations {
		if entry.class != classPublic {
			continue
		}
		spec, ok := ops[op]
		if !assert.True(t, ok, "%s is not in the spec", op) {
			continue
		}
		assert.Empty(t, spec.schemes, "%s %s is classed public but asks for a credential", spec.method, spec.path)
	}
}
