import type { ZitadelMiddlewareOptions } from "@zitadel/sdk-core/middleware";
import type { ZitadelLoginPageOptions } from "@zitadel/sdk-core/session";

import { useRuntimeConfig } from "#imports";

import { refuseLegacyConfig } from "../lib/legacy";
import { resolveProjectId, resolveUrl } from "../lib/settings";
import { createZitadelMiddleware } from "./middleware";

/**
 * Narrows a value to a non-empty string.
 *
 * @param value - The value to check.
 * @returns The value when it is a non-empty string, otherwise `undefined`.
 */
function nonEmptyString(value: unknown): string | undefined {
  return typeof value === "string" && value !== "" ? value : undefined;
}

/**
 * Reads a list of strings from a runtime-config value.
 *
 * A list stays as it is. A plain string, which is how an environment variable that is not valid
 * JSON arrives, is split on commas, and each entry is trimmed and dropped when it is empty, so
 * `/a,/b` is the two routes `/a` and `/b`.
 *
 * @param value - The value to read.
 * @returns The list, or `undefined` when the value is empty or of another type.
 */
function stringList(value: unknown): string[] | undefined {
  if (Array.isArray(value)) {
    return value.map(String);
  }
  const text = nonEmptyString(value);
  if (text === undefined) {
    return undefined;
  }
  const entries = text
    .split(",")
    .map((entry) => entry.trim())
    .filter((entry) => entry !== "");
  return entries.length > 0 ? entries : undefined;
}

/**
 * Narrows a value to a finite number.
 *
 * @param value - The value to check.
 * @returns The value when it is a finite number, otherwise `undefined`.
 */
function finiteNumber(value: unknown): number | undefined {
  return typeof value === "number" && Number.isFinite(value) ? value : undefined;
}

/**
 * Narrows a value to a non-empty string, turning a safe integer back into its digits.
 *
 * Nitro parses an environment override, so `NUXT_ZITADEL_SIGN_IN_OPTIONS_TEAM_ID=123456` arrives
 * as the number 123456. A string passes through as {@link nonEmptyString} reads it. A number too
 * large to hold exactly has already lost digits and counts as unset.
 *
 * @param value - The value to check.
 * @returns The text, or `undefined` when the value holds none.
 */
function textOrNumber(value: unknown): string | undefined {
  if (typeof value === "number") {
    return Number.isSafeInteger(value) ? String(value) : undefined;
  }
  return nonEmptyString(value);
}

/**
 * Reads the sign-in options of `runtimeConfig.zitadel.signInOptions`.
 *
 * An empty string, or a value that is neither a string nor a safe integer, counts as unset. A
 * value that is not acceptable is kept as it is and refuses the redirect, as it does in every
 * other SDK.
 *
 * @param value - The `signInOptions` entry of the runtime configuration.
 * @returns The options, or `undefined` when none is set.
 */
function signInOptionsOf(value: unknown): ZitadelMiddlewareOptions["signInOptions"] {
  const options =
    typeof value === "object" && value !== null ? (value as Record<string, unknown>) : {};
  const accountName = textOrNumber(options.accountName);
  const flowPurpose = nonEmptyString(options.flowPurpose);
  const teamId = textOrNumber(options.teamId);
  if (accountName === undefined && flowPurpose === undefined && teamId === undefined) {
    return undefined;
  }
  return {
    ...(accountName === undefined ? {} : { accountName }),
    ...(flowPurpose === undefined
      ? {}
      : { flowPurpose: flowPurpose as ZitadelLoginPageOptions["flowPurpose"] }),
    ...(teamId === undefined ? {} : { teamId }),
  };
}

/**
 * Turns the module's `runtimeConfig.zitadel` into middleware options.
 *
 * Nitro stores an option the app left unset as an empty string, which keeps it settable at
 * run time through a `NUXT_ZITADEL_<NAME>` environment variable. Those variables arrive parsed:
 * a JSON list becomes a list, a number becomes a number, anything else stays a string. So an
 * empty string, or a value of the wrong type, counts as unset and the middleware's own default
 * applies. Passed through, an empty string would make every timeout zero and would reject every
 * token for the audience `""`.
 *
 * The project id is `zitadel.projectId`, then the public project id the widgets sign users in
 * to. With neither, the middleware falls back to `ZITADEL_PROJECT_ID`. A session counts only in
 * that project. The `jwtKey` option is not passed on, because offline verification is reserved
 * and unused.
 *
 * @param zitadel - The private `runtimeConfig.zitadel` object. Defaults to an empty object.
 * @param publicConfig - The `runtimeConfig.public` object, for the public project id. Defaults
 *   to an empty object.
 * @returns The options for {@link createZitadelMiddleware}.
 */
export function middlewareOptions(
  zitadel: Record<string, unknown> = {},
  publicConfig: Record<string, unknown> = {},
): ZitadelMiddlewareOptions {
  return {
    url: resolveUrl(zitadel),
    // Sessions are held to this project; with none set, to the public project
    // id the widgets sign users in to, and with neither, to ZITADEL_PROJECT_ID
    // (the middleware's own default).
    projectId:
      resolveProjectId(zitadel.projectId) ?? resolveProjectId(publicConfig.zitadelProjectId),
    proxyPath: nonEmptyString(zitadel.proxyPath) ?? "/__nextgen",
    loginPath: nonEmptyString(zitadel.loginPath) ?? "/login",
    protectedRoutes: stringList(zitadel.protectedRoutes) ?? [],
    signInOptions: signInOptionsOf(zitadel.signInOptions),
    ignoredRoutes: stringList(zitadel.ignoredRoutes),
    allowedAlgorithms: stringList(zitadel.allowedAlgorithms),
    allowedTokenTypes: stringList(zitadel.allowedTokenTypes),
    audience: stringList(zitadel.audience),
    clockSkewMs: finiteNumber(zitadel.clockSkewMs),
    jwksTimeoutMs: finiteNumber(zitadel.jwksTimeoutMs),
    proxyTimeoutMs: finiteNumber(zitadel.proxyTimeoutMs),
    opaqueTokenTimeoutMs: finiteNumber(zitadel.opaqueTokenTimeoutMs),
  };
}

/**
 * The process environment, or an empty map when there is none.
 *
 * `process` is undefined in some edge and serverless runtimes, so the environment is read
 * defensively and the fallback never throws a `ReferenceError`.
 */
const PROCESS_ENV: Record<string, string | undefined> =
  typeof process !== "undefined" && process.env ? process.env : {};

const config = useRuntimeConfig() as {
  nextgen?: unknown;
  zitadel?: Record<string, unknown>;
  public?: Record<string, unknown>;
};

// Refuses to start on an old name that only the running server's environment carries.
refuseLegacyConfig({ env: PROCESS_ENV, runtimeConfig: config, publicConfig: config.public });

/**
 * The global Nitro event handler that the module registers as server middleware.
 *
 * It builds {@link createZitadelMiddleware} from the runtime config once, when the server starts,
 * so an app that uses the module does not write its own `server/middleware` file. Because the
 * options come from `runtimeConfig.zitadel`, the `zitadel` key in `nuxt.config.ts` and the
 * `NUXT_ZITADEL_*` environment variables both reach it.
 */
export default createZitadelMiddleware(middlewareOptions(config.zitadel, config.public));
