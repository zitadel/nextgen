
package com.zitadel.client.auth.oauth

import com.zitadel.client.auth.Authenticator
import com.zitadel.client.auth.CredentialEnvironment

/**
 * Authenticator for the `oauth2` security scheme.
 */
class Oauth2SchemeAuthorizationCodeAuthenticator : OAuth2AuthorizationCodeAuthenticator {
    /**
     * Creates an authenticator for the `oauth2` security scheme.
     *
     * @param host the base URL of the API
     * @param clientId the clientId credential; left out, it is read once from `ZITADEL_NEXT_GEN_CLIENT_ID` (an empty value counts as unset)
     * @param clientSecret the clientSecret credential; left out, it is read once from `ZITADEL_NEXT_GEN_CLIENT_SECRET` (an empty value counts as unset)
     * @param redirectUri the redirectUri credential; left out, it is read once from `ZITADEL_NEXT_GEN_REDIRECT_URI` (an empty value counts as unset)
     * @throws IllegalArgumentException if a credential is neither passed nor set in its variable
     */
    constructor(host: String, clientId: String? = null, clientSecret: String? = null, redirectUri: String? = null) : super(host, CredentialEnvironment.require(clientId, "ZITADEL_NEXT_GEN_CLIENT_ID", "clientId"), CredentialEnvironment.require(clientSecret, "ZITADEL_NEXT_GEN_CLIENT_SECRET", "clientSecret"), "https://acc.nextgen.zitadel.com/oauth/authorize", "https://acc.nextgen.zitadel.com/oauth/token", CredentialEnvironment.require(redirectUri, "ZITADEL_NEXT_GEN_REDIRECT_URI", "redirectUri"), listOf("openid", "profile", "email", "schema.read", "schema.write", "user.write", "user.read", "user.delete", "user.set_password", "team.read", "team.write", "team.delete", "team_membership.read", "team_membership.create", "team_membership.write", "team_membership.delete", "platform.read", "flow_definition.read", "flow_definition.write", "flow_definition.delete", "project.read", "project.write", "role_assignment.create", "role_assignment.read", "role_assignment.delete", "delegation.read", "delegation.delete", "branding.read", "branding.write", "oauth_settings.read", "oauth_settings.write", "policy.read", "policy.write", "connection.read", "connection.write", "application.read", "application.write", "release.read", "release.write", "deployment.read", "deployment.write", "events.read", "variable.read", "variable.write", "domain.read", "domain.write", "domain.delete", "feature.read", "feature.write", "origin.read", "origin.write", "origin.delete", "signing_key.create", "signing_key.read", "signing_key.delete", "webhook.read", "webhook.write", "webhook.delete", "session.read", "session.write", "session.delete", "personal_access_token.create", "personal_access_token.read", "personal_access_token.delete", "auth_attempt.read", "auth_attempt.write"), null)
}
