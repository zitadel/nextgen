import { generateKeyPairSync, sign } from "node:crypto";
import { vi } from "vitest";

// Zitadel signs a project's OAuth tokens with Ed25519 (EdDSA).
const keys = generateKeyPairSync("ed25519");
const stranger = generateKeyPairSync("ed25519");

const b64url = (value: string | Buffer): string => Buffer.from(value).toString("base64url");

let counter = 0;

/**

 * A project as Zitadel serves it: a front issuer, a back-channel one, and their keys.

 */
export interface FakeProject {
  readonly issuer: string;
  readonly backChannel: string;
  readonly resource: string;
  /**
   * Signs an access token; `claims` and `header` override the defaults.
   */
  token(
    claims?: Record<string, unknown>,
    header?: Record<string, unknown>,
    foreign?: boolean,
  ): string;
  /**
   * The URLs fetched so far.
   */
  readonly fetched: string[];
}

/**
 * Serves a fresh project's metadata and JWKS through a stubbed `fetch`. Each call names new
 * hosts, so the JWKS cache of one test never serves another.
 */
export function fakeProject(
  options: {
    metadataStatus?: number;
    /**
     * Answers the server's decision calls, under `<back-channel base>/api/v1/decisions`.
     */
    decisions?: (url: string, init: RequestInit | undefined) => Response | Promise<Response>;
  } = {},
): FakeProject {
  const n = ++counter;
  const issuer = `https://auth-${n}.shop.test/oauth/proj_${n}`;
  const backChannel = `https://zitadel-${n}.test/oauth/proj_${n}`;
  const resource = `https://shop-${n}.test/mcp`;
  const fetched: string[] = [];
  const metadataUrl = `https://auth-${n}.shop.test/.well-known/oauth-authorization-server/oauth/proj_${n}`;
  vi.stubGlobal(
    "fetch",
    vi.fn(async (input: string | URL | Request, init?: RequestInit) => {
      const url = typeof input === "string" ? input : input instanceof URL ? input.href : input.url;
      fetched.push(url);
      if (options.decisions && url.startsWith(`https://zitadel-${n}.test/api/v1/decisions`)) {
        return options.decisions(url, init);
      }
      if (url === metadataUrl) {
        return options.metadataStatus
          ? new Response("down", { status: options.metadataStatus })
          : Response.json({ issuer, jwks_uri: `${backChannel}/jwks` });
      }
      if (url === `${backChannel}/jwks`) {
        return Response.json({
          keys: [
            {
              ...keys.publicKey.export({ format: "jwk" }),
              kid: "k1",
              alg: "EdDSA",
              use: "sig",
            },
          ],
        });
      }
      return new Response("not found", { status: 404 });
    }),
  );
  return {
    issuer,
    backChannel,
    resource,
    fetched,
    token(claims = {}, header = {}, foreign = false) {
      const now = Math.floor(Date.now() / 1000);
      const head = b64url(JSON.stringify({ alg: "EdDSA", typ: "at+jwt", kid: "k1", ...header }));
      const body = b64url(
        JSON.stringify({
          iss: issuer,
          sub: "user_1",
          aud: [resource],
          client_id: "https://agent.example/client.json",
          scope: "orders.read refunds.write",
          iat: now,
          exp: now + 120,
          jti: `at_${n}`,
          ...claims,
        }),
      );
      const signature = sign(
        null,
        Buffer.from(`${head}.${body}`),
        (foreign ? stranger : keys).privateKey,
      );
      return `${head}.${body}.${b64url(signature)}`;
    },
  };
}

/**

 * A request to `url` that carries `token` as its bearer.

 */
export const withToken = (url: string, token?: string, init: RequestInit = {}): Request =>
  new Request(url, {
    ...init,
    headers: {
      ...(token === undefined ? {} : { authorization: `Bearer ${token}` }),
      ...init.headers,
    },
  });
