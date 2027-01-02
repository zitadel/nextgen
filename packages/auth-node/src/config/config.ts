import { ZitadelSecret } from "../credential/credential.ts";
import { ZitadelAuthError } from "../failure/failure.ts";
import {
  ZitadelClientId,
  ZitadelIssuer,
  ZitadelProjectId,
  type ZitadelScope,
} from "../identifier/identifier.ts";
import { isSecureUrl } from "../metadata/metadata.ts";

/**
 * How long a session lives. There is no default.
 */
export interface ZitadelLifetime {
  /**
   * The longest time between two requests.
   */
  readonly idleSeconds: number;
  /**
   * The longest life of a session.
   */
  readonly maxSeconds: number;
}

/**
 * The login page of the application in hosted mode.
 */
export const defaultLoginPath = "/login";

/**
 * The time limit of a call of the hosted mode, in milliseconds.
 */
export const defaultProxyTimeout = 5000;

/**
 * What goes on the login page of the hosted mode.
 */
export interface ZitadelSignInOptions {
  /**
   * Prefills the account.
   */
  readonly accountName?: string | undefined;
  /**
   * One of `login`, `register`, `recovery`, `profiling`, `reauth` and `link_account`.
   */
  readonly flowPurpose?: string | undefined;
  /**
   * Signs in to this team.
   */
  readonly teamId?: string | undefined;
}

const flowPurposes = ["login", "register", "recovery", "profiling", "reauth", "link_account"];

// No control character and no character that changes the reading direction.
function plain(value: string, limit: number): boolean {
  return [...value].length <= limit && !/[\p{Cc}\p{Bidi_Control}]/u.test(value);
}

/**
 * Checks the values that are set.
 *
 * @throws ZitadelAuthError `config_invalid` naming the first wrong value.
 *
 * @example
 * ```ts
 * checkSignInOptions({ flowPurpose: "reauth" });
 * ```
 */
export function checkSignInOptions(options: ZitadelSignInOptions): void {
  const { accountName = "", flowPurpose = "", teamId = "" } = options;
  if (flowPurpose !== "" && !flowPurposes.includes(flowPurpose)) {
    throw invalid("flowPurpose");
  }
  if (!plain(accountName, 254)) {
    throw invalid("accountName");
  }
  if (!plain(teamId, 128)) {
    throw invalid("teamId");
  }
}

/**
 * A path of this site, with or without a query: it starts with one slash and has
 * no backslash, control character, empty segment or dot segment. It gives the
 * value as it is, or `undefined`.
 *
 * @example
 * ```ts
 * const page = parseLocalPath("/sign-in?lang=de");
 * ```
 */
export function parseLocalPath(value: string): string | undefined {
  if (
    !value.startsWith("/") ||
    value.startsWith("//") ||
    !value.isWellFormed() ||
    // biome-ignore lint/suspicious/noControlCharactersInRegex: control characters are refused.
    /[\\\x00-\x1f\x7f]/.test(value)
  ) {
    return undefined;
  }
  const [path = ""] = value.split(/[?#]/, 1);
  const segments = path.slice(1).split("/");
  const refused = segments.some((segment, index) => {
    const read = segment.replace(/%2e/gi, ".");
    return read === "." || read === ".." || (read === "" && index !== segments.length - 1);
  });
  return refused ? undefined : value;
}

/**
 * All settings. The three web login settings, `redirectUrl`, `secrets` and
 * `lifetime`, go together.
 */
export interface ZitadelAuthConfig {
  readonly issuer: ZitadelIssuer;
  /**
   * Needed by the login, the logout and the calls to the token endpoint. An API or
   * MCP server that only checks tokens needs none. Without it, `projectId` selects
   * the hosted mode.
   */
  readonly clientId?: ZitadelClientId | undefined;
  readonly clientSecret?: ZitadelSecret | undefined;
  /**
   * The public address of the callback route.
   */
  readonly redirectUrl?: string | undefined;
  /**
   * The first secret encrypts and all of them decrypt. Each has at least 32 bytes.
   */
  readonly secrets?: readonly ZitadelSecret[] | undefined;
  readonly lifetime?: ZitadelLifetime | undefined;
  /**
   * Scopes of every login, next to `openid`. Default `offline_access`. A list
   * here replaces the default, so name `offline_access` in it to get a refresh
   * token.
   */
  readonly scopes?: readonly ZitadelScope[] | undefined;
  /**
   * A relative path. Default `/`.
   */
  readonly defaultReturnTo?: string | undefined;
  /**
   * The accepted clock difference. Default 60.
   */
  readonly leewaySeconds?: number | undefined;
  /**
   * With `projectSecret` and without `clientId` it selects the hosted mode, in
   * which the login runs in the web components of Zitadel and `issuer` is the
   * address of the server.
   */
  readonly projectId?: ZitadelProjectId | undefined;
  readonly projectSecret?: ZitadelSecret | undefined;
  /**
   * The login page of the application in hosted mode. Default `/login`.
   */
  readonly loginPath?: string | undefined;
  /**
   * Goes on the login page of each redirect of a guard.
   */
  readonly signIn?: ZitadelSignInOptions | undefined;
  /**
   * Reads `X-Forwarded-Host`, `-Proto` and `-For`. Set it only behind a proxy
   * that writes them.
   */
  readonly trustForwardedHeaders?: boolean | undefined;
  /**
   * The time limit of each call of the hosted mode. Default 5 000.
   */
  readonly proxyTimeoutMs?: number | undefined;
}

/**
 * Whether the settings are those of the hosted mode.
 *
 * @example
 * ```ts
 * const hosted = isHosted(config);
 * ```
 */
export function isHosted(config: ZitadelAuthConfig): boolean {
  return !config.clientId && Boolean(config.projectId);
}

function invalid(field: string): ZitadelAuthError<"config_invalid"> {
  return new ZitadelAuthError("config_invalid", { field });
}

// An empty entry is a lost secret, so it names the variable.
function secretList(value: string): readonly ZitadelSecret[] {
  const parts = value.split(",").map((one) => one.trim());
  if (parts.includes("")) {
    throw invalid("ZITADEL_SECRET");
  }
  return parts.map((one) => ZitadelSecret.from(one));
}

/**
 * Checks every value and returns a frozen copy. It makes no call.
 *
 * @throws ZitadelAuthError `config_invalid` naming the first wrong value.
 *
 * @example
 * ```ts
 * const config = checkConfig(input);
 * ```
 */
export function checkConfig(config: ZitadelAuthConfig): ZitadelAuthConfig {
  const issuer = ZitadelIssuer.from(config.issuer ?? "");
  const hosted = isHosted(config);
  if (hosted && !config.projectSecret) {
    throw invalid("projectSecret");
  }
  const clientId =
    hosted || config.clientId === undefined ? undefined : ZitadelClientId.from(config.clientId);
  const { redirectUrl, secrets, lifetime, defaultReturnTo, leewaySeconds } = config;
  const { signIn = {}, proxyTimeoutMs = defaultProxyTimeout } = config;
  const loginPath = config.loginPath || defaultLoginPath;
  if (parseLocalPath(loginPath) === undefined) {
    throw invalid("loginPath");
  }
  checkSignInOptions(signIn);
  if (!(proxyTimeoutMs > 0)) {
    throw invalid("proxyTimeout");
  }
  // A redirect address has no fragment (RFC 6749 section 3.1.2).
  if (redirectUrl !== undefined && (!isSecureUrl(redirectUrl) || redirectUrl.includes("#"))) {
    throw invalid("redirectUrl");
  }
  // The hosted mode keeps no session of its own, so it needs no secret.
  const web =
    !hosted && (redirectUrl !== undefined || secrets !== undefined || lifetime !== undefined);
  if (web) {
    if (clientId === undefined) {
      throw invalid("clientId");
    }
    if (redirectUrl === undefined) {
      throw invalid("redirectUrl");
    }
    const bytes = new TextEncoder();
    if (!secrets?.length || secrets.some((one) => bytes.encode(one.reveal()).length < 32)) {
      throw invalid("secrets");
    }
    if (lifetime === undefined) {
      throw invalid("lifetime");
    }
    const { idleSeconds, maxSeconds } = lifetime;
    if (!(idleSeconds > 0)) {
      throw invalid("lifetime.idle");
    }
    if (!(maxSeconds > 0) || maxSeconds < idleSeconds) {
      throw invalid("lifetime.max");
    }
  }
  if (defaultReturnTo !== undefined && !/^\/(?![/\\])/.test(defaultReturnTo)) {
    throw invalid("defaultReturnTo");
  }
  if (leewaySeconds !== undefined && !(leewaySeconds >= 0 && leewaySeconds <= 300)) {
    throw invalid("leewaySeconds");
  }
  return Object.freeze({
    ...config,
    issuer,
    ...(clientId !== undefined && { clientId }),
    loginPath,
    proxyTimeoutMs,
    defaultReturnTo: defaultReturnTo ?? "/",
    leewaySeconds: leewaySeconds ?? 60,
  });
}

/**
 * Reads and checks the `ZITADEL_*` variables.
 *
 * @example
 * ```ts
 * const config = ZitadelAuthConfig.fromEnv(process.env);
 * ```
 */
export const ZitadelAuthConfig: {
  readonly fromEnv: (env: Readonly<Record<string, string | undefined>>) => ZitadelAuthConfig;
} = Object.freeze({
  fromEnv(env: Readonly<Record<string, string | undefined>>): ZitadelAuthConfig {
    const required = (name: string): string => {
      const value = env[name];
      if (value === undefined || value === "") {
        throw invalid(name);
      }
      return value;
    };
    const seconds = (name: string): number => {
      const value = required(name);
      if (!/^[1-9][0-9]*$/.test(value)) {
        throw invalid(name);
      }
      return Number(value);
    };
    // Without a client ID, a project ID selects the hosted mode.
    const set = (name: string): boolean => Boolean(env[name]);
    if (!set("ZITADEL_CLIENT_ID") && set("ZITADEL_PROJECT_ID")) {
      const address = required("ZITADEL_URL");
      return checkConfig({
        issuer: address as ZitadelIssuer,
        projectId: ZitadelProjectId.from(required("ZITADEL_PROJECT_ID")),
        projectSecret: ZitadelSecret.from(required("ZITADEL_PROJECT_SECRET")),
      });
    }
    const issuer = required("ZITADEL_ISSUER");
    // Set but empty is an error, so a lost value never makes the client public.
    const clientId =
      env.ZITADEL_CLIENT_ID === undefined ? undefined : required("ZITADEL_CLIENT_ID");
    const clientSecret =
      env.ZITADEL_CLIENT_SECRET === undefined ? undefined : required("ZITADEL_CLIENT_SECRET");
    const web = [
      "ZITADEL_REDIRECT_URL",
      "ZITADEL_SECRET",
      "ZITADEL_SESSION_IDLE",
      "ZITADEL_SESSION_MAX",
    ].some((name) => env[name] !== undefined);
    return checkConfig({
      issuer: issuer as ZitadelIssuer,
      ...(clientId !== undefined && { clientId: clientId as ZitadelClientId }),
      ...(clientSecret !== undefined && { clientSecret: ZitadelSecret.from(clientSecret) }),
      ...(web && {
        redirectUrl: required("ZITADEL_REDIRECT_URL"),
        secrets: secretList(required("ZITADEL_SECRET")),
        lifetime: {
          idleSeconds: seconds("ZITADEL_SESSION_IDLE"),
          maxSeconds: seconds("ZITADEL_SESSION_MAX"),
        },
      }),
    });
  },
});
