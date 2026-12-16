import { type OidcSettings, OidcProvider } from "./oidc-provider.js";
import type { CallbackGuidance } from "./provider.js";
import type { ConnectionSlug, DisplayName, Issuer, Scopes } from "./types.js";

/**
 * Sign in with Claude, as `auth-method sso enable` scaffolds it.
 *
 * Taken from Anthropic's documentation and its discovery document. Claude
 * signs a person in with OpenID Connect; the endpoints live on
 * `auth.claude.com`, not the issuer's host, and come from discovery.
 */
export class ClaudeProvider extends OidcProvider {
  readonly slug = "claude" as ConnectionSlug;
  readonly displayName = "Claude" as DisplayName;
  readonly template = "claude";
  /** The app is registered in the Claude Console of an API organization, not on claude.ai; this page says where. */
  readonly consoleUrl =
    "https://platform.claude.com/docs/en/manage-claude/oauth-apps/sign-in-with-claude-setup";
  readonly docsUrl =
    "https://platform.claude.com/docs/en/manage-claude/oauth-apps/sign-in-with-claude";
  /**
   * One app takes up to ten exact redirect URIs, and `sub` differs for each
   * app, so one app serves every environment: another app would give the same
   * person a second account.
   */
  readonly callbackGuidance: CallbackGuidance = "multi_uri_client";
  readonly issuer = "https://identity.anthropic.com/users" as Issuer;

  /** Claude has a single `name`, no given or family name. */
  protected readonly claimTable = {
    email: "email",
  };

  protected readonly scopes: Scopes = ["openid", "email"];

  /** `sub` is pairwise: stable for this app, and different in every other. */
  protected override readonly subjectClaim = "sub";

  /** `email_verified` is `true` or absent, never `false`; absent stays unverified. */
  protected override readonly verifiedClaims = { email: "email_verified" };

  /**
   * Claude publishes no userinfo endpoint, so the claims come from the ID
   * token. Its token endpoint reads the secret from the body only: it does
   * not read an HTTP Basic header.
   */
  protected override readonly oidcSettings: OidcSettings = {
    id_token_mapping: true,
    token_endpoint_auth_method: "client_secret_post",
  };
}
