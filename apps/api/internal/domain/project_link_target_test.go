package domain_test

import (
	"strings"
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
	const (
		badOrigin = "the link target must start with a primary origin of the project"
		badPath   = "the link target must have a path after the origin, and no query or fragment"
		badParse  = "the link target is not a valid URL, or is longer than 2048 bytes"
	)
	tests := []struct {
		name        string
		url         string
		want        *domain.LinkTarget
		wantMessage string
	}{
		{name: "primary origin", url: "https://app.acme.com/sign-in", want: new(domain.LinkTarget("https://app.acme.com/sign-in"))},
		{name: "origin is normalized, the path keeps its case", url: "HTTPS://App.Acme.com/Sign-In", want: new(domain.LinkTarget("https://app.acme.com/Sign-In"))},
		{name: "path with two segments", url: "https://app.acme.com/auth/sign-in", want: new(domain.LinkTarget("https://app.acme.com/auth/sign-in"))},
		{name: "root path", url: "https://app.acme.com/", want: new(domain.LinkTarget("https://app.acme.com/"))},
		{name: "preview origin", url: "https://pr-1-acme.vercel.app/login", wantMessage: badOrigin},
		{name: "preview pattern", url: "https://*-acme.vercel.app/login", wantMessage: badOrigin},
		{name: "not an origin of the project", url: "https://evil.example/login", wantMessage: badOrigin},
		{name: "host that only starts with the origin", url: "https://app.acme.com.evil.example/login", wantMessage: badOrigin},
		{name: "space before the origin", url: " https://app.acme.com/login", wantMessage: badOrigin},
		{name: "space between the origin and the path", url: "https://app.acme.com /login", wantMessage: badOrigin},
		{name: "userinfo", url: "https://app.acme.com@evil.example/login", wantMessage: badOrigin},
		{name: "no scheme", url: "app.acme.com/login", wantMessage: badOrigin},
		{name: "empty", url: "", wantMessage: badOrigin},
		{name: "no path", url: "https://app.acme.com", wantMessage: badPath},
		{name: "query right after the origin", url: "https://app.acme.com?x=1", wantMessage: badPath},
		{name: "fragment right after the origin", url: "https://app.acme.com#x", wantMessage: badPath},
		{name: "path with a query", url: "https://app.acme.com/login?x=1", wantMessage: badPath},
		{name: "path with a fragment", url: "https://app.acme.com/login#x", wantMessage: badPath},
		{name: "path with two leading slashes", url: "https://app.acme.com//evil.example", wantMessage: badParse},
		{name: "path the parser would rewrite", url: "https://app.acme.com/100%", wantMessage: badParse},
		{name: "longer than 2048 bytes", url: "https://app.acme.com/" + strings.Repeat("a", 2048), wantMessage: badParse},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			got, err := domain.NewLinkTarget(tt.url, origins)
			if tt.wantMessage == "" {
				require.NoError(t, err)
				assert.Equal(t, tt.want, got)
				return
			}
			require.ErrorIs(t, err, domain.ErrProjectLinkTargetInvalid())
			var derr domain.Error
			require.ErrorAs(t, err, &derr)
			assert.Equal(t, tt.wantMessage, derr.Message)
			assert.Equal(t, domain.RequestInvalidFieldDetails{Field: "link_target"}, derr.Details)
		})
	}
}
