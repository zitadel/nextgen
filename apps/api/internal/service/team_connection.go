package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/zitadel/nextgen/internal/audit"
	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/storage/database"
)

// TeamConnectionTemplates are the provider kinds a team's connection names.
// Each fills the standard OIDC claims; they differ only in the button.
var TeamConnectionTemplates = []string{"okta", "entra", "google", "oidc"}

// teamConnectionDefaultScopes are asked of the provider when the caller names
// none.
var teamConnectionDefaultScopes = []string{"openid", "profile", "email"}

// teamConnectionEmailVerifiedClaim names the claim by which the template's
// provider vouches for the email. Entra ID sends no email_verified: its
// xms_edov (an optional claim the app registration adds) says the email's
// domain is verified by the user's tenant. Without it no one is created.
func teamConnectionEmailVerifiedClaim(template string) string {
	if template == "entra" {
		return "xms_edov"
	}
	return "email_verified"
}

// SetTeamConnectionInput is the whole of a team's connection, except
// ClientSecret, which is kept when nil.
type SetTeamConnectionInput struct {
	ProjectID      string
	TeamID         string
	Template       string
	DisplayName    string
	Issuer         string
	ClientID       string
	ClientSecret   *string
	Domains        []string
	Enabled        bool
	Scopes         []string
	ClaimMapping   map[string]string
	VerifiedClaims map[string]string
}

// TeamConnectionView is a team's connection as the API answers it: the row
// and the newest revision of its document. It never holds the secret.
type TeamConnectionView struct {
	Connection *domain.TeamConnection
	IDP        *domain.IDPConnection
	Document   TeamConnectionDocument
	// Origins are the project's primary origins without a wildcard: the
	// ones a provider can register a redirect URI on.
	Origins []string
}

// TeamConnectionDocument is the part of a team connection's document the
// API answers with.
type TeamConnectionDocument struct {
	Template    string
	DisplayName string
	Issuer      string
	ClientID    string
	Scopes      []string
}

// TeamConnectionService writes and reads teams' own connections, and answers
// the sign-in's questions about them: which team's connection a flow offers,
// whether it is on, its secret, and whom it may create.
type TeamConnectionService struct {
	db   *DB
	idps *idpConnectionService
	keys KeyService
	now  func() time.Time
}

// NewTeamConnectionService builds the service over its own identity provider
// connection writer: a team's connection is an ordinary connection, checked
// against the same schemas.
func NewTeamConnectionService(db *DB, schemas BuiltinSchemaProvider, keys KeyService) *TeamConnectionService {
	return &TeamConnectionService{db: db, idps: NewIDPConnectionService(db, schemas), keys: keys, now: func() time.Time { return time.Now().UTC() }}
}

// Set writes the team's connection: a new revision of its document when the
// document changed, and its row with the domains, the switch and the secret,
// in one transaction, with team.connection.updated.
func (s *TeamConnectionService) Set(ctx context.Context, in SetTeamConnectionInput) (_ *TeamConnectionView, err error) {
	ctx, end := startSpan(ctx, "TeamConnectionService.Set")
	defer end(&err)

	domains, err := normalizeTeamConnectionDomains(in.Domains)
	if err != nil {
		return nil, err
	}
	if in.Template == "" {
		in.Template = "oidc"
	}
	if !slices.Contains(TeamConnectionTemplates, in.Template) {
		return nil, domain.ErrTeamConnectionInvalid(map[string]string{"field": "template"})
	}
	var encrypted string
	if in.ClientSecret != nil {
		crypter, err := s.keys.GetProjectCrypter(ctx, in.ProjectID, domain.EncryptionKeyPurposeSecret)
		if err != nil {
			return nil, err
		}
		if encrypted, err = crypter.Encrypt(*in.ClientSecret); err != nil {
			return nil, domain.ErrInternal(err).WithMessage("failed to encrypt the client secret")
		}
	}

	var view *TeamConnectionView
	err = s.db.Transaction(ctx, func(ctx context.Context, tx Statementer[AllStatements]) error {
		stmts := tx.Statements()
		if err := stmts.LockActiveTeam(ctx, in.ProjectID, in.TeamID); err != nil {
			if _, ok := errors.AsType[*database.NoRowFoundError](err); ok {
				return domain.ErrTeamNotFound().WithParent(err)
			}
			return err
		}
		team, err := stmts.GetTeamByID(ctx, in.ProjectID, in.TeamID)
		if err != nil {
			return err
		}
		document, err := s.document(in, team.Name)
		if err != nil {
			return err
		}
		existing, err := stmts.GetTeamConnection(ctx, in.ProjectID, in.TeamID)
		if _, missing := errors.AsType[*database.NoRowFoundError](err); missing {
			existing, err = nil, nil
		}
		if err != nil {
			return err
		}
		secret := encrypted
		if secret == "" {
			if existing == nil {
				return domain.ErrTeamConnectionSecretRequired()
			}
			secret = existing.ClientSecret
		}
		for _, d := range domains {
			holder, err := stmts.GetTeamConnectionByDomain(ctx, in.ProjectID, d)
			if _, missing := errors.AsType[*database.NoRowFoundError](err); missing {
				continue
			}
			if err != nil {
				return err
			}
			if holder.TeamID != in.TeamID {
				return domain.ErrTeamConnectionDomainTaken(map[string]string{"domain": d})
			}
		}
		holders, err := stmts.ListTeamConnectionsByIssuer(ctx, in.ProjectID, in.Issuer)
		if err != nil {
			return err
		}
		for _, holder := range holders {
			if holder.TeamID != in.TeamID {
				return domain.ErrTeamConnectionIssuerTaken()
			}
		}
		// An issuer leads to one team: one a team trusts as its trusted
		// issuer is taken too.
		if _, err := stmts.GetTeamTrustedIssuerByIssuer(ctx, in.ProjectID, in.Issuer); err == nil {
			return domain.ErrTeamConnectionIssuerTaken()
		} else if _, missing := errors.AsType[*database.NoRowFoundError](err); !missing {
			return err
		}
		idp, written, err := s.writeDocument(ctx, stmts, in.ProjectID, existing, domain.TeamConnectionSlug(in.TeamID), document)
		if err != nil {
			return err
		}
		// Nothing changed (the document, whether it is on, its domains):
		// no write and no event. A secret sent again is a change: its
		// ciphertext differs.
		if existing != nil && !written && existing.ConnectionID == idp.ID && existing.Issuer == in.Issuer && encrypted == "" &&
			existing.Enabled == in.Enabled && slices.Equal(existing.Domains, domains) {
			view, err = teamConnectionView(existing, idp)
			return err
		}
		connection := &domain.TeamConnection{
			ProjectID:    in.ProjectID,
			TeamID:       in.TeamID,
			ConnectionID: idp.ID,
			Issuer:       in.Issuer,
			Enabled:      in.Enabled,
			Domains:      domains,
			ClientSecret: secret,
			UpdatedAt:    s.now(),
		}
		if err := stmts.PutTeamConnection(ctx, connection); err != nil {
			if _, ok := errors.AsType[*database.UniqueError](err); ok {
				return domain.ErrTeamConnectionDomainTaken(nil).WithParent(err)
			}
			return err
		}
		// Turning the connection off ends what its assertions granted.
		if existing != nil && existing.Enabled && !in.Enabled {
			if err := revokeIssuerDelegations(ctx, stmts, in.ProjectID, existing.Issuer, s.now()); err != nil {
				return err
			}
		}
		if err := audit.Emit(ctx, stmts, audit.EmitSpec{
			Type:       domain.EventTypeTeamConnectionUpdated,
			Category:   domain.EventCategoryAdmin,
			ProjectID:  in.ProjectID,
			EntityType: "team",
			EntityID:   in.TeamID,
			Payload: domain.TeamConnectionUpdatedPayload{
				TeamID:              in.TeamID,
				IDPID:               idp.ID,
				RevisionID:          idp.RevisionID,
				Enabled:             connection.Enabled,
				Domains:             connection.Domains,
				ClientSecretChanged: encrypted != "",
			},
		}); err != nil {
			return err
		}
		view, err = teamConnectionView(connection, idp)
		return err
	})
	if err != nil {
		return nil, err
	}
	if view.Origins, err = s.redirectOrigins(ctx, in.ProjectID); err != nil {
		return nil, err
	}
	return view, nil
}

// redirectOrigins lists the project's primary origins a provider can hold a
// redirect URI for: one without a wildcard.
func (s *TeamConnectionService) redirectOrigins(ctx context.Context, projectID string) ([]string, error) {
	project, err := s.db.Statements().GetProjectByID(ctx, projectID)
	if err != nil {
		return nil, fmt.Errorf("read the project's origins: %w", err)
	}
	origins := []string{}
	for _, origin := range project.Origins {
		if origin.Kind == domain.OriginKindPrimary && !strings.Contains(origin.Pattern, "*") {
			origins = append(origins, strings.TrimSuffix(origin.Pattern, "/"))
		}
	}
	slices.Sort(origins)
	return origins, nil
}

// writeDocument creates the team's connection document, or appends a
// revision when it differs from the newest one, and reports whether it
// wrote either. Unlike a login config's publish it never reuses an older
// revision: sign-ins serve the newest.
func (s *TeamConnectionService) writeDocument(ctx context.Context, stmts AllStatements, projectID string, existing *domain.TeamConnection, slug string, document []byte) (*domain.IDPConnection, bool, error) {
	if existing == nil {
		entity := &domain.IDPConnection{ProjectID: projectID, Slug: slug, Document: document}
		err := s.idps.create(ctx, stmts, entity)
		if err == nil {
			return entity, true, nil
		}
		if !errors.Is(err, errIDPSlugTaken) {
			return nil, false, mapIDPCreateError(err)
		}
		// A document with the team's slug and no row: revise it.
	}
	current, err := stmts.GetIDPConnection(ctx, idpConnectionBy(projectID, domain.IDPConnectionFieldSlug, slug))
	if err != nil {
		return nil, false, mapIDPConnectionReadError(err)
	}
	if err := stmts.LockIDPConnection(ctx, projectID, current.ID); err != nil {
		return nil, false, err
	}
	same, err := domain.JSONEqual(current.Document, document)
	if err != nil {
		return nil, false, domain.ErrInternal(err).WithMessage("failed to compare identity provider documents")
	}
	if same {
		return current, false, nil
	}
	revised, err := s.idps.revise(ctx, stmts, current, document)
	if _, ok := errors.AsType[*database.UniqueError](err); ok {
		return nil, false, domain.ErrIDPConnectionRevisionConflict().WithParent(err)
	}
	if err != nil {
		return nil, false, err
	}
	return revised, true, nil
}

// document builds the connection's identity provider document and checks
// it as a published one is checked. Its slug holds a dot, which the schema
// keeps from declared connections, so the check runs on a copy with a
// declared slug.
func (s *TeamConnectionService) document(in SetTeamConnectionInput, teamName string) ([]byte, error) {
	displayName := in.DisplayName
	if displayName == "" {
		displayName = teamName
	}
	scopes := in.Scopes
	if len(scopes) == 0 {
		scopes = teamConnectionDefaultScopes
	}
	claimMapping := in.ClaimMapping
	if len(claimMapping) == 0 {
		claimMapping = map[string]string{"email": "email"}
	}
	verified := map[string]any{}
	if len(in.VerifiedClaims) == 0 {
		verified["email"] = teamConnectionEmailVerifiedClaim(in.Template)
	}
	for property, claim := range in.VerifiedClaims {
		verified[property] = claim
	}
	doc := map[string]any{
		"slug":            "team",
		"protocol":        "oidc",
		"template":        in.Template,
		"display_name":    displayName,
		"claim_mapping":   claimMapping,
		"verified_claims": verified,
		"provisioning":    map[string]any{"creation": "auto"},
		"oidc": map[string]any{
			"issuer":                     in.Issuer,
			"client_id":                  in.ClientID,
			"client_secret":              domain.TeamConnectionSecretRef,
			"scopes":                     scopes,
			"id_token_mapping":           false,
			"pkce_enabled":               true,
			"token_endpoint_auth_method": "client_secret_basic",
		},
	}
	check, err := json.Marshal(doc)
	if err != nil {
		return nil, domain.ErrInternal(err).WithMessage("failed to encode the team connection")
	}
	if _, err := s.idps.validate(check); err != nil {
		return nil, err
	}
	doc["slug"] = domain.TeamConnectionSlug(in.TeamID)
	document, err := json.Marshal(doc)
	if err != nil {
		return nil, domain.ErrInternal(err).WithMessage("failed to encode the team connection")
	}
	return document, nil
}

// Get reads the team's connection.
func (s *TeamConnectionService) Get(ctx context.Context, projectID, teamID string) (_ *TeamConnectionView, err error) {
	ctx, end := startSpan(ctx, "TeamConnectionService.Get")
	defer end(&err)

	stmts := s.db.Statements()
	if _, err := stmts.GetTeamByID(ctx, projectID, teamID); err != nil {
		if _, ok := errors.AsType[*database.NoRowFoundError](err); ok {
			return nil, domain.ErrTeamNotFound()
		}
		return nil, err
	}
	connection, err := stmts.GetTeamConnection(ctx, projectID, teamID)
	if _, ok := errors.AsType[*database.NoRowFoundError](err); ok {
		return nil, domain.ErrTeamConnectionNotFound()
	}
	if err != nil {
		return nil, err
	}
	idp, err := s.idps.Get(ctx, projectID, connection.ConnectionID)
	if err != nil {
		return nil, err
	}
	view, err := teamConnectionView(connection, idp)
	if err != nil {
		return nil, err
	}
	if view.Origins, err = s.redirectOrigins(ctx, projectID); err != nil {
		return nil, err
	}
	return view, nil
}

func teamConnectionView(connection *domain.TeamConnection, idp *domain.IDPConnection) (*TeamConnectionView, error) {
	var doc struct {
		Template    string `json:"template"`
		DisplayName string `json:"display_name"`
		OIDC        struct {
			Issuer   string   `json:"issuer"`
			ClientID string   `json:"client_id"`
			Scopes   []string `json:"scopes"`
		} `json:"oidc"`
	}
	if err := json.Unmarshal(idp.Document, &doc); err != nil {
		return nil, domain.ErrInternal(err).WithMessage("failed to read the team connection document")
	}
	return &TeamConnectionView{
		Connection: connection,
		IDP:        idp,
		Document: TeamConnectionDocument{
			Template:    doc.Template,
			DisplayName: doc.DisplayName,
			Issuer:      doc.OIDC.Issuer,
			ClientID:    doc.OIDC.ClientID,
			Scopes:      doc.OIDC.Scopes,
		},
	}, nil
}

// normalizeTeamConnectionDomains lowercases, deduplicates and sorts domains,
// and refuses one that is no domain name.
func normalizeTeamConnectionDomains(in []string) ([]string, error) {
	if len(in) == 0 {
		return nil, domain.ErrTeamConnectionInvalid(map[string]string{"field": "domains", "reason": "at least one domain is needed"})
	}
	out := make([]string, 0, len(in))
	for _, d := range in {
		d = strings.ToLower(strings.TrimSpace(d))
		if !validEmailDomain(d) {
			return nil, domain.ErrTeamConnectionInvalid(map[string]string{"field": "domains", "domain": d})
		}
		out = append(out, d)
	}
	slices.Sort(out)
	return slices.Compact(out), nil
}

func validEmailDomain(d string) bool {
	if len(d) < 3 || len(d) > 253 || !strings.Contains(d, ".") {
		return false
	}
	for label := range strings.SplitSeq(d, ".") {
		if label == "" || len(label) > 63 || label[0] == '-' || label[len(label)-1] == '-' {
			return false
		}
		for _, r := range label {
			if (r < 'a' || r > 'z') && (r < '0' || r > '9') && r != '-' {
				return false
			}
		}
	}
	return true
}

// ---- What sign-in asks ----

// Resolve implements [flowengine.TeamConnectionResolver]: the provider of the
// enabled connection of the team the flow is for, teamID when set, else the
// team whose connection answers for email's domain. Nil when there is none,
// or the team is not active.
func (s *TeamConnectionService) Resolve(ctx context.Context, projectID, teamID, email string) (_ *domain.FlowSSOProvider, err error) {
	ctx, end := startSpan(ctx, "TeamConnectionService.Resolve")
	defer end(&err)

	stmts := s.db.Statements()
	var connection *domain.TeamConnection
	switch {
	case teamID != "":
		connection, err = stmts.GetTeamConnection(ctx, projectID, teamID)
	case email != "":
		emailDomain, ok := domain.EmailDomain(email)
		if !ok {
			return nil, nil
		}
		connection, err = stmts.GetTeamConnectionByDomain(ctx, projectID, emailDomain)
	default:
		return nil, nil
	}
	if _, missing := errors.AsType[*database.NoRowFoundError](err); missing {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("resolve team connection: %w", err)
	}
	live, err := s.live(ctx, stmts, connection)
	if err != nil || !live {
		return nil, err
	}
	idp, err := s.idps.Get(ctx, projectID, connection.ConnectionID)
	if err != nil {
		return nil, fmt.Errorf("resolve team connection: %w", err)
	}
	provider, err := flowSSOProvider(idp)
	if err != nil {
		return nil, err
	}
	return &provider, nil
}

// live reports whether people sign in through connection: it is enabled and
// its team is active.
func (s *TeamConnectionService) live(ctx context.Context, stmts AllStatements, connection *domain.TeamConnection) (bool, error) {
	if !connection.Enabled {
		return false, nil
	}
	team, err := stmts.GetTeamByID(ctx, connection.ProjectID, connection.TeamID)
	if _, missing := errors.AsType[*database.NoRowFoundError](err); missing {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("read the team of a team connection: %w", err)
	}
	return team.Status == domain.TeamStatusActive, nil
}

// LiveConnection returns the newest revision of the team connection slug
// names, while it is live; [domain.ErrIDPConnectionNotFound] otherwise, as
// for a slug no connection has.
func (s *TeamConnectionService) LiveConnection(ctx context.Context, projectID, slug string) (_ *domain.IDPConnection, err error) {
	ctx, end := startSpan(ctx, "TeamConnectionService.LiveConnection")
	defer end(&err)

	teamID := strings.TrimPrefix(slug, domain.TeamConnectionSlugPrefix)
	stmts := s.db.Statements()
	connection, err := stmts.GetTeamConnection(ctx, projectID, teamID)
	if _, missing := errors.AsType[*database.NoRowFoundError](err); missing {
		return nil, domain.ErrIDPConnectionNotFound()
	}
	if err != nil {
		return nil, err
	}
	live, err := s.live(ctx, stmts, connection)
	if err != nil {
		return nil, err
	}
	if !live {
		return nil, domain.ErrIDPConnectionNotFound()
	}
	return s.idps.Get(ctx, projectID, connection.ConnectionID)
}

// ByConnectionID returns the team connection whose document is connection
// connectionID, or nil when it belongs to no team.
// ByIssuer returns the live team connection of the project whose document
// has issuer: [domain.ErrTeamConnectionNotFound] when none is live. An
// issuer belongs to one team's connection of a project.
func (s *TeamConnectionService) ByIssuer(ctx context.Context, projectID, issuer string) (_ *domain.TeamConnection, err error) {
	ctx, end := startSpan(ctx, "TeamConnectionService.ByIssuer")
	defer end(&err)

	stmts := s.db.Statements()
	connections, err := stmts.ListTeamConnectionsByIssuer(ctx, projectID, issuer)
	if err != nil {
		return nil, fmt.Errorf("read team connections by issuer: %w", err)
	}
	for _, connection := range connections {
		live, err := s.live(ctx, stmts, connection)
		if err != nil {
			return nil, err
		}
		if live {
			return connection, nil
		}
	}
	return nil, domain.ErrTeamConnectionNotFound()
}

func (s *TeamConnectionService) ByConnectionID(ctx context.Context, projectID, connectionID string) (_ *domain.TeamConnection, err error) {
	ctx, end := startSpan(ctx, "TeamConnectionService.ByConnectionID")
	defer end(&err)

	connection, err := s.db.Statements().GetTeamConnectionByConnectionID(ctx, projectID, connectionID)
	if _, missing := errors.AsType[*database.NoRowFoundError](err); missing {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read team connection: %w", err)
	}
	return connection, nil
}

// LiveClientSecret returns the decrypted client secret of the team
// connection whose document is connectionID. It refuses a connection that is
// not live, so a sign-in in flight when it was turned off ends at the
// callback. ok is false when the connection belongs to no team.
func (s *TeamConnectionService) LiveClientSecret(ctx context.Context, projectID, connectionID string) (secret string, ok bool, err error) {
	ctx, end := startSpan(ctx, "TeamConnectionService.LiveClientSecret")
	defer end(&err)

	connection, err := s.ByConnectionID(ctx, projectID, connectionID)
	if err != nil || connection == nil {
		return "", false, err
	}
	live, err := s.live(ctx, s.db.Statements(), connection)
	if err != nil {
		return "", true, err
	}
	if !live {
		return "", true, errors.New("the team connection is turned off or its team is not active")
	}
	secret, err = decrypterOfWritingKey(ctx, s.keys).Decrypt(connection.ClientSecret)
	if err != nil {
		return "", true, fmt.Errorf("decrypt the team connection's client secret: %w", err)
	}
	return secret, true, nil
}

// CreatableOwner reports whether the team connection whose document is
// connectionID may create a user with email, and the team that then owns
// the user. A team's connection creates only people of its own domains, and
// only while it is live: a provider the team controls must not mint accounts
// for another team's or the project's other people. ok is false, with an
// empty team, when the connection belongs to no team.
func (s *TeamConnectionService) CreatableOwner(ctx context.Context, projectID, connectionID string, email any) (teamID string, allowed, ok bool, err error) {
	ctx, end := startSpan(ctx, "TeamConnectionService.CreatableOwner")
	defer end(&err)

	connection, err := s.ByConnectionID(ctx, projectID, connectionID)
	if err != nil || connection == nil {
		return "", false, false, err
	}
	live, err := s.live(ctx, s.db.Statements(), connection)
	if err != nil || !live {
		return connection.TeamID, false, true, err
	}
	address, _ := email.(string)
	return connection.TeamID, connection.HoldsEmail(address), true, nil
}
