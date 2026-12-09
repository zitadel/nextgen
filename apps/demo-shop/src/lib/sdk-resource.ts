/**
 * A stand-in for `@zitadel/sdk-resource`, written to section 8 of the MVP
 * contracts (docs/design/api/agent-authority.md) so that Shop is built against
 * the real shape from day one. When the Attach lane publishes the package,
 * `zitadel.ts` imports `createZitadelResource` from it instead and this file
 * goes.
 *
 * It runs on the Fetch API and WebCrypto alone, as the package must.
 */

/** Who called: the verified claims of the access token. */
export interface ZitadelCaller {
  readonly userId: string;
  readonly clientId: string;
  /** Who acts for the user (RFC 8693 `act`), absent when the client acts as itself. */
  readonly act?: ZitadelActor;
  readonly delegationId?: string;
  readonly scopes: ReadonlyArray<string>;
  readonly token: string;
}

export interface ZitadelActor {
  readonly sub: string;
  readonly act?: ZitadelActor;
}

export interface ZitadelResourceOptions {
  readonly issuer: string;
  readonly resource: string;
  readonly clientId: string;
  readonly clientSecret: string;
  /** The decision API's base; the contract leaves it to the package. Default: the issuer's origin + `/api/v1`. */
  readonly apiUrl?: string;
  /**
   * Other issuers this project's tokens may name: a client credentials token
   * carries the server's public base + `/oauth/{project}` (contracts, section
   * 2), not the issuer the app's proxy serves.
   */
  readonly otherIssuers?: ReadonlyArray<string>;
  /** Default: the issuer + `/jwks`. */
  readonly jwksUri?: string;
  readonly fetch?: typeof fetch;
  readonly now?: () => number;
}

export type DecisionContext = Readonly<Record<string, string | number | boolean>>;

export interface DecideOptions {
  /** Resume a decision that was pending. */
  readonly decisionId?: string;
  /** Opaque, recorded with the decision, such as `order:ord_42`. */
  readonly resource?: string;
}

export interface Decision {
  readonly decision_id: string;
  readonly decision: "allow" | "deny" | "ask";
  readonly status?: string;
  readonly rule?: string;
  readonly reason?: string;
  readonly expires_at?: string;
  readonly approval?: {
    readonly approval_id: string;
    readonly url: string;
    readonly required: number;
    readonly given: number;
  };
}

export class ZitadelUnauthorized extends Error {
  override readonly name = "ZitadelUnauthorized";
}

export class ZitadelDenied extends Error {
  override readonly name = "ZitadelDenied";
  readonly decisionId: string;
  readonly reason: string | undefined;
  readonly rule: string | undefined;
  constructor(decisionId: string, reason: string | undefined, rule: string | undefined) {
    super(`denied${rule ? ` by rule ${rule}` : ""}${reason ? ` (${reason})` : ""}`);
    this.decisionId = decisionId;
    this.reason = reason;
    this.rule = rule;
  }
}

export class ZitadelApprovalPending extends Error {
  override readonly name = "ZitadelApprovalPending";
  readonly decisionId: string;
  readonly url: string;
  constructor(decisionId: string, url: string) {
    super(`a person must approve this first: ${url}`);
    this.decisionId = decisionId;
    this.url = url;
  }
}

export interface ZitadelResource {
  verify(request: Request): Promise<ZitadelCaller>;
  unauthorized(options?: { readonly scope?: string; readonly error?: string }): Response;
  metadata(): Record<string, unknown>;
  /** Where the protected-resource metadata is served (RFC 9728 §3.1). */
  metadataUrl(): string;
  decided<T>(
    caller: ZitadelCaller,
    action: string,
    context: DecisionContext,
    run: () => Promise<T>,
    options?: DecideOptions,
  ): Promise<T>;
}

interface Jwk extends JsonWebKey {
  readonly kid?: string;
}

const base64url = (text: string): Uint8Array<ArrayBuffer> => {
  const padded = text
    .replace(/-/g, "+")
    .replace(/_/g, "/")
    .padEnd(Math.ceil(text.length / 4) * 4, "=");
  return Uint8Array.from(atob(padded), (char) => char.charCodeAt(0));
};

const decodeJson = (part: string): Record<string, unknown> =>
  JSON.parse(new TextDecoder().decode(base64url(part))) as Record<string, unknown>;

/** The WebCrypto algorithm a JWS `alg` names, for import and for verify. */
function algorithmOf(alg: string): {
  readonly importAs: RsaHashedImportParams | EcKeyImportParams | Algorithm;
  readonly verifyAs: AlgorithmIdentifier | RsaPssParams | EcdsaParams;
} {
  switch (alg) {
    case "RS256":
      return {
        importAs: { name: "RSASSA-PKCS1-v1_5", hash: "SHA-256" },
        verifyAs: { name: "RSASSA-PKCS1-v1_5" },
      };
    case "ES256":
      return {
        importAs: { name: "ECDSA", namedCurve: "P-256" },
        verifyAs: { name: "ECDSA", hash: "SHA-256" },
      };
    case "EdDSA":
      return { importAs: { name: "Ed25519" }, verifyAs: { name: "Ed25519" } };
    default:
      throw new ZitadelUnauthorized(`unsupported alg ${alg}`);
  }
}

const basic = (id: string, secret: string): string =>
  `Basic ${btoa(`${encodeURIComponent(id)}:${encodeURIComponent(secret)}`)}`;

const asStrings = (value: unknown): ReadonlyArray<string> =>
  typeof value === "string" ? value.split(" ").filter(Boolean) : [];

export function createZitadelResource(options: ZitadelResourceOptions): ZitadelResource {
  const doFetch = options.fetch ?? fetch;
  const now = options.now ?? Date.now;
  const issuer = options.issuer.replace(/\/+$/, "");
  const issuers = [
    issuer,
    ...(options.otherIssuers ?? []).map((other) => other.replace(/\/+$/, "")),
  ];
  const apiUrl = (options.apiUrl ?? `${new URL(issuer).origin}/api/v1`).replace(/\/+$/, "");
  const jwksUri = options.jwksUri ?? `${issuer}/jwks`;
  let keys: Promise<ReadonlyArray<Jwk>> | undefined;

  const loadKeys = (refresh: boolean): Promise<ReadonlyArray<Jwk>> => {
    if (keys === undefined || refresh) {
      keys = doFetch(jwksUri).then(async (response) => {
        if (!response.ok) {
          keys = undefined;
          throw new ZitadelUnauthorized(`the issuer's keys answered ${response.status}`);
        }
        return ((await response.json()) as { keys?: Jwk[] }).keys ?? [];
      });
    }
    return keys;
  };

  async function verifyToken(token: string): Promise<ZitadelCaller> {
    const [head, body, signature] = token.split(".");
    if (head === undefined || body === undefined || signature === undefined) {
      throw new ZitadelUnauthorized("not a JWT");
    }
    const header = decodeJson(head);
    if (header.typ !== "at+jwt") {
      throw new ZitadelUnauthorized("not an access token (typ)");
    }
    const alg = String(header.alg);
    const { importAs, verifyAs } = algorithmOf(alg);
    const pick = (all: ReadonlyArray<Jwk>) => all.find((key) => key.kid === header.kid);
    const jwk = pick(await loadKeys(false)) ?? pick(await loadKeys(true));
    if (jwk === undefined) {
      throw new ZitadelUnauthorized("unknown signing key");
    }
    const key = await crypto.subtle.importKey("jwk", jwk, importAs, false, ["verify"]);
    const valid = await crypto.subtle.verify(
      verifyAs,
      key,
      base64url(signature),
      new TextEncoder().encode(`${head}.${body}`),
    );
    if (!valid) {
      throw new ZitadelUnauthorized("bad signature");
    }
    const claims = decodeJson(body);
    const audience = Array.isArray(claims.aud) ? claims.aud : [claims.aud];
    if (!issuers.includes(String(claims.iss))) {
      throw new ZitadelUnauthorized("wrong issuer");
    }
    if (!audience.includes(options.resource)) {
      throw new ZitadelUnauthorized("wrong audience");
    }
    if (typeof claims.exp !== "number" || claims.exp * 1000 <= now()) {
      throw new ZitadelUnauthorized("expired");
    }
    return {
      userId: String(claims.sub),
      clientId: String(claims.client_id),
      ...(claims.act ? { act: claims.act as ZitadelActor } : {}),
      ...(typeof claims.delegation_id === "string" ? { delegationId: claims.delegation_id } : {}),
      scopes: asStrings(claims.scope),
      token,
    };
  }

  const metadataUrl = (): string => {
    const resource = new URL(options.resource);
    return `${resource.origin}/.well-known/oauth-protected-resource${resource.pathname.replace(/\/$/, "")}`;
  };

  async function call(method: "GET" | "POST", path: string, body?: unknown): Promise<Decision> {
    const response = await doFetch(`${apiUrl}${path}`, {
      method,
      headers: {
        authorization: basic(options.clientId, options.clientSecret),
        ...(body === undefined ? {} : { "content-type": "application/json" }),
      },
      ...(body === undefined ? {} : { body: JSON.stringify(body) }),
    });
    if (!response.ok) {
      throw new Error(`${method} ${path} answered ${response.status}: ${await response.text()}`);
    }
    return (await response.json()) as Decision;
  }

  const report = (decisionId: string, outcome: "succeeded" | "failed", detail?: unknown) =>
    call("POST", `/decisions/${encodeURIComponent(decisionId)}/outcome`, {
      outcome,
      ...(detail === undefined ? {} : { detail }),
    });

  return {
    async verify(request) {
      const header = request.headers.get("authorization") ?? "";
      const [scheme, token] = header.split(" ");
      if (scheme?.toLowerCase() !== "bearer" || !token) {
        throw new ZitadelUnauthorized("no bearer token");
      }
      return verifyToken(token);
    },

    unauthorized({ scope, error } = {}) {
      const parts = [
        `resource_metadata="${metadataUrl()}"`,
        ...(error ? [`error="${error}"`] : []),
        ...(scope ? [`scope="${scope}"`] : []),
      ];
      return new Response(null, {
        status: error === "insufficient_scope" ? 403 : 401,
        headers: { "www-authenticate": `Bearer ${parts.join(", ")}` },
      });
    },

    metadata() {
      return {
        resource: options.resource,
        authorization_servers: [issuer],
        bearer_methods_supported: ["header"],
      };
    },

    metadataUrl,

    async decided(caller, action, context, run, decideOptions = {}) {
      const decision =
        decideOptions.decisionId === undefined
          ? await call("POST", "/decisions", {
              token: caller.token,
              api: options.resource,
              action,
              context,
              ...(decideOptions.resource ? { resource: decideOptions.resource } : {}),
            })
          : await call("GET", `/decisions/${encodeURIComponent(decideOptions.decisionId)}`);
      const allowed =
        decision.status === undefined
          ? decision.decision === "allow"
          : decision.status === "allowed";
      const pending =
        decision.status === undefined ? decision.decision === "ask" : decision.status === "pending";
      if (pending) {
        throw new ZitadelApprovalPending(decision.decision_id, decision.approval?.url ?? "");
      }
      if (!allowed) {
        throw new ZitadelDenied(
          decision.decision_id,
          decision.reason ?? decision.status,
          decision.rule,
        );
      }
      const ran = await run().then(
        (value) => ({ ok: true as const, value }),
        (error: unknown) => ({ ok: false as const, error }),
      );
      if (!ran.ok) {
        await report(decision.decision_id, "failed", {
          error: ran.error instanceof Error ? ran.error.message.slice(0, 500) : "failed",
        });
        throw ran.error;
      }
      await report(decision.decision_id, "succeeded");
      return ran.value;
    },
  };
}
