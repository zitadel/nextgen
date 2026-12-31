package service

import (
	"context"
	"errors"
	"net"
	"net/url"
	"slices"
	"strings"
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
// (ADR 104).
type ProjectDomainService interface {
	// Add stores a domain: pending, or verified at once where there is nothing
	// to prove. An empty hostname asks for the name the deployment gives the
	// project. A hostname the project already has is answered as it is stored.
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
	// Main returns the domain the project is told to use, or nil when it has
	// none verified: the one it verified first, so that a further one changes
	// no address an app already has. The name the deployment gave it is the one
	// only until the project has a hostname of its own.
	Main(ctx context.Context, projectID string) (*domain.ProjectDomain, error)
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
	// Local is a deployment on the machine of the person who uses it. A name
	// of that machine, such as app.localhost, can be a domain there.
	Local bool
	// ReservedOrigins are the origins the deployment itself answers on. No
	// project may have their hosts.
	ReservedOrigins []string
	// ProjectsDomain is the domain under which the deployment gives each
	// project that asks a name ([domain.ProjectHostname]), normalized. Empty,
	// it gives none.
	ProjectsDomain string
	// PlatformProjectID is the project the deployment's own accounts are in,
	// empty for none. With one, only a project a team owns is given a name.
	PlatformProjectID string
	// Resolver answers the TXT lookups; nil is the system's resolver.
	Resolver TXTResolver
}

type projectDomainService struct {
	db                StatementPool
	resolver          TXTResolver
	trustUnproven     bool
	local             bool
	reservedHosts     []string
	projectsDomain    string
	platformProjectID string
	now               func() time.Time
}

// NewProjectDomainService manages the domains in db under cfg.
func NewProjectDomainService(db StatementPool, cfg ProjectDomainConfig) ProjectDomainService {
	s := &projectDomainService{
		db:                db,
		resolver:          cfg.Resolver,
		trustUnproven:     cfg.TrustUnproven,
		local:             cfg.Local,
		projectsDomain:    cfg.ProjectsDomain,
		platformProjectID: cfg.PlatformProjectID,
		now:               time.Now,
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

	projectDomain, err := s.newDomain(projectID, rawHostname)
	if err != nil {
		return nil, err
	}

	err = s.db.Transaction(ctx, func(ctx context.Context, tx Statementer[AllStatements]) error {
		stmts := tx.Statements()
		// The lock keeps two concurrent adds from passing the limit together.
		if err := stmts.LockProject(ctx, projectID); err != nil {
			if isNoRowFound(err) {
				return domain.ErrProjectNotFound()
			}
			return err
		}
		if projectDomain.Given() {
			claimed, err := projectIsClaimedOrExempt(ctx, stmts, s.platformProjectID, projectID)
			if err != nil {
				return err
			}
			if !claimed {
				return domain.ErrProjectDomainProjectUnclaimed()
			}
		}
		held, err := stmts.ListProjectDomains(ctx, projectDomainListOptions(projectID, domain.MaxProjectDomains, ""))
		if err != nil {
			return err
		}
		if i := slices.IndexFunc(held.Items, func(d *domain.ProjectDomain) bool { return d.Hostname == projectDomain.Hostname }); i >= 0 {
			projectDomain = held.Items[i]
		} else {
			if len(held.Items) >= domain.MaxProjectDomains {
				return domain.ErrProjectDomainLimit()
			}
			if err := stmts.CreateProjectDomain(ctx, projectDomain); err != nil {
				return err
			}
			if err := emitProjectDomainEvent(ctx, stmts, domain.EventTypeDomainAdded, projectDomain); err != nil {
				return err
			}
		}
		if projectDomain.Status() == domain.ProjectDomainStatusPending && s.vouchedFor(projectDomain) {
			projectDomain, err = s.setVerified(ctx, stmts, projectDomain)
		}
		return err
	})
	if err != nil {
		return nil, projectDomainError(err, "failed to add the domain")
	}
	return projectDomain, nil
}

// newDomain is the domain a project asks for: the hostname it names, or the
// one the deployment gives it when it names none.
func (s *projectDomainService) newDomain(projectID, rawHostname string) (*domain.ProjectDomain, error) {
	projectDomain := &domain.ProjectDomain{ProjectID: projectID}
	switch {
	case rawHostname != "":
		projectDomain.VerificationToken = domain.NewDomainVerificationToken()
	case s.projectsDomain != "":
		rawHostname = domain.ProjectHostname(projectID, s.projectsDomain)
	default:
		return nil, domain.ErrProjectDomainInvalid().
			WithMessage("domain: name a hostname, such as auth.example.com; this server gives projects none")
	}
	var err error
	if projectDomain.Hostname, err = domain.NormalizeProjectDomain(rawHostname); err != nil {
		return nil, err
	}
	// The names under the projects' domain are the deployment's to give.
	if slices.Contains(s.reservedHosts, projectDomain.Hostname) ||
		!projectDomain.Given() && s.projectsDomain != "" && strings.HasSuffix("."+projectDomain.Hostname, "."+s.projectsDomain) {
		return nil, domain.ErrProjectDomainReserved()
	}
	if projectDomain.Local() && !s.local {
		return nil, domain.ErrProjectDomainInvalid().
			WithMessage("domain: a name under .localhost works only with a Zitadel server on your own machine")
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
		projectDomain, err = s.setVerified(ctx, tx.Statements(), projectDomain)
		return err
	})
	if err != nil {
		return nil, projectDomainError(err, "failed to verify the domain")
	}
	return projectDomain, nil
}

// setVerified stores that the domain is the project's, unless another request
// has done so meanwhile.
func (s *projectDomainService) setVerified(ctx context.Context, stmts AllStatements, projectDomain *domain.ProjectDomain) (*domain.ProjectDomain, error) {
	projectDomain, verified, err := stmts.VerifyProjectDomain(ctx, projectDomain.ProjectID, projectDomain.ID, s.now().UTC())
	if _, ok := errors.AsType[*database.UniqueError](err); ok {
		return nil, domain.ErrProjectDomainTaken()
	}
	if err != nil || !verified {
		return projectDomain, err
	}
	return projectDomain, emitProjectDomainEvent(ctx, stmts, domain.EventTypeDomainVerified, projectDomain)
}

// vouchedFor reports whether the domain needs no proof: the operator answers
// for every hostname, it is a name of the local machine, or the very one the
// deployment gives this project.
func (s *projectDomainService) vouchedFor(d *domain.ProjectDomain) bool {
	return s.trustUnproven || d.Local() ||
		s.projectsDomain != "" && d.Hostname == domain.ProjectHostname(d.ProjectID, s.projectsDomain)
}

// prove asks DNS for the domain's TXT record.
func (s *projectDomainService) prove(ctx context.Context, projectDomain *domain.ProjectDomain) error {
	if s.vouchedFor(projectDomain) {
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

// Main implements [ProjectDomainService].
func (s *projectDomainService) Main(ctx context.Context, projectID string) (_ *domain.ProjectDomain, err error) {
	ctx, end := startSpan(ctx, "ProjectDomainService.Main")
	defer end(&err)

	held, err := s.db.Statements().ListProjectDomains(ctx, projectDomainListOptions(projectID, domain.MaxProjectDomains, ""))
	if err != nil {
		return nil, mapStorageError(err)
	}
	var main *domain.ProjectDomain
	for _, d := range held.Items {
		if d.VerifiedAt != nil && (main == nil || goesBefore(d, main)) {
			main = d
		}
	}
	return main, nil
}

// goesBefore reports whether a project is told to use its verified domain a
// rather than b.
func goesBefore(a, b *domain.ProjectDomain) bool {
	if a.Given() != b.Given() {
		return b.Given()
	}
	return a.VerifiedAt.Before(*b.VerifiedAt)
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
