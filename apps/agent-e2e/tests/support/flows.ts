/**
 * The OAuth calls host steps make themselves: a token request, and a code flow
 * of Shop's `web` client run in the harness's browser, whose redirect is caught
 * before Shop redeems the code.
 */
import { createHash, randomBytes } from "node:crypto";

import type { Page } from "playwright";

import { settings } from "./settings.ts";
import type { StoryContext } from "./story.ts";

/** One token request, with the client's secret as Basic auth; answers the access token. */
export async function tokenRequest(
  issuer: string,
  client: { id: string; secret: string },
  params: Record<string, string>,
): Promise<string> {
  const response = await fetch(`${issuer}/token`, {
    method: "POST",
    headers: {
      authorization: `Basic ${btoa(`${encodeURIComponent(client.id)}:${encodeURIComponent(client.secret)}`)}`,
      "content-type": "application/x-www-form-urlencoded",
    },
    body: new URLSearchParams(params).toString(),
  });
  const body = (await response.json().catch(() => ({}))) as {
    access_token?: string;
    error?: string;
  };
  if (!response.ok || body.access_token === undefined) {
    throw new Error(`${params.grant_type} answered ${response.status}: ${JSON.stringify(body)}`);
  }
  return body.access_token;
}

/** The project's issuer as Shop's users see it: behind the SDK proxy on Shop's origin. */
export const shopIssuer = (context: StoryContext): string =>
  `${settings.shopUrl}/__nextgen/oauth/${String(context.vars.project_id)}`;

/**
 * An access token for Shop's API from a code flow of Shop's `web` client in
 * `page`, or `undefined` when the flow did not come back within `timeoutMs`
 * (a person would have had to sign in). It stands in for an agent's client
 * connecting to Shop's MCP server: the same authorize, the same `/login` page.
 */
export async function codeFlow(
  context: StoryContext,
  page: Page,
  issuer: string,
  timeoutMs = 30_000,
): Promise<string | undefined> {
  const verifier = randomBytes(32).toString("base64url");
  const challenge = createHash("sha256").update(verifier).digest("base64url");
  const redirectUri = `${settings.shopUrl}/callback`;
  let code: string | undefined;
  await page.route(`${redirectUri}**`, async (route) => {
    code = new URL(route.request().url()).searchParams.get("code") ?? undefined;
    await route.fulfill({ status: 200, body: "caught" });
  });
  try {
    const authorize = new URL(`${issuer}/authorize`);
    authorize.search = new URLSearchParams({
      response_type: "code",
      client_id: String(context.vars.web_client_id),
      redirect_uri: redirectUri,
      resource: `${settings.shopUrl}/mcp`,
      scope: "openid orders.read refunds.write",
      state: randomBytes(8).toString("hex"),
      code_challenge: challenge,
      code_challenge_method: "S256",
    }).toString();
    await page.goto(authorize.toString());
    await page.waitForURL(`${redirectUri}**`, { timeout: timeoutMs }).catch(() => undefined);
  } finally {
    await page.unroute(`${redirectUri}**`);
  }
  if (code === undefined) {
    return undefined;
  }
  return tokenRequest(
    issuer,
    { id: String(context.vars.web_client_id), secret: String(context.vars.web_client_secret) },
    {
      grant_type: "authorization_code",
      code,
      code_verifier: verifier,
      redirect_uri: redirectUri,
      resource: `${settings.shopUrl}/mcp`,
    },
  );
}

/** The claims of a JWT, unverified: the harness reads what the server put in its own token. */
export const claimsOf = (token: string): Record<string, unknown> =>
  JSON.parse(Buffer.from(token.split(".")[1] ?? "", "base64url").toString("utf8")) as Record<
    string,
    unknown
  >;
