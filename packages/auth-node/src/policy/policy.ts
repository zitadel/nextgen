import type { ZitadelCoazEvaluation } from "../authzen/authzen.ts";
import type { ZitadelPrincipalKind } from "../dialect/dialect.ts";
import { ZitadelAuthError } from "../failure/failure.ts";
import type { ZitadelRole, ZitadelScope } from "../identifier/identifier.ts";
import { checkCoaz, type ZitadelCoazMapping, coazKey } from "./coaz.ts";

/**
 * The `_meta` key of a policy.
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
 * The policy of one tool, prompt or resource: who may call it, and which
 * questions the decision point must answer. Only the fields that are set are
 * written to `_meta`.
 *
 * @example
 * ```ts
 * const policy = new ZitadelPolicy({ roles: ["admin"] });
 * ```
 */
export class ZitadelPolicy {
  /**
   * No token needed. It stands alone.
   */
  readonly public?: boolean | undefined;
  /**
   * All of them.
   */
  readonly scopes?: readonly (ZitadelScope | string)[] | undefined;
  /**
   * At least one of them.
   */
  readonly roles?: readonly (ZitadelRole | string)[] | undefined;
  readonly callers?: readonly ZitadelPrincipalKind[] | undefined;
  readonly team?: ZitadelTeamRule | undefined;
  readonly login?: ZitadelLoginRule | undefined;
  /**
   * The proof of possession that the entry needs. The endpoint needs a checker
   * for it.
   */
  readonly proof?: ZitadelProof | undefined;
  /**
   * Whether a list shows the entry also to a caller who cannot use it. Default:
   * the `visibleToEveryone` of the endpoint. It never lets a call pass.
   */
  readonly visibleToEveryone?: boolean | undefined;
  /**
   * The questions that the decision point must answer for each call.
   */
  readonly coaz?: readonly ZitadelCoazEvaluation[] | undefined;

  constructor(input: Partial<ZitadelPolicy> = {}) {
    Object.assign(this, input);
  }
}

/**
 * The `_meta` of a policy: the access rule and the COAZ mapping.
 */
export type ZitadelPolicyMeta = {
  readonly "com.zitadel/access"?: ZitadelPolicy | undefined;
  readonly "net.openid.authzen/coaz-mcp"?: ZitadelCoazMapping | undefined;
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

// Only the access fields are read from the wire. The COAZ mapping is not one of them.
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
 * Checks an access rule strictly, also a hand-written one.
 *
 * @throws ZitadelAuthError `config_invalid` for a malformed rule.
 * @example
 * ```ts
 * const access = parsePolicy(tool._meta?.["com.zitadel/access"]);
 * ```
 */
export function parsePolicy(value: unknown): ZitadelPolicy {
  const access = value as ZitadelPolicy;
  const alone = () => Object.values(access).filter((one) => one !== undefined).length === 1;
  if (!shape(value, accessFields) || (access.public === true && !alone())) {
    throw new ZitadelAuthError("config_invalid", { field: "access" });
  }
  return access;
}

/**
 * The `_meta` of a policy. A policy that sets nothing is refused: it must not
 * silently mean "no rule".
 *
 * @throws ZitadelAuthError `config_invalid` for an empty or malformed policy.
 * @example
 * ```ts
 * server.registerTool("delete_todo", { _meta: create({ roles: ["admin"] }) }, deleteTodo);
 * ```
 */
export function create(policy: Partial<ZitadelPolicy>): ZitadelPolicyMeta {
  const { coaz, scopes, roles, ...others } = policy;
  const access: Record<string, unknown> = Object.fromEntries(
    Object.entries(others).filter(([, one]) => one !== undefined),
  );
  if (scopes !== undefined) {
    access.scopes = scopes.map(String);
  }
  if (roles !== undefined) {
    access.roles = roles.map(String);
  }
  const questions = (coaz ?? []).map((one) => {
    checkCoaz(one);
    return one;
  });
  const caller = { type: "identity", id: "$token.sub" };
  let mapping: ZitadelCoazMapping | undefined;
  const [only] = questions;
  if (questions.length === 1 && only !== undefined) {
    mapping = { evaluation: { ...only, subject: caller } };
  } else if (questions.length > 1) {
    // The subject is the caller of all questions, so it is written once.
    mapping = {
      subject: caller,
      evaluations: questions.map(({ action, resource, context }) => ({
        action,
        resource,
        ...(context !== undefined && { context }),
      })),
    };
  }
  const hasAccess = Object.keys(access).length > 0;
  return {
    ...(hasAccess && { [accessKey]: parsePolicy(access) }),
    ...(mapping !== undefined && { [coazKey]: mapping }),
  };
}

/**
 * The `_meta` of an entry that needs every one of the roles in the active team.
 *
 * @example
 * ```ts
 * server.registerTool("delete_todo", { _meta: roles("admin") }, deleteTodo);
 * ```
 */
export function roles(...names: readonly (ZitadelRole | string)[]): ZitadelPolicyMeta {
  return create({ roles: names });
}

/**
 * The `_meta` of an entry that needs all of the scopes.
 *
 * @example
 * ```ts
 * server.registerTool("list_todos", { _meta: scopes("todos:read") }, listTodos);
 * ```
 */
export function scopes(...names: readonly (ZitadelScope | string)[]): ZitadelPolicyMeta {
  return create({ scopes: names });
}

/**
 * The value of an argument of the call, for the ID of a COAZ question.
 *
 * @example
 * ```ts
 * coaz("can_delete", "list", arg("listId"));
 * ```
 */
export function arg(name: string): string {
  return `$params.arguments.${name}`;
}

/**
 * The `_meta` of an entry that asks one COAZ question: may the caller do the
 * action on the resource of the type with this ID. The ID is an `arg` or a
 * literal value.
 *
 * @throws ZitadelAuthError `config_invalid`
 * @example
 * ```ts
 * server.registerTool("refund", { _meta: coaz("refund", "invoice", arg("id")) }, refund);
 * ```
 */
export function coaz(action: string, resourceType: string, id: string): ZitadelPolicyMeta {
  return create({ coaz: [{ action: { name: action }, resource: { type: resourceType, id } }] });
}
