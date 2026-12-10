import { verifyJwt } from "@zitadel/sdk-core/jwt";

import {
  type ZitadelApprovalDetails,
  ZitadelApprovalPending,
  ZitadelDenied,
  ZitadelInvalidReceipt,
  ZitadelUnauthorized,
} from "./errors";
import { verifyEvents, type ZitadelEvent, type ZitadelVerifyEventsOptions } from "./events";
import {
  contextSha256,
  receiptOf,
  type ZitadelReceipt,
  type ZitadelVerifyReceiptOptions,
} from "./receipt";

/**
 * The JOSE `typ` of a decision receipt. Access tokens are `at+jwt`, so neither is taken for the
 * other.
 */
const RECEIPT_TYPE = "decision-receipt+jwt";

/**
 * The options of {@link createZitadelResource}.
 *
 * @example
 * ```ts
 * const options: ZitadelResourceOptions = {
 *   issuer: "https://auth.shop.example/oauth/proj_123",
 *   resource: "https://shop.example/mcp",
 *   clientId: process.env.ZITADEL_CLIENT_ID,
 *   clientSecret: process.env.ZITADEL_CLIENT_SECRET,
 * };
 * ```
 */
export interface ZitadelResourceOptions {
  /**
   * The project's issuer, the `iss` of the tokens a person's sign-in brings.
   *
   * Its metadata (RFC 8414) names the JWKS and, through it, the project's back-channel issuer,
   * which the tokens of the client credentials grant carry; both issuers are accepted. A trailing
   * slash is ignored.
   *
   * @example "https://auth.shop.example/oauth/proj_123"
   */
  readonly issuer: string;

  /**
   * The API's identifier, as its application declares it in `apis`.
   *
   * It is the `resource` a client asks for (RFC 8707) and the `aud` of every token for this API;
   * a token for another API is refused.
   *
   * @example "https://shop.example/mcp"
   */
  readonly resource: string;

  /**
   * The id of one of the API's `clients`, which this server authenticates as when it asks
   * Zitadel for a decision. Verifying a token needs none.
   */
  readonly clientId?: string;

  /**
   * The secret of {@link ZitadelResourceOptions.clientId}. Keep it out of code; read it from the
   * environment.
   */
  readonly clientSecret?: string;

  /**
   * The scopes the API defines, published as `scopes_supported` in its metadata and asked for by
   * {@link ZitadelResource.unauthorized} when it names none. When unset, the metadata lists none.
   *
   * @example ["orders.read", "refunds.write"]
   */
  readonly scopes?: readonly string[];

  /**
   * The API's name for people, published as `resource_name` in its metadata.
   *
   * @example "Shop support"
   */
  readonly name?: string;

  /**
   * How far the clocks of Zitadel and this server may drift apart, in milliseconds, for the
   * `exp`, `nbf` and `iat` checks.
   *
   * @defaultValue 5000
   */
  readonly clockSkewMs?: number;
}

/**
 * Who called: the verified claims of the access token.
 *
 * @example
 * ```ts
 * const caller: ZitadelCaller = await zitadel.verify(request);
 * if (!caller.scopes.includes("orders.read")) {
 *   return zitadel.unauthorized({ scope: "orders.read", error: "insufficient_scope" });
 * }
 * ```
 */
export interface ZitadelCaller {
  /**
   * The token's `sub`: the person the client acts for, or the client itself when it signed in as
   * itself with client credentials.
   */
  readonly userId: string;

  /**
   * The client the token was issued to (`client_id`).
   */
  readonly clientId: string;

  /**
   * Who acts for the user (RFC 8693 `act`), present only when an agent acts on a person's behalf.
   */
  readonly act?: ZitadelActor;

  /**
   * The delegation the token was issued under (`delegation_id`): present for a token exchange (with `act`),
   * an identity assertion grant (ID-JAG, without `act`) and a token a user consented to.
   */
  readonly delegationId?: string;

  /**
   * Your application's own id of the user (`app_sub`): present when your application vouched for the
   * user at sign-in, or imported them, so you can find them in your own database without a lookup.
   *
   * @example
   * ```ts
   * const caller = await zitadel.verify(request);
   * const customer = caller.appUserId ? await db.customers.find(caller.appUserId) : undefined;
   * ```
   */
  readonly appUserId?: string;

  /**
   * The scopes the token grants, from its `scope` claim.
   */
  readonly scopes: readonly string[];

  /**
   * The access token itself, to pass on when this server asks Zitadel for a decision.
   */
  readonly token: string;
}

/**
 * An actor (RFC 8693 `act`): who acts, and, nested, for whom that one acts in turn.
 *
 * @example
 * ```ts
 * const agent: string | undefined = caller.act?.sub;
 * ```
 */
export interface ZitadelActor {
  /**
   * The actor's id.
   */
  readonly sub: string;

  /**
   * The actor this one acts for, when the chain is longer.
   */
  readonly act?: ZitadelActor;
}

/**
 * The context of a decision: the facts about one call that the API's rules read, such as an
 * amount. Keys are the names the action declares.
 *
 * @example
 * ```ts
 * const context: ZitadelDecisionContext = { amount: 600, currency: "USD", order_id: "ord_42" };
 * ```
 */
export type ZitadelDecisionContext = Readonly<Record<string, string | number | boolean>>;

/**
 * The options of {@link ZitadelResource.decided}.
 *
 * @example
 * ```ts
 * const options: ZitadelDecideOptions = { decisionId: "dec_123" };
 * ```
 */
export interface ZitadelDecideOptions {
  /**
   * The decision to resume, from a {@link ZitadelApprovalPending}: the call reads it instead of
   * asking anew.
   */
  readonly decisionId?: string;
}

/**
 * The options of {@link ZitadelResource.unauthorized}.
 *
 * @example
 * ```ts
 * const options: ZitadelUnauthorizedOptions = { scope: "refunds.write", error: "insufficient_scope" };
 * ```
 */
export interface ZitadelUnauthorizedOptions {
  /**
   * The scopes, separated by spaces, that a client should ask for. When unset,
   * {@link ZitadelResourceOptions.scopes} is used, and without those the header names none.
   */
  readonly scope?: string;

  /**
   * The RFC 6750 error code: `invalid_token` for a token that does not verify, which answers
   * `401`, or `insufficient_scope` for one that lacks a scope, which answers `403`. Leave it
   * unset when the request carried no token.
   */
  readonly error?: "invalid_token" | "insufficient_scope";
}

/**
 * An API or MCP server that Zitadel protects. {@link createZitadelResource} makes one.
 *
 * @example
 * ```ts
 * const zitadel: ZitadelResource = createZitadelResource({
 *   issuer: "https://auth.shop.example/oauth/proj_123",
 *   resource: "https://shop.example/mcp",
 * });
 * ```
 */
export interface ZitadelResource {
  /**
   * Verifies the request's bearer token and says who called.
   *
   * The token must be a JWT access token (`typ` `at+jwt`) signed with a key of the issuer's JWKS,
   * for this API (`aud`), not expired, and issued by the configured issuer or the project's
   * back-channel issuer. The first call reads the issuer's metadata; the keys are cached.
   *
   * @param request - The incoming request; only its `Authorization` header is read.
   * @returns The caller.
   * @throws {@link ZitadelUnauthorized} when the request has no such token.
   * @throws Error when the issuer's metadata cannot be read, so the server answers an outage, not
   *   a `401` that would send the client to sign in again.
   *
   * @example
   * ```ts
   * const caller = await zitadel.verify(request);
   * ```
   */
  verify(request: Request): Promise<ZitadelCaller>;

  /**
   * The answer to a request without a good token: `401` (or `403` for `insufficient_scope`) with
   * a `WWW-Authenticate` header that names this API's metadata (RFC 9728 §5.1), from which an MCP
   * client finds where to sign in.
   *
   * @param options - The scope to ask for and the error code.
   * @returns The response.
   *
   * @example
   * ```ts
   * return zitadel.unauthorized({ scope: "orders.read" });
   * ```
   */
  unauthorized(options?: ZitadelUnauthorizedOptions): Response;

  /**
   * This API's protected-resource metadata (RFC 9728): its identifier, the issuer that protects
   * it, how tokens are sent, and its scopes and name when the options give them. Serve it as JSON
   * at {@link ZitadelResource.metadataUrl}.
   *
   * @returns The metadata document.
   *
   * @example
   * ```ts
   * export const GET = () => Response.json(zitadel.metadata());
   * ```
   */
  metadata(): Record<string, unknown>;

  /**
   * Where this API's metadata is served: the API's origin, `/.well-known/oauth-protected-resource`,
   * then the identifier's path (RFC 9728 §3.1). For `https://shop.example/mcp` that is
   * `https://shop.example/.well-known/oauth-protected-resource/mcp`.
   *
   * @returns The URL.
   *
   * @example
   * ```ts
   * const url = zitadel.metadataUrl();
   * ```
   */
  metadataUrl(): string;

  /**
   * Asks Zitadel whether the caller may take an action, runs `run` when allowed, and reports the
   * outcome: `succeeded` when `run` returns, `failed` when it throws, whose error it rethrows.
   *
   * `run` receives the decision's receipt, the signed record of the allow: store it with what the
   * action did, so an auditor can check it with {@link ZitadelResource.verifyReceipt} later. A
   * denial carries its receipt on {@link ZitadelDenied.receipt}.
   *
   * It authenticates as {@link ZitadelResourceOptions.clientId}, one of the API's `clients`. On
   * `deny` it throws {@link ZitadelDenied}. On `ask` it throws {@link ZitadelApprovalPending}
   * with the approval page; call it again with that error's `decisionId` in `options` to resume:
   * it reads the decision and runs `run` once a person approved, or throws the same errors while
   * it waits or after it was declined. An allowed decision runs once.
   *
   * @param caller - The caller, from {@link ZitadelResource.verify}.
   * @param action - The action's name, as the API declares it.
   * @param context - The facts the rules read.
   * @param run - The action itself, given the decision's receipt.
   * @param options - A decision to resume.
   * @returns What `run` returns.
   * @throws Error when an allowed decision carries no receipt; the action does not run.
   *
   * @example
   * ```ts
   * const refund = await zitadel.decided(caller, "refund.create", { amount: 600 }, (receipt) =>
   *   payments.refund("ord_42", 600, { metadata: { zitadel_receipt: receipt } }),
   * );
   * ```
   */
  decided<T>(
    caller: ZitadelCaller,
    action: string,
    context: ZitadelDecisionContext,
    run: (receipt: string) => Promise<T>,
    options?: ZitadelDecideOptions,
  ): Promise<T>;

  /**
   * Checks a decision's receipt without asking Zitadel: its signature against the keys
   * {@link ZitadelResource.verify} uses, its `typ` (`decision-receipt+jwt`, so an access token is
   * never one), that the project issued it and that it is for this API. Given the context the
   * decision was asked with, it also checks the receipt records that context's hash.
   *
   * A receipt has no expiry: it is a record, not a permission, and verifies for as long as its key
   * is in the project's JWKS. It lets no one in; never accept one where a token is expected.
   *
   * @param receipt - The receipt, from `run` or {@link ZitadelDenied.receipt}.
   * @param options - The context to check it against.
   * @returns What it records.
   * @throws {@link ZitadelInvalidReceipt} when it does not verify, or records another context.
   * @throws Error when the issuer's metadata cannot be read.
   *
   * @example
   * ```ts
   * const receipt = await zitadel.verifyReceipt(stored.receipt, { context: stored.context });
   * console.log(receipt.decision, receipt.rule, receipt.approvals.length);
   * ```
   */
  verifyReceipt(receipt: string, options?: ZitadelVerifyReceiptOptions): Promise<ZitadelReceipt>;

  /**
   * Verifies a delivery of the project's webhook destination and reads its events: the callback
   * for what happens in Zitadel, such as `authz.approval.closed` when an approval is granted,
   * declined or expires.
   *
   * It checks `Zitadel-Signature`, the HMAC-SHA256 of the timestamp and the raw body keyed with
   * the destination's secret, in constant time, and refuses a signature older than the tolerance.
   * It reads the body, so pass the request untouched. Answer `2xx` once the events are handled:
   * any other answer has the same batch delivered again, so an event can arrive twice.
   *
   * Delivery runs on a schedule, every few seconds on a long-running server and about once a
   * minute on the cloud; an approval allows its action for five minutes, so resume promptly.
   *
   * @param request - The delivery.
   * @param options - The destination's signing secret.
   * @returns The events, oldest first.
   * @throws {@link ZitadelInvalidSignature} when the signature does not verify or is too old.
   *
   * @example
   * ```ts
   * export async function POST(request: Request): Promise<Response> {
   *   const events = await zitadel.verifyEvents(request, { secret: process.env.ZITADEL_EVENTS_SECRET! });
   *   for (const event of events) {
   *     if (event.type === "authz.approval.closed" && event.payload.status === "granted") {
   *       await resumeRefund(String(event.payload.decision_id));
   *     }
   *   }
   *   return new Response(null, { status: 204 });
   * }
   * ```
   */
  verifyEvents(request: Request, options: ZitadelVerifyEventsOptions): Promise<ZitadelEvent[]>;

  /**
   * Reads where a decision stands, as {@link ZitadelResource.decided} reads one it resumes, and
   * runs nothing: for a view or a poll that follows an approval. A decision of another caller
   * reads as `denied`.
   *
   * @param caller - The caller the decision was asked for.
   * @param decisionId - The decision, from a {@link ZitadelApprovalPending}.
   * @returns Where it stands.
   *
   * @example
   * ```ts
   * const { status } = await zitadel.readDecision(caller, "dec_123");
   * if (status === "allowed") {
   *   // call decided again with the decision id
   * }
   * ```
   */
  readDecision(caller: ZitadelCaller, decisionId: string): Promise<ZitadelDecisionState>;
}

/**
 * Where a decision stands, as {@link ZitadelResource.readDecision} answers it.
 *
 * @example
 * ```ts
 * const state: ZitadelDecisionState = { decisionId: "dec_123", status: "pending", required: 1, given: 0 };
 * ```
 */
export interface ZitadelDecisionState extends ZitadelApprovalDetails {
  /**
   * The decision.
   */
  readonly decisionId: string;
  /**
   * `pending` while an approval is open; `allowed` once it was granted and the action may run
   * once; `denied`, `declined` or `expired` when it may not; `succeeded`, `failed` or `unknown`
   * once the one run it allowed is spent.
   */
  readonly status: string;
  /**
   * The approval page, while one is open.
   */
  readonly url?: string;
}

/**

 * What this package reads of the issuer's metadata.

 */
interface IssuerMetadata {
  readonly jwksUri: string;
  readonly backChannelIssuer: string | undefined;
}

/**
 * The value without its trailing slashes. A loop rather than `/\/+$/`, which backtracks
 * quadratically on a value with many slashes that do not end it.
 *
 * @param value - The value.
 * @returns The value without trailing slashes.
 */
function withoutSlash(value: string): string {
  let end = value.length;
  while (end > 0 && value.charCodeAt(end - 1) === 0x2f) {
    end--;
  }
  return value.slice(0, end);
}

/**
 * A decision as Zitadel answers `requestDecision` and `getDecision`.
 */
interface DecisionDocument {
  readonly decision_id: string;
  readonly decision: "allow" | "deny" | "ask";
  readonly status: string;
  readonly reason?: string;
  readonly rule?: string;
  readonly expires_at?: string;
  readonly receipt?: string;
  readonly caller?: { readonly user_id?: string; readonly client_id?: string };
  readonly approval?: {
    readonly url?: string;
    readonly required?: number;
    readonly given?: number;
  };
}

/**
 * Where the decision calls are: the server's API under the back-channel issuer's base, which is
 * Zitadel's own origin even when the project's issuer is on the customer's.
 *
 * @param issuer - The project's issuer, without a trailing slash.
 * @param backChannelIssuer - The back-channel issuer, `<base>/oauth/<project>`, when known.
 * @returns The URL of `POST /decisions`.
 */
function decisionsLocation(issuer: string, backChannelIssuer: string | undefined): string {
  const from = backChannelIssuer ?? issuer;
  const base = from.replace(/\/oauth\/[^/]+$/, "");
  return `${withoutSlash(base === from ? new URL(from).origin : base)}/api/v1/decisions`;
}

/**
 * The URL of an issuer's metadata (RFC 8414 §3.1): `/.well-known/oauth-authorization-server`
 * between the issuer's origin and its path.
 *
 * @param issuer - The issuer, without a trailing slash.
 * @returns The URL.
 */
function metadataLocation(issuer: string): string {
  const url = new URL(issuer);
  return `${url.origin}/.well-known/oauth-authorization-server${withoutSlash(url.pathname)}`;
}

/**
 * Reads the issuer's metadata: its `jwks_uri`, and the back-channel issuer that is the JWKS's
 * location without `/jwks`.
 *
 * @param issuer - The issuer, without a trailing slash.
 * @returns What verification needs.
 */
async function readIssuerMetadata(issuer: string): Promise<IssuerMetadata> {
  const location = metadataLocation(issuer);
  const response = await fetch(location, {
    headers: { accept: "application/json" },
  });
  if (!response.ok) {
    throw new Error(`[zitadel] the issuer's metadata at ${location} answered ${response.status}`);
  }
  const document = (await response.json()) as {
    issuer?: unknown;
    jwks_uri?: unknown;
  };
  if (typeof document.issuer !== "string" || withoutSlash(document.issuer) !== issuer) {
    throw new Error(`[zitadel] the metadata at ${location} is not that of the issuer ${issuer}`);
  }
  if (typeof document.jwks_uri !== "string") {
    throw new Error(`[zitadel] the metadata at ${location} names no jwks_uri`);
  }
  const jwksUri = document.jwks_uri;
  return {
    jwksUri,
    backChannelIssuer: jwksUri.endsWith("/jwks") ? jwksUri.slice(0, -"/jwks".length) : undefined,
  };
}

/**
 * The bearer token of an `Authorization` header (RFC 6750 §2.1), or `undefined` when it holds none.
 *
 * @param header - The header's value.
 * @returns The token.
 */
function bearerToken(header: string | null): string | undefined {
  const match = /^Bearer +([A-Za-z0-9\-._~+/]+=*) *$/i.exec(header ?? "");
  return match?.[1];
}

/**
 * Quotes a value for a `WWW-Authenticate` parameter.
 *
 * @param value - The value.
 * @returns The quoted string.
 */
const quoted = (value: string): string => `"${value.replace(/["\\]/g, "\\$&")}"`;

/**
 * Makes the server half of an API or MCP server that Zitadel protects: it verifies the access
 * tokens clients bring, answers those without one so the client can find where to sign in, and
 * serves the API's protected-resource metadata.
 *
 * Declare the API first, in the `apis` of an application of the project's login config; its
 * `identifier` is {@link ZitadelResourceOptions.resource} here. It is a factory: call it once, at
 * module scope, and share the result, so the issuer's metadata and keys are read once.
 *
 * It runs on the Fetch API (`Request`, `Response`), Web Crypto and `fetch`, as Node 18 and later
 * provide them; it needs no framework.
 *
 * @param options - The issuer and the API.
 * @returns The resource.
 *
 * @example
 * ```ts
 * import { createZitadelResource, ZitadelUnauthorized } from "@zitadel/sdk-resource";
 *
 * const zitadel = createZitadelResource({
 *   issuer: process.env.ZITADEL_ISSUER!,
 *   resource: "https://shop.example/api",
 *   scopes: ["orders.read"],
 * });
 *
 * export async function GET(request: Request): Promise<Response> {
 *   try {
 *     const caller = await zitadel.verify(request);
 *     return Response.json({ orders: await listOrders(caller.userId) });
 *   } catch (error) {
 *     if (error instanceof ZitadelUnauthorized) {
 *       return zitadel.unauthorized();
 *     }
 *     throw error;
 *   }
 * }
 * ```
 */
export function createZitadelResource(options: ZitadelResourceOptions): ZitadelResource {
  const issuer = withoutSlash(options.issuer);
  const resource = options.resource;
  const clockSkewMs = options.clockSkewMs ?? 5_000;
  let metadata: Promise<IssuerMetadata> | undefined;

  const issuerMetadata = (): Promise<IssuerMetadata> => {
    metadata ??= readIssuerMetadata(issuer).catch((error: unknown) => {
      // A failed read is not cached, so the next request tries again.
      metadata = undefined;
      throw error;
    });
    return metadata;
  };

  const metadataUrl = (): string => {
    const url = new URL(resource);
    return `${url.origin}/.well-known/oauth-protected-resource${withoutSlash(url.pathname)}`;
  };

  /**
   * The decision calls, authenticated as one of the API's clients.
   *
   * @param method - The method that needs them, for the error without a client.
   * @returns Where the decisions are, and a call to them.
   */
  const decisionCalls = async (
    method: string,
  ): Promise<{
    location: string;
    call: (url: string, body?: unknown) => Promise<DecisionDocument>;
  }> => {
    const { clientId, clientSecret } = options;
    if (!clientId || !clientSecret) {
      throw new Error(
        `[zitadel] ${method} needs clientId and clientSecret: one of the API's clients asks for decisions`,
      );
    }
    const { backChannelIssuer } = await issuerMetadata();
    const authorization = `Basic ${btoa(`${clientId}:${clientSecret}`)}`;
    const call = async (url: string, body?: unknown): Promise<DecisionDocument> => {
      const response = await fetch(url, {
        method: body === undefined ? "GET" : "POST",
        headers: {
          accept: "application/json",
          authorization,
          ...(body === undefined ? {} : { "content-type": "application/json" }),
        },
        ...(body === undefined ? {} : { body: JSON.stringify(body) }),
      });
      if (!response.ok) {
        throw new Error(`[zitadel] the decision call to ${url} answered ${response.status}`);
      }
      return (await response.json()) as DecisionDocument;
    };
    return { location: decisionsLocation(issuer, backChannelIssuer), call };
  };

  return {
    async verify(request) {
      const header = request.headers.get("authorization");
      const token = bearerToken(header);
      if (token === undefined) {
        throw new ZitadelUnauthorized("the request carries no bearer token", header !== null);
      }
      const { jwksUri, backChannelIssuer } = await issuerMetadata();
      const claims = await verifyJwt(token, {
        issuerUrl: issuer,
        additionalIssuers: backChannelIssuer === undefined ? [] : [backChannelIssuer],
        jwksUri,
        audience: resource,
        allowedTokenTypes: ["at+jwt"],
        clockSkewMs,
      });
      if (claims === null) {
        throw new ZitadelUnauthorized("the token does not verify for this API", true);
      }
      const clientId = claims.client_id;
      if (typeof claims.sub !== "string" || typeof clientId !== "string") {
        throw new ZitadelUnauthorized("the token names no subject or client", true);
      }
      const act = claims.act as ZitadelActor | undefined;
      const delegationId = claims.delegation_id;
      const appUserId = claims.app_sub;
      return {
        userId: claims.sub,
        clientId,
        ...(act !== undefined && typeof act === "object" ? { act } : {}),
        ...(typeof delegationId === "string" ? { delegationId } : {}),
        ...(typeof appUserId === "string" && appUserId !== "" ? { appUserId } : {}),
        scopes: typeof claims.scope === "string" ? claims.scope.split(" ").filter(Boolean) : [],
        token,
      };
    },

    unauthorized({ scope, error } = {}) {
      const asked = scope ?? options.scopes?.join(" ");
      const parameters = [
        `resource_metadata=${quoted(metadataUrl())}`,
        ...(error === undefined ? [] : [`error=${quoted(error)}`]),
        ...(asked ? [`scope=${quoted(asked)}`] : []),
      ];
      return new Response(null, {
        status: error === "insufficient_scope" ? 403 : 401,
        headers: { "www-authenticate": `Bearer ${parameters.join(", ")}` },
      });
    },

    metadata() {
      return {
        resource,
        authorization_servers: [issuer],
        bearer_methods_supported: ["header"],
        ...(options.scopes?.length ? { scopes_supported: [...options.scopes] } : {}),
        ...(options.name ? { resource_name: options.name } : {}),
      };
    },

    metadataUrl,

    async decided(caller, action, context, run, decideOptions = {}) {
      const { location, call } = await decisionCalls("decided");
      const decision =
        decideOptions.decisionId === undefined
          ? await call(location, {
              token: caller.token,
              api: resource,
              action,
              context,
            })
          : await call(`${location}/${encodeURIComponent(decideOptions.decisionId)}`);
      // A resumed decision must be this caller's: another's approval allows nothing here.
      if (decideOptions.decisionId !== undefined && !isCallersDecision(decision, caller)) {
        // Another caller's receipt is not this caller's to hold.
        throw new ZitadelDenied(decision.decision_id, "caller");
      }
      switch (decision.status) {
        case "allowed":
          break;
        case "pending":
          throw new ZitadelApprovalPending(decision.decision_id, decision.approval?.url ?? "", {
            action,
            context,
            ...approvalDetails(decision),
          });
        case "denied":
          throw new ZitadelDenied(
            decision.decision_id,
            decision.reason,
            decision.rule,
            decision.receipt,
          );
        case "declined":
        case "expired":
          throw new ZitadelDenied(
            decision.decision_id,
            decision.status,
            decision.rule,
            decision.receipt,
          );
        default:
          // succeeded, failed or unknown: the one run this decision allowed is spent.
          throw new ZitadelDenied(decision.decision_id, "used", decision.rule);
      }

      const receipt = decision.receipt;
      if (!receipt) {
        throw new Error(
          `[zitadel] the allowed decision ${decision.decision_id} carries no receipt, so the action does not run`,
        );
      }
      const report = (outcome: "succeeded" | "failed"): Promise<unknown> =>
        call(`${location}/${encodeURIComponent(decision.decision_id)}/outcome`, { outcome }).catch(
          // The action ran; a lost report is recorded as `unknown` when the decision expires.
          () => undefined,
        );
      let result: Awaited<ReturnType<typeof run>>;
      try {
        result = await run(receipt);
      } catch (error) {
        await report("failed");
        throw error;
      }
      await report("succeeded");
      return result;
    },

    async verifyReceipt(receipt, verifyOptions = {}) {
      const { jwksUri, backChannelIssuer } = await issuerMetadata();
      const claims = await verifyJwt(receipt, {
        issuerUrl: issuer,
        additionalIssuers: backChannelIssuer === undefined ? [] : [backChannelIssuer],
        jwksUri,
        audience: resource,
        allowedTokenTypes: [RECEIPT_TYPE],
        requireExpiry: false,
        clockSkewMs,
      });
      const verified = claims === null ? undefined : receiptOf(claims as Record<string, unknown>);
      if (verified === undefined) {
        throw new ZitadelInvalidReceipt("the receipt does not verify for this API");
      }
      if (
        verifyOptions.context !== undefined &&
        (await contextSha256(verifyOptions.context)) !== verified.contextSha256
      ) {
        throw new ZitadelInvalidReceipt("the receipt records another context");
      }
      return verified;
    },

    verifyEvents(request, eventOptions) {
      return verifyEvents(request, eventOptions);
    },

    async readDecision(caller, decisionId) {
      const { location, call } = await decisionCalls("readDecision");
      const decision = await call(`${location}/${encodeURIComponent(decisionId)}`);
      if (!isCallersDecision(decision, caller)) {
        return { decisionId: decision.decision_id, status: "denied" };
      }
      return {
        decisionId: decision.decision_id,
        status: decision.status,
        ...(decision.status === "pending" && decision.approval?.url
          ? { url: decision.approval.url }
          : {}),
        ...approvalDetails(decision),
      };
    },
  };
}

/**
 * Whether a decision was asked for this caller. The decision's user must be the caller's user. A
 * decision asked without a user (a client acting as itself, whose `sub` is its own client id)
 * matches only that client acting as itself, so a missing user never matches everyone.
 */
function isCallersDecision(decision: DecisionDocument, caller: ZitadelCaller): boolean {
  const user = decision.caller?.user_id;
  if (user) {
    return user === caller.userId;
  }
  return (
    caller.act === undefined &&
    caller.userId === caller.clientId &&
    decision.caller?.client_id === caller.clientId
  );
}

/**
 * What a decision says of its approval: the rule, how many must approve and have, and when it
 * runs out.
 *
 * @param decision - The decision.
 * @returns The details it carries.
 */
function approvalDetails(decision: DecisionDocument): ZitadelApprovalDetails {
  return {
    ...(decision.rule ? { rule: decision.rule } : {}),
    ...(decision.approval?.required === undefined ? {} : { required: decision.approval.required }),
    ...(decision.approval?.given === undefined ? {} : { given: decision.approval.given }),
    ...(decision.expires_at ? { expiresAt: decision.expires_at } : {}),
  };
}
