package postgres

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestCockroachClusterName(t *testing.T) {
	t.Setenv(dbClusterEnv, "")
	for host, want := range map[string]string{
		"cloud-preview-37356.j77.cockroachlabs.cloud": "cloud-preview",
		"navy-liger-12.g8z.cockroachlabs.cloud":       "navy-liger",
		"plain.cockroachlabs.cloud":                   "plain",
		"preview-v2.x.cockroachlabs.cloud":            "preview-v2",
		"localhost":                                   "",
		"db.example.com":                              "",
	} {
		assert.Equal(t, want, cockroachClusterName(host), host)
	}
	t.Setenv(dbClusterEnv, "named")
	assert.Equal(t, "named", cockroachClusterName("localhost"))
}
