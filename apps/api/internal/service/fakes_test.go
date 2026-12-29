package service_test

import (
	"context"
	"testing"

	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/service"
)

// v2TestTx satisfies Statementer for transaction closures in tests.
type v2TestTx struct {
	stmts service.AllStatements
}

func (tx v2TestTx) Statements() service.AllStatements { return tx.stmts }

// pinnedReleaseContext is a request context whose release pins pointers.
func pinnedReleaseContext(t *testing.T, pointers ...domain.ReleasePointer) context.Context {
	t.Helper()
	return service.WithRuntimeResolution(t.Context(), &service.RuntimeResolution{
		Release: &domain.Release{Pointers: pointers},
	})
}

// fakeAuthAttempts captures the AuthAttemptService calls the provider redirect
// and callback make. Any other call panics on the nil interface.
type fakeAuthAttempts struct {
	service.AuthAttemptService

	attempt          *domain.AuthAttempt
	getByIDProjectID string
	getByIDAttemptID string
	issueSSOStateIn  service.IssueSSOStateInput
	issueSSOState    *domain.SSOState
	issueSSOStateErr error
	consumeState     string
	consumeNonce     string
	consumeCheck     *domain.SSOCallbackCheck
	consumeErr       error
	setResultCheck   *domain.SSOCallbackCheck
	setResult        *domain.SSOCallbackResult
	setResultEvent   domain.EventType
	// setResultErrs answers SetSSOCallbackResult calls in order; a call past
	// the end succeeds.
	setResultErrs []error
}

func (f *fakeAuthAttempts) GetByID(_ context.Context, projectID, attemptID string) (*domain.AuthAttempt, error) {
	f.getByIDProjectID, f.getByIDAttemptID = projectID, attemptID
	return f.attempt, nil
}

func (f *fakeAuthAttempts) IssueSSOState(_ context.Context, in service.IssueSSOStateInput) (*domain.SSOState, error) {
	f.issueSSOStateIn = in
	return f.issueSSOState, f.issueSSOStateErr
}

func (f *fakeAuthAttempts) ConsumeSSOState(_ context.Context, _, state, bindingNonce string) (*domain.SSOCallbackCheck, error) {
	f.consumeState, f.consumeNonce = state, bindingNonce
	return f.consumeCheck, f.consumeErr
}

func (f *fakeAuthAttempts) SetSSOCallbackResult(_ context.Context, _ string, check *domain.SSOCallbackCheck, result *domain.SSOCallbackResult, eventType domain.EventType) error {
	f.setResultCheck, f.setResult, f.setResultEvent = check, result, eventType
	if len(f.setResultErrs) == 0 {
		return nil
	}
	err := f.setResultErrs[0]
	f.setResultErrs = f.setResultErrs[1:]
	return err
}
