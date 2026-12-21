package api

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"net/url"
	"strings"

	"github.com/zitadel/nextgen/internal/api/middleware"
	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/errorpage"
	"github.com/zitadel/nextgen/internal/httputil"
	"github.com/zitadel/nextgen/internal/instrumentation/errlog"
	"github.com/zitadel/nextgen/internal/service"
)

// The one page for every failed callback: the handler has no return target to
// send the browser to, so it offers no way on, and one page for unknown,
// consumed and tampered states alike means a state value cannot be probed.
// Nothing from the request is reflected into it.
const (
	idpCallbackFailedTitle       = "Sign-in failed"
	idpCallbackFailedDescription = "The sign-in could not be completed. Return to the application and try again."
)

// ssoCallbackProcessor is the service half of the callback route
// ([service.FlowSSOCallback]).
type ssoCallbackProcessor interface {
	Process(ctx context.Context, in service.FlowSSOCallbackInput) (service.FlowSSOCallbackOutput, error)
}

// IDPCallbackHandler answers the provider's redirect on [IDPCallbackPattern]. It
// is a plain net/http handler, not an API operation: the request shape is
// RFC 6749's, the browser arriving here carries no API credential, and the
// response is a redirect or an error page, never JSON.
type IDPCallbackHandler struct {
	callback ssoCallbackProcessor
	cell     string
}

func NewIDPCallbackHandler(callback ssoCallbackProcessor) *IDPCallbackHandler {
	return &IDPCallbackHandler{callback: callback, cell: domain.DefaultCellID}
}

// WithCell sets the cell this server holds the projects of. A callback on the
// path without a project whose state names another cell's project is sent on
// to the project's own path, which the edge routes to that cell; one on a
// project's path that names another cell's project is answered 421, as every
// project path is.
func (h *IDPCallbackHandler) WithCell(cellID string) *IDPCallbackHandler {
	h.cell = cellID
	return h
}

func (h *IDPCallbackHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	// The route is not an ogen operation, so it sets its own operation id for
	// the request log and the request.api event: one key for both mounts.
	ctx := middleware.WithOperationIDContext(r.Context(), "idpCallback")
	// For the same reason it names the request's server span itself.
	if span, ok := middleware.ServerSpan(ctx); ok {
		span.SetName("idpCallback")
	}
	if r.Method != http.MethodGet {
		w.Header().Set("Allow", http.MethodGet)
		errlog.Log(ctx, domain.ErrRequestMethodNotAllowed())
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	query := r.URL.Query()
	pathProject := r.PathValue(idpCallbackProjectWildcard)
	if h.misdirected(w, r, pathProject, query.Get("state")) {
		return
	}
	in := service.FlowSSOCallbackInput{
		PathProjectID:    pathProject,
		ConnectionSlug:   r.PathValue(idpCallbackSlugWildcard),
		State:            query.Get("state"),
		Code:             query.Get("code"),
		Error:            query.Get("error"),
		ErrorDescription: query.Get("error_description"),
		ErrorURI:         query.Get("error_uri"),
		Issuer:           query.Get("iss"),
	}
	// The cookie name depends on the scheme of this request, the same way the
	// submit chose it (see ssoBindingCookieName); a missing cookie stays "",
	// which never matches the record.
	if cookie, err := r.Cookie(ssoBindingCookieName(cookieSecureFromContext(ctx))); err == nil {
		in.BindingNonce = cookie.Value
	}
	// The response is per-user and single-use either way.
	w.Header().Set("Cache-Control", "private, no-store")
	out, err := h.callback.Process(ctx, in)
	if out.Failure != nil {
		// The ceremony failed and the step shows the key; the cause is the
		// operator's, logged whatever the answer below, even when storing
		// the key failed too. An internal cause is a bug in the process, not
		// an outcome of the ceremony.
		level := slog.LevelWarn
		if errors.Is(out.Failure.Cause, domain.ErrInternal(nil)) {
			level = slog.LevelError
		}
		errlog.LogLevel(ctx, level, out.Failure.Cause,
			slog.String("step_error", out.Failure.Key),
			slog.String("project_id", out.ProjectID),
			slog.String("slug", out.Slug),
		)
	}
	if errors.Is(err, domain.ErrSSOStateInvalid()) {
		errlog.Log(ctx, err)
		writeIDPCallbackErrorPage(w, r, http.StatusBadRequest)
		return
	}
	if err != nil {
		// A ceremony failure is answered with a step error; what reaches here
		// is a bug in the process, logged with its cause before the
		// cause-free page.
		errlog.LogFault(ctx, err)
		writeIDPCallbackErrorPage(w, r, http.StatusInternalServerError)
		return
	}
	// The target was checked when the sign-in started. It is checked again
	// where it is used, so a target stored before the check was as strict as it
	// is now can never be redirected to.
	if _, err := httputil.ParseRedirectTarget(out.ReturnTarget); err != nil {
		errlog.LogFault(ctx, domain.ErrInternal(err).WithMessage("sso callback return target refused"),
			slog.String("return_target", out.ReturnTarget))
		writeIDPCallbackErrorPage(w, r, http.StatusInternalServerError)
		return
	}
	http.Redirect(w, r, out.ReturnTarget, http.StatusSeeOther)
}

// misdirected answers a callback this server does not hold the project of,
// and reports whether it did. Only the project's id is read, before any
// lookup, as for every project path (projectCellRefusal).
//
//   - On a project's path (pathProject set), another cell's project is 421,
//     a page naming no cell: the edge sends the path to the right cell, so
//     only a misconfigured edge gets here.
//   - On the path without a project, the state names the project. A
//     provider registered before the project's cell was in the path sends
//     the browser here, which in a deployment with cells is the platform: a
//     project of another cell is sent on, 303, to its own path on the same
//     origin, relative so that the SDK's proxy keeps it on the app (see
//     ontoThisApp in sdk-core). Nothing of the callback is read or kept on
//     the way: the code passes through the browser only.
func (h *IDPCallbackHandler) misdirected(w http.ResponseWriter, r *http.Request, pathProject, state string) bool {
	if pathProject != "" {
		if place, _ := domain.PlaceProject(pathProject, h.cell); place == domain.ProjectHere {
			return false
		}
		errlog.Log(r.Context(), domain.ErrCellMisdirected().WithMessage("the callback names a project of another cell"))
		writeIDPCallbackErrorPage(w, r, http.StatusMisdirectedRequest)
		return true
	}
	project := domain.SSOStateProjectID(state)
	if place, _ := domain.PlaceProject(project, h.cell); place != domain.ProjectElsewhere || !plainProjectID(project) {
		// Here, or nowhere: an unknown state, or one whose project is no id
		// a server mints, is the processor's to refuse, with the one page
		// every failed callback gets. The state is the browser's to write,
		// so only an id of letters and digits is sent on.
		return false
	}
	target := "../" + url.PathEscape(project) + "/" + url.PathEscape(r.PathValue(idpCallbackSlugWildcard)) + "/callback"
	if r.URL.RawQuery != "" {
		target += "?" + r.URL.RawQuery
	}
	w.Header().Set("Cache-Control", "private, no-store")
	w.Header().Set("Location", target)
	w.WriteHeader(http.StatusSeeOther)
	return true
}

// plainProjectID reports whether id is proj_<cell>_<body> with a body of
// letters and digits alone, as every minted id is: a state carrying
// anything else is not sent on to a path built from it.
func plainProjectID(id string) bool {
	_, body, ok := strings.Cut(strings.TrimPrefix(id, string(domain.PrefixProject)+"_"), "_")
	if !ok || body == "" {
		return false
	}
	for _, r := range body {
		if (r < '0' || r > '9') && (r < 'A' || r > 'Z') && (r < 'a' || r > 'z') {
			return false
		}
	}
	return true
}

func writeIDPCallbackErrorPage(w http.ResponseWriter, r *http.Request, status int) {
	errorpage.Write(w, r, errorpage.Page{
		Status:      status,
		Title:       idpCallbackFailedTitle,
		Description: idpCallbackFailedDescription,
	})
}
