package main

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
)

// Spanner mode serves a deployment from Cloud Spanner instead of PlanetScale
// Postgres, for the Vercel + Spanner test. CLOUD_SPANNER_DATABASE names the
// database (projects/P/instances/I/databases/D), which must exist, and
// CLOUD_GCP_SA_KEY_JSON_B64 is the base64 of a service account key the
// Spanner client authenticates with (Application Default Credentials). With
// the first set, the Postgres variables are ignored: there is no preview
// database to create, no pooler and no seed lock, so every deployment that
// carries the variable migrates, seeds and serves that one database.
const (
	spannerDatabaseVar = "CLOUD_SPANNER_DATABASE"
	spannerKeyVar      = "CLOUD_GCP_SA_KEY_JSON_B64"
	spannerKeyFile     = "gcp-service-account.json"
)

var spannerDatabasePattern = regexp.MustCompile(`^projects/[a-z][-a-z0-9]{4,28}[a-z0-9]/instances/[a-z][-a-z0-9]{0,62}/databases/[a-z][a-z0-9_-]{0,28}[a-z0-9]$`)

// spannerMode reports whether the deployment serves from Spanner.
func spannerMode() bool { return os.Getenv(spannerDatabaseVar) != "" }

// spannerKeyPath remembers where setupSpanner wrote the key, so a second call
// in the same process (render after prepareMigration) finds it although the
// variable is gone.
var spannerKeyPath string

// setupSpanner points the server at the Spanner database: it writes the key
// to the data dir's parent, sets GOOGLE_APPLICATION_CREDENTIALS and
// NEXTGEN_DATABASE_SPANNER, and removes the key from the environment so the
// server process does not carry it.
func setupSpanner() (string, error) {
	db := os.Getenv(spannerDatabaseVar)
	if !spannerDatabasePattern.MatchString(db) {
		return "", fmt.Errorf("%s must name a database as projects/P/instances/I/databases/D, got %q", spannerDatabaseVar, db)
	}
	if spannerKeyPath == "" {
		keyB64 := os.Getenv(spannerKeyVar)
		if keyB64 == "" {
			return "", fmt.Errorf("%s must be set with %s (base64 of a service account key)", spannerKeyVar, spannerDatabaseVar)
		}
		key, err := base64.StdEncoding.DecodeString(keyB64)
		if err != nil {
			return "", fmt.Errorf("%s is not base64: %w", spannerKeyVar, err)
		}
		var parsed struct {
			Type string `json:"type"`
		}
		if err := json.Unmarshal(key, &parsed); err != nil || parsed.Type != "service_account" {
			return "", errors.New(spannerKeyVar + " does not decode to a service account key")
		}
		path := filepath.Join(os.TempDir(), spannerKeyFile)
		if err := os.WriteFile(path, key, 0o600); err != nil {
			return "", fmt.Errorf("writing the service account key: %w", err)
		}
		spannerKeyPath = path
		if err := os.Unsetenv(spannerKeyVar); err != nil {
			return "", err
		}
	}
	for k, v := range map[string]string{
		"GOOGLE_APPLICATION_CREDENTIALS": spannerKeyPath,
		"NEXTGEN_DATABASE_SPANNER":       db,
	} {
		if err := os.Setenv(k, v); err != nil {
			return "", err
		}
	}
	if err := os.Unsetenv("NEXTGEN_DATABASE_POSTGRES"); err != nil {
		return "", err
	}
	return db, nil
}
