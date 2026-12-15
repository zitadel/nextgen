package deployment

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/zitadel/nextgen/internal/domain"
)

func TestNextSeqs(t *testing.T) {
	read := []domain.OriginDeployment{{Origin: "https://app.acme.com", Seq: 7}}
	assert.Equal(t, []int64{8, 1}, NextSeqs([]string{"https://app.acme.com", "https://www.acme.com"}, read))
}

func TestDecodeTargets(t *testing.T) {
	got, err := DecodeTargets(nil)
	require.NoError(t, err)
	assert.Nil(t, got)

	got, err = DecodeTargets([]byte(`[]`))
	require.NoError(t, err)
	assert.Nil(t, got)

	got, err = DecodeTargets([]byte(`["https://www.acme.com","https://app.acme.com"]`))
	require.NoError(t, err)
	assert.Equal(t, []domain.DeploymentTarget{
		{Origin: "https://app.acme.com"},
		{Origin: "https://www.acme.com"},
	}, got)
}
