package service

import (
	"context"
	"errors"
	"net"
	"net/url"
	"slices"
	"time"

	"github.com/zitadel/nextgen/internal/audit"
	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/storage/database"
)

const (
	// projectDomainEntity is the entity type of the domain.* events.
	projectDomainEntity = "domain"
	// txtLookupTimeout bounds the DNS lookup of one verification, which its
	// caller waits for.
	txtLookupTimeout = 5 * time.Second
)

// ProjectDomainService manages the hostnames a project serves its login on
// (ADR 103).
type ProjectDomainService interface {
	// Add stores a pending domain. A hostname the project already has is
	// answered as it is stored.
	Add(ctx context.Context, projectID, hostname string) (*domain.ProjectDomain, error)
	// Get returns the domain. One the project does not have is
	// [domain.ErrProjectDomainNotFound].
	Get(ctx context.Context, projectID, domainID string) (*domain.ProjectDomain, error)
	// List returns a page of the project's domains, oldest first.
	List(ctx context.Context, req ListProjectDomainsRequest) (*ListProjectDomainsResponse, error)
	// Verify looks the domain's TXT record up and marks the domain verified
	// when it is there. Verifying a verified domain changes nothing.
	Verify(ctx context.Context, projectID, domainID string) (*domain.ProjectDomain, error)
	// Remove deletes the domain. Removing one the project does not have is no
	// error.
	Remove(ctx context.Context, projectID, domainID string) error
	// Serving returns the verified domain a request to host is for, or nil
	// when no project has it: an address, a name of the deployment itself, or
	// one nobody proved.
	Serving(ctx context.Context, host string) (*domain.ProjectDomain, error)
}

// ListProjectDomainsRequest is a page of a project's domains.
type ListProjectDomainsRequest struct {
	ProjectID string
	Limit     int
	PageToken string
}

// ListProjectDomainsResponse is a page of domains and the token of the next.
type ListProjectDomainsResponse struct {
	Domains       []*domain.ProjectDomain
	NextPageToken string
}

// TXTResolver answers the TXT records of a DNS name, as [net.Resolver] does.
type TXTResolver interface {
	LookupTXT(ctx context.Context, name string) ([]string, error)
}

// ProjectDomainConfig is the deployment's policy for custom domains.
type ProjectDomainConfig struct {
	// TrustUnproven verifies a hostname without asking DNS, for a deployment
	// whose operator answers for every hostname that reaches it.
	TrustUnproven bool
	// ReservedOrigins are the origins the deployment itself answers on. No
	// project may have their hosts.
	ReservedOrigins []string
	// Resolver answers the TXT lookups; nil is the system's resolver.
	Resolver TXTResolver
}

type projectDomainService struct {
	db            StatementPool
	resolver      TXTResolver
	trustUnproven bool
	reservedHosts []string
	now           func() time.Time
}

// NewProjectDomainService manages the domains in db under cfg.
func NewProjectDomainService(db StatementPool, cfg ProjectDomainConfig) ProjectDomainService {
	s := &projectDomainService{
		db:            db,
		resolver:      cfg.Resolver,
		trustUnproven: cfg.TrustUnproven,
		now:           time.Now,
	}
	if s.resolver == nil {
		s.resolver = net.DefaultResolver
	}
	for _, origin := range cfg.ReservedOrigins {
		if u, err := url.Parse(origin); err == nil && u.Hostname() != "" {
			s.reservedHosts = append(s.reservedHosts, u.Hostname())
		}
	}
	return s
}

// Add implements [ProjectDomainService].
func (s *projectDomainService) Add(ctx context.Context, projectID, rawHostname string) (_ *domain.ProjectDomain, err error) {
	ctx, end := startSpan(ctx, "ProjectDomainService.Add")
	defer end(&err)

	hostname, err := domain.NormalizeProjectDomain(rawHostname)
	if err != nil {
		return nil, err
	}
	if slices.Contains(s.reservedHosts, hostname) {
		return nil, domain.ErrProjectDomainReserved()
	}

	var projectDomain *domain.ProjectDomain
	err = s.db.Transaction(ctx, func(ctx context.Context, tx Statementer[AllStatements]) error {
		stmts := tx.Statements()
		// The lock keeps two concurrent adds from passing the limit together.
		if err := stmts.LockProject(ctx, projectID); err != nil {
			if isNoRowFound(err) {
				return domain.ErrProjectNotFound()
			}
			return err
		}
		held, err := stmts.ListProjectDomains(ctx, projectDomainListOptions(projectID, domain.MaxProjectDomains, ""))
		if err != nil {
			return err
		}
		for _, existing := range held.Items {
			if existing.Hostname == hostname {
				projectDomain = existing
				return nil
			}
		}
		if len(held.Items) >= domain.MaxProjectDomains {
			return domain.ErrProjectDomainLimit()
		}
		projectDomain = &domain.ProjectDomain{
			ProjectID:         projectID,
			Hostname:          hostname,
			VerificationToken: domain.NewDomainVerificationToken(),
		}
		if err := stmts.CreateProjectDomain(ctx, projectDomain); err != nil {
			return err
		}
		return emitProjectDomainEvent(ctx, stmts, domain.EventTypeDomainAdded, projectDomain)
	})
	if err != nil {
		return nil, projectDomainError(err, "failed to add the domain")
	}
	return projectDomain, nil
}

// Get implements [ProjectDomainService].
func (s *projectDomainService) Get(ctx context.Context, projectID, domainID string) (_ *domain.ProjectDomain, err error) {
	ctx, end := startSpan(ctx, "ProjectDomainService.Get")
	defer end(&err)

	projectDomain, err := s.db.Statements().GetProjectDomain(ctx, projectID, domainID)
	if err != nil {
		return nil, projectDomainError(err, "failed to read the domain")
	}
	return projectDomain, nil
}

// List implements [ProjectDomainService].
func (s *projectDomainService) List(ctx context.Context, req ListProjectDomainsRequest) (_ *ListProjectDomainsResponse, err error) {
	ctx, end := startSpan(ctx, "ProjectDomainService.List")
	defer end(&err)

	result, err := s.db.Statements().ListProjectDomains(ctx, projectDomainListOptions(req.ProjectID, normalizeLimit(req.Limit), req.PageToken))
	if err != nil {
		return nil, mapListError(err, "failed to list the domains")
	}
	return &ListProjectDomainsResponse{Domains: result.Items, NextPageToken: string(result.NextCursor)}, nil
}

// Verify implements [ProjectDomainService].
func (s *projectDomainService) Verify(ctx context.Context, projectID, domainID string) (_ *domain.ProjectDomain, err error) {
	ctx, end := startSpan(ctx, "ProjectDomainService.Verify")
	defer end(&err)

	projectDomain, err := s.Get(ctx, projectID, domainID)
	if err != nil {
		return nil, err
	}
	if projectDomain.Status() == domain.ProjectDomainStatusVerified {
		return projectDomain, nil
	}
	// Outside the transaction: DNS may take seconds, and a domain removed
	// meanwhile is not found below, since its successor has another id.
	if err := s.prove(ctx, projectDomain); err != nil {
		return nil, err
	}
	err = s.db.Transaction(ctx, func(ctx context.Context, tx Statementer[AllStatements]) error {
		stmts := tx.Statements()
		var verified bool
		projectDomain, verified, err = stmts.VerifyProjectDomain(ctx, projectID, domainID, s.now().UTC())
		if err != nil || !verified {
			return err
		}
		return emitProjectDomainEvent(ctx, stmts, domain.EventTypeDomainVerified, projectDomain)
	})
	if err != nil {
		if _, ok := errors.AsType[*database.UniqueError](err); ok {
			return nil, domain.ErrProjectDomainTaken()
		}
		return nil, projectDomainError(err, "failed to verify the domain")
	}
	return projectDomain, nil
}

// prove asks DNS for the domain's TXT record.
func (s *projectDomainService) prove(ctx context.Context, projectDomain *domain.ProjectDomain) error {
	if s.trustUnproven {
		return nil
	}
	ctx, cancel := context.WithTimeout(ctx, txtLookupTimeout)
	defer cancel()
	// The final dot keeps the resolver from appending the host's own search
	// domains, under which somebody else could hold the record.
	records, err := s.resolver.LookupTXT(ctx, projectDomain.VerificationRecordName()+".")
	if err != nil {
		// Only an answer that says there is no record is one; a timeout or a
		// failing name server says nothing about the record.
		if dnsErr, ok := errors.AsType[*net.DNSError](err); !ok || !dnsErr.IsNotFound {
			return domain.ErrUnavailable().WithMessage("DNS did not answer for this hostname. Try again.").WithParent(err)
		}
	}
	if !projectDomain.ProvenBy(records) {
		return domain.ErrProjectDomainNotProven(domain.ProjectDomainRecordDetails{
			Type:  "TXT",
			Name:  projectDomain.VerificationRecordName(),
			Value: projectDomain.VerificationRecordValue(),
		})
	}
	return nil
}

// Remove implements [ProjectDomainService].
func (s *projectDomainService) Remove(ctx context.Context, projectID, domainID string) (err error) {
	ctx, end := startSpan(ctx, "ProjectDomainService.Remove")
	defer end(&err)

	err = s.db.Transaction(ctx, func(ctx context.Context, tx Statementer[AllStatements]) error {
		stmts := tx.Statements()
		removed, err := stmts.DeleteProjectDomain(ctx, projectID, domainID)
		if err != nil {
			return err
		}
		return emitProjectDomainEvent(ctx, stmts, domain.EventTypeDomainRemoved, removed)
	})
	if err != nil && !isNoRowFound(err) {
		return projectDomainError(err, "failed to remove the domain")
	}
	return nil
}

// Serving implements [ProjectDomainService].
func (s *projectDomainService) Serving(ctx context.Context, host string) (_ *domain.ProjectDomain, err error) {
	ctx, end := startSpan(ctx, "ProjectDomainService.Serving")
	defer end(&err)

	if name, _, err := net.SplitHostPort(host); err == nil {
		host = name
	}
	hostname, err := domain.NormalizeHostname(host)
	if err != nil || slices.Contains(s.reservedHosts, hostname) {
		return nil, nil
	}
	projectDomain, err := s.db.Statements().GetVerifiedProjectDomain(ctx, hostname)
	if isNoRowFound(err) {
		return nil, nil
	}
	if err != nil {
		return nil, projectDomainError(err, "failed to look the hostname up")
	}
	return projectDomain, nil
}

// projectDomainListOptions is a page of the project's domains, oldest first.
func projectDomainListOptions(projectID string, limit int, pageToken string) *database.ListOptions[domain.ProjectDomainField] {
	return &database.ListOptions[domain.ProjectDomainField]{
		Filter: database.Equal(database.Col(domain.ProjectDomainFieldProjectID), projectID),
		Pagination: database.Page[domain.ProjectDomainField]{
			Limit: uint32(limit),
			OrderBy: database.OrderBy[domain.ProjectDomainField]{
				Columns: []database.Column[domain.ProjectDomainField]{
					database.Col(domain.ProjectDomainFieldCreatedAt),
					database.Col(domain.ProjectDomainFieldID),
				},
				Direction: database.OrderAsc,
			},
			Cursor: []byte(pageToken),
		},
	}
}

func emitProjectDomainEvent(ctx context.Context, stmts AllStatements, eventType domain.EventType, projectDomain *domain.ProjectDomain) error {
	return audit.Emit(ctx, stmts, audit.EmitSpec{
		Type:       eventType,
		Category:   domain.EventCategoryEntity,
		ProjectID:  projectDomain.ProjectID,
		EntityType: projectDomainEntity,
		EntityID:   projectDomain.ID,
		Payload:    domain.DomainPayload{Hostname: projectDomain.Hostname},
	})
}

// projectDomainError maps a storage failure of a domain operation.
func projectDomainError(err error, message string) error {
	if isNoRowFound(err) {
		return domain.ErrProjectDomainNotFound()
	}
	err = mapStorageError(err)
	if _, ok := errors.AsType[domain.Error](err); ok {
		return err
	}
	return domain.ErrInternal(err).WithMessage(message)
}

var _ ProjectDomainService = (*projectDomainService)(nil)
