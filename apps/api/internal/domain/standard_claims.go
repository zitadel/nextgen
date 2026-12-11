package domain

import (
	"encoding/json"
	"maps"
	"slices"

	"github.com/zitadel/oidc/v3/pkg/oidc"
)

// ClaimScopes are the standard scopes that release claims from the user
// schema (OpenID Connect Core §5.4). `openid` releases none: it asks for the
// ID token.
var ClaimScopes = []string{oidc.ScopeProfile, oidc.ScopeEmail, oidc.ScopeAddress, oidc.ScopePhone}

// standardClaims are the claims each of [ClaimScopes] releases (OpenID
// Connect Core §5.4), without email_verified and phone_number_verified: a
// user's property holds no verification state, so the server asserts none.
var standardClaims = map[string][]string{
	oidc.ScopeProfile: {
		"name", "family_name", "given_name", "middle_name", "nickname", "preferred_username",
		"profile", "picture", "website", "gender", "birthdate", "zoneinfo", "locale", "updated_at",
	},
	oidc.ScopeEmail:   {"email"},
	oidc.ScopeAddress: {"address"},
	oidc.ScopePhone:   {"phone_number"},
}

// addressMembers are the members of the address claim (OpenID Connect Core
// §5.1.1).
var addressMembers = []string{"formatted", "street_address", "locality", "region", "postal_code", "country"}

// StandardClaims are the standard claims (OpenID Connect Core §5.1) that
// scopes release from a user whose schema is schemaDocument: each property
// whose x-claim names a claim of one of the scopes gives that claim the
// user's value of it (ADR 082 §6).
//
// A claim takes a value of its own type only, so none is ever null or empty:
// a non-empty string, a number for updated_at, and for address an object of
// the property's members that §5.1.1 names. A property without such a value
// releases nothing. Where several properties name one claim, the first that
// holds a value releases it, walking the properties by name, each before
// those below it. An x-claim that names no standard claim releases nothing.
func StandardClaims(schemaDocument []byte, attributes Attributes, scopes []string) map[string]any {
	released := map[string]bool{}
	for _, scope := range scopes {
		for _, claim := range standardClaims[scope] {
			released[claim] = true
		}
	}
	if len(released) == 0 {
		return nil
	}
	var schema map[string]any
	if err := json.Unmarshal(schemaDocument, &schema); err != nil {
		return nil
	}
	claims := map[string]any{}
	for _, property := range claimingProperties(schema, "") {
		if _, done := claims[property.claim]; done || !released[property.claim] {
			continue
		}
		if value, ok := claimValue(property.claim, property.key, attributes); ok {
			claims[property.claim] = value
		}
	}
	return claims
}

// claimingProperty is a property of a user schema that carries x-claim.
type claimingProperty struct {
	key   AttributeKey
	claim string
}

// claimingProperties are the properties below schema, at any depth, that
// carry x-claim: by name, each before those below it.
func claimingProperties(schema map[string]any, parent AttributeKey) []claimingProperty {
	properties, _ := schema["properties"].(map[string]any)
	var found []claimingProperty
	for _, name := range slices.Sorted(maps.Keys(properties)) {
		property, ok := properties[name].(map[string]any)
		if !ok {
			continue
		}
		key := parent.AppendNode(name)
		if claim, _ := property[SchemaAnnotationClaim].(string); claim != "" {
			found = append(found, claimingProperty{key: key, claim: claim})
		}
		found = append(found, claimingProperties(property, key)...)
	}
	return found
}

// claimValue is the value claim takes from the attribute at key, and
// whether the user holds one of the claim's type there.
func claimValue(claim string, key AttributeKey, attributes Attributes) (any, bool) {
	switch claim {
	case "address":
		address := map[string]any{}
		for _, member := range addressMembers {
			value, _ := attributes.Get(key.AppendNode(member))
			if text, ok := value.(string); ok && text != "" {
				address[member] = text
			}
		}
		return address, len(address) > 0
	case "updated_at":
		value, _ := attributes.Get(key)
		seconds, ok := value.(float64)
		return seconds, ok
	default:
		value, _ := attributes.Get(key)
		text, ok := value.(string)
		return text, ok && text != ""
	}
}
