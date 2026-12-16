//go:build postgres_integration || sqlite_integration

package stmttest

import (
	"context"
	"fmt"
	"slices"
	"testing"
	"time"

	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/service"
)

// forEachAuthzDialect runs fn the way [forEachDialect] does, then once more
// per dialect with the resolver statements wrapped in [grantSetStatements]:
// the second run answers every check of a user outside its home project from
// the grant set the platform hands a cell (ADR 102 §3), and fails a
// statement whose grant-set answer differs from the answer without one. The
// cases a test asserts therefore hold through both paths, and the two paths
// agree on each statement the test makes.
func forEachAuthzDialect(t *testing.T, fn func(t *testing.T, d dialect)) {
	t.Helper()
	forEachDialect(t, func(t *testing.T, d dialect) {
		t.Run("local", func(t *testing.T) { fn(t, d) })
		t.Run("grant_set", func(t *testing.T) {
			d.stmts = grantSetStatements{AllStatements: d.stmts}
			d.grantSets = true
			fn(t, d)
		})
	})
}

// skipUnreachableForGrantSets skips a case of the grant-set run that stages
// what the schema forbids for a user checked outside its home: a membership
// edge in the project naming that user. Edges follow team_memberships, whose
// fk_team_memberships_user ties the member to a user of the same project, so
// the edge names a user of the project, never a platform principal; the rows
// count it as a foothold, the platform's grant set (rightly) does not.
func skipUnreachableForGrantSets(t *testing.T, d dialect) {
	t.Helper()
	if d.grantSets {
		t.Skip("a membership edge in the project names a user of the project (fk_team_memberships_user), never a principal homed elsewhere")
	}
}

// grantSetStatements answers the resolver statements for a user checked
// outside its home project from the user's grant set on the project
// (GetAuthzGrantSet), as a cell does for a platform principal, and checks
// each answer against the same statement without a grant set: a statement
// whose two answers differ returns an error naming both.
type grantSetStatements struct {
	service.AllStatements
}

// grantSet is the grant set a check of params answers from, nil when the
// check reads the rows itself: a principal that is not a user, a user in its
// home project, or the platform project, which no grant set covers.
func (s grantSetStatements) grantSet(ctx context.Context, params domain.AuthzCheckParams) (*domain.AuthzGrantSet, error) {
	if params.PrincipalType != domain.AuthzPrincipalTypeUser || params.Grants != nil || params.ProjectID == "" {
		return nil, nil
	}
	home := params.HomeProjectID()
	if home == params.ProjectID || params.ProjectID == params.PlatformProjectID {
		return nil, nil
	}
	set, err := s.AllStatements.GetAuthzGrantSet(ctx, domain.AuthzGrantSetParams{
		CatalogID:         params.CatalogID,
		ProjectID:         params.ProjectID,
		HomeProjectID:     home,
		UserID:            params.PrincipalID,
		PlatformProjectID: params.PlatformProjectID,
	})
	if err != nil {
		return nil, fmt.Errorf("grant set: %w", err)
	}
	return set, nil
}

func (s grantSetStatements) CheckAuthz(ctx context.Context, params domain.AuthzCheckParams) (bool, bool, bool, error) {
	allowed, foothold, platformAdmin, err := s.AllStatements.CheckAuthz(ctx, params)
	if err != nil {
		return allowed, foothold, platformAdmin, err
	}
	set, err := s.grantSet(ctx, params)
	if err != nil || set == nil {
		return allowed, foothold, platformAdmin, err
	}
	params.Grants = set
	gAllowed, gFoothold, gPlatformAdmin, err := s.AllStatements.CheckAuthz(ctx, params)
	if err != nil {
		return false, false, false, fmt.Errorf("check from grant set: %w", err)
	}
	path, err := s.AllStatements.CheckAuthzGrants(ctx, params)
	if err != nil {
		return false, false, false, fmt.Errorf("check grants: %w", err)
	}
	pathFoothold := params.GrantFoothold(set.Live(time.Now()))
	if gAllowed != allowed || gFoothold != foothold || gPlatformAdmin != platformAdmin ||
		(path != "") != (allowed || platformAdmin) || (path == domain.AuthzGrantPathPlatformAdmin) != platformAdmin || pathFoothold != foothold {
		return false, false, false, fmt.Errorf(
			"grant set disagrees on %s#%s (resource %q, team %q) for %s: rows (allowed %t, foothold %t, platform admin %t), grant set (allowed %t, foothold %t, platform admin %t), path %q with foothold %t; grants %+v",
			params.ObjectType, params.Relation, params.ResourceID, params.ResourceTeamID, params.PrincipalID,
			allowed, foothold, platformAdmin, gAllowed, gFoothold, gPlatformAdmin, path, pathFoothold, *set)
	}
	return gAllowed, gFoothold, gPlatformAdmin, nil
}

func (s grantSetStatements) CheckAuthzProjects(ctx context.Context, params domain.AuthzCheckParams, projectIDs []string) ([]domain.AuthzCheckResult, error) {
	results, err := s.AllStatements.CheckAuthzProjects(ctx, params, projectIDs)
	if err != nil {
		return results, err
	}
	out := slices.Clone(results)
	for i, projectID := range projectIDs {
		p := params
		p.ProjectID = projectID
		set, err := s.grantSet(ctx, p)
		if err != nil {
			return nil, err
		}
		if set == nil {
			continue
		}
		p.Grants = set
		// The grant set answers for its own project among others it leaves
		// to the rows, as a cell's search over several projects does.
		got, err := s.AllStatements.CheckAuthzProjects(ctx, p, projectIDs)
		if err != nil {
			return nil, fmt.Errorf("check projects from grant set: %w", err)
		}
		if !slices.Equal(got, results) {
			return nil, fmt.Errorf("grant set on %s disagrees on %s#%s for %s: rows %+v, grant set %+v; grants %+v",
				projectID, params.ObjectType, params.Relation, params.PrincipalID, results, got, *set)
		}
		out[i] = got[i]
	}
	return out, nil
}

func (s grantSetStatements) ListAuthzObjectIDs(ctx context.Context, params domain.AuthzListObjectsParams) ([]string, error) {
	ids, err := s.AllStatements.ListAuthzObjectIDs(ctx, params)
	if err != nil {
		return ids, err
	}
	set, err := s.grantSet(ctx, params.AuthzCheckParams)
	if err != nil || set == nil {
		return ids, err
	}
	params.Grants = set
	got, err := s.AllStatements.ListAuthzObjectIDs(ctx, params)
	if err != nil {
		return nil, fmt.Errorf("list from grant set: %w", err)
	}
	if !slices.Equal(sortedCopy(got), sortedCopy(ids)) {
		return nil, fmt.Errorf("grant set disagrees on the %s list (%s#%s) for %s: rows %v, grant set %v; grants %+v",
			params.ResourceKind, params.ObjectType, params.Relation, params.PrincipalID, ids, got, *set)
	}
	return got, nil
}

func (s grantSetStatements) HasAuthzProjectFoothold(ctx context.Context, projectID, homeProjectID string, principalType domain.AuthzPrincipalType, principalID string) (bool, error) {
	ok, err := s.AllStatements.HasAuthzProjectFoothold(ctx, projectID, homeProjectID, principalType, principalID)
	if err != nil {
		return ok, err
	}
	params := domain.AuthzCheckParams{
		ProjectID:              projectID,
		PrincipalHomeProjectID: homeProjectID,
		PrincipalType:          principalType,
		PrincipalID:            principalID,
	}
	set, err := s.grantSet(ctx, params)
	if err != nil || set == nil {
		return ok, err
	}
	params.Grants = set
	if got := params.GrantFoothold(set.Live(time.Now())); got != ok {
		return false, fmt.Errorf("grant set disagrees on the foothold of %s on %s: rows %t, grant set %t; grants %+v",
			principalID, projectID, ok, got, *set)
	}
	return ok, nil
}

func sortedCopy(ids []string) []string {
	out := slices.Clone(ids)
	slices.Sort(out)
	return out
}
