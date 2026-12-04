package service_test

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"

	"github.com/zitadel/nextgen/internal/audit"
	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/service"
	servicemocks "github.com/zitadel/nextgen/internal/service/mocks"
	"github.com/zitadel/nextgen/internal/storage/database"
	"github.com/zitadel/nextgen/internal/storage/deployment"
)

const appOrigin = "https://app.acme.com"

var deployedAt = time.Date(2026, 10, 2, 14, 52, 0, 0, time.UTC)

func newMockedDeploymentService(t *testing.T) (*service.DeploymentService, *servicemocks.MockAllStatements) {
	t.Helper()
	svc, statements := newStrictDeploymentService(t)
	statements.EXPECT().InsertEvent(gomock.Any(), gomock.Any()).Return(nil).AnyTimes()
	return svc, statements
}

// expectPrimaryLock expects a primary deploy to lock the project once. A
// preview deploy expects none: it stays lock-free.
func expectPrimaryLock(statements *servicemocks.MockAllStatements) {
	statements.EXPECT().LockProject(gomock.Any(), "proj_1").Return(nil)
}

// newStrictDeploymentService leaves InsertEvent for the test to expect.
func newStrictDeploymentService(t *testing.T) (*service.DeploymentService, *servicemocks.MockAllStatements) {
	t.Helper()
	ctrl := gomock.NewController(t)
	pool := servicemocks.NewMockPool(ctrl)
	statements := servicemocks.NewMockAllStatements(ctrl)
	statementer := servicemocks.NewMockStatementer[service.AllStatements](ctrl)
	pool.EXPECT().Statements().Return(statements).AnyTimes()
	pool.EXPECT().
		Transaction(gomock.Any(), gomock.Any()).
		DoAndReturn(func(ctx context.Context, fn func(context.Context, service.Statementer[service.AllStatements]) error) error {
			return fn(ctx, statementer)
		}).
		AnyTimes()
	statementer.EXPECT().Statements().Return(statements).AnyTimes()
	return newDeploymentService(ctrl, pool), statements
}

func newDeploymentService(ctrl *gomock.Controller, pool *servicemocks.MockPool) *service.DeploymentService {
	db := service.NewPool(pool)
	variables := service.NewVariableService(db, servicemocks.NewMockKeyService(ctrl))
	return service.NewDeploymentService(db, variables)
}

func deploymentInput() service.CreateDeploymentInput {
	return service.CreateDeploymentInput{
		ProjectID:  "proj_1",
		ReleaseID:  "rel_1",
		OriginKind: domain.DeploymentOriginKindPrimary,
		Origins:    []string{appOrigin},
	}
}

func emptyVariableSet() *domain.VariableSet {
	set, err := domain.NewVariableSet("proj_1", nil)
	if err != nil {
		panic(err)
	}
	return set
}

func expectLiveVariables(statements *servicemocks.MockAllStatements, kind domain.DeploymentOriginKind) {
	statements.EXPECT().GetVariables(gomock.Any(), domain.VariableOwner{ProjectID: "proj_1"}, kind).Return(nil, nil)
}

func expectDeploymentSet(statements *servicemocks.MockAllStatements, id string, set *domain.VariableSet) {
	statements.EXPECT().GetDeploymentVariables(gomock.Any(), "proj_1", id).Return(set, nil)
}

// expectServing sets up the reads of one primary attempt: the release, the
// live primary variables, what appOrigin last received (nothing when serving
// is nil), and the project's newest primary deployment. It returns what was
// read for the lock. The current set is read separately, and only when the
// release and origins match.
func expectServing(statements *servicemocks.MockAllStatements, serving *domain.Deployment) []domain.OriginDeployment {
	statements.EXPECT().GetReleaseByID(gomock.Any(), "proj_1", "rel_1").Return(&domain.Release{ID: "rel_1"}, nil)
	expectLiveVariables(statements, domain.DeploymentOriginKindPrimary)
	return expectServedPrimary(statements, serving)
}

// expectRollbackServing is expectServing for a rollback: the set comes from
// the restored deployment, not from the live rows.
func expectRollbackServing(statements *servicemocks.MockAllStatements, serving *domain.Deployment, previousID string, previous *domain.VariableSet) []domain.OriginDeployment {
	statements.EXPECT().GetReleaseByID(gomock.Any(), "proj_1", "rel_1").Return(&domain.Release{ID: "rel_1"}, nil)
	expectDeploymentSet(statements, previousID, previous)
	return expectServedPrimary(statements, serving)
}

func expectServedPrimary(statements *servicemocks.MockAllStatements, serving *domain.Deployment) []domain.OriginDeployment {
	var read []domain.OriginDeployment
	if serving != nil {
		read = []domain.OriginDeployment{{
			Origin: appOrigin, DeploymentID: serving.ID, ReleaseID: serving.ReleaseID, Kind: serving.OriginKind,
			DeployedAt: serving.DeployedAt, Seq: 7,
		}}
	}
	statements.EXPECT().GetNewestPerOrigin(gomock.Any(), "proj_1", []string{appOrigin}).Return(read, nil)
	newest := &database.ListResult[*domain.Deployment]{}
	if serving != nil && serving.OriginKind == domain.DeploymentOriginKindPrimary {
		newest.Items = []*domain.Deployment{serving}
	}
	statements.EXPECT().ListDeployments(unrestricted, gomock.Any()).Return(newest, nil)
	return read
}

// unrestricted matches the context of a lookup that is not the caller's
// list, so it must not carry the caller's authz list filter.
var unrestricted = gomock.Cond(func(ctx context.Context) bool { return service.AuthzListUnrestricted(ctx) })

func expectInsert(statements *servicemocks.MockAllStatements, read []domain.OriginDeployment, set *domain.VariableSet) {
	statements.EXPECT().CreateDeployment(gomock.Any(), gomock.Any(), read).
		DoAndReturn(func(_ context.Context, entity *domain.Deployment, _ []domain.OriginDeployment) error {
			entity.ID = "dep_new"
			entity.DeployedAt = deployedAt
			return nil
		})
	statements.EXPECT().EnsureVariableSet(gomock.Any(), set).Return(nil)
	statements.EXPECT().LinkDeploymentVariableSet(gomock.Any(), "proj_1", "dep_new", set.Hash).Return(nil)
}

func servingDeployment(releaseID string) *domain.Deployment {
	return &domain.Deployment{
		ProjectID: "proj_1", ID: "dep_serving", ReleaseID: releaseID,
		OriginKind: domain.DeploymentOriginKindPrimary,
		Targets:    []domain.DeploymentTarget{{Origin: appOrigin}},
		DeployedAt: deployedAt.Add(-time.Hour),
	}
}

func TestDeploymentServiceCreateRecordsActor(t *testing.T) {
	svc, statements := newMockedDeploymentService(t)
	expectPrimaryLock(statements)
	expectInsert(statements, expectServing(statements, nil), emptyVariableSet())

	ctx := audit.WithActorContext(t.Context(), audit.ActorContext{
		ActorID:   new("user_1"),
		ActorType: new(domain.EventActorTypeHuman),
	})
	result, err := svc.Create(ctx, deploymentInput())
	require.NoError(t, err)
	assert.True(t, result.Created)
	assert.Equal(t, "dep_new", result.Deployment.ID)
	assert.Equal(t, "user_1", *result.Deployment.Metadata.DeployedBy)
	assert.Equal(t, domain.EventActorTypeHuman, *result.Deployment.Metadata.DeployedByType)
}

func TestDeploymentServiceCreateWithoutActor(t *testing.T) {
	svc, statements := newMockedDeploymentService(t)
	expectPrimaryLock(statements)
	expectInsert(statements, expectServing(statements, nil), emptyVariableSet())

	result, err := svc.Create(t.Context(), deploymentInput())
	require.NoError(t, err)
	assert.Nil(t, result.Deployment.Metadata.DeployedBy)
	assert.Nil(t, result.Deployment.Metadata.DeployedByType)
}

// The insert gets what was read: that is the optimistic lock.
func TestDeploymentServiceCreateInsertsAgainstWhatItRead(t *testing.T) {
	svc, statements := newMockedDeploymentService(t)
	expectPrimaryLock(statements)
	read := expectServing(statements, servingDeployment("rel_0"))
	expectInsert(statements, read, emptyVariableSet())

	result, err := svc.Create(t.Context(), deploymentInput())
	require.NoError(t, err)
	assert.True(t, result.Created)
}

// The deployed release's keep takes each target's retained deployments from the
// deployment it replaces there, which the insert stores and the event records.
func TestDeploymentServiceCreateTakesTheRetainedDeployments(t *testing.T) {
	for name, tc := range map[string]struct {
		keep int
		want []domain.RetainedDeployment
	}{
		"keep 2 lists the replaced deployment and its own list": {2, []domain.RetainedDeployment{
			{DeploymentID: "dep_serving", ReleaseID: "rel_0"}, {DeploymentID: "dep_older", ReleaseID: "rel_older"},
		}},
		"keep 0 cuts every earlier deployment off": {0, nil},
	} {
		t.Run(name, func(t *testing.T) {
			svc, statements := newStrictDeploymentService(t)
			expectPrimaryLock(statements)
			statements.EXPECT().GetReleaseByID(gomock.Any(), "proj_1", "rel_1").
				Return(&domain.Release{ID: "rel_1", Retention: &domain.ReleaseRetention{Keep: tc.keep}}, nil)
			expectLiveVariables(statements, domain.DeploymentOriginKindPrimary)
			serving := servingDeployment("rel_0")
			serving.Targets[0].RetainedDeployments = []domain.RetainedDeployment{
				{DeploymentID: "dep_older", ReleaseID: "rel_older"}, {DeploymentID: "dep_oldest", ReleaseID: "rel_oldest"},
			}
			read := []domain.OriginDeployment{{
				Origin: appOrigin, DeploymentID: serving.ID, ReleaseID: serving.ReleaseID, Kind: serving.OriginKind,
				DeployedAt: serving.DeployedAt, Seq: 7, RetainedDeployments: serving.Targets[0].RetainedDeployments,
			}}
			statements.EXPECT().GetNewestPerOrigin(gomock.Any(), "proj_1", []string{appOrigin}).Return(read, nil)
			statements.EXPECT().ListDeployments(unrestricted, gomock.Any()).
				Return(&database.ListResult[*domain.Deployment]{Items: []*domain.Deployment{serving}}, nil)
			var stored []domain.RetainedDeployment
			statements.EXPECT().CreateDeployment(gomock.Any(), gomock.Any(), read).
				DoAndReturn(func(_ context.Context, entity *domain.Deployment, _ []domain.OriginDeployment) error {
					entity.ID = "dep_new"
					stored = entity.Targets[0].RetainedDeployments
					return nil
				})
			statements.EXPECT().EnsureVariableSet(gomock.Any(), gomock.Any()).Return(nil)
			statements.EXPECT().LinkDeploymentVariableSet(gomock.Any(), "proj_1", "dep_new", gomock.Any()).Return(nil)
			var payload domain.DeploymentPayload
			statements.EXPECT().InsertEvent(gomock.Any(), gomock.Any()).DoAndReturn(func(_ context.Context, ev *domain.Event) error {
				return json.Unmarshal(ev.Payload, &payload)
			})

			result, err := svc.Create(t.Context(), deploymentInput())
			require.NoError(t, err)
			assert.Equal(t, tc.want, stored)
			assert.Equal(t, tc.want, result.Deployment.Targets[0].RetainedDeployments)
			if tc.want == nil {
				assert.Empty(t, payload.RetainedDeployments)
				return
			}
			require.Len(t, payload.RetainedDeployments, 1)
			assert.Equal(t, appOrigin, payload.RetainedDeployments[0].Origin)
			assert.Len(t, payload.RetainedDeployments[0].Deployments, len(tc.want))
			assert.Equal(t, "dep_serving", payload.RetainedDeployments[0].Deployments[0].DeploymentID)
		})
	}
}

// Losing the optimistic lock: an unguarded deploy retries on what the winner
// left, a guarded one answers a conflict.
func TestDeploymentServiceCreateRetriesALostLock(t *testing.T) {
	t.Run("unguarded deploy writes on the retry", func(t *testing.T) {
		svc, statements := newMockedDeploymentService(t)
		statements.EXPECT().LockProject(gomock.Any(), "proj_1").Return(nil).Times(2)
		expectServing(statements, nil)
		statements.EXPECT().CreateDeployment(gomock.Any(), gomock.Any(), gomock.Any()).Return(new(database.UniqueError))
		read := expectServing(statements, servingDeployment("rel_0"))
		expectInsert(statements, read, emptyVariableSet())

		result, err := svc.Create(t.Context(), deploymentInput())
		require.NoError(t, err)
		assert.True(t, result.Created)
	})

	t.Run("guarded deploy answers a conflict without retrying", func(t *testing.T) {
		svc, statements := newMockedDeploymentService(t)
		expectPrimaryLock(statements)
		before := servingDeployment("rel_0")
		before.ID = "dep_before"
		expectServing(statements, before)
		statements.EXPECT().CreateDeployment(gomock.Any(), gomock.Any(), gomock.Any()).Return(new(database.UniqueError))
		winner := servingDeployment("rel_0")
		statements.EXPECT().GetNewestPerOrigin(gomock.Any(), "proj_1", []string{appOrigin}).Return([]domain.OriginDeployment{{
			Origin: appOrigin, DeploymentID: winner.ID, DeployedAt: winner.DeployedAt, Seq: 8,
		}}, nil)
		statements.EXPECT().ListDeployments(unrestricted, gomock.Any()).
			Return(&database.ListResult[*domain.Deployment]{Items: []*domain.Deployment{winner}}, nil)

		input := deploymentInput()
		input.ExpectedDeploymentID = new("dep_before")
		_, err := svc.Create(t.Context(), input)
		de := assertServiceDomainCode(t, err, domain.ErrDeploymentConflict(domain.DeploymentConflictDetails{}).Code)
		assert.Equal(t, domain.DeploymentConflictDetails{Deployment: winner}, de.Details)
	})

	t.Run("gives up with a conflict", func(t *testing.T) {
		svc, statements := newMockedDeploymentService(t)
		statements.EXPECT().LockProject(gomock.Any(), "proj_1").Return(nil).Times(3)
		for range 3 {
			expectServing(statements, nil)
			statements.EXPECT().CreateDeployment(gomock.Any(), gomock.Any(), gomock.Any()).Return(new(database.UniqueError))
		}
		winner := servingDeployment("rel_0")
		statements.EXPECT().GetNewestPerOrigin(gomock.Any(), "proj_1", []string{appOrigin}).Return([]domain.OriginDeployment{{
			Origin: appOrigin, DeploymentID: winner.ID, DeployedAt: winner.DeployedAt, Seq: 9,
		}}, nil)
		statements.EXPECT().ListDeployments(unrestricted, gomock.Any()).
			Return(&database.ListResult[*domain.Deployment]{Items: []*domain.Deployment{winner}}, nil)

		_, err := svc.Create(t.Context(), deploymentInput())
		de := assertServiceDomainCode(t, err, domain.ErrDeploymentConflict(domain.DeploymentConflictDetails{}).Code)
		assert.Equal(t, domain.DeploymentConflictDetails{Deployment: winner}, de.Details)
	})
}

func variableSet(t *testing.T, name, value string) *domain.VariableSet {
	t.Helper()
	variable, err := domain.NewVariable(name, domain.VariableOwner{ProjectID: "proj_1"}, value)
	require.NoError(t, err)
	set, err := domain.NewVariableSet("proj_1", []*domain.Variable{variable})
	require.NoError(t, err)
	return set
}

// Deploying the release the newest primary deployment has, to the same
// origins, writes nothing and answers with that deployment.
func TestDeploymentServiceCreateUnchangedPrimaryWritesNothing(t *testing.T) {
	svc, statements := newMockedDeploymentService(t)
	expectPrimaryLock(statements)
	serving := servingDeployment("rel_1")
	expectServing(statements, serving)
	expectDeploymentSet(statements, serving.ID, emptyVariableSet())

	result, err := svc.Create(t.Context(), deploymentInput())
	require.NoError(t, err)
	assert.False(t, result.Created)
	assert.Same(t, serving, result.Deployment)
}

// The same release and origins with a different set is a new deployment.
func TestDeploymentServiceCreateChangedSetWrites(t *testing.T) {
	svc, statements := newMockedDeploymentService(t)
	expectPrimaryLock(statements)
	serving := servingDeployment("rel_1")
	statements.EXPECT().GetReleaseByID(gomock.Any(), "proj_1", "rel_1").Return(&domain.Release{ID: "rel_1"}, nil)
	live := variableSet(t, "GOOGLE_CLIENT_ID", "client")
	variable := live.Variables()["GOOGLE_CLIENT_ID"]
	statements.EXPECT().GetVariables(gomock.Any(), domain.VariableOwner{ProjectID: "proj_1"}, domain.DeploymentOriginKindPrimary).
		Return([]*domain.Variable{variable}, nil)
	read := expectServedPrimary(statements, serving)
	expectDeploymentSet(statements, serving.ID, emptyVariableSet())
	expectInsert(statements, read, live)

	result, err := svc.Create(t.Context(), deploymentInput())
	require.NoError(t, err)
	assert.True(t, result.Created)
	assert.Equal(t, "dep_new", result.Deployment.ID)
}

// A release that names a variable this kind does not hold writes nothing.
func TestDeploymentServiceCreateMissingVariableWritesNothing(t *testing.T) {
	svc, statements := newStrictDeploymentService(t)
	expectPrimaryLock(statements)
	statements.EXPECT().GetReleaseByID(gomock.Any(), "proj_1", "rel_1").Return(&domain.Release{
		ID: "rel_1",
		Pointers: []domain.ReleasePointer{{
			Kind: domain.ReleasePointerKindIDP, Handle: "google", RevisionID: "idprev_1",
		}},
	}, nil)
	expectLiveVariables(statements, domain.DeploymentOriginKindPrimary)
	statements.EXPECT().GetIDPConnectionRevision(gomock.Any(), "proj_1", "idprev_1").
		Return(&domain.IDPConnection{Document: []byte(`{"client_secret":"${{ MISSING }}"}`)}, nil)

	_, err := svc.Create(t.Context(), deploymentInput())
	de := assertServiceDomainCode(t, err, domain.ErrDeploymentVariablesMissing(domain.DeploymentOriginKindPrimary, nil).Code)
	assert.Equal(t, domain.DeploymentVariablesDetails{
		Kind:  "primary",
		Names: []string{"MISSING"},
	}, de.Details)
}

// An identity provider's client secret must be a secret variable: a plain
// one refuses the deploy rather than failing every sign-in.
func TestDeploymentServiceCreatePlainIDPClientSecretWritesNothing(t *testing.T) {
	svc, statements := newStrictDeploymentService(t)
	expectPrimaryLock(statements)
	statements.EXPECT().GetReleaseByID(gomock.Any(), "proj_1", "rel_1").Return(&domain.Release{
		ID: "rel_1",
		Pointers: []domain.ReleasePointer{{
			Kind: domain.ReleasePointerKindIDP, Handle: "google", RevisionID: "idprev_1",
		}},
	}, nil)
	statements.EXPECT().GetVariables(gomock.Any(), domain.VariableOwner{ProjectID: "proj_1"}, domain.DeploymentOriginKindPrimary).
		Return([]*domain.Variable{
			{Name: "GOOGLE_CLIENT_ID", Value: "client"},
			{Name: "GOOGLE_CLIENT_SECRET", Value: "plain"},
		}, nil)
	statements.EXPECT().GetIDPConnectionRevision(gomock.Any(), "proj_1", "idprev_1").
		Return(&domain.IDPConnection{Document: []byte(`{"oidc":{"client_id":"${{ GOOGLE_CLIENT_ID }}","client_secret":"${{ GOOGLE_CLIENT_SECRET }}"}}`)}, nil)

	_, err := svc.Create(t.Context(), deploymentInput())
	de := assertServiceDomainCode(t, err, domain.ErrDeploymentVariablesNotSecret(domain.DeploymentOriginKindPrimary, nil).Code)
	assert.Equal(t, domain.DeploymentVariablesDetails{
		Kind:  "primary",
		Names: []string{"GOOGLE_CLIENT_SECRET"},
	}, de.Details, "a plain client_id is fine")
}

// A policy pointer is part of the release. Its config is scanned like any
// other pinned document, so a name it references and the kind does not hold
// refuses the deploy.
func TestDeploymentServiceCreateScansPolicyConfig(t *testing.T) {
	svc, statements := newStrictDeploymentService(t)
	expectPrimaryLock(statements)
	statements.EXPECT().GetReleaseByID(gomock.Any(), "proj_1", "rel_1").Return(&domain.Release{
		ID: "rel_1",
		Pointers: []domain.ReleasePointer{{
			Kind: domain.ReleasePointerKindPolicy, Handle: service.OperationPasswordSet, RevisionID: "polrev_1",
		}},
	}, nil)
	expectLiveVariables(statements, domain.DeploymentOriginKindPrimary)
	statements.EXPECT().GetPolicyRevision(gomock.Any(), "proj_1", "polrev_1").
		Return(&domain.Policy{Config: []byte(`{"note":"${{ MISSING }}"}`)}, nil)

	_, err := svc.Create(t.Context(), deploymentInput())
	de := assertServiceDomainCode(t, err, domain.ErrDeploymentVariablesMissing(domain.DeploymentOriginKindPrimary, nil).Code)
	assert.Equal(t, domain.DeploymentVariablesDetails{
		Kind:  "primary",
		Names: []string{"MISSING"},
	}, de.Details)
}

// An origin last served by a preview of the same release still gets the
// primary deploy written, or it would expire with the preview.
func TestDeploymentServiceCreatePrimaryOverPreviewWrites(t *testing.T) {
	svc, statements := newMockedDeploymentService(t)
	expectPrimaryLock(statements)
	serving := servingDeployment("rel_1")
	serving.OriginKind = domain.DeploymentOriginKindPreview
	expectInsert(statements, expectServing(statements, serving), emptyVariableSet())

	result, err := svc.Create(t.Context(), deploymentInput())
	require.NoError(t, err)
	assert.True(t, result.Created)
}

// A preview deploy is always written, and renews the previews from its stamp.
func TestDeploymentServiceCreatePreviewAlwaysRenews(t *testing.T) {
	svc, statements := newMockedDeploymentService(t)
	serving := servingDeployment("rel_1")
	serving.OriginKind = domain.DeploymentOriginKindPreview
	statements.EXPECT().GetReleaseByID(gomock.Any(), "proj_1", "rel_1").Return(&domain.Release{ID: "rel_1"}, nil)
	expectLiveVariables(statements, domain.DeploymentOriginKindPreview)
	read := []domain.OriginDeployment{{
		Origin: appOrigin, DeploymentID: serving.ID, ReleaseID: serving.ReleaseID, Kind: serving.OriginKind,
		DeployedAt: serving.DeployedAt, Seq: 7,
	}}
	statements.EXPECT().GetNewestPerOrigin(gomock.Any(), "proj_1", []string{appOrigin}).Return(read, nil)
	statements.EXPECT().GetDeploymentByID(gomock.Any(), "proj_1", serving.ID).Return(serving, nil)
	expectInsert(statements, read, emptyVariableSet())
	statements.EXPECT().UpsertPreviews(gomock.Any(), "proj_1", []string{appOrigin}, deployedAt.Add(168*time.Hour), deployedAt).Return(nil)

	input := deploymentInput()
	input.OriginKind = domain.DeploymentOriginKindPreview
	input.PreviewTTL = 168 * time.Hour
	result, err := svc.Create(t.Context(), input)
	require.NoError(t, err)
	assert.True(t, result.Created)
}

func TestDeploymentServiceCreateGuard(t *testing.T) {
	t.Run("matching", func(t *testing.T) {
		svc, statements := newMockedDeploymentService(t)
		expectPrimaryLock(statements)
		serving := servingDeployment("rel_0")
		expectInsert(statements, expectServing(statements, serving), emptyVariableSet())

		input := deploymentInput()
		input.ExpectedDeploymentID = new(serving.ID)
		_, err := svc.Create(t.Context(), input)
		require.NoError(t, err)
	})

	t.Run("mismatch carries what is served", func(t *testing.T) {
		svc, statements := newMockedDeploymentService(t)
		expectPrimaryLock(statements)
		serving := servingDeployment("rel_0")
		expectServing(statements, serving)

		input := deploymentInput()
		input.ExpectedDeploymentID = new("dep_stale")
		_, err := svc.Create(t.Context(), input)
		de := assertServiceDomainCode(t, err, domain.ErrDeploymentConflict(domain.DeploymentConflictDetails{}).Code)
		assert.Equal(t, domain.DeploymentConflictDetails{Deployment: serving}, de.Details)
	})

	// A stale guard is refused even when the deploy would change nothing.
	t.Run("checked before the no-op", func(t *testing.T) {
		svc, statements := newMockedDeploymentService(t)
		expectPrimaryLock(statements)
		serving := servingDeployment("rel_1")
		expectServing(statements, serving)
		expectDeploymentSet(statements, serving.ID, emptyVariableSet())

		input := deploymentInput()
		input.ExpectedDeploymentID = new("dep_stale")
		_, err := svc.Create(t.Context(), input)
		assertServiceDomainCode(t, err, domain.ErrDeploymentConflict(domain.DeploymentConflictDetails{}).Code)
	})

	t.Run("nothing deployed yet", func(t *testing.T) {
		svc, statements := newMockedDeploymentService(t)
		expectPrimaryLock(statements)
		expectServing(statements, nil)

		input := deploymentInput()
		input.ExpectedDeploymentID = new("dep_any")
		_, err := svc.Create(t.Context(), input)
		de := assertServiceDomainCode(t, err, domain.ErrDeploymentConflict(domain.DeploymentConflictDetails{}).Code)
		assert.Equal(t, domain.DeploymentConflictDetails{}, de.Details)
	})
}

func expectProjectOrigins(statements *servicemocks.MockAllStatements, origins ...domain.Origin) {
	statements.EXPECT().GetProjectByID(gomock.Any(), "proj_1").Return(&domain.Project{ID: "proj_1", Origins: origins}, nil)
}

var appPrimary = domain.Origin{Pattern: appOrigin, Kind: domain.OriginKindPrimary}

func TestDeploymentServiceDeployExpandsPrimary(t *testing.T) {
	svc, statements := newMockedDeploymentService(t)
	expectPrimaryLock(statements)
	expectProjectOrigins(statements, appPrimary)
	expectInsert(statements, expectServing(statements, nil), emptyVariableSet())

	result, err := svc.Deploy(t.Context(), service.DeployInput{ProjectID: "proj_1", ReleaseID: "rel_1", To: domain.DeployToPrimary()})
	require.NoError(t, err)
	assert.True(t, result.Created)
	assert.Equal(t, []string{appOrigin}, result.Deployment.Origins())
}

// A primary deploy reads the origins it freezes inside its transaction, after
// the project lock that origin writes take too.
func TestDeploymentServiceDeployReadsPrimaryOriginsUnderTheLock(t *testing.T) {
	ctrl := gomock.NewController(t)
	pool := servicemocks.NewMockPool(ctrl)
	// Outside the transaction nothing may be read.
	pool.EXPECT().Statements().Return(servicemocks.NewMockAllStatements(ctrl)).AnyTimes()
	statements := servicemocks.NewMockAllStatements(ctrl)
	statementer := servicemocks.NewMockStatementer[service.AllStatements](ctrl)
	statementer.EXPECT().Statements().Return(statements).AnyTimes()
	pool.EXPECT().
		Transaction(gomock.Any(), gomock.Any()).
		DoAndReturn(func(ctx context.Context, fn func(context.Context, service.Statementer[service.AllStatements]) error) error {
			return fn(ctx, statementer)
		})
	gomock.InOrder(
		statements.EXPECT().LockProject(gomock.Any(), "proj_1").Return(nil),
		statements.EXPECT().GetProjectByID(gomock.Any(), "proj_1").
			Return(&domain.Project{ID: "proj_1", Origins: []domain.Origin{appPrimary}}, nil),
	)
	statements.EXPECT().InsertEvent(gomock.Any(), gomock.Any()).Return(nil).AnyTimes()
	expectInsert(statements, expectServing(statements, nil), emptyVariableSet())

	result, err := newDeploymentService(ctrl, pool).Deploy(t.Context(), service.DeployInput{ProjectID: "proj_1", ReleaseID: "rel_1", To: domain.DeployToPrimary()})
	require.NoError(t, err)
	assert.Equal(t, []string{appOrigin}, result.Deployment.Origins())
}

func TestDeploymentServiceDeployRejects(t *testing.T) {
	t.Run("a ttl for primary origins", func(t *testing.T) {
		svc, _ := newMockedDeploymentService(t)
		_, err := svc.Deploy(t.Context(), service.DeployInput{ProjectID: "proj_1", ReleaseID: "rel_1", To: domain.DeployToPrimary(), TTL: new(time.Hour)})
		assertServiceDomainCode(t, err, domain.ErrDeploymentInvalid().Code)
		assert.ErrorContains(t, err, "ttl is only valid for preview URLs")
	})

	t.Run("a ttl above the maximum for primary origins", func(t *testing.T) {
		svc, _ := newMockedDeploymentService(t)
		_, err := svc.Deploy(t.Context(), service.DeployInput{ProjectID: "proj_1", ReleaseID: "rel_1", To: domain.DeployToPrimary(), TTL: new(domain.MaxPreviewTTL + time.Second)})
		assertServiceDomainCode(t, err, domain.ErrDeploymentInvalid().Code)
		assert.ErrorContains(t, err, "ttl is only valid for preview URLs")
	})

	t.Run("a ttl above the maximum for preview URLs", func(t *testing.T) {
		svc, statements := newMockedDeploymentService(t)
		expectProjectOrigins(statements, previewPattern)
		_, err := svc.Deploy(t.Context(), service.DeployInput{ProjectID: "proj_1", ReleaseID: "rel_1", To: domain.DeployToPreviews([]string{gitOrigin}), TTL: new(domain.MaxPreviewTTL + time.Second)})
		assertServiceDomainCode(t, err, domain.ErrDeploymentInvalid().Code)
		assert.ErrorContains(t, err, "at most 365 days")
	})

	t.Run("an exact primary origin", func(t *testing.T) {
		svc, statements := newMockedDeploymentService(t)
		expectProjectOrigins(statements, appPrimary)
		_, err := svc.Deploy(t.Context(), service.DeployInput{ProjectID: "proj_1", ReleaseID: "rel_1", To: domain.DeployToPreviews([]string{appOrigin})})
		assertServiceDomainCode(t, err, domain.ErrDeploymentInvalid().Code)
	})

	t.Run("a URL no preview pattern matches", func(t *testing.T) {
		svc, statements := newMockedDeploymentService(t)
		expectProjectOrigins(statements, appPrimary, previewPattern)
		_, err := svc.Deploy(t.Context(), service.DeployInput{ProjectID: "proj_1", ReleaseID: "rel_1", To: domain.DeployToPreviews([]string{"https://acme.example"})})
		assertServiceDomainCode(t, err, domain.ErrProjectOriginNotAllowed(nil).Code)
	})

	t.Run("a missing project", func(t *testing.T) {
		svc, statements := newMockedDeploymentService(t)
		expectPrimaryLock(statements)
		statements.EXPECT().GetProjectByID(gomock.Any(), "proj_1").Return(nil, database.NewNoRowFoundError(nil))
		_, err := svc.Deploy(t.Context(), service.DeployInput{ProjectID: "proj_1", ReleaseID: "rel_1", To: domain.DeployToPrimary()})
		assertServiceDomainCode(t, err, domain.ErrProjectNotFound().Code)
	})
}

func TestDeploymentServiceRollback(t *testing.T) {
	rollback := func(expected *string) service.RollbackDeploymentInput {
		return service.RollbackDeploymentInput{ProjectID: "proj_1", DeploymentID: "dep_previous", ExpectedDeploymentID: expected}
	}
	previousDeployment := func() *domain.Deployment {
		previous := servingDeployment("rel_1")
		previous.ID = "dep_previous"
		return previous
	}

	t.Run("re-deploys the release to the origins it froze", func(t *testing.T) {
		svc, statements := newMockedDeploymentService(t)
		expectPrimaryLock(statements)
		statements.EXPECT().GetDeploymentByID(gomock.Any(), "proj_1", "dep_previous").Return(previousDeployment(), nil)
		serving := servingDeployment("rel_0")
		previousSet := emptyVariableSet()
		read := expectRollbackServing(statements, serving, "dep_previous", previousSet)
		statements.EXPECT().CreateDeployment(gomock.Any(), gomock.Any(), read).
			DoAndReturn(func(_ context.Context, entity *domain.Deployment, _ []domain.OriginDeployment) error {
				entity.ID = "dep_new"
				entity.DeployedAt = deployedAt
				return nil
			})
		statements.EXPECT().EnsureVariableSet(gomock.Any(), previousSet).Return(nil)
		statements.EXPECT().LinkDeploymentVariableSet(gomock.Any(), "proj_1", "dep_new", previousSet.Hash).Return(nil)

		result, err := svc.Rollback(t.Context(), rollback(new(serving.ID)))
		require.NoError(t, err)
		assert.True(t, result.Created)
		assert.Equal(t, "rel_1", result.Deployment.ReleaseID)
		assert.Equal(t, []string{appOrigin}, result.Deployment.Origins())
		assert.Equal(t, domain.DeploymentReasonRollback, result.Deployment.Metadata.Reason)
		assert.Equal(t, new("dep_previous"), result.Deployment.Metadata.RollbackTo)
	})

	t.Run("unchanged answers the newest primary deployment", func(t *testing.T) {
		svc, statements := newMockedDeploymentService(t)
		expectPrimaryLock(statements)
		statements.EXPECT().GetDeploymentByID(gomock.Any(), "proj_1", "dep_previous").Return(previousDeployment(), nil)
		serving := servingDeployment("rel_1")
		set := emptyVariableSet()
		expectRollbackServing(statements, serving, "dep_previous", set)
		expectDeploymentSet(statements, serving.ID, set)

		result, err := svc.Rollback(t.Context(), rollback(nil))
		require.NoError(t, err)
		assert.False(t, result.Created)
		assert.Same(t, serving, result.Deployment)
	})

	// The release and origins already match. The write happens because the
	// restored set is not the one the newest deployment holds.
	t.Run("links the restored set and does not freeze", func(t *testing.T) {
		svc, statements := newMockedDeploymentService(t)
		expectPrimaryLock(statements)
		statements.EXPECT().GetDeploymentByID(gomock.Any(), "proj_1", "dep_previous").Return(previousDeployment(), nil)
		serving := servingDeployment("rel_1")
		previous := variableSet(t, "GOOGLE_CLIENT_ID", "old")
		current := variableSet(t, "GOOGLE_CLIENT_ID", "new")
		read := expectRollbackServing(statements, serving, "dep_previous", previous)
		expectDeploymentSet(statements, serving.ID, current)
		statements.EXPECT().CreateDeployment(gomock.Any(), gomock.Any(), read).
			DoAndReturn(func(_ context.Context, entity *domain.Deployment, _ []domain.OriginDeployment) error {
				entity.ID = "dep_new"
				entity.DeployedAt = deployedAt
				return nil
			})
		statements.EXPECT().EnsureVariableSet(gomock.Any(), previous).Return(nil)
		statements.EXPECT().LinkDeploymentVariableSet(gomock.Any(), "proj_1", "dep_new", previous.Hash).Return(nil)

		result, err := svc.Rollback(t.Context(), rollback(nil))
		require.NoError(t, err)
		assert.True(t, result.Created)
		assert.Equal(t, new("dep_previous"), result.Deployment.Metadata.RollbackTo)
	})

	t.Run("the restored set already live writes nothing", func(t *testing.T) {
		svc, statements := newMockedDeploymentService(t)
		expectPrimaryLock(statements)
		statements.EXPECT().GetDeploymentByID(gomock.Any(), "proj_1", "dep_previous").Return(previousDeployment(), nil)
		serving := servingDeployment("rel_1")
		set := variableSet(t, "GOOGLE_CLIENT_ID", "old")
		expectRollbackServing(statements, serving, "dep_previous", set)
		expectDeploymentSet(statements, serving.ID, set)

		result, err := svc.Rollback(t.Context(), rollback(nil))
		require.NoError(t, err)
		assert.False(t, result.Created)
		assert.Same(t, serving, result.Deployment)
	})

	t.Run("a deployment to preview URLs", func(t *testing.T) {
		svc, statements := newMockedDeploymentService(t)
		previous := previousDeployment()
		previous.OriginKind = domain.DeploymentOriginKindPreview
		statements.EXPECT().GetDeploymentByID(gomock.Any(), "proj_1", "dep_previous").Return(previous, nil)

		_, err := svc.Rollback(t.Context(), rollback(nil))
		assertServiceDomainCode(t, err, domain.ErrDeploymentInvalid().Code)
	})

	t.Run("a guard mismatch carries the newest primary deployment", func(t *testing.T) {
		svc, statements := newMockedDeploymentService(t)
		expectPrimaryLock(statements)
		statements.EXPECT().GetDeploymentByID(gomock.Any(), "proj_1", "dep_previous").Return(previousDeployment(), nil)
		serving := servingDeployment("rel_0")
		expectRollbackServing(statements, serving, "dep_previous", emptyVariableSet())

		_, err := svc.Rollback(t.Context(), rollback(new("dep_stale")))
		de := assertServiceDomainCode(t, err, domain.ErrDeploymentConflict(domain.DeploymentConflictDetails{}).Code)
		assert.Equal(t, domain.DeploymentConflictDetails{Deployment: serving}, de.Details)
	})

	// The restored release and set already passed the name check, and a
	// pinned revision does not change, so the rollback does not read it.
	t.Run("a pinned document is not scanned", func(t *testing.T) {
		svc, statements := newMockedDeploymentService(t)
		expectPrimaryLock(statements)
		statements.EXPECT().GetDeploymentByID(gomock.Any(), "proj_1", "dep_previous").Return(previousDeployment(), nil)
		serving := servingDeployment("rel_0")
		previousSet := emptyVariableSet()
		statements.EXPECT().GetReleaseByID(gomock.Any(), "proj_1", "rel_1").Return(&domain.Release{
			ID: "rel_1",
			Pointers: []domain.ReleasePointer{{
				Kind: domain.ReleasePointerKindIDP, Handle: "google", RevisionID: "idprev_1",
			}},
		}, nil)
		expectDeploymentSet(statements, "dep_previous", previousSet)
		read := expectServedPrimary(statements, serving)
		statements.EXPECT().CreateDeployment(gomock.Any(), gomock.Any(), read).
			DoAndReturn(func(_ context.Context, entity *domain.Deployment, _ []domain.OriginDeployment) error {
				entity.ID = "dep_new"
				entity.DeployedAt = deployedAt
				return nil
			})
		statements.EXPECT().EnsureVariableSet(gomock.Any(), previousSet).Return(nil)
		statements.EXPECT().LinkDeploymentVariableSet(gomock.Any(), "proj_1", "dep_new", previousSet.Hash).Return(nil)

		result, err := svc.Rollback(t.Context(), rollback(nil))
		require.NoError(t, err)
		assert.True(t, result.Created)
		assert.Equal(t, new("dep_previous"), result.Deployment.Metadata.RollbackTo)
	})

	t.Run("an unknown deployment", func(t *testing.T) {
		svc, statements := newMockedDeploymentService(t)
		statements.EXPECT().GetDeploymentByID(gomock.Any(), "proj_1", "dep_previous").Return(nil, database.NewNoRowFoundError(nil))

		_, err := svc.Rollback(t.Context(), rollback(nil))
		assertServiceDomainCode(t, err, domain.ErrDeploymentNotFound().Code)
	})
}

func TestDeploymentServiceCreateRefusesARevokedRelease(t *testing.T) {
	svc, statements := newMockedDeploymentService(t)
	expectPrimaryLock(statements)
	revokedAt := deployedAt.Add(-time.Hour)
	statements.EXPECT().GetReleaseByID(gomock.Any(), "proj_1", "rel_1").Return(&domain.Release{ID: "rel_1", RevokedAt: &revokedAt}, nil)

	_, err := svc.Create(t.Context(), deploymentInput())
	assertServiceDomainCode(t, err, domain.ErrReleaseRevoked().Code)
}

func TestDeploymentServiceCreateErrorMapping(t *testing.T) {
	t.Run("release missing", func(t *testing.T) {
		svc, statements := newMockedDeploymentService(t)
		expectPrimaryLock(statements)
		statements.EXPECT().GetReleaseByID(gomock.Any(), "proj_1", "rel_1").Return(nil, new(database.NoRowFoundError))

		_, err := svc.Create(t.Context(), deploymentInput())
		assertServiceDomainCode(t, err, domain.ErrReleaseNotFound().Code)
	})

	// The release was read first, so a foreign key failing on insert is the
	// project.
	t.Run("project missing", func(t *testing.T) {
		svc, statements := newMockedDeploymentService(t)
		expectPrimaryLock(statements)
		expectServing(statements, nil)
		statements.EXPECT().CreateDeployment(gomock.Any(), gomock.Any(), gomock.Any()).Return(new(database.ForeignKeyError))

		_, err := svc.Create(t.Context(), deploymentInput())
		assertServiceDomainCode(t, err, domain.ErrProjectNotFound().Code)
	})

	t.Run("invalid input writes nothing", func(t *testing.T) {
		svc, statements := newMockedDeploymentService(t)
		expectPrimaryLock(statements)
		input := deploymentInput()
		input.RollbackTo = new("dep_1")
		_, err := svc.Create(t.Context(), input)
		assertServiceDomainCode(t, err, domain.ErrDeploymentInvalid().Code)
	})

	t.Run("preview without ttl never reaches storage", func(t *testing.T) {
		svc, _ := newMockedDeploymentService(t)
		input := deploymentInput()
		input.OriginKind = domain.DeploymentOriginKindPreview
		_, err := svc.Create(t.Context(), input)
		assertServiceDomainCode(t, err, domain.ErrDeploymentInvalid().Code)
	})

	t.Run("a preview ttl above the maximum never reaches storage", func(t *testing.T) {
		svc, _ := newMockedDeploymentService(t)
		input := deploymentInput()
		input.OriginKind = domain.DeploymentOriginKindPreview
		input.PreviewTTL = domain.MaxPreviewTTL + time.Second
		_, err := svc.Create(t.Context(), input)
		assertServiceDomainCode(t, err, domain.ErrDeploymentInvalid().Code)
	})
}

func assertServiceDomainCode(t *testing.T, err error, code string) domain.Error {
	t.Helper()
	require.Error(t, err)
	de, ok := err.(domain.Error)
	require.True(t, ok, "expected a domain error, got %T", err)
	assert.Equal(t, code, de.Code)
	return de
}

// Expanding hydrates the page's releases in one batched, deduplicated read.
func TestDeploymentServiceListExpandsReleases(t *testing.T) {
	svc, statements := newMockedDeploymentService(t)

	items := []*domain.Deployment{
		{ProjectID: "proj_1", ID: "dep_1", ReleaseID: "rel_a"},
		{ProjectID: "proj_1", ID: "dep_2", ReleaseID: "rel_b"},
		{ProjectID: "proj_1", ID: "dep_3", ReleaseID: "rel_a"},
	}
	statements.EXPECT().
		ListDeployments(gomock.Any(), gomock.Any()).
		Return(&database.ListResult[*domain.Deployment]{Items: items}, nil)
	expectStatusLookup(statements, items[0])
	statements.EXPECT().
		GetReleasesByIDs(gomock.Any(), "proj_1", []string{"rel_a", "rel_b"}).
		Return([]*domain.Release{
			{ProjectID: "proj_1", ID: "rel_a"},
			{ProjectID: "proj_1", ID: "rel_b"},
		}, nil)

	result, err := svc.List(t.Context(), service.ListDeploymentsInput{
		ProjectID:       "proj_1",
		IncludeReleases: true,
	})
	require.NoError(t, err)
	require.Len(t, result.ReleasesByID, 2)
	assert.Equal(t, "rel_a", result.ReleasesByID["rel_a"].ID)
}

// Not asking reads nothing and leaves the map nil.
func TestDeploymentServiceListWithoutExpand(t *testing.T) {
	svc, statements := newMockedDeploymentService(t)
	only := &domain.Deployment{ProjectID: "proj_1", ID: "dep_1", ReleaseID: "rel_a"}
	statements.EXPECT().
		ListDeployments(gomock.Any(), gomock.Any()).
		Return(&database.ListResult[*domain.Deployment]{Items: []*domain.Deployment{only}}, nil)
	expectStatusLookup(statements, only)

	result, err := svc.List(t.Context(), service.ListDeploymentsInput{ProjectID: "proj_1"})
	require.NoError(t, err)
	assert.Nil(t, result.ReleasesByID)
}

// expectStatusLookup answers the unfiltered read of which listed deployments
// are live, with live.
func expectStatusLookup(statements *servicemocks.MockAllStatements, live ...*domain.Deployment) {
	statements.EXPECT().ListLiveDeployments(unrestricted, gomock.Any(), gomock.Any()).
		Return(&database.ListResult[*domain.Deployment]{Items: live}, nil)
}

// status is what the storage live predicate answers for the listed ids.
func TestDeploymentServiceListStatus(t *testing.T) {
	svc, statements := newMockedDeploymentService(t)
	newer := &domain.Deployment{ProjectID: "proj_1", ID: "dep_newer"}
	preview := &domain.Deployment{ProjectID: "proj_1", ID: "dep_preview", OriginKind: domain.DeploymentOriginKindPreview}
	older := &domain.Deployment{ProjectID: "proj_1", ID: "dep_older"}
	statements.EXPECT().ListDeployments(gomock.Any(), gomock.Any()).
		Return(&database.ListResult[*domain.Deployment]{Items: []*domain.Deployment{newer, preview, older}}, nil)
	expectStatusLookup(statements, newer, preview)

	result, err := svc.List(t.Context(), service.ListDeploymentsInput{ProjectID: "proj_1"})
	require.NoError(t, err)
	assert.Equal(t, map[string]bool{"dep_newer": true, "dep_preview": true}, result.Live)
}

// The live view is one page of the storage live list, with its cursor.
func TestDeploymentServiceListLive(t *testing.T) {
	svc, statements := newMockedDeploymentService(t)
	served := &domain.Deployment{ProjectID: "proj_1", ID: "dep_served"}
	statements.EXPECT().ListLiveDeployments(gomock.Any(), gomock.Any(), gomock.Any()).
		DoAndReturn(func(_ context.Context, _ time.Time, opts *database.ListOptions[domain.DeploymentField]) (*database.ListResult[*domain.Deployment], error) {
			assert.Equal(t, []byte("cursor"), opts.Pagination.Cursor)
			return &database.ListResult[*domain.Deployment]{Items: []*domain.Deployment{served}, NextCursor: []byte("next")}, nil
		})

	result, err := svc.List(t.Context(), service.ListDeploymentsInput{ProjectID: "proj_1", Live: true, PageToken: "cursor"})
	require.NoError(t, err)
	assert.Equal(t, []*domain.Deployment{served}, result.Items)
	assert.Equal(t, "next", result.NextPageToken)
	assert.True(t, result.Live["dep_served"])
}

// With an origin, the live view asks storage for the deployment serving it at
// the same time it reads the live set.
func TestDeploymentServiceListLiveOrigin(t *testing.T) {
	svc, statements := newMockedDeploymentService(t)
	serving := &domain.Deployment{ID: "dep_serving"}
	statements.EXPECT().ListLiveDeployments(gomock.Any(), gomock.Any(), gomock.Any()).
		DoAndReturn(func(_ context.Context, now time.Time, opts *database.ListOptions[domain.DeploymentField]) (*database.ListResult[*domain.Deployment], error) {
			filters := opts.Filter.(database.AndFilter[domain.DeploymentField]).Filters
			assert.Contains(t, filters, deployment.ServesOrigin(appOrigin, now))
			return &database.ListResult[*domain.Deployment]{Items: []*domain.Deployment{serving}}, nil
		})

	result, err := svc.List(t.Context(), service.ListDeploymentsInput{ProjectID: "proj_1", Live: true, Origin: new(appOrigin)})
	require.NoError(t, err)
	assert.Equal(t, []*domain.Deployment{serving}, result.Items)
}

const (
	gitOrigin = "https://acme-git-sso-acmeinc.vercel.app"
	shaOrigin = "https://acme-k3x9v2-acmeinc.vercel.app"
)

var previewPattern = domain.Origin{Pattern: "https://*-acmeinc.vercel.app", Kind: domain.OriginKindPreview}

// expectPreviewServing sets up the reads of one preview attempt: the release,
// what the preview URLs last received, and the newest of those deployments.
func expectPreviewServing(statements *servicemocks.MockAllStatements, origins []string, read []domain.OriginDeployment, newest *domain.Deployment) {
	statements.EXPECT().GetReleaseByID(gomock.Any(), "proj_1", "rel_1").Return(&domain.Release{ID: "rel_1"}, nil)
	expectLiveVariables(statements, domain.DeploymentOriginKindPreview)
	statements.EXPECT().GetNewestPerOrigin(gomock.Any(), "proj_1", origins).Return(read, nil)
	if newest != nil {
		statements.EXPECT().GetDeploymentByID(gomock.Any(), "proj_1", newest.ID).Return(newest, nil)
	}
}

// expectPreviewWrite expects the insert and the renewal of the previews of
// origins for the default ttl.
func expectPreviewWrite(statements *servicemocks.MockAllStatements, origins []string, read []domain.OriginDeployment) {
	expectPreviewWriteFor(statements, origins, read, 7*24*time.Hour)
}

func expectPreviewWriteFor(statements *servicemocks.MockAllStatements, origins []string, read []domain.OriginDeployment, ttl time.Duration) {
	expectInsert(statements, read, emptyVariableSet())
	statements.EXPECT().UpsertPreviews(gomock.Any(), "proj_1", origins, deployedAt.Add(ttl), deployedAt).Return(nil)
}

func previewDeployment(id, origin string, at time.Time) *domain.Deployment {
	return &domain.Deployment{
		ProjectID: "proj_1", ID: id, ReleaseID: "rel_1",
		OriginKind: domain.DeploymentOriginKindPreview,
		Targets:    []domain.DeploymentTarget{{Origin: origin}},
		DeployedAt: at,
	}
}

func TestDeploymentServiceDeployPreview(t *testing.T) {
	origins := []string{gitOrigin, shaOrigin}

	t.Run("renews each preview for 7 days", func(t *testing.T) {
		svc, statements := newMockedDeploymentService(t)
		expectProjectOrigins(statements, appPrimary, previewPattern)
		expectPreviewServing(statements, origins, nil, nil)
		expectPreviewWrite(statements, origins, nil)

		result, err := svc.Deploy(t.Context(), service.DeployInput{ProjectID: "proj_1", ReleaseID: "rel_1", To: domain.DeployToPreviews([]string{shaOrigin, gitOrigin})})
		require.NoError(t, err)
		assert.True(t, result.Created)
		assert.Equal(t, domain.DeploymentOriginKindPreview, result.Deployment.OriginKind)
		assert.Equal(t, origins, result.Deployment.Origins())
	})

	t.Run("a request ttl sets the expiry", func(t *testing.T) {
		svc, statements := newMockedDeploymentService(t)
		expectProjectOrigins(statements, previewPattern)
		expectPreviewServing(statements, []string{gitOrigin}, nil, nil)
		expectPreviewWriteFor(statements, []string{gitOrigin}, nil, time.Hour)

		_, err := svc.Deploy(t.Context(), service.DeployInput{ProjectID: "proj_1", ReleaseID: "rel_1", To: domain.DeployToPreviews([]string{gitOrigin}), TTL: new(time.Hour)})
		require.NoError(t, err)
	})

	// The same release to the same URL is still written: it renews the preview.
	t.Run("a redeploy renews", func(t *testing.T) {
		svc, statements := newMockedDeploymentService(t)
		serving := previewDeployment("dep_serving", gitOrigin, deployedAt.Add(-time.Hour))
		read := []domain.OriginDeployment{{Origin: gitOrigin, DeploymentID: serving.ID, ReleaseID: "rel_1", Kind: serving.OriginKind, DeployedAt: serving.DeployedAt, Seq: 3}}
		expectProjectOrigins(statements, previewPattern)
		expectPreviewServing(statements, []string{gitOrigin}, read, serving)
		expectPreviewWrite(statements, []string{gitOrigin}, read)

		result, err := svc.Deploy(t.Context(), service.DeployInput{ProjectID: "proj_1", ReleaseID: "rel_1", To: domain.DeployToPreviews([]string{gitOrigin})})
		require.NoError(t, err)
		assert.True(t, result.Created)
		assert.Equal(t, "dep_new", result.Deployment.ID)
	})

	// The guard names the newest deployment to any of the preview URLs.
	t.Run("guard", func(t *testing.T) {
		older := previewDeployment("dep_older", gitOrigin, deployedAt.Add(-2*time.Hour))
		newer := previewDeployment("dep_newer", shaOrigin, deployedAt.Add(-time.Hour))
		read := []domain.OriginDeployment{
			{Origin: gitOrigin, DeploymentID: older.ID, ReleaseID: "rel_1", Kind: older.OriginKind, DeployedAt: older.DeployedAt, Seq: 1},
			{Origin: shaOrigin, DeploymentID: newer.ID, ReleaseID: "rel_1", Kind: newer.OriginKind, DeployedAt: newer.DeployedAt, Seq: 1},
		}

		svc, statements := newMockedDeploymentService(t)
		expectProjectOrigins(statements, previewPattern)
		expectPreviewServing(statements, origins, read, newer)
		expectPreviewWrite(statements, origins, read)
		_, err := svc.Deploy(t.Context(), service.DeployInput{ProjectID: "proj_1", ReleaseID: "rel_1", To: domain.DeployToPreviews(origins), ExpectedDeploymentID: new(newer.ID)})
		require.NoError(t, err)

		svc, statements = newMockedDeploymentService(t)
		expectProjectOrigins(statements, previewPattern)
		expectPreviewServing(statements, origins, read, newer)
		_, err = svc.Deploy(t.Context(), service.DeployInput{ProjectID: "proj_1", ReleaseID: "rel_1", To: domain.DeployToPreviews(origins), ExpectedDeploymentID: new(older.ID)})
		de := assertServiceDomainCode(t, err, domain.ErrDeploymentConflict(domain.DeploymentConflictDetails{}).Code)
		assert.Equal(t, domain.DeploymentConflictDetails{Deployment: newer}, de.Details)
	})
}
