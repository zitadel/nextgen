// Package cell holds the contract between a cell and the platform (ADR 103):
// the PlatformAuthority a server asks about platform credentials, and the
// wire types of the server-to-server calls under /_cp/v1.
//
// Every call runs from a cell to the platform (ADR 103 §11). The platform
// never calls a cell, so only cells sign and only the platform verifies.
//
// This package carries types and interfaces only. Implementations live
// beside the code that serves them: the local authority with the security
// handler, the HTTP authority and the signing code in their own packages, so
// the later swap to Zitadel's own OAuth replaces them in one place.
package cell
