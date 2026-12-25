package view_test

import (
	"strings"
	"testing"

	"github.com/a-h/templ"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"go.zitadel.com/zitadel/v5/login/view"
)

func TestPage(t *testing.T) {
	var out strings.Builder
	ctx := templ.WithChildren(t.Context(), templ.Raw(`<p id="step">hello</p>`))
	require.NoError(t, view.Page("de", "Anmelden", "main{color:red}").Render(ctx, &out))

	html := out.String()
	assert.True(t, strings.HasPrefix(html, "<!doctype html>"), html)
	assert.Contains(t, html, `<html lang="de">`)
	assert.Contains(t, html, "<title>Anmelden</title>")
	assert.Contains(t, html, "<style>main{color:red}</style>")
	assert.Contains(t, html, `<main><p id="step">hello</p></main>`)
}

func TestPageCSSCannotCloseTheStyleElement(t *testing.T) {
	for name, css := range map[string]string{
		"plain":  `main{}</style><script>alert(1)</script><STYLE>main{}`,
		"cased":  `main{}</StYlE ><script>alert(1)</script>`,
		"nested": `main{}</sty</stylele><script>alert(1)</script>`,
	} {
		t.Run(name, func(t *testing.T) {
			var out strings.Builder
			require.NoError(t, view.Page("en", "Sign in", css).Render(t.Context(), &out))

			// A style element is raw text up to its own end tag, so markup that
			// never closes it never runs. The one closing tag is the shell's own.
			html := out.String()
			assert.Equal(t, 1, strings.Count(strings.ToLower(html), "</style"), html)
			injected := strings.Index(html, "<script>")
			assert.Greater(t, injected, strings.Index(html, "<style>"), "the injected markup stays inside the element")
			assert.Less(t, injected, strings.Index(html, "</style>"), html)
		})
	}
}
