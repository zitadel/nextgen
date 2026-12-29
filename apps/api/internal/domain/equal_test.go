package domain_test

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"

	"github.com/zitadel/nextgen/internal/domain"
)

func TestBranding_Equal(t *testing.T) {
	t.Parallel()

	base := &domain.Branding{
		ProjectID:      "prj_a",
		ID:             "brnd_1",
		Layout:         domain.BrandingLayoutCentered,
		LiquidTemplate: "{{ content }}",
		LogoURL:        "https://example.com/logo.png",
		HeroURL:        "https://example.com/hero.png",
		Theme: domain.BrandingTheme{
			Mode: domain.BrandingThemeLight,
			Light: &domain.BrandingThemeSide{
				Palette: &domain.BrandingPalette{Primary: "#111111"},
			},
		},
		Typography: domain.BrandingTypography{FontFamily: "Inter", Scale: 1},
		Shape:      domain.BrandingShape{Density: domain.BrandingDensityRegular},
		CreatedAt:  time.Unix(1, 0),
	}

	t.Run("same content different identity", func(t *testing.T) {
		t.Parallel()
		other := *base
		other.ProjectID = "prj_b"
		other.ID = "brnd_2"
		other.CreatedAt = time.Unix(99, 0)
		assert.True(t, base.Equal(&other))
	})

	t.Run("layout difference", func(t *testing.T) {
		t.Parallel()
		other := *base
		other.Layout = domain.BrandingLayoutSplit
		assert.False(t, base.Equal(&other))
	})

	t.Run("theme difference", func(t *testing.T) {
		t.Parallel()
		other := *base
		other.Theme.Mode = domain.BrandingThemeDark
		assert.False(t, base.Equal(&other))
	})

	t.Run("nil receivers", func(t *testing.T) {
		t.Parallel()
		var nilBranding *domain.Branding
		assert.True(t, nilBranding.Equal(nil))
		assert.False(t, nilBranding.Equal(base))
		assert.False(t, base.Equal(nil))
	})
}
