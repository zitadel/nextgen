package login

import (
	"bytes"
	"cmp"
	"crypto/sha256"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/a-h/templ"
	"go.zitadel.com/zitadel/v5/api"
	"go.zitadel.com/zitadel/v5/login/view"
)

// Mount serves the login at prefix on mux: GET renders the current step and
// POST submits it, every step a plain form, so the whole password path
// works with JavaScript off. A signed-in user gets the session cookie the
// Zitadel SDKs read and lands on the flow's redirect, else on
// cfg.PostSignInURL.
func Mount(mux *http.ServeMux, prefix string, cfg Config) error {
	flow, err := NewFlow(cfg)
	if err != nil {
		return err
	}
	prefix = strings.TrimSuffix(prefix, "/")
	h := &handler{
		cfg:   cfg,
		flow:  flow,
		texts: Texts{Locale: cfg.Locale},
		log:   cfg.logger(),
		css:   tokensCSS + loginCSS,
		// Each step loads at most one of these, and only when it needs it.
		// The passkey glue listens, so it comes before its atom; the sign-up
		// glue calls a global its bundle leaves, so it comes after.
		scripts: map[string]string{
			"passkey.js":    passkeyFormJS + passkeyStandaloneJS,
			"signup-pow.js": signupPowStandaloneJS + signupPowFormJS,
		},
		path: prefix + "/",
		// The __Host- prefix needs Path=/ and makes the cookie unsettable by
		// a sibling subdomain, the one way to plant a flow; over plain http
		// the prefix is not allowed, and the login's own path will do.
		cookie: &http.Cookie{Path: prefix + "/", HttpOnly: true, SameSite: http.SameSiteLaxMode},
	}
	if cfg.secure() {
		h.cookiePrefix = "__Host-"
		h.cookie = &http.Cookie{Path: "/", Secure: true, HttpOnly: true, SameSite: http.SameSiteLaxMode}
	}
	mux.HandleFunc("GET "+prefix+"/{$}", h.get)
	mux.HandleFunc("POST "+prefix+"/{$}", h.post)
	h.etags = make(map[string]string, len(h.scripts))
	for name, body := range h.scripts {
		h.etags[name] = fmt.Sprintf(`"%x"`, sha256.Sum256([]byte(body)))
		mux.HandleFunc("GET "+prefix+"/"+name, h.script(name))
	}
	return nil
}

// Handler is the login as a handler of its own, serving at the root of
// wherever it is put. Under a path, Mount it instead: its redirects are
// relative to the request path, which a StripPrefix hides.
func Handler(cfg Config) (http.Handler, error) {
	mux := http.NewServeMux()
	return mux, Mount(mux, "", cfg)
}

type handler struct {
	cfg   Config
	flow  *Flow
	texts Texts
	log   *slog.Logger
	css   string
	// scripts are the browser assets a step may load, by the name they are
	// served under; etags are their hashes, taken once in Mount.
	scripts map[string]string
	etags   map[string]string
	// path is the login's route, where its cookie and redirects point.
	path string
	// cookie is the browser's copy of a flow cookie, without a name or a
	// value: each flow has its own name, so both are set per flow.
	cookie *http.Cookie
	// cookiePrefix is "__Host-" where the origin allows it, else empty.
	cookiePrefix string
}

// flowCookieName is what the browser keeps flowID's state under: the API's
// own name, with the prefix the origin allows.
func (h *handler) flowCookieName(flowID string) string {
	return h.cookiePrefix + FlowCookieName(flowID)
}

// request is a driver for one request, seeded with the browser's copy of
// the flow cookie.
func (h *handler) request(r *http.Request) *Flow {
	f := *h.flow
	f.UserAgent, f.ClientIP = r.UserAgent(), clientIP(r)
	// A flow's cookie is named after it, so only the flow this request names
	// can be seeded. A request naming none is starting a new flow.
	if id := r.URL.Query().Get("flow"); id != "" {
		if c, err := r.Cookie(h.flowCookieName(id)); err == nil {
			f.CookieName, f.Cookie = FlowCookieName(id), c.Value
		}
	}
	return &f
}

// clientIP is the address the browser reached this host from: the first
// forwarded hop when the host sits behind a proxy, else the peer.
//
// shortcut: a client that sets X-Forwarded-For itself is believed, as the
// API believes this host. Read it from a trusted proxy's own header when one
// is configured.
func clientIP(r *http.Request) string {
	if hop, _, _ := strings.Cut(r.Header.Get("X-Forwarded-For"), ","); strings.TrimSpace(hop) != "" {
		return strings.TrimSpace(hop)
	}
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}

// get renders the step of the flow named in the query, resuming it after a
// POST, a reload or an SSO return; without one a new flow starts, and so
// does one the API no longer knows.
func (h *handler) get(w http.ResponseWriter, r *http.Request) {
	flow := h.request(r)
	var res *api.FlowResponse
	var err error
	continued := false
	if id := r.URL.Query().Get("flow"); id != "" && flow.Cookie != "" {
		res, err = flow.Step(r.Context(), id)
		continued = true
	} else {
		res, err = flow.Start(r.Context())
	}
	if err != nil {
		h.fail(w, r, err)
		return
	}
	// Only a step this browser was already on can carry what the submission
	// before it said. A flow that starts here was not asked for by the URL
	// that named one, so a link could otherwise open a brand-new sign-in
	// already showing "Wrong password."
	if !continued {
		h.finish(w, r, flow, res, false)
		return
	}
	// The error of the submission that redirected here: the API reports it
	// on the refused submission only, not on a later read of the step. Only
	// a key the API could have sent is shown, never free text off a URL.
	if key := r.URL.Query().Get("error"); key != "" && h.texts.knownErrors(key, fieldNames(res.Step)) {
		res.Step.Error = api.NewOptNilString(key)
	}
	// The notice of that submission too: a sign-in the API moved to sign-up
	// says so once, on the response that moved it, and the step read after
	// the redirect no longer carries it.
	if key := r.URL.Query().Get("notice"); key != "" && h.knownNotice(key) {
		res.Step.Notice = api.NewOptNilString(key)
	}
	h.finish(w, r, flow, res, false)
}

// post submits the form's action with its other values and, after a passkey
// ceremony, the proof passkey-form.js put in challenge_response, or starts
// the sign-in with the chosen provider, and sends the browser back to get.
func (h *handler) post(w http.ResponseWriter, r *http.Request) {
	flow := h.request(r)
	id := r.URL.Query().Get("flow")
	r.Body = http.MaxBytesReader(w, r.Body, 64<<10)
	if err := r.ParseForm(); err != nil || id == "" || flow.Cookie == "" {
		h.restart(w, r)
		return
	}
	var res *api.FlowResponse
	var err error
	if r.PostForm.Get("action") == "sso" {
		res, err = flow.SubmitSSO(r.Context(), id, r.PostForm.Get("sso_provider_id"), h.cfg.PublicOrigin+h.path+"?flow="+url.QueryEscape(id))
	} else {
		var challenge *api.FlowSubmitRequestChallengeResponse
		if raw := r.PostForm.Get("challenge_response"); raw != "" {
			challenge = new(api.FlowSubmitRequestChallengeResponse)
			if err := challenge.UnmarshalJSON([]byte(raw)); err != nil {
				http.Error(w, "challenge_response is not the atom's result", http.StatusBadRequest)
				return
			}
		}
		fields := make(map[string]string, len(r.PostForm))
		for name := range r.PostForm {
			if name != "action" && name != "challenge_response" {
				fields[name] = r.PostForm.Get(name)
			}
		}
		res, err = flow.Submit(r.Context(), id, r.PostForm.Get("action"), fields, challenge)
	}
	if err != nil {
		// A gate answer that was stale, spent or never given is not a dead
		// end: reading the step again issues a fresh puzzle for the browser
		// to answer, which is the retry the sign-up glue counts on.
		if e, ok := errors.AsType[*APIError](err); ok && e.Code == proofInvalid {
			q := url.Values{"flow": {id}, "error": {"error.signup_check_failed"}}
			http.Redirect(w, r, "?"+q.Encode(), http.StatusSeeOther)
			return
		}
		h.fail(w, r, err)
		return
	}
	h.finish(w, r, flow, res, true)
}

// finish answers with res: a signed-in user gets the session cookie and a
// redirect, an SSO step the provider's URL, a terminal step without a user
// its page, a POST the redirect back to the step, and a GET the page. Every
// other answer hands the rotated flow cookie on.
func (h *handler) finish(w http.ResponseWriter, r *http.Request, flow *Flow, res *api.FlowResponse, posted bool) {
	if res.Step.Complete.IsSet() {
		h.setFlowCookie(w, h.flowCookieName(res.ID), "", 0)
		token, ok := res.HandoffToken.Get()
		if !ok {
			// A terminal step with nobody to sign in, such as "no account":
			// shown once, since the API answers a later read with 410.
			h.render(w, r, res)
			return
		}
		session, maxAge, err := flow.Exchange(r.Context(), token)
		if err != nil {
			h.fail(w, r, err)
			return
		}
		secure := h.cfg.secure()
		http.SetCookie(w, &http.Cookie{
			Name:     sessionCookieName(h.cfg.ProjectID, secure),
			Value:    session,
			Path:     "/",
			MaxAge:   maxAge,
			HttpOnly: true,
			Secure:   secure,
			SameSite: http.SameSiteLaxMode,
		})
		w.Header().Set("Cache-Control", "private, no-store")
		http.Redirect(w, r, cmp.Or(optURL(res.RedirectURI), optURL(res.Step.RedirectURL), h.cfg.PostSignInURL, "/"), http.StatusSeeOther)
		return
	}
	// Only when the API rotated it: a plain step read re-seals nothing, and
	// re-sending the browser's own value without the API's Max-Age would
	// turn it into a cookie that dies with the browser.
	if name := h.flowCookieName(res.ID); flow.Cookie != "" && flow.Cookie != browserCookie(r, name) {
		h.setFlowCookie(w, name, flow.Cookie, flow.CookieMaxAge)
		h.expireSurplusFlowCookies(w, r, name, h.replacedFlowCookie(r, res.ID))
	}
	if to := optURL(res.Step.RedirectURL); to != "" {
		http.Redirect(w, r, to, http.StatusSeeOther)
		return
	}
	if posted {
		q := url.Values{"flow": {res.ID}}
		if key, ok := res.Step.Error.Get(); ok {
			q.Set("error", key)
		}
		if key, ok := res.Step.Notice.Get(); ok {
			q.Set("notice", key)
		}
		http.Redirect(w, r, "?"+q.Encode(), http.StatusSeeOther)
		return
	}
	h.render(w, r, res)
}

func (h *handler) render(w http.ResponseWriter, r *http.Request, res *api.FlowResponse) {
	title := h.texts.Text(res.Step.Texts.Value.TitleKey.Or("identifier.title"))
	step := view.Step(res.Step, h.texts, "?flow="+url.QueryEscape(res.ID))
	var body bytes.Buffer
	if err := view.Page(cmp.Or(h.cfg.Locale, "en"), title, h.css).Render(templ.WithChildren(r.Context(), step), &body); err != nil {
		h.fail(w, r, err)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	// A login page in a frame is clickjacking.
	w.Header().Set("Content-Security-Policy", "frame-ancestors 'none'")
	_, _ = w.Write(body.Bytes())
}

// passkeyJS serves the passkey step's script, which is part of the binary:
// cached by the browser and revalidated against its ETag, so an update
// reaches it with the page.
func (h *handler) script(name string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("ETag", h.etags[name])
		w.Header().Set("Cache-Control", "no-cache")
		http.ServeContent(w, r, name, time.Time{}, strings.NewReader(h.scripts[name]))
	}
}

// fail answers an error: a flow the API will not continue starts over,
// anything else is logged in full and told to the browser only in general.
func (h *handler) fail(w http.ResponseWriter, r *http.Request, err error) {
	if Restartable(err) {
		h.restart(w, r)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	// A 4xx is the request's own fault and will fail the same way however
	// often it is sent: answer in kind, and keep it out of the error log,
	// which anyone could otherwise fill one malformed POST at a time.
	if e, ok := errors.AsType[*APIError](err); ok && ClientError(err) {
		h.log.InfoContext(r.Context(), "login: request refused", "err", err, "route", r.Pattern)
		http.Error(w, h.message(string(e.Code), true), e.Status)
		return
	}
	h.log.ErrorContext(r.Context(), "login: request failed", "err", err, "route", r.Pattern)
	http.Error(w, h.message("", false), http.StatusBadGateway)
}

// restart drops the flow the browser holds and sends it to a fresh one.
func (h *handler) restart(w http.ResponseWriter, r *http.Request) {
	if id := r.URL.Query().Get("flow"); id != "" {
		h.setFlowCookie(w, h.flowCookieName(id), "", 0)
	}
	http.Redirect(w, r, h.path, http.StatusSeeOther)
}

// browserCookie is the value the browser sent under name, or "".
func browserCookie(r *http.Request, name string) string {
	if c, err := r.Cookie(name); err == nil {
		return c.Value
	}
	return ""
}

// maxFlowCookies is how many flow cookies one browser may hold, as the API
// caps them (maxFlowCookies in its flow_cookie.go). The API cannot hold the
// line here: it is told about one flow cookie per request, and only the
// first Set-Cookie of its answer reaches the driver, so its deletions would
// not arrive. The host counts them instead.
const maxFlowCookies = 3

// expireSurplusFlowCookies clears the oldest flow cookies the browser holds,
// so that adding keep leaves it with no more than the cap. A browser sends
// its cookies oldest first (RFC 6265 §5.4), and re-sealing one keeps its
// age, so the oldest is the flow that started first.
func (h *handler) expireSurplusFlowCookies(w http.ResponseWriter, r *http.Request, keep, stale string) {
	var held []string
	for _, c := range r.Cookies() {
		if !strings.HasPrefix(c.Name, h.cookiePrefix+flowCookiePrefix) || c.Name == keep {
			continue
		}
		if c.Name == stale {
			// The flow moved to another id, so the cookie it stood under is
			// spent: drop it instead of counting it as another live flow.
			h.setFlowCookie(w, c.Name, "", 0)
			continue
		}
		held = append(held, c.Name)
	}
	for _, name := range held[:max(len(held)+1-maxFlowCookies, 0)] {
		h.setFlowCookie(w, name, "", 0)
	}
}

// replacedFlowCookie is the cookie of the flow the request named when the
// answer stands under another id, as a pivot or a pop leaves it; "" when the
// flow kept its id.
func (h *handler) replacedFlowCookie(r *http.Request, id string) string {
	if was := r.URL.Query().Get("flow"); was != "" && was != id {
		return h.flowCookieName(was)
	}
	return ""
}

// knownNotice reports whether key is a notice the API could have sent: one
// the catalogs name. It keeps a URL-borne notice from carrying free text.
func (h *handler) knownNotice(key string) bool {
	if !strings.HasPrefix(key, "notice.") {
		return false
	}
	_, ok := h.texts.lookup(key)
	return ok
}

// message is the copy for an API error code, which is not a catalog key:
// `flow.invalid_action` names no sentence. A code the catalogs cannot
// resolve reads as a generic failure rather than as itself, while the code
// itself stays in the log. client tells the two generics apart: a refusal
// the request caused will fail the same way however long the visitor waits,
// so it is not the one that asks them to.
func (h *handler) message(code string, client bool) string {
	if code != "" {
		if msg := h.texts.Errors("", code)[0]; msg != code {
			return msg
		}
	}
	if client {
		return h.texts.Text("error.outcome_unhandled")
	}
	return h.texts.Text("error.sign_in_server.title") + " " + h.texts.Text("error.sign_in_server.body")
}

// proofInvalid is the API's code for a sign-up gate answer it will not take.
const proofInvalid api.ErrorCode = "flow.proof_invalid"

// setFlowCookie hands the browser its copy of the flow cookie, expiring
// with the API's; an empty value clears it. Lax, not the API's Strict: a
// provider's callback sends the browser back here cross-site, with it.
func (h *handler) setFlowCookie(w http.ResponseWriter, name, value string, maxAge int) {
	c := *h.cookie
	c.Name = name
	c.Value = value
	c.MaxAge = maxAge
	if value == "" {
		c.MaxAge = -1
	}
	http.SetCookie(w, &c)
}

// sessionCookieName is the name the Zitadel SDKs keep a project's session
// under: `__Host-zitadel_session_<project>`, or without the prefix and
// Secure over plain http, where Safari refuses Secure on loopback.
func sessionCookieName(projectID string, secure bool) string {
	if secure {
		return "__Host-zitadel_session_" + projectID
	}
	return "zitadel_session_" + projectID
}

func fieldNames(step api.FlowStep) []string {
	names := make([]string, len(step.Fields))
	for i, f := range step.Fields {
		names[i] = f.Name
	}
	return names
}

func optURL(u api.OptURI) string {
	if !u.Set {
		return ""
	}
	return u.Value.String()
}
