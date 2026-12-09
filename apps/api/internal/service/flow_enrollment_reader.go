package service

import (
	"context"
	"errors"
	"fmt"

	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/flowengine"
	"github.com/zitadel/nextgen/internal/storage/database"
)

// FlowEnrollmentReader loads durable sign-in factors for adaptive credential
// steps. Separate from [FlowSSOIdentityResolver]: SSO owns parked/link
// lifecycle only.
type FlowEnrollmentReader struct {
	db StatementPool
}

// NewFlowEnrollmentReader wires the enrollment probe against the project DB.
func NewFlowEnrollmentReader(db StatementPool) *FlowEnrollmentReader {
	return &FlowEnrollmentReader{db: db}
}

var _ flowengine.EnrollmentReader = (*FlowEnrollmentReader)(nil)

// LoadEnrolledFactors reports password / passkey presence and every IdP
// connection linked to the user. Three storage reads, one engine call.
func (r *FlowEnrollmentReader) LoadEnrolledFactors(ctx context.Context, projectID, userID string) (flowengine.EnrolledFactors, error) {
	password, err := r.userHasPassword(ctx, projectID, userID)
	if err != nil {
		return flowengine.EnrolledFactors{}, err
	}
	passkey, err := r.userHasPasskey(ctx, projectID, userID)
	if err != nil {
		return flowengine.EnrolledFactors{}, err
	}
	linked, err := r.userLinkedConnectionIDs(ctx, projectID, userID)
	if err != nil {
		return flowengine.EnrolledFactors{}, err
	}
	return flowengine.EnrolledFactors{
		Password:            password,
		Passkey:             passkey,
		LinkedConnectionIDs: linked,
	}, nil
}

func (r *FlowEnrollmentReader) userHasPasskey(ctx context.Context, projectID, userID string) (bool, error) {
	opts := &database.ListOptions[domain.UserPasskeyField]{
		Filter: database.And(
			database.Equal(database.Col(domain.UserPasskeyFieldProjectID), projectID),
			database.Equal(database.Col(domain.UserPasskeyFieldUserID), userID),
		),
	}
	result, err := r.db.Statements().ListUserPasskeys(ctx, opts.WithLimit(1))
	if err != nil {
		return false, fmt.Errorf("read user passkeys: %w", err)
	}
	return len(result.Items) > 0, nil
}

func (r *FlowEnrollmentReader) userHasPassword(ctx context.Context, projectID, userID string) (bool, error) {
	_, err := r.db.Statements().GetUserPassword(ctx, database.And(
		database.Equal(database.Col(domain.UserPasswordFieldProjectID), projectID),
		database.Equal(database.Col(domain.UserPasswordFieldUserID), userID),
	))
	if _, ok := errors.AsType[*database.NoRowFoundError](err); ok {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("read user password: %w", err)
	}
	return true, nil
}

func (r *FlowEnrollmentReader) userLinkedConnectionIDs(ctx context.Context, projectID, userID string) ([]string, error) {
	opts := &database.ListOptions[domain.IDPIdentityLinkField]{
		Filter: database.And(
			database.Equal(database.Col(domain.IDPIdentityLinkFieldProjectID), projectID),
			database.Equal(database.Col(domain.IDPIdentityLinkFieldUserID), userID),
		),
	}
	result, err := r.db.Statements().ListIDPIdentityLinks(ctx, opts)
	if err != nil {
		return nil, fmt.Errorf("read user identity links: %w", err)
	}
	ids := make([]string, 0, len(result.Items))
	for _, link := range result.Items {
		ids = append(ids, link.ConnectionID)
	}
	return ids, nil
}
