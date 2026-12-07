package domain

import (
	"encoding/json"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"time"
)

// A login is the sign-in experience one or more URLs of a project serve: the
// flow definitions it runs, its branding, the connections it offers and the
// policies it tightens. It replaces the release and the deployment as what a
// person or an agent edits: each save is an immutable revision, and saving one
// makes it live on the login's targets at once (POC for "logins instead of
// releases"). Rolling back is saving an earlier revision's content again.
//
// Users, the user schema and the security floor stay on the project, shared
// by every login: a login may tighten a policy of the floor, never loosen it.

// PrefixLogin namespaces login ids ("lgn_01KX..."), the id a login keeps
// across its revisions (ADR 063).
const PrefixLogin ResourcePrefix = "lgn"

// PrefixLoginRevision namespaces login revision ids ("lgnrev_01KX...").
const PrefixLoginRevision ResourcePrefix = "lgnrev"

// MaxLoginPreviewURLs caps the preview URLs one login serves.
const MaxLoginPreviewURLs = MaxDeploymentTargets

func ErrLoginNotFound() Error {
	return newError(PrefixLogin.ErrorCodePrefix("not_found"), "login: not found", nil, nil)
}

// ErrLoginInvalid refuses a login revision; WithMessage says why.
func ErrLoginInvalid(details any) Error {
	return newError(PrefixLogin.ErrorCodePrefix("invalid"), "login: invalid", details, nil)
}

// LoginLoosensFloorDetails names each policy setting a login would loosen.
type LoginLoosensFloorDetails struct {
	Operation string   `json:"operation"`
	Settings  []string `json:"settings"`
}

// ErrLoginLoosensFloor refuses a login whose policy is weaker than the
// project's floor in some setting: a login can tighten the floor, never
// loosen it, or an attacker would pick the weakest login.
func ErrLoginLoosensFloor(details LoginLoosensFloorDetails) Error {
	return newError(PrefixLogin.ErrorCodePrefix("loosens_floor"),
		"login: a policy may tighten the project's floor, never loosen it", details, nil)
}

// ErrLoginTargetTaken refuses a target another login already serves.
func ErrLoginTargetTaken(details map[string]string) Error {
	return newError(PrefixLogin.ErrorCodePrefix("target_taken"), "login: another login already serves this target", details, nil)
}

// ErrLoginConnectionNotFound refuses a login offering a connection slug the
// project's library does not hold.
func ErrLoginConnectionNotFound(details map[string]string) Error {
	return newError(PrefixLogin.ErrorCodePrefix("connection_not_found"), "login: the project has no connection with this slug", details, nil)
}

// ErrLoginRevisionConflict reports another save of the same login in the
// same instant. Retrying saves on top of it.
func ErrLoginRevisionConflict() Error {
	return newError(PrefixLogin.ErrorCodePrefix("revision_conflict"), "login: another revision of the same login was saved at the same instant; retry", nil, nil)
}

func ErrLoginPermissionDenied() Error {
	return newError(PrefixLogin.ErrorCodePrefix("permission_denied"), "login: the caller's project role does not allow this operation", nil, nil)
}

// LoginTargets is where a login is live: every primary origin of the project
// (and callers that send no Origin), or a list of preview URLs. One login
// per project serves primary.
type LoginTargets struct {
	Primary     bool     `json:"primary,omitempty"`
	PreviewURLs []string `json:"preview_urls,omitempty"`
}

// DeployTo is where the login's revisions deploy.
func (t LoginTargets) DeployTo() DeployTo {
	if t.Primary {
		return DeployToPrimary()
	}
	return DeployToPreviews(t.PreviewURLs)
}

// LoginFlow is one flow definition a login runs, pinned at the revision the
// save resolved.
type LoginFlow struct {
	Name       string `json:"name"`
	RevisionID string `json:"revision_id"`
}

// LoginPolicy is one policy the login tightens: an operation and its config,
// which every setting must be at least as strict as the project's floor.
type LoginPolicy struct {
	Operation string          `json:"operation"`
	Config    json.RawMessage `json:"config"`
}

// LoginBody is the content of one login revision.
type LoginBody struct {
	Targets LoginTargets `json:"targets"`
	Flows   []LoginFlow  `json:"flows"`
	// BrandingRevisionID is the branding revision the login renders, "" for
	// the built-in branding.
	BrandingRevisionID string `json:"branding_revision_id,omitempty"`
	// Connections are the slugs of the project connections the login
	// offers. They are read live: a connection's newest revision applies
	// without a save of the login.
	Connections []string      `json:"connections"`
	Policies    []LoginPolicy `json:"policies"`
	Message     *string       `json:"message,omitempty"`
	// RevertedFrom names the revision a revert copied.
	RevertedFrom *string `json:"reverted_from,omitempty"`
}

// LoginLive is where a login revision went live: the release the server
// compiled from it and the deployment that serves it. Neither is shown to a
// person; they are how the sign-in path pins the revision a flow started on.
type LoginLive struct {
	ReleaseID    string
	DeploymentID string
}

// Login is one revision of a project's login. ID is shared by every revision
// of the login; RevisionID names this one.
type Login struct {
	ProjectID  string
	ID         string
	RevisionID string
	Slug       string
	Body       LoginBody
	// CreatedBy and CreatedByType record who saved the revision: a person, an
	// agent through MCP or a CI job (zitadel apply).
	CreatedBy     *string
	CreatedByType *EventActorType
	// CreatedAt is when the login was first saved; UpdatedAt when this
	// revision was.
	CreatedAt time.Time
	UpdatedAt time.Time
}

// LoginField enumerates the fields of Login that reads filter and order on.
type LoginField uint8

const (
	LoginFieldUnspecified LoginField = iota
	LoginFieldProjectID
	LoginFieldID
	LoginFieldSlug
	LoginFieldRevisionID
	LoginFieldCreatedAt
	LoginFieldUpdatedAt
)

var loginSlugPattern = regexp.MustCompile(`^[a-z0-9]([a-z0-9-]{0,62}[a-z0-9])?$`)

// ValidLoginSlug reports whether slug names a login: lower case letters,
// digits and dashes, 1 to 64 characters, no dash at either end.
func ValidLoginSlug(slug string) bool {
	return loginSlugPattern.MatchString(slug)
}

// NormalizeLoginBody validates a login's content and puts it in canonical
// form: targets and connections sorted and deduplicated, policies one per
// operation in operation order. Whether the connections, flows and branding
// exist, and whether the policies tighten the floor, is the service's to
// check against the project.
func NormalizeLoginBody(body LoginBody) (LoginBody, error) {
	if body.Targets.Primary && len(body.Targets.PreviewURLs) > 0 {
		return body, ErrLoginInvalid(nil).WithMessage("a login serves primary or a list of preview URLs, not both")
	}
	if !body.Targets.Primary {
		if len(body.Targets.PreviewURLs) == 0 {
			return body, ErrLoginInvalid(nil).WithMessage("a login needs a target: primary or at least one preview URL")
		}
		urls := make([]string, 0, len(body.Targets.PreviewURLs))
		for _, raw := range body.Targets.PreviewURLs {
			normalized, err := NormalizeOrigin(strings.TrimSpace(raw))
			if err != nil {
				return body, ErrLoginInvalid(map[string]string{"preview_url": raw}).WithMessage(raw + " is not an origin")
			}
			urls = append(urls, normalized)
		}
		urls = slices.Compact(slices.Sorted(slices.Values(urls)))
		if len(urls) > MaxLoginPreviewURLs {
			return body, ErrLoginInvalid(nil).WithMessage(fmt.Sprintf("a login serves at most %d preview URLs", MaxLoginPreviewURLs))
		}
		body.Targets.PreviewURLs = urls
	}

	if len(body.Flows) == 0 {
		return body, ErrLoginInvalid(nil).WithMessage("a login runs at least one flow definition")
	}
	seenFlows := map[string]bool{}
	for _, flow := range body.Flows {
		if strings.TrimSpace(flow.Name) == "" || strings.TrimSpace(flow.RevisionID) == "" {
			return body, ErrLoginInvalid(nil).WithMessage("a flow needs a name and a revision")
		}
		if seenFlows[flow.Name] {
			return body, ErrLoginInvalid(map[string]string{"flow": flow.Name}).WithMessage("flow " + flow.Name + " is listed twice")
		}
		seenFlows[flow.Name] = true
	}
	slices.SortFunc(body.Flows, func(a, b LoginFlow) int { return strings.Compare(a.Name, b.Name) })

	for _, slug := range body.Connections {
		if strings.TrimSpace(slug) == "" {
			return body, ErrLoginInvalid(nil).WithMessage("a connection slug is empty")
		}
	}
	body.Connections = slices.Compact(slices.Sorted(slices.Values(body.Connections)))
	if body.Connections == nil {
		body.Connections = []string{}
	}

	seenOps := map[string]bool{}
	for _, p := range body.Policies {
		if !LoginTightenableOperation(p.Operation) {
			return body, ErrLoginInvalid(map[string]string{"operation": p.Operation}).
				WithMessage("a login cannot tighten operation " + p.Operation)
		}
		if seenOps[p.Operation] {
			return body, ErrLoginInvalid(map[string]string{"operation": p.Operation}).
				WithMessage("operation " + p.Operation + " is listed twice")
		}
		seenOps[p.Operation] = true
	}
	slices.SortFunc(body.Policies, func(a, b LoginPolicy) int { return strings.Compare(a.Operation, b.Operation) })
	if body.Policies == nil {
		body.Policies = []LoginPolicy{}
	}
	return body, nil
}

// Policy is the login's policy for operation, nil when it tightens none.
func (b LoginBody) Policy(operation string) *LoginPolicy {
	for i := range b.Policies {
		if b.Policies[i].Operation == operation {
			return &b.Policies[i]
		}
	}
	return nil
}

// LiveDeploymentID and LiveReleaseID name the live configuration where a
// deployment and a release used to: with live config on, nothing is
// deployed, and a request is served the newest revision of every resource.
// A sign-in that sealed them reads live config again on every step, so a
// policy tightened mid-sign-in applies to it.
const (
	LiveDeploymentID = "dep_live"
	LiveReleaseID    = "rel_live"
)

// LiveReleaseIDFor is the id of the live configuration as login serves it:
// a sign-in seals it, so every later step reads live config through the same
// login. An empty slug is the project's configuration without a login.
func LiveReleaseIDFor(slug string) string {
	if slug == "" {
		return LiveReleaseID
	}
	return LiveReleaseID + ":" + slug
}

// ParseLiveReleaseID reports whether id names live configuration, and the
// login it was served through, "" for none.
func ParseLiveReleaseID(id string) (slug string, ok bool) {
	if id == LiveReleaseID {
		return "", true
	}
	if rest, found := strings.CutPrefix(id, LiveReleaseID+":"); found {
		return rest, true
	}
	return "", false
}

// NewLiveRelease is the in-memory release live config hands the rest of the
// server: content's pointers in canonical order, under id. Unlike
// [NewRelease] it refuses nothing: a revision with no handle or id is left
// out and a second revision of a resource ignored, so a sign-in never fails
// on bookkeeping. ok is false when content pins nothing at all.
func NewLiveRelease(projectID, id string, content ReleaseContent) (release *Release, ok bool) {
	var pointers []ReleasePointer
	add := func(kind ReleasePointerKind, handle, revisionID string) {
		if strings.TrimSpace(handle) == "" || strings.TrimSpace(revisionID) == "" {
			return
		}
		for _, p := range pointers {
			if p.Kind == kind && p.Handle == handle {
				return
			}
		}
		pointers = append(pointers, ReleasePointer{Kind: kind, Handle: handle, RevisionID: revisionID})
	}
	for _, schema := range content.Schemas {
		if schema.ObjectType != nil {
			add(ReleasePointerKindSchema, *schema.ObjectType, schema.URL)
		}
	}
	for _, flow := range content.FlowDefinitions {
		add(ReleasePointerKindFlowDefinition, flow.Name, flow.ID)
	}
	for _, idp := range content.IDPConnections {
		add(ReleasePointerKindIDP, idp.Slug, idp.RevisionID)
	}
	for _, application := range content.Applications {
		add(ReleasePointerKindApplication, application.Slug, application.RevisionID)
	}
	for _, policy := range content.Policies {
		add(ReleasePointerKindPolicy, policy.Operation, policy.RevisionID)
	}
	if content.Branding != nil {
		add(ReleasePointerKindBranding, ReleaseBrandingHandle, content.Branding.ID)
	}
	if content.OAuth != nil {
		add(ReleasePointerKindOauth, ReleaseOAuthHandle, content.OAuth.ID)
	}
	if content.Login != nil {
		add(ReleasePointerKindLogin, content.Login.Slug, content.Login.RevisionID)
	}
	if len(pointers) == 0 {
		return nil, false
	}
	slices.SortFunc(pointers, compareReleasePointers)
	return &Release{
		ProjectID:   projectID,
		ID:          id,
		ContentHash: releaseContentHash(pointers),
		Pointers:    pointers,
	}, true
}
