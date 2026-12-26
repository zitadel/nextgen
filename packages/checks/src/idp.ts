import { generateKeyPairSync, randomBytes, sign } from "node:crypto";
import { createServer, type IncomingMessage, type Server, type ServerResponse } from "node:http";
import type { AddressInfo } from "node:net";

/**
 * An OpenID Connect provider double. It stands in for every connection of
 * the project under test (Google, Entra, Okta …): the checks point each
 * connection's issuer at `http://127.0.0.1:<port>/<slug>/<its own issuer>`
 * and queue the claims the next sign-in returns. Its authorize endpoint
 * approves at once, so no page is rendered. Asked with `max_age` to
 * authenticate somebody again, it does so for whoever signed in last, and
 * reports it in `auth_time` as OpenID Connect requires.
 *
 * It proves that Zitadel maps and stores what a provider sends. It does not
 * prove anything about the real provider: a wrong client secret, a claim
 * the provider stopped sending or an `auth_time` it never sends is out of its
 * reach.
 */
export class IdpDouble {
  static readonly clientId = "outcome-check-client";
  static readonly clientSecret = "outcome-check-secret";

  private server: Server | undefined;
  private port = 0;
  private readonly key = generateKeyPairSync("ec", { namedCurve: "P-256" });
  private readonly kid = randomBytes(6).toString("hex");
  private readonly queued = new Map<string, Record<string, unknown>[]>();
  private readonly codes = new Map<
    string,
    { slug: string; claims: Record<string, unknown>; nonce?: string }
  >();
  private readonly present = new Map<string, Record<string, unknown>>();
  private asked = 0;

  async start(): Promise<void> {
    const server = createServer((req, res) => {
      this.handle(req, res).catch((error: unknown) => {
        res.writeHead(500, { "content-type": "text/plain" });
        res.end(String(error));
      });
    });
    await new Promise<void>((resolve) => server.listen(0, "127.0.0.1", resolve));
    this.server = server;
    this.port = (server.address() as AddressInfo).port;
  }

  async stop(): Promise<void> {
    await new Promise<void>((resolve) =>
      this.server ? this.server.close(() => resolve()) : resolve(),
    );
  }

  /**
   * The double's issuer for a connection. It carries the issuer the
   * connection names, so two different issuers stay two different issuers:
   * a change the server refuses on a live connection is refused here too.
   */
  issuer(slug: string, original = ""): string {
    return `http://127.0.0.1:${this.port}/${slug}/${Buffer.from(original).toString("base64url") || "-"}`;
  }

  /** The claims the next sign-in through `slug` answers with. */
  enqueue(slug: string, claims: Record<string, unknown>): void {
    const list = this.queued.get(slug) ?? [];
    list.push(claims);
    this.queued.set(slug, list);
  }

  /** Forget who came for `slug`: the sign-in it was for is over. */
  clear(slug: string): void {
    this.queued.delete(slug);
    this.present.delete(slug);
  }

  /** How often somebody who had signed in here was asked to do it again. */
  get askedAgain(): number {
    return this.asked;
  }

  private async handle(req: IncomingMessage, res: ServerResponse): Promise<void> {
    const url = new URL(req.url ?? "/", `http://127.0.0.1:${this.port}`);
    const [, slug = "", tag = "", ...rest] = url.pathname.split("/");
    const path = `/${rest.join("/")}`;
    const issuer = `http://127.0.0.1:${this.port}/${slug}/${tag}`;
    if (path === "/.well-known/openid-configuration") {
      return json(res, {
        issuer,
        authorization_endpoint: `${issuer}/authorize`,
        token_endpoint: `${issuer}/token`,
        userinfo_endpoint: `${issuer}/userinfo`,
        jwks_uri: `${issuer}/jwks`,
        response_types_supported: ["code"],
        subject_types_supported: ["public"],
        id_token_signing_alg_values_supported: ["ES256"],
        token_endpoint_auth_methods_supported: ["client_secret_basic", "client_secret_post"],
        code_challenge_methods_supported: ["S256"],
        scopes_supported: ["openid", "profile", "email"],
      });
    }
    if (path === "/jwks") {
      const jwk = this.key.publicKey.export({ format: "jwk" });
      return json(res, { keys: [{ ...jwk, kid: this.kid, use: "sig", alg: "ES256" }] });
    }
    if (path === "/authorize") {
      const claims = this.identity(slug, url.searchParams.has("max_age"));
      const redirect = new URL(url.searchParams.get("redirect_uri") ?? "");
      if (!claims) {
        redirect.searchParams.set("error", "access_denied");
        redirect.searchParams.set("error_description", "no identity queued for this sign-in");
      } else {
        const code = randomBytes(16).toString("hex");
        this.codes.set(code, { slug, claims, nonce: url.searchParams.get("nonce") ?? undefined });
        redirect.searchParams.set("code", code);
      }
      redirect.searchParams.set("state", url.searchParams.get("state") ?? "");
      redirect.searchParams.set("iss", issuer);
      res.writeHead(302, { location: redirect.toString() });
      res.end();
      return;
    }
    if (path === "/token") {
      const body = new URLSearchParams(await read(req));
      const grant = this.codes.get(body.get("code") ?? "");
      if (!grant || grant.slug !== slug) {
        return json(res, { error: "invalid_grant" }, 400);
      }
      this.codes.delete(body.get("code") ?? "");
      const now = Math.floor(Date.now() / 1000);
      const idToken = this.jwt({
        iss: issuer,
        aud: IdpDouble.clientId,
        iat: now,
        exp: now + 300,
        ...(grant.nonce ? { nonce: grant.nonce } : {}),
        ...grant.claims,
      });
      const accessToken = `at.${randomBytes(12).toString("hex")}`;
      this.codes.set(accessToken, grant);
      return json(res, {
        access_token: accessToken,
        token_type: "Bearer",
        expires_in: 300,
        id_token: idToken,
      });
    }
    if (path === "/userinfo") {
      const token = (req.headers.authorization ?? "").replace(/^Bearer /i, "");
      const grant = this.codes.get(token);
      return grant ? json(res, grant.claims) : json(res, { error: "invalid_token" }, 401);
    }
    res.writeHead(404);
    res.end();
  }

  /** Who signs in through `slug` now. */
  private identity(slug: string, afresh: boolean): Record<string, unknown> | undefined {
    const next = this.queued.get(slug)?.shift();
    if (next) {
      this.present.set(slug, next);
    }
    const claims = next ?? (afresh ? this.present.get(slug) : undefined);
    if (claims && !next) {
      this.asked += 1;
    }
    return claims && afresh ? { auth_time: Math.floor(Date.now() / 1000), ...claims } : claims;
  }

  private jwt(payload: Record<string, unknown>): string {
    const encode = (value: unknown) => Buffer.from(JSON.stringify(value)).toString("base64url");
    const input = `${encode({ alg: "ES256", typ: "JWT", kid: this.kid })}.${encode(payload)}`;
    const signature = sign("sha256", Buffer.from(input), {
      key: this.key.privateKey,
      dsaEncoding: "ieee-p1363",
    });
    return `${input}.${signature.toString("base64url")}`;
  }
}

function json(res: ServerResponse, body: unknown, status = 200): void {
  res.writeHead(status, { "content-type": "application/json" });
  res.end(JSON.stringify(body));
}

async function read(req: IncomingMessage): Promise<string> {
  const chunks: Buffer[] = [];
  for await (const chunk of req) {
    chunks.push(chunk as Buffer);
  }
  return Buffer.concat(chunks).toString("utf8");
}
