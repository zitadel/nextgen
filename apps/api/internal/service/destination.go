package service

import (
	"context"
	"encoding/base64"
	"errors"
	"net"
	"net/url"
	"strings"
	"unicode/utf8"

	"github.com/zitadel/nextgen/internal/audit"
	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/storage/database"
)

// DestinationService manages a project's event destinations
// (agent-authority.md §6). Delivery itself is [audit.DestinationDelivery],
// a periodic job.
type DestinationService struct {
	pool StatementPool
	keys KeyService
}

func NewDestinationService(pool StatementPool, keys KeyService) *DestinationService {
	return &DestinationService{pool: pool, keys: keys}
}

// CreateDestinationInput is what createDestination sends.
type CreateDestinationInput struct {
	ProjectID string
	Name      string
	Type      domain.DestinationType
	URL       string
}

// CreatedDestination carries the signing secret, which no later read returns.
type CreatedDestination struct {
	*domain.Destination
	// SigningSecret is a webhook's; empty for OTLP.
	SigningSecret string
}

// Create stores a destination. A webhook's signing secret is minted here,
// stored encrypted with the project's secret key, and returned once.
func (s *DestinationService) Create(ctx context.Context, input CreateDestinationInput) (_ *CreatedDestination, err error) {
	ctx, end := startSpan(ctx, "DestinationService.Create")
	defer end(&err)

	if err := validateDestination(&input); err != nil {
		return nil, err
	}
	dest := &domain.Destination{ProjectID: input.ProjectID, Name: input.Name, Type: input.Type, URL: input.URL}
	var secret string
	if input.Type == domain.DestinationTypeWebhook {
		if secret, err = domain.NewDestinationSecret(); err != nil {
			return nil, domain.ErrInternal(err).WithMessage("failed to mint the destination's signing secret")
		}
		// Key lookups use the pool, which inside the transaction can deadlock
		// on SQLite's one connection: encrypt first.
		crypter, err := s.keys.GetProjectCrypter(ctx, input.ProjectID, domain.EncryptionKeyPurposeSecret)
		if err != nil {
			return nil, err
		}
		if dest.EncryptedSecret, err = crypter.Encrypt(secret); err != nil {
			return nil, domain.ErrInternal(err).WithMessage("failed to encrypt the destination's signing secret")
		}
	}
	err = s.pool.Transaction(ctx, func(ctx context.Context, tx Statementer[AllStatements]) error {
		stmts := tx.Statements()
		existing, err := stmts.ListDestinations(ctx, input.ProjectID)
		if err != nil {
			return mapDestinationError(err, "failed to count the project's destinations")
		}
		if len(existing) >= domain.MaxDestinationsPerProject {
			return domain.ErrDestinationLimit()
		}
		if err := stmts.CreateDestination(ctx, dest); err != nil {
			return mapDestinationError(err, "failed to create the destination")
		}
		return emitDestination(ctx, stmts, domain.EventTypeDestinationCreated, dest)
	})
	if err != nil {
		return nil, err
	}
	return &CreatedDestination{Destination: dest, SigningSecret: secret}, nil
}

// Get returns one destination with its delivery status.
func (s *DestinationService) Get(ctx context.Context, projectID, id string) (_ *domain.Destination, err error) {
	ctx, end := startSpan(ctx, "DestinationService.Get")
	defer end(&err)

	dest, err := s.pool.Statements().GetDestination(ctx, projectID, id)
	if err != nil {
		return nil, mapDestinationError(err, "failed to get the destination")
	}
	return dest, nil
}

// List returns a page of the project's destinations, oldest first. The page
// token is the last id of the page before; a project holds few destinations,
// so the page is cut from the whole list.
func (s *DestinationService) List(ctx context.Context, projectID string, limit int, pageToken string) (_ []*domain.Destination, nextPageToken string, err error) {
	ctx, end := startSpan(ctx, "DestinationService.List")
	defer end(&err)

	after := ""
	if pageToken != "" {
		raw, err := base64.RawURLEncoding.DecodeString(pageToken)
		if err != nil || !domain.PrefixDestination.Matches(string(raw)) {
			return nil, "", domain.ErrRequestInvalid().WithMessage("page_token is not valid: send the next_page_token of the previous response unchanged")
		}
		after = string(raw)
	}
	all, err := s.pool.Statements().ListDestinations(ctx, projectID)
	if err != nil {
		return nil, "", mapDestinationError(err, "failed to list the destinations")
	}
	start := 0
	if after != "" {
		start = len(all)
		for i, d := range all {
			if d.ID == after {
				start = i + 1
				break
			}
		}
	}
	limit = normalizeLimit(limit)
	page := all[start:]
	if len(page) > limit {
		page = page[:limit]
		nextPageToken = base64.RawURLEncoding.EncodeToString([]byte(page[len(page)-1].ID))
	}
	return page, nextPageToken, nil
}

// Delete deletes a destination; nothing more is sent to it.
func (s *DestinationService) Delete(ctx context.Context, projectID, id string) (err error) {
	ctx, end := startSpan(ctx, "DestinationService.Delete")
	defer end(&err)

	return s.pool.Transaction(ctx, func(ctx context.Context, tx Statementer[AllStatements]) error {
		stmts := tx.Statements()
		dest, err := stmts.GetDestination(ctx, projectID, id)
		if err != nil {
			return mapDestinationError(err, "failed to get the destination")
		}
		removed, err := stmts.DeleteDestination(ctx, projectID, id)
		if err != nil {
			return mapDestinationError(err, "failed to delete the destination")
		}
		if !removed {
			return domain.ErrDestinationNotFound()
		}
		return emitDestination(ctx, stmts, domain.EventTypeDestinationDeleted, dest)
	})
}

// DestinationSecrets decrypts a webhook's signing secret for delivery, with
// the key that wrote it.
func DestinationSecrets(keys KeyService) audit.SecretDecrypter {
	return func(ctx context.Context, encrypted string) (string, error) {
		return decrypterOfWritingKey(ctx, keys).Decrypt(encrypted)
	}
}

const maxDestinationNameLen = 64

func validateDestination(input *CreateDestinationInput) error {
	input.Name = strings.TrimSpace(input.Name)
	if input.Name == "" || utf8.RuneCountInString(input.Name) > maxDestinationNameLen {
		return domain.ErrDestinationInvalid().WithMessage("destination: name must be 1 to 64 characters")
	}
	switch input.Type {
	case domain.DestinationTypeWebhook, domain.DestinationTypeOTLP:
	default:
		return domain.ErrDestinationInvalid().WithMessage("destination: type must be webhook or otlp")
	}
	return validateDestinationURL(input.URL)
}

// validateDestinationURL admits an https URL, or http on localhost for local
// development. Where the URL may lead is the egress client's to refuse
// (ADR 061): a private address is blocked when delivered to, not here.
func validateDestinationURL(raw string) error {
	if len(raw) > 2048 {
		return domain.ErrDestinationInvalid().WithMessage("destination: url must be at most 2048 characters")
	}
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" || u.User != nil || u.Fragment != "" {
		return domain.ErrDestinationInvalid().WithMessage("destination: url must be an absolute URL without credentials or fragment")
	}
	switch u.Scheme {
	case "https":
		return nil
	case "http":
		host := u.Hostname()
		if host == "localhost" {
			return nil
		}
		if ip := net.ParseIP(host); ip != nil && ip.IsLoopback() {
			return nil
		}
	}
	return domain.ErrDestinationInvalid().WithMessage("destination: url must use https, or http on localhost")
}

func mapDestinationError(err error, internalMsg string) error {
	if errors.Is(err, new(database.NoRowFoundError)) {
		return domain.ErrDestinationNotFound()
	}
	if errors.Is(err, new(database.UniqueError)) {
		return domain.ErrDestinationAlreadyExists()
	}
	if de, ok := errors.AsType[domain.Error](err); ok {
		return de
	}
	return domain.ErrInternal(err).WithMessage(internalMsg)
}

func emitDestination(ctx context.Context, stmts EventStatements, typ domain.EventType, dest *domain.Destination) error {
	return audit.Emit(ctx, stmts, audit.EmitSpec{
		Type:       typ,
		Category:   domain.EventCategoryAdmin,
		ProjectID:  dest.ProjectID,
		EntityType: "destination",
		EntityID:   dest.ID,
		Payload:    domain.DestinationPayload{Name: dest.Name, Type: string(dest.Type), URL: dest.URL},
	})
}
