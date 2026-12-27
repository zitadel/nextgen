import type { ZitadelPrincipalKind } from "../dialect/dialect.ts";
import { ZitadelAuthError } from "../failure/failure.ts";
import type { ZitadelRole, ZitadelScope } from "../identifier/identifier.ts";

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
 * The proof that an entry needs: only DPoP-bound tokens with a valid proof
 * (RFC 9449).
 */
export type ZitadelProof = "dpop";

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
  /**
   * The proof of possession that the entry needs. The gate needs a checker
   * for it.
   */
  readonly proof?: ZitadelProof | undefined;
  /**
   * Whether a list shows the entry also to a caller who cannot use it. Default:
   * the `visibleToEveryone` of the gate. It never lets a call pass.
   */
  readonly visibleToEveryone?: boolean | undefined;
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
  visibleToEveryone: boolean,
  proof: (value) => value === "dpop",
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
