import { OidcProvider } from "./oidc-provider.js";
import type { CallbackGuidance } from "./provider.js";
import type { ConnectionSlug, DisplayName, Issuer, Scopes } from "./types.js";

/**
 * Sign in with ChatGPT, as `auth-method sso enable` scaffolds it.
 *
 * Taken from OpenAI's documentation and its discovery document. OpenAI
 * issues client ids (`oaiapp_…`) to the partners admitted to its trial; the
 * connection is the same OpenID Connect sign-in for everyone else once they
 * have one.
 */
export class ChatGptProvider extends OidcProvider {
  readonly slug = "chatgpt" as ConnectionSlug;
  readonly displayName = "ChatGPT" as DisplayName;
  readonly template = "chatgpt";
  /** Client ids are requested from OpenAI, not created in a console. */
  readonly consoleUrl = "https://developers.openai.com/siwc/request-client-id";
  readonly docsUrl = "https://developers.openai.com/siwc/website";
  /** OpenAI registers one exact callback URL for each environment. */
  readonly callbackGuidance: CallbackGuidance = "app_per_environment";
  readonly issuer = "https://auth.openai.com" as Issuer;

  protected readonly claimTable = {
    email: "email",
    givenName: "given_name",
    familyName: "family_name",
  };

  protected readonly scopes: Scopes = ["openid", "profile", "email"];

  protected override readonly subjectClaim = "sub";

  protected override readonly verifiedClaims = { email: "email_verified" };
}
