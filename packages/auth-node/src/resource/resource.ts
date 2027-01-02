import {
  allowsBearer,
  bindingChallenges,
  checkBinding,
  readToken,
  schemeChecker,
} from "../proof/dpop.ts";
import type { ZitadelProofChecker } from "../proof/signature.ts";
import { ZitadelAccessToken } from "../credential/credential.ts";
import {
  checkExpectation,
  type ZitadelExpectation,
  type ZitadelPrincipal,
  type ZitadelPrincipalKind,
  type ZitadelTokenVerifier,
} from "../dialect/dialect.ts";
import {
  ZitadelAuthError,
  type ZitadelChallengeFields,
  type ZitadelErrorCode,
} from "../failure/failure.ts";
import {
  ZitadelAudience,
  type ZitadelIssuer,
  type ZitadelResourceUrl,
  type ZitadelRole,
  type ZitadelScope,
} from "../identifier/identifier.ts";
import {
  allows,
  refusal,
  refuse,
  type ZitadelGuard,
  type ZitadelGuardResult,
} from "../guard/guard.ts";
import { ZitadelPermissions } from "../permission/permission.ts";

/**
 * The metadata file of a protected resource, RFC 9728.
 *
 * @example
 * ```ts
 * return api.document.toResponse();
 * ```
 */
export class ZitadelResourceDocument {
  readonly #fields: Readonly<Record<string, unknown>>;
  /**
   * The address of the document.
   */
  readonly url: string;

  constructor(options: {
    readonly resource: ZitadelResourceUrl;
    readonly issuers: readonly string[];
    readonly scopes?: readonly ZitadelScope[] | undefined;
    /**
     * The checkers of the API. A DPoP checker adds its members.
     */
    readonly proofs?: readonly ZitadelProofChecker[] | undefined;
  }) {
    const resource = new URL(options.resource);
    const path = resource.pathname === "/" ? "" : resource.pathname;
    this.url = `${resource.origin}/.well-known/oauth-protected-resource${path}`;
    const dpop = schemeChecker(options.proofs ?? []);
    this.#fields = Object.freeze({
      resource: options.resource,
      authorization_servers: options.issuers,
      ...(options.scopes?.length && { scopes_supported: options.scopes.map(String) }),
      bearer_methods_supported: ["header"],
      ...(dpop && { dpop_signing_alg_values_supported: dpop.algorithms }),
      ...(dpop &&
        !allowsBearer(options.proofs ?? []) && { dpop_bound_access_tokens_required: true }),
    });
  }

  toJSON(): Readonly<Record<string, unknown>> {
    return this.#fields;
  }

  toResponse(): Response {
    return Response.json(this.#fields, { headers: { "access-control-allow-origin": "*" } });
  }
}

export interface ZitadelProtectedResourceOptions {
  /**
   * Accepted values of `aud`, instead of the address of the resource. On
   * Zitadel v4 set the project ID.
   */
  readonly audiences?: readonly ZitadelAudience[] | undefined;
  readonly issuer?: ZitadelIssuer | undefined;
  readonly tokenType?: string | undefined;
  /**
   * The token must have all of them.
   */
  readonly scopes?: readonly ZitadelScope[] | undefined;
  /**
   * The caller must have all of them in the active team.
   */
  readonly roles?: readonly ZitadelRole[] | undefined;
  /**
   * Default: users only.
   */
  readonly callers?: readonly ZitadelPrincipalKind[] | undefined;
  readonly verifier?: ZitadelTokenVerifier | undefined;
  /**
   * Every checker must pass.
   */
  readonly proofs?: readonly ZitadelProofChecker[] | undefined;
  readonly problemDetails?: boolean | undefined;
}

const permissionsOf = new WeakMap<ZitadelProtectedResource, ZitadelPermissions>();

/**
 * Gives a resource the deciders of the application that made it. Not part of the public API.
 *
 * @internal
 */
export function bindPermissions(
  resource: ZitadelProtectedResource,
  permissions: ZitadelPermissions,
): void {
  permissionsOf.set(resource, permissions);
}

/**
 * One API with its address, audiences, permissions and callers.
 *
 * @example
 * ```ts
 * const orders = auth.resource(ZitadelResourceUrl.from("https://orders.example.com"));
 * const handler = wrap(orders.guard(), async (_request, { principal }) => new Response(principal?.id));
 * ```
 */
export class ZitadelProtectedResource {
  readonly expectation: ZitadelExpectation;
  readonly document: ZitadelResourceDocument;
  readonly #options: ZitadelProtectedResourceOptions;
  readonly #verifier: ZitadelTokenVerifier;
  readonly #defaults = new ZitadelPermissions();
  readonly #address: ZitadelResourceUrl;
  // One instance, so that ZitadelAllGuards knows it again.
  readonly #guard = {
    name: "resource",
    decide: (request: Request) => this.#decide(request),
  } as ZitadelGuard;

  constructor(
    address: ZitadelResourceUrl,
    options: ZitadelProtectedResourceOptions & {
      readonly issuer: ZitadelIssuer;
      readonly verifier: ZitadelTokenVerifier;
    },
  ) {
    const [first, ...others] = options.audiences ?? [];
    const audiences: ZitadelExpectation["audiences"] =
      first === undefined ? [ZitadelAudience.from(address)] : [first, ...others];
    this.expectation = Object.freeze({
      issuer: options.issuer,
      audiences,
      tokenType: options.tokenType,
    });
    checkExpectation(this.expectation);
    if (options.callers?.length === 0) {
      throw new ZitadelAuthError("config_invalid", { field: "callers" });
    }
    this.document = new ZitadelResourceDocument({
      resource: address,
      issuers: [options.issuer],
      scopes: options.scopes,
      proofs: options.proofs,
    });
    this.#options = options;
    this.#verifier = options.verifier;
    this.#address = address;
  }

  guard(): ZitadelGuard {
    return this.#guard;
  }

  async #decide(request: Request): Promise<ZitadelGuardResult> {
    const {
      scopes = [],
      roles = [],
      callers = ["user"],
      proofs = [],
      problemDetails = false,
    } = this.#options;
    const sent = readToken(request);
    const challenges = (values: ZitadelChallengeFields = {}) =>
      bindingChallenges({ ...values, resourceMetadata: this.document.url }, sent.scheme, proofs);
    // Every 401 says which scopes a login needs.
    const needed = scopes.length > 0 ? { scope: scopes.map(String) } : {};
    if (sent.invalid) {
      return refuse(400, "token_invalid", {
        challenge: challenges({ error: "invalid_request" }),
        problemDetails,
      });
    }
    if (sent.token === undefined) {
      return refuse(401, "login_required", { challenge: challenges(needed), problemDetails });
    }
    const rejected = (code: ZitadelErrorCode, error: string, headers?: Headers, cause?: unknown) =>
      refuse(401, code, {
        challenge: challenges({ ...needed, error }),
        headers,
        problemDetails,
        cause,
      });
    let principal: ZitadelPrincipal;
    try {
      principal = await this.#verifier.verify(
        ZitadelAccessToken.from(sent.token),
        this.expectation,
        { signal: request.signal },
      );
    } catch (error) {
      const result = refusal(error, problemDetails);
      return result.status === 401
        ? rejected(result.code, "invalid_token", undefined, error)
        : result;
    }
    const { headers, refusal: refused } = await checkBinding(
      request,
      this.#address,
      sent.scheme,
      principal.claims,
      proofs,
    );
    if (refused !== undefined) {
      return refused.status !== 401
        ? refusal(refused.cause, problemDetails)
        : rejected(refused.code, refused.name, headers, refused.cause);
    }
    if (!callers.includes(principal.kind)) {
      return refuse(403, "permission_missing", { headers, problemDetails });
    }
    const permissions = permissionsOf.get(this) ?? this.#defaults;
    try {
      if (!(await allows(permissions, principal, scopes))) {
        return refuse(403, "permission_missing", {
          challenge: challenges({ error: "insufficient_scope", scope: scopes.map(String) }),
          headers,
          problemDetails,
        });
      }
      // A token without an active team holds no role, whatever a decider says.
      const held =
        roles.length === 0 ||
        (principal.team !== undefined && (await allows(permissions, principal, roles)));
      if (!held) {
        return refuse(403, "permission_missing", { headers, problemDetails });
      }
    } catch (error) {
      return refusal(error, problemDetails);
    }
    return { kind: "proceed", principal, headers };
  }
}
