package api

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"strings"

	api "github.com/zitadel/nextgen/internal/api/generated"
	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/instrumentation/errlog"
	"github.com/zitadel/nextgen/internal/service"
)

// approvedOperations let someone in or lock someone out
// (docs/design/api/agent-authority.md §4): a person approves each call an
// agent makes, with a token a client holds for them. Console sessions,
// personal access tokens and project secrets are no agent's.
var approvedOperations = map[api.OperationName]bool{
	api.CreateGrantOperation:                 true,
	api.DeleteGrantOperation:                 true,
	api.CreateInvitationOperation:            true,
	api.RevokeDelegationOperation:            true,
	api.CreateMyPersonalAccessTokenOperation: true,
	api.SetTeamConnectionOperation:           true,
	api.SetTeamTrustedIssuerOperation:        true,
	api.CreateTeamMembershipOperation:        true,
	api.SetUserPasswordOperation:             true,
	// An import may give a user a password, which lets someone in.
	api.ImportUsersOperation:                   true,
	api.CreateUserPasskeyRegistrationOperation: true,
	api.RotateApplicationClientSecretOperation: true,
	// Where a project's events go: silencing its destinations is how a
	// hijacked agent would hide what it does.
	api.CreateDestinationOperation: true,
	api.DeleteDestinationOperation: true,
	// See platformOnlyApproved.
	api.AddProjectOriginOperation:    true,
	api.RemoveProjectOriginOperation: true,
}

// platformOnlyApproved are approved only where they let someone into
// Zitadel itself: on the platform project. A token issued on an identity
// assertion, which no person signed in for, asks on every project.
var platformOnlyApproved = map[api.OperationName]bool{
	api.AddProjectOriginOperation:    true,
	api.RemoveProjectOriginOperation: true,
}

// maxApprovedBody is the largest body an approved operation's request is
// named by. Every such operation takes a small JSON body; a larger one is
// refused, as no approval could name it.
const maxApprovedBody = 1 << 20

// ownRequest is an approved operation's request as the API received it,
// before the security handler judges its credential.
type ownRequest struct {
	// operationID is the operation's operationId.
	operationID string
	// projectID is the project the request's path or its project_id query
	// parameter names, empty for none.
	projectID string
	method    string
	path      string
	// sha256 names the request; empty when it could not be named.
	sha256 string
	// finish records the outcome of the decision that let the request
	// through, once the operation answered; nil when none did.
	finish func(succeeded bool)
	// approved marks a request a person approved.
	approved bool
}

type ownRequestKey struct{}

func ownRequestFrom(ctx context.Context) *ownRequest {
	r, _ := ctx.Value(ownRequestKey{}).(*ownRequest)
	return r
}

// approvedRequest reports whether a person approved the request's
// operation, which then passes the checks that refuse an agent's token
// outright.
func approvedRequest(ctx context.Context) bool {
	r := ownRequestFrom(ctx)
	return r != nil && r.approved
}

// ownRequests names each request for an approved operation, so the security
// handler can match it to its approval, and records the outcome of the
// decision that let it through.
type ownRequests struct {
	Router
}

// ServeHTTP implements http.Handler.
func (o ownRequests) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	route, ok := o.FindPath(r.Method, r.URL)
	if !ok || !approvedOperations[api.OperationName(route.Name())] {
		o.Router.ServeHTTP(w, r)
		return
	}
	own := &ownRequest{
		operationID: route.OperationID(),
		projectID:   pathArg(route.PathPattern(), route.Args(), "project_id"),
		method:      r.Method,
		path:        r.URL.Path,
	}
	if own.projectID == "" {
		own.projectID = r.URL.Query().Get("project_id")
	}
	if r.Body != nil {
		// The operation reads the body after it is named: what was read
		// comes first, then what is left of a body too large to name.
		body, err := io.ReadAll(io.LimitReader(r.Body, maxApprovedBody+1))
		if err == nil && len(body) <= maxApprovedBody {
			if sum, err := service.OwnRequestSHA256(r.Method, r.URL.Path, r.URL.Query(), body); err == nil {
				own.sha256 = sum
			}
		}
		r.Body = struct {
			io.Reader
			io.Closer
		}{io.MultiReader(bytes.NewReader(body), r.Body), r.Body}
	} else if sum, err := service.OwnRequestSHA256(r.Method, r.URL.Path, r.URL.Query(), nil); err == nil {
		own.sha256 = sum
	}
	recorded := &statusRecorder{ResponseWriter: w, status: http.StatusOK}
	o.Router.ServeHTTP(recorded, r.WithContext(context.WithValue(r.Context(), ownRequestKey{}, own)))
	if own.finish != nil {
		own.finish(recorded.status < http.StatusBadRequest)
	}
}

// pathArg is the value of the path parameter name in a route's arguments,
// which follow its pattern's parameters in order.
func pathArg(pattern string, args []string, name string) string {
	i := 0
	for part := range strings.SplitSeq(pattern, "/") {
		if !strings.HasPrefix(part, "{") || !strings.HasSuffix(part, "}") {
			continue
		}
		if strings.Trim(part, "{}") == name && i < len(args) {
			value, err := url.PathUnescape(args[i])
			if err != nil {
				return args[i]
			}
			return value
		}
		i++
	}
	return ""
}

// statusRecorder notes the status a handler answers with.
type statusRecorder struct {
	http.ResponseWriter
	status int
	wrote  bool
}

func (s *statusRecorder) WriteHeader(status int) {
	if !s.wrote {
		s.status, s.wrote = status, true
	}
	s.ResponseWriter.WriteHeader(status)
}

func (s *statusRecorder) Write(p []byte) (int, error) {
	s.wrote = true
	return s.ResponseWriter.Write(p)
}

// Unwrap lets http.ResponseController reach the writer underneath.
func (s *statusRecorder) Unwrap() http.ResponseWriter { return s.ResponseWriter }

// OwnDecisions asks a person to approve an agent's call of an approved
// operation: the [service.DecisionService] methods the API needs.
type OwnDecisions interface {
	AdmitOwnOperation(ctx context.Context, op service.OwnOperation, approvalURL func(approvalID string) string) (*domain.Decision, error)
	FinishOwnOperation(ctx context.Context, decision *domain.Decision, succeeded bool) error
}

// WithOwnDecisions lets an agent's call of an approved operation ask for a
// person's approval, whose page approvalURL names, instead of being refused.
func (s *SecurityHandler) WithOwnDecisions(decisions OwnDecisions, approvalURL func(approvalID string) string) *SecurityHandler {
	s.ownDecisions = decisions
	s.approvalURL = approvalURL
	return s
}

// asksApproval reports whether an agent's call of operation, with a token
// asserted or not, waits for a person's approval.
func (s SecurityHandler) asksApproval(ctx context.Context, operation api.OperationName, asserted bool) bool {
	if !approvedOperations[operation] {
		return false
	}
	if !platformOnlyApproved[operation] || asserted {
		return true
	}
	own := ownRequestFrom(ctx)
	return own != nil && s.platformProjectID != "" && own.projectID == s.platformProjectID
}

// admitApproved lets an agent's call of an approved operation through once
// a person approved this very request, and otherwise answers with the
// approval to give (auth.approval_required, with its URL). A request the
// API could not name is refused outright.
func (s SecurityHandler) admitApproved(ctx context.Context, token *service.AccessToken) error {
	own := ownRequestFrom(ctx)
	if s.ownDecisions == nil || own == nil || own.sha256 == "" {
		return domain.ErrAuthApprovalRequired()
	}
	caller := domain.DecisionCallerChain{
		UserID:       token.UserID,
		ClientID:     token.ClientID,
		DelegationID: token.DelegationID,
		Grantor:      token.Grantor,
		Scopes:       token.Scopes,
	}
	if token.Actor != nil {
		act, err := json.Marshal(token.Actor)
		if err != nil {
			return domain.ErrInternal(err).WithMessage("failed to record who acts")
		}
		caller.Act = act
	}
	audience := s.audience
	if throughEndpoint(ctx) && s.endpointAudience != "" {
		audience = s.endpointAudience
	}
	decision, err := s.ownDecisions.AdmitOwnOperation(ctx, service.OwnOperation{
		ProjectID:       token.ProjectID,
		API:             audience,
		Operation:       own.operationID,
		TargetProjectID: own.projectID,
		Method:          own.method,
		Path:            own.path,
		RequestSHA256:   own.sha256,
		Caller:          caller,
	}, s.approvalURL)
	if err != nil {
		return err
	}
	own.approved = true
	own.finish = func(succeeded bool) {
		// The outcome is written after the answer is, whatever became of
		// the request's own context.
		if err := s.ownDecisions.FinishOwnOperation(context.WithoutCancel(ctx), decision, succeeded); err != nil {
			errlog.LogFault(ctx, err)
		}
	}
	return nil
}
