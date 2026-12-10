package service

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/storage/database"
)

// appSubject is the application's own id of userID for a token for the API
// resource names: the subject of the user's `app:<slug>` identity link, where
// slug is the application that declares the API in release
// (docs/design/api/on-ramp.md §2). Empty when the token has no user or no
// API, the API is the platform's or no release serves it, or the application
// links no id to the user. releaseID names the release the token's request
// was made on; empty, it is the one the request resolved, or the one the
// project's newest primary deployment serves.
func appSubject(ctx context.Context, stmts AllStatements, projectID, releaseID, resource, userID string) (string, error) {
	if resource == "" || userID == "" || projectID == domain.PlatformProjectID {
		return "", nil
	}
	// Most users have no application link: one read of the user's links, on
	// their (project, user) index, settles it before any release is read.
	subjects, err := appSubjects(ctx, stmts, projectID, userID)
	if err != nil || len(subjects) == 0 {
		return "", err
	}
	var release *domain.Release
	if releaseID != "" {
		if release, err = stmts.GetReleaseByID(ctx, projectID, releaseID); err != nil {
			return "", fmt.Errorf("app subject: %w", err)
		}
	} else if resolved := RuntimeResolutionFromContext(ctx); resolved != nil && resolved.Project != nil && resolved.Project.ID == projectID {
		release = resolved.Release
	}
	if release == nil {
		if release, err = servingRelease(ctx, stmts, projectID, ""); err != nil {
			return "", fmt.Errorf("app subject: %w", err)
		}
	}
	if release == nil || release.Revoked() {
		return "", nil
	}
	served, err := releaseAPI(ctx, stmts, projectID, release, resource)
	if errors.Is(err, domain.ErrApplicationAPINotFound()) {
		return "", nil
	}
	if err != nil {
		return "", fmt.Errorf("app subject: %w", err)
	}
	return subjects[domain.AppIdentityLinkSource(served.Application.Slug)], nil
}

// appSubjects is the subject of each of the user's application links, by
// source.
func appSubjects(ctx context.Context, stmts AllStatements, projectID, userID string) (map[string]string, error) {
	links, err := stmts.ListIDPIdentityLinks(ctx, &database.ListOptions[domain.IDPIdentityLinkField]{
		Filter: database.And(
			database.Equal(database.Col(domain.IDPIdentityLinkFieldProjectID), projectID),
			database.Equal(database.Col(domain.IDPIdentityLinkFieldUserID), userID),
		),
	})
	if _, missing := errors.AsType[*database.NoRowFoundError](err); missing {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("app subject: read the user's identity links: %w", err)
	}
	subjects := map[string]string{}
	for _, link := range links.Items {
		if strings.HasPrefix(link.Source, domain.IdentityLinkSourceAppPrefix) {
			subjects[link.Source] = link.Subject
		}
	}
	return subjects, nil
}
