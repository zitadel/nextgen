import { checkCoaz, type ZitadelCoazEvaluation } from "../authzen/authzen.ts";
import type { ZitadelPrincipalKind } from "../dialect/dialect.ts";
import { ZitadelPrincipal } from "../dialect/dialect.ts";
import { ZitadelAuthError } from "../failure/failure.ts";
import type { ZitadelRole, ZitadelScope } from "../identifier/identifiers.ts";

/**
 * The `_meta` key of a rule.
 */
export const accessKey = "com.zitadel/access";

/**
 * How strong and recent the login must be.
 */
export type ZitadelLoginRule = {
  readonly mfa?: boolean | undefined;
  /**
   * Greater than 0.
   */
  readonly maxAgeSeconds?: number | undefined;
  readonly acr?: readonly string[] | undefined;
};

/**
 * Which team the caller must have.
 */
export type ZitadelTeamRule = {
  readonly required?: boolean | undefined;
  /**
   * The argument whose value must be the ID of the active team.
   */
  readonly argument?: string | undefined;
};

/**
 * The access rule of one tool, prompt or resource.
 */
export type ZitadelAccess = {
  /**
   * No token needed. It stands alone.
   */
  readonly public?: boolean | undefined;
  /**
   * All of them.
   */
  readonly scopes?: readonly string[] | undefined;
  /**
   * At least one of them.
   */
  readonly roles?: readonly string[] | undefined;
  readonly callers?: readonly ZitadelPrincipalKind[] | undefined;
  readonly team?: ZitadelTeamRule | undefined;
  readonly login?: ZitadelLoginRule | undefined;
};

/**
 * A rule as the helper takes it, with typed names or plain text.
 */
export type ZitadelAccessInput = Omit<ZitadelAccess, "scopes" | "roles"> & {
  readonly scopes?: readonly (ZitadelScope | string)[] | undefined;
  readonly roles?: readonly (ZitadelRole | string)[] | undefined;
};

type Check = (value: unknown) => boolean;

const boolean: Check = (value) => typeof value === "boolean";
const names: Check = (value) =>
  Array.isArray(value) && value.every((one) => typeof one === "string" && one !== "");
const loginFields: Readonly<Record<string, Check>> = {
  mfa: boolean,
  maxAgeSeconds: (value) => Number.isInteger(value) && (value as number) > 0,
  acr: names,
};
const teamFields: Readonly<Record<string, Check>> = {
  required: boolean,
  argument: (value) => typeof value === "string" && value !== "",
};

function shape(value: unknown, fields: Readonly<Record<string, Check>>): boolean {
  return (
    typeof value === "object" &&
    value !== null &&
    !Array.isArray(value) &&
    Object.entries(value).every(
      ([key, one]) => one === undefined || (Object.hasOwn(fields, key) && fields[key]?.(one)),
    )
  );
}

const accessFields: Readonly<Record<string, Check>> = {
  public: boolean,
  scopes: names,
  roles: names,
  callers: (value) =>
    Array.isArray(value) &&
    value.length > 0 &&
    value.every((one) => one === "user" || one === "service"),
  team: (value) => shape(value, teamFields),
  login: (value) => shape(value, loginFields),
};

/**
 * Checks a rule strictly, also a hand-written one.
 *
 * @throws ZitadelAuthError `config_invalid` for a malformed rule.
 * @example
 * ```ts
 * const access = parseAccess(tool._meta?.["com.zitadel/access"]);
 * ```
 */
export function parseAccess(value: unknown): ZitadelAccess {
  const access = value as ZitadelAccess;
  const alone = () => Object.values(access).filter((one) => one !== undefined).length === 1;
  if (!shape(value, accessFields) || (access.public === true && !alone())) {
    throw new ZitadelAuthError("config_invalid", { field: "access" });
  }
  return access;
}

/**
 * The `_meta` of a tool, prompt or resource with its rule.
 *
 * @throws ZitadelAuthError `config_invalid` for a malformed rule.
 * @example
 * ```ts
 * server.registerTool("delete_todo", { _meta: rule({ roles: ["admin"] }) }, deleteTodo);
 * ```
 */
export function rule(input: ZitadelAccessInput): { "com.zitadel/access": ZitadelAccess } {
  const access = {
    ...input,
    ...(input.scopes && { scopes: input.scopes.map(String) }),
    ...(input.roles && { roles: input.roles.map(String) }),
  } as ZitadelAccess;
  return { [accessKey]: parseAccess(access) };
}

/**
 * The caller that the gate checked, or `undefined` for a call without a token.
 *
 * @example
 * ```ts
 * const principal = caller(ctx);
 * ```
 */
export function caller(context: {
  readonly http?:
    | {
        readonly authInfo?:
          | { readonly extra?: Readonly<Record<string, unknown>> | undefined }
          | undefined;
      }
    | undefined;
}): ZitadelPrincipal | undefined {
  const principal = context.http?.authInfo?.extra?.principal;
  return principal instanceof ZitadelPrincipal ? principal : undefined;
}

/**
 * The `_meta` of a tool whose every call the policy decision point allows or
 * refuses. The subject is always the caller.
 *
 * @throws ZitadelAuthError `config_invalid`
 * @example
 * ```ts
 * server.registerTool(
 *   "refund",
 *   { _meta: coaz({ action: { name: "refund" }, resource: { type: "invoice", id: "1" } }) },
 *   refund,
 * );
 * ```
 */
export function coaz(evaluation: ZitadelCoazEvaluation): {
  "net.openid.authzen/coaz-mcp": { evaluation: ZitadelCoazEvaluation };
} {
  const filled = { ...evaluation, subject: { type: "identity", id: "$token.sub" } };
  checkCoaz(filled);
  return { "net.openid.authzen/coaz-mcp": { evaluation: filled } };
}
