import { readFile, writeFile } from "node:fs/promises";

import {
  Client,
  DpopSession,
  StreamableHTTPClientTransport,
  UnauthorizedError,
} from "@modelcontextprotocol/client";
import type { Page } from "@playwright/test";
import { expect, loginAction, registerWithPassword } from "@zitadel/testing/playwright";
import * as oauth from "oauth4webapi";

import { test } from "../support/cli";
import { clientId, redirectUri } from "../support/clients";
import { McpSignIn } from "../support/mcp-sign-in";

/**
 * The kinds of OAuth client people connect, each through its whole life
 * against the built server: a person signs up in the browser and allows the
 * client, the client calls as that person, renews its access, and loses it.
 *
 * The server's own rules are tested beside its code. What only a client's
 * code can show is here: that it finds its way from the server's metadata,
 * takes every answer the server gives, and stops when its access ends.
 */

/** The instance is on loopback http, which `oauth4webapi` refuses unless told. */
const insecure = { [oauth.allowInsecureRequests]: true } as const;

// Bearer tokens, and tokens bound to a key the client holds (DPoP): a client
// chooses, and either way its life is the same.
for (const tokens of ["Bearer", "DPoP"] as const) {
  test(`an OAuth library signs in, calls, refreshes and revokes with ${tokens}`, async ({
    page,
    seed,
    zitadel,
  }) => {
    const { baseUrl } = zitadel.handle;
    const user = seed.identity();
    const client: oauth.Client = { client_id: clientId("oauth-library") };
    const proving = async () =>
      tokens === "DPoP"
        ? { ...insecure, DPoP: oauth.DPoP(client, await oauth.generateKeyPair("ES256")) }
        : insecure;
    const options = await proving();
    const issuer = new URL("/oauth", baseUrl);
    const server = await oauth.processDiscoveryResponse(
      issuer,
      await oauth.discoveryRequest(issuer, { algorithm: "oauth2", ...insecure }),
    );

    const api = new URL("/api/v1", baseUrl).href;
    const state = oauth.generateRandomState();
    const verifier = oauth.generateRandomCodeVerifier();
    const authorize = new URL(server.authorization_endpoint ?? "");
    authorize.search = new URLSearchParams({
      client_id: client.client_id,
      redirect_uri: redirectUri,
      response_type: "code",
      scope: "user.read offline_access",
      state,
      code_challenge: await oauth.calculatePKCECodeChallenge(verifier),
      code_challenge_method: "S256",
      resource: api,
    }).toString();
    await signUpAndAllow(page, authorize, user, "oauth-library");
    await page.waitForURL(`${redirectUri}?*`);

    const first = await oauth.processAuthorizationCodeResponse(
      server,
      client,
      await oauth.authorizationCodeGrantRequest(
        server,
        client,
        oauth.None(),
        oauth.validateAuthResponse(server, client, new URL(page.url()), state),
        redirectUri,
        verifier,
        options,
      ),
    );
    // The library lowercases it.
    expect(first.token_type).toBe(tokens.toLowerCase());
    const callAs = ({ access_token }: oauth.TokenEndpointResponse, as: typeof options = options) =>
      oauth.protectedResourceRequest(
        access_token,
        "GET",
        new URL(`${api}/platform/users/me`),
        undefined,
        undefined,
        as,
      );
    // The library throws a refusal that says why, and returns any other.
    const refusedWith = (answer: Promise<Response>) =>
      answer.then(
        ({ status }) => status,
        ({ status }: oauth.WWWAuthenticateChallengeError) => status,
      );
    expect(await (await callAs(first)).json()).toMatchObject({ identifier: user.email });

    const refresh = async (
      { refresh_token = "" }: oauth.TokenEndpointResponse,
      as: typeof options = options,
    ) =>
      oauth.processRefreshTokenResponse(
        server,
        client,
        await oauth.refreshTokenGrantRequest(server, client, oauth.None(), refresh_token, as),
      );
    const second = await refresh(first);
    expect(await (await callAs(second)).json()).toMatchObject({ identifier: user.email });

    if (tokens === "DPoP") {
      // Whoever copied the tokens holds another key, or none: they cannot use
      // them, and trying ends nothing.
      for (const thief of [insecure, await proving()]) {
        expect(await refusedWith(callAs(second, thief))).toBe(401);
        await expect(refresh(second, thief)).rejects.toMatchObject({ error: "invalid_grant" });
      }
      expect(await (await callAs(second)).json()).toMatchObject({ identifier: user.email });
    }

    const { refresh_token = "" } = second;
    await oauth.processRevocationResponse(
      await oauth.revocationRequest(server, client, oauth.None(), refresh_token, insecure),
    );
    expect(await refusedWith(callAs(second))).toBe(401);
    await expect(refresh(second)).rejects.toMatchObject({ error: "invalid_grant" });
  });

  test(`an MCP client signs in, calls, refreshes and is disconnected with ${tokens}`, async ({
    page,
    seed,
    zitadel,
  }) => {
    const { baseUrl } = zitadel.handle;
    const user = seed.identity();
    const signIn = new McpSignIn(tokens === "DPoP" ? await DpopSession.create() : undefined);
    const connection = () => ({
      client: new Client({ name: "mcp-client", version: "0.0.1" }),
      transport: new StreamableHTTPClientTransport(new URL("/api/v1/mcp", baseUrl), {
        authProvider: signIn,
      }),
    });

    // The endpoint's URL is all the client is given: from the refusal on, the
    // SDK finds where to sign in, and as which client.
    const refused = connection();
    await expect(refused.client.connect(refused.transport)).rejects.toThrow(UnauthorizedError);
    await signUpAndAllow(page, signIn.sentTo(), user, "mcp-client");
    await page.waitForURL(`${redirectUri}?*`);
    const callback = new URL(page.url()).searchParams;
    expect(callback.get("state")).toBe(signIn.sentTo().searchParams.get("state"));
    await refused.transport.finishAuth(callback);

    const { client, transport } = connection();
    await client.connect(transport);
    const call = () => client.callTool({ name: "getMyPlatformUser" });
    const answered = { structuredContent: { identifier: user.email } };
    expect(await call()).toMatchObject(answered);

    // The SDK renews on a 401, which an expired token gets like any other the
    // server does not take.
    const first = signIn.tokens();
    expect(first?.token_type).toBe(tokens);
    signIn.saveTokens({ token_type: tokens, ...first, access_token: "expired" });
    expect(await call()).toMatchObject(answered);
    expect(signIn.tokens()?.token_type).toBe(tokens);
    expect(signIn.tokens()?.refresh_token).not.toBe(first?.refresh_token);

    // The person ends it in the console, and the SDK sends them to sign in
    // again.
    const before = signIn.sentTo();
    await page.goto("/ui/console/account");
    await page.getByRole("button", { name: /^Revoke / }).click();
    await page.getByRole("button", { name: "Revoke access" }).click();
    await expect(page.getByText("You have not allowed any app to act for you.")).toBeVisible();
    await expect(call()).rejects.toThrow(UnauthorizedError);
    expect(signIn.tokens()).toBeUndefined();
    expect(signIn.sentTo()).not.toBe(before);
  });
}

test("the CLI logs in, calls, refreshes and logs out", async ({ page, seed, zitadel, cli }) => {
  const { baseUrl } = zitadel.handle;
  const user = seed.identity();

  const login = cli.start("login", "--server", baseUrl, "--no-open");
  const link = /^http\S+$/m;
  await expect.poll(login.output).toMatch(link);
  const [authorizationUrl = ""] = link.exec(login.output()) ?? [];
  await signUpAndAllow(page, new URL(authorizationUrl), user, "Zitadel CLI");
  expect((await login.exited).code, login.output()).toBe(0);

  const call = () => cli.start("api", "getMyPlatformUser", "--server", baseUrl, "--json").exited;
  const answered = { code: 0, envelope: { data: { identifier: user.email } } };
  expect(await call()).toMatchObject(answered);

  const first = await cli.expireAccessToken();
  expect(await call()).toMatchObject(answered);
  const second = await cli.expireAccessToken();
  expect(second.refresh_token).not.toBe(first.refresh_token);

  // Put back after the logout, the sign-in is what a thief who copied the
  // file would hold.
  const copied = await readFile(cli.credentials);
  expect(await cli.start("logout", "--server", baseUrl, "--json").exited).toMatchObject({
    code: 0,
    envelope: { data: { signed_out: true, revoked: true } },
  });
  await writeFile(cli.credentials, copied);
  expect(await call()).toMatchObject({
    code: 1,
    envelope: { code: "E_AUTH", message: `Your sign-in at ${baseUrl} ended` },
  });
});

/**
 * Opens the page a client sends the person to, signs them up, and allows the
 * client by the name the consent step gives it. What starts ticked is
 * granted: reading, and staying connected.
 */
async function signUpAndAllow(
  page: Page,
  authorizationUrl: URL,
  user: { email: string; password: string },
  clientName: string,
): Promise<void> {
  await page.goto(authorizationUrl.href);
  await registerWithPassword(page, user);
  await expect(page.getByRole("heading", { name: `Authorize ${clientName}` })).toBeVisible();
  await loginAction(page, "accept").click();
}
