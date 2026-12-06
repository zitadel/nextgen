package main

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestCockroachDatabaseSwitch(t *testing.T) {
	t.Setenv(cockroachClusterVar, "super")
	t.Setenv(cockroachSuperDatabaseURLVar, "postgresql://u:p@cloud-preview.example.cockroachlabs.cloud:26257/defaultdb?sslmode=verify-full")

	t.Setenv(cockroachDatabaseVar, "")
	assert.Equal(t, "postgresql://u:p@cloud-preview.example.cockroachlabs.cloud:26257/defaultdb?sslmode=verify-full", cockroachOverride("preview"))

	t.Setenv(cockroachDatabaseVar, "zitadel")
	assert.Equal(t, "postgresql://u:p@cloud-preview.example.cockroachlabs.cloud:26257/zitadel?sslmode=verify-full", cockroachOverride("preview"))

	assert.Empty(t, cockroachOverride("production"), "production never takes the override")
}
