package service

import (
	"context"

	"github.com/zitadel/nextgen/internal/domain"
)

// pinnedPasswordSignIn reads whether the user's schema, as the release that
// serves the request pins it, turns password sign-in on. It reads the schema
// only: the identity providers the schema names are not loaded, so a provider
// that cannot be read does not fail the answer.
//
// A release that pins no revision of the schema turns nothing off.
//
// @param ctx the request context, which carries the release that serves it.
// @param stmts reads the schema revisions.
// @param projectID the project the user lives in.
// @param schemaURL the schema the user record names.
// @returns whether password sign-in is enabled for the user.
// @throws domain.ErrInternal when the schema, a pinned revision or its auth methods cannot be read or parsed.
func pinnedPasswordSignIn(ctx context.Context, stmts userSchemaReader, projectID, schemaURL string) (bool, error) {
	resolution := RuntimeResolutionFromContext(ctx)
	if resolution == nil || resolution.Release == nil {
		return true, nil
	}
	document, err := pinnedUserSchemaDocument(ctx, stmts, projectID, schemaURL, resolution.Release.Pins(domain.ReleasePointerKindSchema))
	if err != nil {
		return false, err
	}
	if document == nil {
		return true, nil
	}
	authMethods, err := domain.NewSchemaReader(document).AuthMethods()
	if err != nil {
		return false, domain.ErrInternal(err).WithMessage("failed to read user schema auth methods")
	}
	return authMethods.IsEnabled("password"), nil
}
