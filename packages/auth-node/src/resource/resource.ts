import { checkProofs, type ZitadelProofChecker } from "../proof/signature.ts";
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
  ZitadelChallenge,
  type ZitadelChallengeFields,
} from "../failure/failure.ts";
import {
  ZitadelAudience,
  type ZitadelIssuer,
  type ZitadelResourceUrl,
  type ZitadelRole,
  type ZitadelScope,
} from "../identifier/identifier.ts";
import { refusal, refuse, type ZitadelGuard, type ZitadelGuardResult } from "../guard/guard.ts";

/**
 * The metadata file of a protected resource, RFC 9728.
 *
 * @example
 * ```ts
 * return api.document().toResponse();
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
  }) {
    const resource = new URL(options.resource);
    const path = resource.pathname === "/" ? "" : resource.pathname;
    this.url = `${resource.origin}/.well-known/oauth-protected-resource${path}`;
    this.#fields = Object.freeze({
      resource: options.resource,
      authorization_servers: options.issuers,
      ...(options.scopes?.length && { scopes_supported: options.scopes.map(String) }),
      bearer_methods_supported: ["header"],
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
   * Default: the address of the resource. On Zitadel v4 set it to the project ID.
   */
  readonly audiences?: readonly ZitadelAudience[] | undefined;
  readonly issuer?: ZitadelIssuer | undefined;
  readonly tokenType?: string | undefined;
  /**
   * The token must have all of them.
   */
  readonly scopes?: readonly ZitadelScope[] | undefined;
  /**
   * The caller must have one of them.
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

  constructor(
    address: ZitadelResourceUrl,
    options: ZitadelProtectedResourceOptions & {
      readonly issuer: ZitadelIssuer;
      readonly verifier: ZitadelTokenVerifier;
    },
  ) {
    const audiences = options.audiences ?? [ZitadelAudience.from(address)];
    this.expectation = Object.freeze({
      issuer: options.issuer,
      audiences: audiences as ZitadelExpectation["audiences"],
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
    });
    this.#options = options;
    this.#verifier = options.verifier;
  }

  guard(): ZitadelGuard {
    const name = "resource";
    return { name, decide: (request: Request) => this.#decide(request) } as ZitadelGuard;
  }

  async #decide(request: Request): Promise<ZitadelGuardResult> {
    const {
      scopes = [],
      roles = [],
      callers = ["user"],
      proofs = [],
      problemDetails = false,
    } = this.#options;
    const challenge = (values: ZitadelChallengeFields = {}): ZitadelChallenge =>
      new ZitadelChallenge({ ...values, resourceMetadata: this.document.url });
    // Every 401 says which scopes a login needs.
    const needed = scopes.length > 0 ? { scope: scopes.map(String) } : {};
    const header = request.headers.get("authorization");
    const found = header === null ? null : /^Bearer +([A-Za-z0-9._~+/=-]+)$/i.exec(header);
    if (
      new URL(request.url).searchParams.has("access_token") ||
      (header !== null && found === null)
    ) {
      return refuse(400, "token_invalid", {
        challenge: challenge({ error: "invalid_request" }),
        problemDetails,
      });
    }
    if (found?.[1] === undefined) {
      return refuse(401, "login_required", { challenge: challenge(needed), problemDetails });
    }
    let principal: ZitadelPrincipal;
    try {
      const call = { signal: request.signal };
      principal = await this.#verifier.verify(
        ZitadelAccessToken.from(found[1]),
        this.expectation,
        call,
      );
      await checkProofs(proofs, request, principal.claims);
    } catch (error) {
      const result = refusal(error, problemDetails);
      if (result.status === 401) {
        const again = challenge({ ...needed, error: "invalid_token" });
        result.headers.set("www-authenticate", again.toString());
      }
      return result;
    }
    if (!callers.includes(principal.kind)) {
      return refuse(403, "permission_missing", { problemDetails });
    }
    if (!scopes.every((scope) => principal.hasScope(scope))) {
      return refuse(403, "permission_missing", {
        challenge: challenge({ error: "insufficient_scope", scope: scopes.map(String) }),
        problemDetails,
      });
    }
    if (roles.length > 0 && !roles.some((role) => principal.holds(role))) {
      return refuse(403, "permission_missing", { problemDetails });
    }
    return { kind: "proceed", principal };
  }
}
