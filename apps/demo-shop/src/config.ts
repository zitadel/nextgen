/**
 * Everything Shop needs to know about the Zitadel project that protects it,
 * read once from the environment. `.env.example` lists the variables; the
 * README says where each value comes from.
 *
 * Shop talks to Zitadel in two ways:
 *
 * - Through its own origin. The sdk-next proxy forwards `/__nextgen/*` to the
 *   server, so the project's issuer is Shop's origin + `/__nextgen/oauth/{project}`
 *   (the issuer a customer project gets behind the SDK proxy). The browser's
 *   sign-in, the code flow and the token endpoint all go through it.
 * - Directly, for the decision call (`POST /decisions`), which an API's backend
 *   makes with its own client credentials.
 */
export interface ShopConfig {
  /** Where Shop runs, such as `http://localhost:3003`. */
  readonly shopUrl: string;
  /** The Zitadel server the proxy forwards to, such as `http://localhost:8080`. */
  readonly zitadelUrl: string;
  /** The base of the Zitadel API, for the decision call. */
  readonly zitadelApiUrl: string;
  readonly projectId: string;
  /** The project's issuer as Shop's users and tokens see it. */
  readonly issuer: string;
  /** The API's identifier: the resource indicator and every token's `aud`. */
  readonly resource: string;
  /** The `web` client: the code flow of Shop's own sign-in. */
  readonly web: ClientCredentials;
  /** The `support-agent` client: client credentials and token exchange. */
  readonly supportAgent: ClientCredentials;
  /** The `mcp` client: one of the API's clients, which verifies tokens and asks for decisions. */
  readonly api: ClientCredentials;
}

export interface ClientCredentials {
  readonly clientId: string;
  readonly clientSecret: string;
}

const trimSlash = (url: string): string => url.replace(/\/+$/, "");

/** The configuration from `env`; missing client secrets are empty, and the calls that need them fail. */
export function readConfig(
  env: Readonly<Record<string, string | undefined>> = process.env,
): ShopConfig {
  const shopUrl = trimSlash(env.SHOP_URL ?? "http://localhost:3003");
  const zitadelUrl = trimSlash(env.ZITADEL_URL ?? "http://localhost:8080");
  const projectId = env.NEXT_PUBLIC_ZITADEL_PROJECT_ID ?? "proj_demo";
  return {
    shopUrl,
    zitadelUrl,
    zitadelApiUrl: trimSlash(env.ZITADEL_API_URL ?? `${zitadelUrl}/api/v1`),
    projectId,
    issuer: trimSlash(env.ZITADEL_ISSUER ?? `${shopUrl}/__nextgen/oauth/${projectId}`),
    resource: env.SHOP_RESOURCE ?? `${shopUrl}/mcp`,
    web: {
      clientId: env.SHOP_WEB_CLIENT_ID ?? "",
      clientSecret: env.SHOP_WEB_CLIENT_SECRET ?? "",
    },
    supportAgent: {
      clientId: env.SHOP_SUPPORT_AGENT_CLIENT_ID ?? "",
      clientSecret: env.SHOP_SUPPORT_AGENT_CLIENT_SECRET ?? "",
    },
    api: {
      clientId: env.SHOP_API_CLIENT_ID ?? "",
      clientSecret: env.SHOP_API_CLIENT_SECRET ?? "",
    },
  };
}

export const config: ShopConfig = readConfig();
