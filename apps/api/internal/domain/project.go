package domain

import (
	"strings"
	"time"

	"github.com/go-jose/go-jose/v4"
	"github.com/zitadel/nextgen/internal/crypto"
)

const (
	PrefixProject ResourcePrefix = "proj"
)

// PlatformProjectID is the well-known id of the deployment's platform project.
// The server owns it: bootstrap (platform.bootstrap_project) creates this row
// and pins default-project resolution to it while the flag is set. Without
// the flag (or platform.project_id naming it) the resolution heuristic
// skips this row — it is infrastructure, never the deployment's own product
// project. Readable body per ADR 047 §3.3; operators never author it.
var PlatformProjectID = PrefixProject.IDPrefix("platform") // "proj_platform"

// ReservedPlatformProjectID is the deployment's reserved platform project
// (Console ADR 0004 §2, D42), given a project the Console signs in to: that
// project when it is the built-in row, else "", as for the first-created
// project a deployment without a platform project signs in to. Only the
// bootstrap provisioner writes that row (POST /projects never mints its id),
// so its id is the persisted marker. platform.project_id names no other
// project.
func ReservedPlatformProjectID(platformProjectID string) string {
	if platformProjectID == PlatformProjectID {
		return platformProjectID
	}
	return ""
}

func ErrProjectNameInvalid() Error {
	return newError(PrefixProject.ErrorCodePrefix("name_invalid"), "The project name is invalid. Expected a non-empty string.", nil, nil)
}

func ErrProjectMissingID() Error {
	return newError(PrefixProject.ErrorCodePrefix("missing_id"), "project: missing id", nil, nil)
}

func ErrProjectNotFound() Error {
	return newError(PrefixProject.ErrorCodePrefix("not_found"), "project not found", nil, nil)
}

func ErrProjectPermissionDenied() Error {
	return newError(PrefixProject.ErrorCodePrefix("permission_denied"), "the project management API requires the project secret", nil, nil)
}

func ErrProjectAlreadyClaimed() Error {
	return newError(PrefixProject.ErrorCodePrefix("already_claimed"), "the project is already claimed by a team", nil, nil)
}

func ErrProjectClaimExpired() Error {
	return newError(PrefixProject.ErrorCodePrefix("claim_expired"), "the claim challenge has expired", nil, nil)
}

// ErrProjectClaimWindowExpired covers a claim attempted after the project's
// ClaimWindow closed. Distinct from ErrProjectClaimExpired, which names a dead
// challenge and invites starting a new one; this refusal is final, so clients
// must not present it as retryable. The message spells out ClaimWindow's 14
// days as a literal because gen_error_schemas lifts it into the OpenAPI error
// component verbatim; keep the two in sync.
func ErrProjectClaimWindowExpired() Error {
	return newError(
		PrefixProject.ErrorCodePrefix("claim_window_expired"),
		"the project was not claimed within 14 days of creation and can no longer be claimed",
		nil, nil,
	)
}

// ProjectLastOwnerDetails names the projects whose owning team would be left
// without an active member. The wire nests this under details.details.
type ProjectLastOwnerDetails struct {
	ProjectIDs []string `json:"project_ids"`
}

// ErrProjectLastOwner refuses removing the last active member of a project's
// owning team (ADR 054 §8). The literal message is what the error schema
// records; the call site overrides it with [Error.WithMessage] so the text a
// client reads names projectIDs. Code stays proj.last_owner either way.
func ErrProjectLastOwner(projectIDs []string) Error {
	return newError(
		PrefixProject.ErrorCodePrefix("last_owner"),
		"This user is the last active member of the team that owns a project. Add another member to that team, then try again.",
		ProjectLastOwnerDetails{ProjectIDs: projectIDs},
		nil,
	)
}

// Project is a minimal representation of the object defined [here](https://github.com/zitadel/nextgen/blob/main/docs/design/api/resource-map.md#projects)
// It is hardly ever modified but read a lot therefore it should be stored in global tables.
type Project struct {
	ID        string
	Name      string
	CreatedAt time.Time
	UpdatedAt time.Time
	// Origins are the project's origin patterns. Callers must set this field
	// before the project is persisted.
	Origins []Origin
	// PasswordHashPolicy is the hashing method this project's passwords are
	// written with. Nil means the deployment default, which is what a project
	// runs on until an admin chooses otherwise. See [PasswordHashPolicy].
	PasswordHashPolicy *PasswordHashPolicy
	// OwningTeamID is the team that owns the project (ADR 054 §2), empty
	// while none does. Read only when a project read asks for it.
	OwningTeamID string
	// Cell is the cell that holds the project's data, empty where this
	// server does. Only a control plane reads a project with a cell: its
	// registry's entry for a project a cell holds (D94), with the name,
	// origins and times the entry keeps and no settings of its own.
	Cell string
}

func NewProject(name string, origins []Origin) (*Project, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return nil, ErrProjectNameInvalid()
	}
	normalized := NormalizeOrigins(origins)
	if err := (OriginValidator{SharedHosts: DefaultSharedHosts}).ValidateAll(normalized); err != nil {
		return nil, err
	}

	return &Project{
		Name:    name,
		Origins: CompactOrigins(normalized),
	}, nil
}

func (p *Project) Token() *Token {
	return &Token{
		ProjectID: p.ID,
		Type:      TokenTypeProjectToken,
		Scope:     []string{"project.write", "project.read"},
	}
}

func (p *Project) PreviewToken() *Token {
	return &Token{
		ProjectID: p.ID,
		Type:      TokenTypeProjectPreview,
		Scope:     []string{"project.read"},
	}
}

// GenerateNewKeySet creates the project's key encryption key, wrapped by the
// deployment's master key, and the purpose-scoped keys wrapped by that KEK.
// mintID must mint the KEK ID before wrapping — that ID is the JWE "kid" for
// purpose keys. Other key IDs stay empty for Create* Ensure.
func (p *Project) GenerateNewKeySet(masterKey crypto.Crypter, mintID func(ResourcePrefix) (string, error)) (*ProjectKeySet, error) {
	kek, err := NewEncryptionKey(p.ID, EncryptionKeyPurposeKEK, jose.A256GCM, masterKey)
	if err != nil {
		return nil, ErrInternal(err).WithMessage("failed to create project key encryption key")
	}
	kek.ID, err = mintID(PrefixEncryptionKey)
	if err != nil {
		return nil, ErrInternal(err).WithMessage("failed to mint project key encryption key id")
	}

	kekCrypter, err := kek.Crypter(masterKey)
	if err != nil {
		return nil, ErrInternal(err).WithMessage("failed to decrypt project key encryption key")
	}

	tek, err := NewEncryptionKey(p.ID, EncryptionKeyPurposeToken, jose.A256GCM, kekCrypter)
	if err != nil {
		return nil, ErrInternal(err).WithMessage("failed to create project token encryption key")
	}

	sek, err := NewEncryptionKey(p.ID, EncryptionKeyPurposeSecret, jose.A256GCM, kekCrypter)
	if err != nil {
		return nil, ErrInternal(err).WithMessage("failed to create project secret encryption key")
	}

	cek, err := NewEncryptionKey(p.ID, EncryptionKeyPurposeCookie, jose.A256GCM, kekCrypter)
	if err != nil {
		return nil, ErrInternal(err).WithMessage("failed to create project cookie encryption key")
	}

	tsk, err := NewSigningKey(p.ID, SigningKeyPurposeToken, jose.EdDSA, kekCrypter)
	if err != nil {
		return nil, ErrInternal(err).WithMessage("failed to create project token signing key")
	}

	return &ProjectKeySet{
		KeyEncryptionKey:    kek,
		TokenEncryptionKey:  tek,
		SecretEncryptionKey: sek,
		CookieEncryptionKey: cek,
		TokenSigningKey:     tsk,
	}, nil
}

// ProjectField enumerates the fields of Project which can be used for ordering in list operations.
type ProjectField uint8

const (
	ProjectFieldUnspecified ProjectField = iota
	ProjectFieldID
	ProjectFieldName
	ProjectFieldCreatedAt
	ProjectFieldUpdatedAt
)

type ProjectKeySet struct {
	KeyEncryptionKey    *EncryptionKey
	TokenEncryptionKey  *EncryptionKey
	SecretEncryptionKey *EncryptionKey
	CookieEncryptionKey *EncryptionKey
	TokenSigningKey     *SigningKey
}

func (s *ProjectKeySet) Activate(oldKeys *ProjectKeySet) {
	if oldKeys != nil {
		s.KeyEncryptionKey.Activate(oldKeys.KeyEncryptionKey)
		s.TokenEncryptionKey.Activate(oldKeys.TokenEncryptionKey)
		s.SecretEncryptionKey.Activate(oldKeys.SecretEncryptionKey)
		s.CookieEncryptionKey.Activate(oldKeys.CookieEncryptionKey)
		s.TokenSigningKey.Activate(oldKeys.TokenSigningKey)
	} else {
		s.KeyEncryptionKey.Activate(nil)
		s.TokenEncryptionKey.Activate(nil)
		s.SecretEncryptionKey.Activate(nil)
		s.CookieEncryptionKey.Activate(nil)
		s.TokenSigningKey.Activate(nil)
	}
}

// ErrProjectResidencyRequired refuses a create that names no residency where
// the server places projects by residency (Zitadel Cloud). details lists the
// residencies to choose from.
func ErrProjectResidencyRequired(residencies []string) Error {
	return newError(PrefixProject.ErrorCodePrefix("residency_required"), "Name the residency to keep the project's data in.", map[string]any{"residencies": residencies}, nil)
}

// ErrProjectResidencyUnknown refuses a residency the server does not offer;
// details lists the ones it does.
func ErrProjectResidencyUnknown(residencies []string) Error {
	return newError(PrefixProject.ErrorCodePrefix("residency_unknown"), "This server offers no such residency.", map[string]any{"residencies": residencies}, nil)
}

// ErrProjectResidencyUnsupported refuses a residency on a server that keeps
// every project where it runs (a self-hosted server).
func ErrProjectResidencyUnsupported() Error {
	return newError(PrefixProject.ErrorCodePrefix("residency_unsupported"), "This server keeps every project where it runs and takes no residency.", nil, nil)
}

// ErrProjectCellForbidden refuses naming a cell directly, which only a
// platform operator may do; everyone else names a residency.
func ErrProjectCellForbidden() Error {
	return newError(PrefixProject.ErrorCodePrefix("cell_forbidden"), "Only a platform operator places a project in a named cell. Name a residency instead.", nil, nil)
}
