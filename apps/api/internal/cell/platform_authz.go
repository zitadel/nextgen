package cell

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"

	"go.opentelemetry.io/otel/attribute"

	"github.com/zitadel/nextgen/internal/domain"
)

// PlatformRemote answers a cell's grant questions about platform people: the
// control plane's own Check code (an Answerer) run on the cell, over its
// copy of the control plane's database, and over the primary for a denial
// the copy may only not have caught up on. It implements resolver.Remote;
// nothing goes over the network but the database reads.
type PlatformRemote struct {
	platform *Platform
	// reader answers from the source the platform picks (the copy, or the
	// primary while the copy is behind); primary always from the primary.
	reader, primary Answerer
}

// ErrPlatformUnavailable is the answer to a platform question while the copy
// is too old and the primary unreachable: the request fails closed.
func ErrPlatformUnavailable() error {
	return domain.ErrUnavailable().WithMessage("platform data is unavailable in this region; try again shortly")
}

// CheckAuthz answers one Check; a denial is confirmed on the primary.
func (pr *PlatformRemote) CheckAuthz(ctx context.Context, p domain.AuthzCheckParams) (bool, bool, error) {
	a, err := pr.ask(ctx, question("check", p), true, func(a CheckAnswer) bool { return a.Allowed })
	return a.Allowed, a.Foothold, err
}

// CheckAuthzProjects answers one Check across projects; any denial in it is
// confirmed on the primary.
func (pr *PlatformRemote) CheckAuthzProjects(ctx context.Context, p domain.AuthzCheckParams, projectIDs []string) ([]domain.AuthzCheckResult, error) {
	q := question("batch_check", p)
	q.TupleKey.Object, q.Context.ProjectID, q.Context.ProjectWide = p.ObjectType+":*", "", true
	q.ProjectIDs = projectIDs
	a, err := pr.ask(ctx, q, true, func(a CheckAnswer) bool {
		for _, r := range a.Results {
			if !r.Allowed {
				return false
			}
		}
		return len(a.Results) == len(projectIDs)
	})
	if err != nil {
		return nil, err
	}
	if len(a.Results) != len(projectIDs) {
		return nil, fmt.Errorf("cell: the platform check answered %d of %d projects", len(a.Results), len(projectIDs))
	}
	return a.Results, nil
}

// CheckPlatformOperator answers whether a person is a platform operator. A
// "no" is not confirmed: nearly every request asks it and nearly every
// person is none, and operators are named long before they act.
func (pr *PlatformRemote) CheckPlatformOperator(ctx context.Context, p domain.AuthzPlatformCheckParams) (bool, error) {
	q := CheckQuestion{
		Kind:     "platform_operator",
		TupleKey: CheckTupleKey{User: string(domain.AuthzPrincipalTypeUser) + ":" + p.UserID, Relation: p.Relation, Object: p.ObjectType + ":*"},
		Context:  CheckContext{ProjectWide: true, HomeProjectID: p.PlatformProjectID, PlatformProjectID: p.PlatformProjectID},
	}
	a, err := pr.ask(ctx, q, false, nil)
	return a.Allowed, err
}

// GrantScopes answers where the person holds the relation in the project.
// Not confirmed: a list right after a grant may miss it for the copy's lag.
func (pr *PlatformRemote) GrantScopes(ctx context.Context, p domain.AuthzCheckParams) (domain.AuthzGrantScopes, error) {
	p.ResourceID, p.ResourceTeamID = "", ""
	a, err := pr.ask(ctx, question("grant_scopes", p), false, nil)
	if err != nil {
		return domain.AuthzGrantScopes{}, err
	}
	if a.Scopes == nil {
		return domain.AuthzGrantScopes{}, errors.New("cell authz: the platform check answered no scopes")
	}
	return *a.Scopes, nil
}

// ask answers q from the source the platform picks. A copy that could not
// answer, and with confirm an answer ok refuses, are asked once more on the
// primary.
func (pr *PlatformRemote) ask(ctx context.Context, q CheckQuestion, confirm bool, ok func(CheckAnswer) bool) (CheckAnswer, error) {
	src := pr.platform.Source(ctx)
	if src.FailClosed {
		return CheckAnswer{}, ErrPlatformUnavailable()
	}
	if src.Primary {
		return pr.primary(ctx, q)
	}
	a, err := pr.reader(ctx, q)
	if err == nil && (!confirm || ok(a)) {
		return a, nil
	}
	// A copy that could not say (it is restarting, say), or a denial it may
	// only not have caught up on, is asked of the primary: within the
	// instance's budget of second looks, and not while the primary is down.
	key := "check:" + questionKey(q)
	verdict := pr.platform.Confirm(ConfirmCheck, key)
	if verdict == ConfirmKnownNegative && err == nil {
		return a, nil
	}
	if verdict != ConfirmAsk || src.PrimaryDown {
		// Nobody can say: 503, which clients retry, not 403.
		RequestSpan(ctx).SetAttributes(attribute.Bool(AttrPlatformUnconfirmed, true))
		return CheckAnswer{}, ErrPlatformUnavailable()
	}
	RequestSpan(ctx).SetAttributes(attribute.Bool(AttrPlatformConfirmed, true))
	pctx, cancel := context.WithTimeout(ctx, PlatformReadTimeout)
	defer cancel()
	confirmed, err := pr.primary(pctx, q)
	if err != nil {
		RequestSpan(ctx).SetAttributes(attribute.Bool(AttrPlatformUnconfirmed, true))
		slog.WarnContext(ctx, "cell: a check the copy could not answer or denied could not be asked of the primary", slog.Any("err", err))
		return CheckAnswer{}, ErrPlatformUnavailable()
	}
	if confirm && !ok(confirmed) {
		pr.platform.ConfirmedNegative(key)
	}
	return confirmed, nil
}

func questionKey(q CheckQuestion) string {
	b, _ := json.Marshal(q)
	sum := sha256.Sum256(b)
	return base64.RawURLEncoding.EncodeToString(sum[:])
}
