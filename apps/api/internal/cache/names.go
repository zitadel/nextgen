package cache

// The names these caches report under; see the metrics package for the series.
// They are exported because whoever builds a cache names it: cache.MeteredLRU
// is generic and cannot name itself, and two caches built under the same name
// sum into one series.
const (
	NameCrypter                = "crypter"
	NameEncryptionKey          = "encryption_key"
	NameProjectEncryptionKey   = "project_encryption_key"
	NameSigningKey             = "signing_key"
	NamePublicSigningKey       = "public_signing_key"
	NameClientDocument         = "client_document"
	NamePolicyRevision         = "policy_revision"
	NameBrandingRevision       = "branding_revision"
	NameOAuthSettingsRevision  = "oauth_settings_revision"
	NameUserSchemaDesignations = "user_schema_designations"
)
