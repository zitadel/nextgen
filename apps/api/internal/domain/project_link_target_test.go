package domain_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/zitadel/nextgen/internal/domain"
)

func TestNewLinkTarget(t *testing.T) {
	t.Parallel()

	origins := []domain.Origin{
		{Pattern: "https://app.acme.com", Kind: domain.OriginKindPrimary},
		{Pattern: "https://*-acme.vercel.app", Kind: domain.OriginKindPreview},
	}
	tests := []struct {
		name      string
		origin    string
		path      string
		want      *domain.LinkTarget
		wantField string
	}{
		{name: "primary origin", origin: "https://app.acme.com", path: "/sign-in", want: &domain.LinkTarget{Origin: "https://app.acme.com", Path: "/sign-in"}},
		{name: "origin is normalized", origin: " HTTPS://App.Acme.com ", path: "/login", want: &domain.LinkTarget{Origin: "https://app.acme.com", Path: "/login"}},
		{name: "preview origin", origin: "https://pr-1-acme.vercel.app", path: "/login", wantField: "link_target.origin"},
		{name: "preview pattern", origin: "https://*-acme.vercel.app", path: "/login", wantField: "link_target.origin"},
		{name: "not an origin of the project", origin: "https://evil.example", path: "/login", wantField: "link_target.origin"},
		{name: "origin with a path", origin: "https://app.acme.com/x", path: "/login", wantField: "link_target.origin"},
		{name: "path without a leading slash", origin: "https://app.acme.com", path: "login", wantField: "link_target.path"},
		{name: "empty path", origin: "https://app.acme.com", path: "", wantField: "link_target.path"},
		{name: "path with two leading slashes", origin: "https://app.acme.com", path: "//evil.example", wantField: "link_target.path"},
		{name: "path with a query", origin: "https://app.acme.com", path: "/login?x=1", wantField: "link_target.path"},
		{name: "path with a fragment", origin: "https://app.acme.com", path: "/login#x", wantField: "link_target.path"},
		{name: "path the parser would rewrite", origin: "https://app.acme.com", path: "/100%", wantField: "link_target.path"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			got, err := domain.NewLinkTarget(tt.origin, tt.path, origins)
			if tt.wantField == "" {
				require.NoError(t, err)
				assert.Equal(t, tt.want, got)
				return
			}
			require.ErrorIs(t, err, domain.ErrProjectLinkTargetInvalid())
			var derr domain.Error
			require.ErrorAs(t, err, &derr)
			assert.Equal(t, domain.RequestInvalidFieldDetails{Field: tt.wantField}, derr.Details)
		})
	}
}
