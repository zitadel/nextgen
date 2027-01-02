import type { ZitadelAccessToken } from "../credential/credential.ts";
import { ZitadelAuthError } from "../failure/failure.ts";
import {
  type ZitadelAudience,
  type ZitadelClientId,
  type ZitadelIssuer,
  type ZitadelProjectId,
  ZitadelRole,
  ZitadelScope,
  type ZitadelTeamId,
  type ZitadelUserId,
  type ZitadelIdpId,
} from "../identifier/identifier.ts";
import type { ZitadelClaims } from "../jose/jose.ts";
import type { ZitadelCallOptions } from "../port/port.ts";

/**
 * Whether a caller is a person or a service.
 */
export const ZitadelPrincipalKind: { readonly User: "user"; readonly Service: "service" } =
  Object.freeze({ User: "user", Service: "service" });

export type ZitadelPrincipalKind = (typeof ZitadelPrincipalKind)[keyof typeof ZitadelPrincipalKind];

/**
 * The checked caller of a request.
 *
 * @example
 * ```ts
 * const id = principal.id;
 * ```
 */
export class ZitadelPrincipal {
  readonly kind: ZitadelPrincipalKind;
  readonly id: ZitadelUserId;
  readonly team: ZitadelTeamId | undefined;
  readonly clientId: ZitadelClientId | undefined;
  readonly scopes: readonly ZitadelScope[];
  readonly acr: string | undefined;
  readonly amr: readonly string[];
  readonly authTime: Date | undefined;
  /**
   * Who acts for the user, from the `act` claim.
   */
  readonly actor: ZitadelUserId | undefined;
  readonly claims: ZitadelClaims;
  readonly #roles: ReadonlyMap<string, readonly ZitadelTeamId[]>;
  readonly #token: ZitadelAccessToken | undefined;

  constructor(fields: {
    readonly kind: ZitadelPrincipalKind;
    readonly id: ZitadelUserId;
    readonly team?: ZitadelTeamId | undefined;
    readonly clientId?: ZitadelClientId | undefined;
    /**
     * The teams in which the caller has each role.
     */
    readonly roles?: ReadonlyMap<string, readonly ZitadelTeamId[]> | undefined;
    readonly scopes?: readonly ZitadelScope[] | undefined;
    readonly acr?: string | undefined;
    readonly amr?: readonly string[] | undefined;
    readonly authTime?: Date | undefined;
    readonly actor?: ZitadelUserId | undefined;
    readonly claims?: ZitadelClaims | undefined;
    readonly token?: ZitadelAccessToken | undefined;
  }) {
    this.kind = fields.kind;
    this.id = fields.id;
    this.team = fields.team;
    this.clientId = fields.clientId;
    this.scopes = Object.freeze([...(fields.scopes ?? [])]);
    this.acr = fields.acr;
    this.amr = Object.freeze([...(fields.amr ?? [])]);
    this.authTime = fields.authTime;
    this.actor = fields.actor;
    this.claims = Object.freeze({ ...fields.claims });
    this.#roles = new Map(fields.roles);
    this.#token = fields.token;
    Object.freeze(this);
  }

  /**
   * The token of the request, to call another part of the same API.
   */
  get token(): ZitadelAccessToken | undefined {
    return this.#token;
  }

  /**
   * The roles, of one team or of all teams.
   */
  roles(team?: ZitadelTeamId): readonly ZitadelRole[] {
    return [...this.#roles]
      .filter(([, teams]) => team === undefined || teams.includes(team))
      .map(([role]) => role)
      .sort()
      .map((role) => ZitadelRole.from(role));
  }

  hasRole(role: ZitadelRole, team?: ZitadelTeamId): boolean {
    return this.roles(team).some((held) => held.equals(role));
  }

  /**
   * The authorization check of a role: in the named team, else in the active
   * team. A caller without an active team holds no role.
   */
  holds(role: ZitadelRole, team: ZitadelTeamId | undefined = this.team): boolean {
    const teams = this.#roles.get(role.value);
    return teams !== undefined && team !== undefined && teams.includes(team);
  }

  /**
   * A copy with another active team.
   */
  withTeam(team: ZitadelTeamId): ZitadelPrincipal {
    const { kind, id, clientId, scopes, acr, amr, authTime, actor, claims } = this;
    return new ZitadelPrincipal({
      ...{ kind, id, team, clientId, scopes, acr, amr, authTime, actor, claims },
      roles: this.#roles,
      token: this.#token,
    });
  }

  hasScope(scope: ZitadelScope): boolean {
    return this.scopes.some((held) => held.equals(scope));
  }

  toJSON(): Readonly<Record<string, unknown>> {
    const { kind, id, team, clientId, scopes, actor } = this;
    return { kind, id, team, clientId, roles: this.roles(), scopes, actor };
  }
}

/**
 * What a token must have.
 */
export interface ZitadelExpectation {
  readonly issuer: ZitadelIssuer;
  readonly audiences: readonly [ZitadelAudience, ...ZitadelAudience[]];
  /**
   * The `typ` header. By default `at+jwt`, or the `JWT` access token of ZITADEL v4.
   */
  readonly tokenType?: string | undefined;
}

/**
 * @throws ZitadelAuthError `config_invalid` if the issuer or the audience is missing.
 *
 * @example
 * ```ts
 * checkExpectation(want);
 * ```
 */
export function checkExpectation(want: ZitadelExpectation): void {
  if (
    !want.issuer ||
    !want.audiences?.length ||
    want.audiences.some((one) => one === ("" as ZitadelAudience))
  ) {
    throw new ZitadelAuthError("config_invalid", { field: "expectation" });
  }
}

/**
 * Turns a token into a principal.
 */
export interface ZitadelTokenVerifier {
  verify(
    token: ZitadelAccessToken,
    want: ZitadelExpectation,
    options?: ZitadelCallOptions,
  ): Promise<ZitadelPrincipal>;
}

/**
 * Reads the claims and builds the scopes of one Zitadel version.
 */
export interface ZitadelDialect {
  scopes(
    team: ZitadelTeamId | undefined,
    idpHint: ZitadelIdpId | undefined,
    projects: readonly ZitadelProjectId[],
  ): readonly ZitadelScope[];

  principal(claims: ZitadelClaims, token?: ZitadelAccessToken): ZitadelPrincipal;
}

function text(value: unknown): string | undefined {
  return typeof value === "string" && value !== "" ? value : undefined;
}

function texts(value: unknown): string[] {
  const list = Array.isArray(value) ? value : [value];
  return list.filter((item): item is string => typeof item === "string" && item !== "");
}

function record(value: unknown): Record<string, unknown> {
  return typeof value === "object" && value !== null && !Array.isArray(value)
    ? (value as Record<string, unknown>)
    : {};
}

function principal(
  claims: ZitadelClaims,
  token: ZitadelAccessToken | undefined,
  team: string | undefined,
  roles: ReadonlyMap<string, readonly ZitadelTeamId[]>,
  personSignal = false,
): ZitadelPrincipal {
  const id = text(claims.sub);
  if (id === undefined) {
    throw new ZitadelAuthError("token_invalid", {});
  }
  const clientId = text(claims.client_id);
  const authTime = claims.auth_time;
  // A machine token of ZITADEL v4 has the account name of the machine as
  // client_id, and its introspection has amr and auth_time too. A machine is never
  // in its own audience, and the client of a person's token is in it.
  const machine =
    clientId !== undefined &&
    (clientId === id || (clientId === claims.username && text(claims.sid) === undefined));
  const person =
    !machine &&
    (typeof authTime === "number" ||
      text(claims.acr) !== undefined ||
      texts(claims.amr).length > 0 ||
      text(claims.sid) !== undefined ||
      personSignal);
  return new ZitadelPrincipal({
    kind: person ? "user" : "service",
    id: id as ZitadelUserId,
    team: team as ZitadelTeamId | undefined,
    clientId: clientId as ZitadelClientId | undefined,
    roles,
    scopes: (typeof claims.scope === "string" ? claims.scope.split(" ") : texts(claims.scope))
      .filter(Boolean)
      .map((scope) => ZitadelScope.from(scope)),
    acr: text(claims.acr),
    amr: texts(claims.amr),
    authTime: typeof authTime === "number" ? new Date(authTime * 1000) : undefined,
    actor: text(record(claims.act).sub) as ZitadelUserId | undefined,
    claims,
    token,
  });
}

function audienceHasClient(claims: ZitadelClaims): boolean {
  const clientId = text(claims.client_id);
  return clientId !== undefined && texts(claims.aud).includes(clientId);
}

function delegated(claims: ZitadelClaims): boolean {
  const delegation = text(claims.delegation_id);
  return delegation !== undefined && delegation !== "";
}

/**
 * Current Zitadel, where a team is an organization.
 *
 * @example
 * ```ts
 * const dialect = new ZitadelV4Dialect();
 * ```
 */
export class ZitadelV4Dialect implements ZitadelDialect {
  scopes(
    team: ZitadelTeamId | undefined,
    idpHint: ZitadelIdpId | undefined,
    projects: readonly ZitadelProjectId[],
  ): readonly ZitadelScope[] {
    return [
      "urn:zitadel:iam:user:resourceowner",
      "urn:zitadel:iam:org:projects:roles",
      ...(team === undefined ? [] : [`urn:zitadel:iam:org:id:${team}`]),
      ...(idpHint === undefined ? [] : [`urn:zitadel:iam:org:idp:id:${idpHint}`]),
      ...projects.map((project) => `urn:zitadel:iam:org:project:id:${project}:aud`),
    ].map((scope) => ZitadelScope.from(scope));
  }

  principal(claims: ZitadelClaims, token?: ZitadelAccessToken): ZitadelPrincipal {
    // Roles are an object, `{role: {organizationId: domain}}`.
    const roles = new Map(
      Object.entries(record(claims["urn:zitadel:iam:org:project:roles"])).map(
        ([role, teams]) => [role, Object.keys(record(teams)) as ZitadelTeamId[]] as const,
      ),
    );
    return principal(
      claims,
      token,
      text(claims["urn:zitadel:iam:user:resourceowner:id"]),
      roles,
      audienceHasClient(claims),
    );
  }
}

/**
 * The next generation of Zitadel.
 *
 * @example
 * ```ts
 * const dialect = new ZitadelV5Dialect();
 * ```
 */
export class ZitadelV5Dialect implements ZitadelDialect {
  scopes(
    team: ZitadelTeamId | undefined,
    idpHint: ZitadelIdpId | undefined,
  ): readonly ZitadelScope[] {
    return [
      ...(team === undefined ? [] : [`team:${team}`]),
      ...(idpHint === undefined ? [] : [`idp:${idpHint}`]),
    ].map((scope) => ZitadelScope.from(scope));
  }

  principal(claims: ZitadelClaims, token?: ZitadelAccessToken): ZitadelPrincipal {
    const team = text(claims.team_id);
    const teams = team === undefined ? [] : [team as ZitadelTeamId];
    const roles = new Map(texts(claims.roles).map((role) => [role, teams] as const));
    return principal(claims, token, team, roles, audienceHasClient(claims) || delegated(claims));
  }
}
