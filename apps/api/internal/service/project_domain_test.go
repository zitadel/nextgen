package service_test

import (
	"context"
	"errors"
	"net"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"

	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/service"
	servicemocks "github.com/zitadel/nextgen/internal/service/mocks"
	"github.com/zitadel/nextgen/internal/storage/database"
)

type txtResolver func(name string) ([]string, error)

func (r txtResolver) LookupTXT(_ context.Context, name string) ([]string, error) { return r(name) }

func newProjectDomainService(t *testing.T, cfg service.ProjectDomainConfig, events *[]*domain.Event, setup func(*servicemocks.MockAllStatements)) service.ProjectDomainService {
	t.Helper()
	ctrl := gomock.NewController(t)
	pool := servicemocks.NewMockPool(ctrl)
	statements := servicemocks.NewMockAllStatements(ctrl)
	statementer := servicemocks.NewMockStatementer[service.AllStatements](ctrl)
	pool.EXPECT().Statements().Return(statements).AnyTimes()
	pool.EXPECT().Transaction(gomock.Any(), gomock.Any()).
		DoAndReturn(func(ctx context.Context, fn func(context.Context, service.Statementer[service.AllStatements]) error) error {
			return fn(ctx, statementer)
		}).AnyTimes()
	statementer.EXPECT().Statements().Return(statements).AnyTimes()
	recordEvents(statements, events)
	setup(statements)
	return service.NewProjectDomainService(service.NewPool(pool), cfg)
}

func eventTypes(events []*domain.Event) []domain.EventType {
	types := make([]domain.EventType, 0, len(events))
	for _, event := range events {
		types = append(types, event.EventType)
	}
	return types
}

func TestProjectDomainService_Add(t *testing.T) {
	t.Parallel()
	holding := func(held ...*domain.ProjectDomain) func(*servicemocks.MockAllStatements) {
		return func(s *servicemocks.MockAllStatements) {
			s.EXPECT().LockProject(gomock.Any(), "proj_1").Return(nil)
			s.EXPECT().ListProjectDomains(gomock.Any(), gomock.Any()).
				Return(&database.ListResult[*domain.ProjectDomain]{Items: held}, nil)
		}
	}

	t.Run("a new hostname is stored pending, in its normal form", func(t *testing.T) {
		t.Parallel()
		var events []*domain.Event
		svc := newProjectDomainService(t, service.ProjectDomainConfig{}, &events, func(s *servicemocks.MockAllStatements) {
			holding()(s)
			s.EXPECT().CreateProjectDomain(gomock.Any(), gomock.Any()).Return(nil)
		})
		got, err := svc.Add(t.Context(), "proj_1", "Auth.Example.com.")
		require.NoError(t, err)
		assert.Equal(t, "auth.example.com", got.Hostname)
		assert.Equal(t, domain.ProjectDomainStatusPending, got.Status())
		assert.NotEmpty(t, got.VerificationToken)
		assert.Equal(t, []domain.EventType{domain.EventTypeDomainAdded}, eventTypes(events))
	})

	t.Run("a hostname the project has keeps its record, at the limit too", func(t *testing.T) {
		t.Parallel()
		held := make([]*domain.ProjectDomain, domain.MaxProjectDomains)
		for i := range held {
			held[i] = &domain.ProjectDomain{Hostname: string(rune('a'+i)) + ".example.com"}
		}
		var events []*domain.Event
		svc := newProjectDomainService(t, service.ProjectDomainConfig{}, &events, holding(held...))
		got, err := svc.Add(t.Context(), "proj_1", "b.example.com")
		require.NoError(t, err)
		assert.Same(t, held[1], got)
		assert.Empty(t, events)

		svc = newProjectDomainService(t, service.ProjectDomainConfig{}, &events, holding(held...))
		_, err = svc.Add(t.Context(), "proj_1", "new.example.com")
		require.ErrorIs(t, err, domain.ErrProjectDomainLimit())
	})

	t.Run("a hostname with nothing to prove is verified at once", func(t *testing.T) {
		t.Parallel()
		asked := txtResolver(func(name string) ([]string, error) { return nil, errors.New("asked for " + name) })
		for hostname, cfg := range map[string]service.ProjectDomainConfig{
			"app.localhost":    {Local: true, Resolver: asked},
			"auth.example.com": {TrustUnproven: true, Resolver: asked},
		} {
			var events []*domain.Event
			svc := newProjectDomainService(t, cfg, &events, func(s *servicemocks.MockAllStatements) {
				holding()(s)
				s.EXPECT().CreateProjectDomain(gomock.Any(), gomock.Any()).DoAndReturn(func(_ context.Context, d *domain.ProjectDomain) error {
					d.ID = "dom_1"
					return nil
				})
				s.EXPECT().VerifyProjectDomain(gomock.Any(), "proj_1", "dom_1", gomock.Any()).
					Return(&domain.ProjectDomain{ProjectID: "proj_1", ID: "dom_1", Hostname: hostname, VerifiedAt: new(time.Now())}, true, nil)
			})
			got, err := svc.Add(t.Context(), "proj_1", hostname)
			require.NoError(t, err, hostname)
			assert.Equal(t, domain.ProjectDomainStatusVerified, got.Status(), hostname)
			assert.Equal(t, []domain.EventType{domain.EventTypeDomainAdded, domain.EventTypeDomainVerified}, eventTypes(events), hostname)
		}
	})

	t.Run("a name of the local machine that another project has", func(t *testing.T) {
		t.Parallel()
		svc := newProjectDomainService(t, service.ProjectDomainConfig{Local: true}, new([]*domain.Event), func(s *servicemocks.MockAllStatements) {
			holding()(s)
			s.EXPECT().CreateProjectDomain(gomock.Any(), gomock.Any()).Return(nil)
			s.EXPECT().VerifyProjectDomain(gomock.Any(), "proj_1", gomock.Any(), gomock.Any()).
				Return(nil, false, database.NewUniqueError("project_domains", "hostname", nil))
		})
		_, err := svc.Add(t.Context(), "proj_1", "app.localhost")
		require.ErrorIs(t, err, domain.ErrProjectDomainTaken())
	})

	t.Run("a name of the local machine on a server elsewhere", func(t *testing.T) {
		t.Parallel()
		svc := newProjectDomainService(t, service.ProjectDomainConfig{TrustUnproven: true}, new([]*domain.Event), func(*servicemocks.MockAllStatements) {})
		_, err := svc.Add(t.Context(), "proj_1", "app.localhost")
		require.ErrorIs(t, err, domain.ErrProjectDomainInvalid())
	})

	t.Run("the deployment's own hosts are refused", func(t *testing.T) {
		t.Parallel()
		cfg := service.ProjectDomainConfig{ReservedOrigins: []string{"https://id.example.com:8443"}}
		svc := newProjectDomainService(t, cfg, new([]*domain.Event), func(*servicemocks.MockAllStatements) {})
		_, err := svc.Add(t.Context(), "proj_1", "ID.example.com")
		require.ErrorIs(t, err, domain.ErrProjectDomainReserved())
	})

	t.Run("an unknown project", func(t *testing.T) {
		t.Parallel()
		svc := newProjectDomainService(t, service.ProjectDomainConfig{}, new([]*domain.Event), func(s *servicemocks.MockAllStatements) {
			s.EXPECT().LockProject(gomock.Any(), "proj_1").Return(database.NewNoRowFoundError(nil))
		})
		_, err := svc.Add(t.Context(), "proj_1", "auth.example.com")
		require.ErrorIs(t, err, domain.ErrProjectNotFound())
	})
}

func TestProjectDomainService_Verify(t *testing.T) {
	t.Parallel()
	pending := domain.ProjectDomain{ProjectID: "proj_1", ID: "dom_1", Hostname: "auth.example.com", VerificationToken: "abc"}
	verified := pending
	verified.VerifiedAt = new(time.Now())
	proof := pending.VerificationRecordValue()

	answering := func(records []string, err error) service.ProjectDomainConfig {
		return service.ProjectDomainConfig{Resolver: txtResolver(func(name string) ([]string, error) {
			// The final dot: without it a resolver tries the host's search
			// domains as well.
			if name != "_zitadel-challenge.auth.example.com." {
				return nil, errors.New("asked for " + name)
			}
			return records, err
		})}
	}
	stored := func(s *servicemocks.MockAllStatements) {
		s.EXPECT().GetProjectDomain(gomock.Any(), "proj_1", "dom_1").Return(&pending, nil)
	}
	storedAndVerified := func(s *servicemocks.MockAllStatements) {
		stored(s)
		s.EXPECT().VerifyProjectDomain(gomock.Any(), "proj_1", "dom_1", gomock.Any()).Return(&verified, true, nil)
	}

	for _, tt := range []struct {
		name  string
		cfg   service.ProjectDomainConfig
		setup func(*servicemocks.MockAllStatements)
		err   error
		event bool
	}{
		{name: "the record is there", cfg: answering([]string{"v=spf1 -all", proof}, nil), setup: storedAndVerified, event: true},
		{name: "another record is there", cfg: answering([]string{"zitadel-domain-verification=other"}, nil), setup: stored, err: domain.ErrProjectDomainNotProven(nil)},
		{name: "no record is there", cfg: answering(nil, &net.DNSError{IsNotFound: true}), setup: stored, err: domain.ErrProjectDomainNotProven(nil)},
		{name: "DNS times out", cfg: answering(nil, &net.DNSError{IsTimeout: true}), setup: stored, err: domain.ErrUnavailable()},
		{
			name: "the operator vouches for every hostname",
			cfg: service.ProjectDomainConfig{TrustUnproven: true, Resolver: txtResolver(func(string) ([]string, error) {
				return nil, errors.New("asked DNS")
			})},
			setup: storedAndVerified, event: true,
		},
		{
			name: "verified before, DNS is not asked", cfg: answering(nil, errors.New("asked DNS")),
			setup: func(s *servicemocks.MockAllStatements) {
				s.EXPECT().GetProjectDomain(gomock.Any(), "proj_1", "dom_1").Return(&verified, nil)
			},
		},
		{
			name: "another request verified it meanwhile", cfg: answering([]string{proof}, nil),
			setup: func(s *servicemocks.MockAllStatements) {
				stored(s)
				s.EXPECT().VerifyProjectDomain(gomock.Any(), "proj_1", "dom_1", gomock.Any()).Return(&verified, false, nil)
			},
		},
		{
			name: "another project has it", cfg: answering([]string{proof}, nil),
			setup: func(s *servicemocks.MockAllStatements) {
				stored(s)
				s.EXPECT().VerifyProjectDomain(gomock.Any(), "proj_1", "dom_1", gomock.Any()).
					Return(nil, false, database.NewUniqueError("project_domains", "hostname", nil))
			},
			err: domain.ErrProjectDomainTaken(),
		},
		{
			name: "unknown", cfg: answering(nil, errors.New("asked DNS")),
			setup: func(s *servicemocks.MockAllStatements) {
				s.EXPECT().GetProjectDomain(gomock.Any(), "proj_1", "dom_1").Return(nil, database.NewNoRowFoundError(nil))
			},
			err: domain.ErrProjectDomainNotFound(),
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			var events []*domain.Event
			svc := newProjectDomainService(t, tt.cfg, &events, tt.setup)
			got, err := svc.Verify(t.Context(), "proj_1", "dom_1")
			if tt.err != nil {
				require.ErrorIs(t, err, tt.err)
				assert.Empty(t, events)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, domain.ProjectDomainStatusVerified, got.Status())
			if tt.event {
				assert.Equal(t, []domain.EventType{domain.EventTypeDomainVerified}, eventTypes(events))
			} else {
				assert.Empty(t, events)
			}
		})
	}
}

func TestProjectDomainService_Remove(t *testing.T) {
	t.Parallel()
	var events []*domain.Event
	svc := newProjectDomainService(t, service.ProjectDomainConfig{}, &events, func(s *servicemocks.MockAllStatements) {
		s.EXPECT().DeleteProjectDomain(gomock.Any(), "proj_1", "dom_1").
			Return(&domain.ProjectDomain{ProjectID: "proj_1", ID: "dom_1", Hostname: "auth.example.com"}, nil)
		s.EXPECT().DeleteProjectDomain(gomock.Any(), "proj_1", "dom_gone").Return(nil, database.NewNoRowFoundError(nil))
	})
	require.NoError(t, svc.Remove(t.Context(), "proj_1", "dom_1"))
	require.NoError(t, svc.Remove(t.Context(), "proj_1", "dom_gone"))
	assert.Equal(t, []domain.EventType{domain.EventTypeDomainRemoved}, eventTypes(events))
}

// A further domain moves no address that an app already has.
func TestProjectDomainService_Main(t *testing.T) {
	t.Parallel()
	at := func(minute int) *time.Time { return new(time.Date(2026, 12, 31, 0, minute, 0, 0, time.UTC)) }
	pending := &domain.ProjectDomain{Hostname: "new.example.com"}
	second := &domain.ProjectDomain{Hostname: "second.example.com", VerifiedAt: at(2)}
	first := &domain.ProjectDomain{Hostname: "first.example.com", VerifiedAt: at(1)}
	for _, tt := range []struct {
		held []*domain.ProjectDomain
		want *domain.ProjectDomain
	}{
		{},
		{held: []*domain.ProjectDomain{pending}},
		{held: []*domain.ProjectDomain{pending, second, first}, want: first},
	} {
		svc := newProjectDomainService(t, service.ProjectDomainConfig{}, new([]*domain.Event), func(s *servicemocks.MockAllStatements) {
			s.EXPECT().ListProjectDomains(gomock.Any(), gomock.Any()).
				Return(&database.ListResult[*domain.ProjectDomain]{Items: tt.held}, nil)
		})
		got, err := svc.Main(t.Context(), "proj_1")
		require.NoError(t, err)
		assert.Same(t, tt.want, got)
	}
}

func TestProjectDomainService_Serving(t *testing.T) {
	t.Parallel()
	verified := &domain.ProjectDomain{ProjectID: "proj_1", ID: "dom_1", Hostname: "auth.example.com"}
	cfg := service.ProjectDomainConfig{ReservedOrigins: []string{"https://zitadel.example"}}
	svc := newProjectDomainService(t, cfg, new([]*domain.Event), func(s *servicemocks.MockAllStatements) {
		s.EXPECT().GetVerifiedProjectDomain(gomock.Any(), "auth.example.com").Return(verified, nil).Times(2)
		s.EXPECT().GetVerifiedProjectDomain(gomock.Any(), "other.example.com").Return(nil, database.NewNoRowFoundError(nil))
		s.EXPECT().GetVerifiedProjectDomain(gomock.Any(), "down.example.com").Return(nil, errors.New("connection refused"))
	})
	for host, want := range map[string]*domain.ProjectDomain{
		"auth.example.com":      verified,
		"Auth.Example.com:8443": verified,
		"other.example.com":     nil,
		// No query for these: the deployment's own name, and what no
		// certificate is issued for.
		"zitadel.example:443": nil,
		"127.0.0.1:8080":      nil,
		"[::1]:8080":          nil,
		"localhost:8080":      nil,
		"":                    nil,
	} {
		got, err := svc.Serving(t.Context(), host)
		require.NoError(t, err, host)
		assert.Equal(t, want, got, host)
	}
	_, err := svc.Serving(t.Context(), "down.example.com")
	assert.True(t, domain.IsServerFault(err), "%v", err)
}
