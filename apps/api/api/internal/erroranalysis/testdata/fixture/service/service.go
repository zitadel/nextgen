// Package service is the fixture's entry-point package: FixtureService is the
// *Service interface the analysis starts from.
//
// It pins the shapes the production tree does not happen to contain, so a
// refactor that introduces one does not discover them the hard way — as an
// operation quietly shipping a smaller error set than it can return.
package service

import (
	"errors"
	"strings"

	"github.com/zitadel/nextgen/api/internal/erroranalysis/testdata/fixture/domain"
)

type FixtureService interface {
	CaughtOne() error
	CaughtEither() error
	CaughtOnOnePath() error
	CaughtWithParent() error
	CaughtAndContinued() error
	CaughtByOwnCause() error
	PinnedEmpty() error
	PinnedOther(mode string) error
	ReassignedAssigned() error
	ReassignedThroughPointer() error
	ReassignedByRange() error
	AsPointerTarget() error
	AsInCondition() error
	AsTypeFirstResult() error
	MutualA() error
	MutualB() error
}

type fixtureService struct {
	branch bool
}

func NewFixtureService() FixtureService { return &fixtureService{} }

func (s *fixtureService) inner() error { return domain.ErrFixtureInner() }

// AsPointerTarget assigns the call's result, so the first LHS is the bool and
// the error lands in the second argument's pointee.
func (s *fixtureService) AsPointerTarget() error {
	err := s.inner()

	var target *domain.Error
	if ok := errors.As(err, &target); ok {
		return target
	}
	return domain.ErrFixtureOuter()
}

// AsInCondition never assigns the call at all — the only place the unwrap
// appears is an if condition.
func (s *fixtureService) AsInCondition() error {
	err := s.inner()

	var target *domain.Error
	if errors.As(err, &target) {
		return target
	}
	return domain.ErrFixtureOuter()
}

// AsTypeFirstResult is the idiom the production code uses, kept alongside so a
// change to one form cannot silently break the other.
func (s *fixtureService) AsTypeFirstResult() error {
	err := s.inner()

	if target, ok := errors.AsType[*domain.Error](err); ok {
		return target
	}
	return domain.ErrFixtureOuter()
}

// MutualA and mutualB close a cycle. Analyzing MutualA leaves mutualB's call
// back into it contributing nothing, so mutualB's set is missing A's own error
// — correct for that walk, wrong to keep. Caching it would hand the truncated
// set to MutualB and to every later caller.
func (s *fixtureService) MutualA() error {
	if s.branch {
		return domain.ErrFixtureA()
	}
	return s.mutualB()
}

// MutualB reaches the same cycle from the other side, after MutualA has been
// analyzed — so it is the one that reads a poisoned cache entry.
func (s *fixtureService) MutualB() error {
	return s.mutualB()
}

func (s *fixtureService) mutualB() error {
	if s.branch {
		return domain.ErrFixtureB()
	}
	return s.MutualA()
}

func (s *fixtureService) PinnedEmpty() error { return s.byMode("") }

func (s *fixtureService) PinnedOther(mode string) error { return s.byMode(mode) }

func (s *fixtureService) ReassignedAssigned() error { return s.assigned("") }

func (s *fixtureService) ReassignedThroughPointer() error { return s.pointed("") }

func (s *fixtureService) ReassignedByRange() error { return s.ranged("") }

func (s *fixtureService) assigned(mode string) error {
	mode = "x"
	if mode == "" {
		return domain.ErrFixtureA()
	}
	return domain.ErrFixtureB()
}

func (s *fixtureService) pointed(mode string) error {
	set(&mode)
	if mode == "" {
		return domain.ErrFixtureA()
	}
	return domain.ErrFixtureB()
}

func (s *fixtureService) ranged(mode string) error {
	for _, mode = range []string{"x"} {
	}
	if mode == "" {
		return domain.ErrFixtureA()
	}
	return domain.ErrFixtureB()
}

func set(mode *string) { *mode = "x" }

// byMode reassigns its parameter the way RuntimeResolver.resolve trims its
// origin, then answers each branch with its own error.
func (s *fixtureService) byMode(mode string) error {
	mode = strings.TrimSpace(mode)
	if mode == "" {
		return domain.ErrFixtureA()
	}
	return domain.ErrFixtureB()
}

func (s *fixtureService) eitherError() error {
	if s.branch {
		return domain.ErrFixtureA()
	}
	return domain.ErrFixtureB()
}

func (s *fixtureService) CaughtOne() error {
	err := s.eitherError()
	if errors.Is(err, domain.ErrFixtureA()) {
		return nil
	}
	return err
}

func (s *fixtureService) CaughtEither() error {
	err := s.eitherError()
	if errors.Is(err, domain.ErrFixtureA()) || errors.Is(err, domain.ErrFixtureB()) {
		return domain.ErrFixtureOuter()
	}
	return err
}

// CaughtOnOnePath catches only when branch is set, so the last return still
// hands back either error.
func (s *fixtureService) CaughtOnOnePath() error {
	err := s.eitherError()
	if s.branch {
		if errors.Is(err, domain.ErrFixtureA()) {
			return nil
		}
	}
	return err
}

// CaughtWithParent catches only the errors of the code that carry that parent.
func (s *fixtureService) CaughtWithParent() error {
	err := s.wrappingOrB()
	if errors.Is(err, domain.ErrFixtureWrapping(s.inner())) {
		return nil
	}
	return err
}

func (s *fixtureService) CaughtAndContinued() error {
	err := s.eitherError()
	if errors.Is(err, domain.ErrFixtureA()) {
		s.branch = false
	}
	return err
}

func (s *fixtureService) CaughtByOwnCause() error {
	err := s.causedOrB()
	if errors.Is(err, domain.ErrFixtureCaused()) {
		return nil
	}
	return err
}

func (s *fixtureService) wrappingOrB() error {
	if s.branch {
		return domain.ErrFixtureWrapping(s.inner())
	}
	return domain.ErrFixtureB()
}

func (s *fixtureService) causedOrB() error {
	if s.branch {
		return domain.ErrFixtureCaused()
	}
	return domain.ErrFixtureB()
}
