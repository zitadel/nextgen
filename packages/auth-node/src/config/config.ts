import { ZitadelSecret } from "../credential/credential.ts";
import { ZitadelAuthError } from "../failure/failure.ts";
import { ZitadelClientId, ZitadelIssuer, type ZitadelScope } from "../identifier/identifiers.ts";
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
 * All settings. The three web login settings, `redirectUrl`, `secrets` and
 * `lifetime`, go together.
 */
export interface ZitadelAuthConfig {
  readonly issuer: ZitadelIssuer;
  readonly clientId: ZitadelClientId;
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
}

function invalid(field: string): ZitadelAuthError<"config_invalid"> {
  return new ZitadelAuthError("config_invalid", { field });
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
  const clientId = ZitadelClientId.from(config.clientId ?? "");
  const { redirectUrl, secrets, lifetime, defaultReturnTo, leewaySeconds } = config;
  if (redirectUrl !== undefined && !isSecureUrl(redirectUrl)) {
    throw invalid("redirectUrl");
  }
  const web = redirectUrl !== undefined || secrets !== undefined || lifetime !== undefined;
  if (web) {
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
    if (!(idleSeconds > 0) || !(maxSeconds > 0) || idleSeconds > maxSeconds) {
      throw invalid("lifetime");
    }
  }
  if (defaultReturnTo !== undefined && !/^\/(?![/\\])/.test(defaultReturnTo)) {
    throw invalid("defaultReturnTo");
  }
  if (leewaySeconds !== undefined && !(leewaySeconds >= 0)) {
    throw invalid("leewaySeconds");
  }
  return Object.freeze({ ...config, issuer, clientId });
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
    const issuer = required("ZITADEL_ISSUER");
    const clientId = required("ZITADEL_CLIENT_ID");
    // Set but empty is an error, so a lost value never makes the client public.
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
      clientId: clientId as ZitadelClientId,
      ...(clientSecret !== undefined && { clientSecret: ZitadelSecret.from(clientSecret) }),
      ...(web && {
        redirectUrl: required("ZITADEL_REDIRECT_URL"),
        secrets: required("ZITADEL_SECRET")
          .split(",")
          .map((value) => ZitadelSecret.from(value.trim())),
        lifetime: {
          idleSeconds: seconds("ZITADEL_SESSION_IDLE"),
          maxSeconds: seconds("ZITADEL_SESSION_MAX"),
        },
      }),
    });
  },
});
