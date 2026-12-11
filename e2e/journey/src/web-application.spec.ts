import { randomBytes } from "node:crypto";
import { createServer, type IncomingMessage, type Server, type ServerResponse } from "node:http";
import type { AddressInfo } from "node:net";

import { expect, type Page, test } from "@playwright/test";
import { identity, loginWithPassword, registerWithPassword } from "@zitadel/testing/playwright";
import * as oauth from "oauth4webapi";

import {
  type JourneyMetadata,
  journeyMetadataOrSkip,
  registrationProfile,
  requiredEnv,
  runCli,
} from "./support";

/**
 * A website with a backend signs its users in with an ordinary OAuth library
 * (#2806). `zitadel application create` declares the web application and its
 * confidential client, `variable set` stores the client secret, and `deploy`
 * ships both, turning the project's authorization server on. The backend is
 * a plain Node server that uses `oauth4webapi` alone: it sends the browser to
 * the authorization endpoint on the login app's origin, the login app signs
 * the user in with the project's flow and returns the browser to the backend's
 * callback, and the backend redeems the code with the client secret and
 * verifies the access token against the issuer's JWKS. One sign-in uses PKCE
 * and one does not; both name the same user in `sub`. The browser never sees
 * the client secret. OIDC, sign-out and claims beyond `sub` are out of scope.
 */
test.describe.configure({ mode: "serial" });
test.setTimeout(180_000);

/** The issuer and the backend are on loopback http, which `oauth4webapi` refuses unless told. */
const insecure = { [oauth.allowInsecureRequests]: true } as const;
/** The backend's own cookie, which ties a callback to the sign-in that browser started. */
const SIGN_IN_COOKIE = "backend_sign_in";

let metadata: JourneyMetadata & { localRuntimeUrl: string };
let backend: Server;
let backendOrigin: string;
let redirectUri: string;
let authorizationServer: oauth.AuthorizationServer;
let client: oauth.Client;
let clientSecret: string;
/** The sign-ins the backend started, by its cookie: what the callback checks against. */
const started = new Map<string, { state: string; codeVerifier: string | undefined }>();
/** The sign-ins the backend completed, with the claims of the access token it verified. */
const signIns: { pkce: boolean; claims: oauth.JWTAccessTokenClaims }[] = [];
/** Why the backend answered a request with an error, so a failure names it. */
const backendErrors: string[] = [];
const user = identity();

test.beforeAll(async () => {
  metadata = await journeyMetadataOrSkip();
  backend = createServer((request, response) => {
    serveBackend(request, response).catch((error: unknown) => {
      const message = error instanceof Error ? `${error.name}: ${error.message}` : String(error);
      backendErrors.push(message);
      response.writeHead(500, { "content-type": "text/plain" }).end(message);
    });
  });
  await new Promise<void>((resolve) => backend.listen(0, "localhost", resolve));
  backendOrigin = `http://localhost:${(backend.address() as AddressInfo).port}`;
  redirectUri = `${backendOrigin}/callback`;
});

test.afterAll(async () => {
  // Unset when the lane skips the spec.
  if (!backend) return;
  // The browser keeps its connections open, which close() would wait for.
  backend.closeAllConnections();
  await new Promise((resolve) => backend.close(resolve));
});

test("application create declares the web application, and deploy ships it", async () => {
  const created = (await runCli(metadata, [
    "application",
    "create",
    "--name",
    "Journey Website",
    "--preset",
    "web",
    "--redirect-uri",
    redirectUri,
    "--non-interactive",
    "--json",
  ])) as {
    data: { client: { id: string; secret_variable: string }; oauth_issuer: string };
  };
  client = { client_id: created.data.client.id };

  // The backend's configuration: the developer picks the secret and gives
  // the project and the backend the same value.
  clientSecret = randomBytes(32).toString("base64url");
  await runCli(
    metadata,
    [
      "variable",
      "set",
      created.data.client.secret_variable,
      "--secret",
      "--non-interactive",
      "--json",
    ],
    clientSecret,
  );
  await runCli(metadata, [
    "deploy",
    "-m",
    "declare the journey website",
    "--non-interactive",
    "--json",
  ]);

  // The issuer is the login app's origin (ADR 081 §5), and its RFC 8414
  // metadata is served there, through the app's proxy.
  const issuer = new URL(created.data.oauth_issuer);
  expect(issuer.origin).toBe(new URL(requiredEnv("JOURNEY_APP_URL")).origin);
  authorizationServer = await oauth.processDiscoveryResponse(
    issuer,
    await oauth.discoveryRequest(issuer, { algorithm: "oauth2", ...insecure }),
  );
});

test("a new user signs up through the login app and returns to the backend, with PKCE", async ({
  page,
}) => {
  const traffic = recordTraffic(page);

  await signInThroughLoginApp(page, true, () =>
    registerWithPassword(page, { ...user, profile: registrationProfile }),
  );

  expect(signIns).toHaveLength(1);
  expect(signIns[0]?.pkce).toBe(true);
  await expectSecretNeverReachedBrowser(page, traffic);
});

test("the user signs in again without PKCE, under the same sub", async ({ page }) => {
  const traffic = recordTraffic(page);

  await signInThroughLoginApp(page, false, () => loginWithPassword(page, user));

  expect(signIns).toHaveLength(2);
  const [first, second] = signIns;
  expect(second?.pkce).toBe(false);
  expect(second?.claims.sub).toBeTruthy();
  expect(second?.claims.sub).toBe(first?.claims.sub);
  await expectSecretNeverReachedBrowser(page, traffic);
});

/**
 * Starts a sign-in at the backend, checks the browser reaches the login app's
 * login page through the authorization endpoint on that app's origin, takes
 * the flow's steps with `authenticate`, and checks the browser comes back to
 * the backend signed in.
 */
async function signInThroughLoginApp(
  page: Page,
  pkce: boolean,
  authenticate: () => Promise<void>,
): Promise<void> {
  const authorizationEndpoint = authorizationServer.authorization_endpoint ?? "";
  const loginOrigin = new URL(authorizationEndpoint).origin;
  const authorizeRequest = page.waitForRequest((request) =>
    request.url().startsWith(`${authorizationEndpoint}?`),
  );

  await page.goto(`${backendOrigin}/sign-in?pkce=${pkce ? "1" : "0"}`);
  await authorizeRequest;
  await page.waitForURL(
    (url) =>
      url.origin === loginOrigin &&
      url.pathname === "/login" &&
      url.searchParams.has("auth_request"),
  );

  await authenticate();

  await page.waitForURL((url) => url.origin === backendOrigin, { timeout: 30_000 });
  expect(backendErrors).toEqual([]);
  await expect(page.getByRole("heading", { name: "Signed in" })).toBeVisible();
}

/**
 * The backend: `/sign-in` sends the browser to the authorization endpoint,
 * `/callback` redeems the code with the client secret and verifies the access
 * token. It is what a developer writes with `oauth4webapi` and nothing else.
 */
async function serveBackend(request: IncomingMessage, response: ServerResponse): Promise<void> {
  const url = new URL(request.url ?? "/", backendOrigin);

  if (url.pathname === "/sign-in") {
    const state = oauth.generateRandomState();
    const codeVerifier =
      url.searchParams.get("pkce") === "1" ? oauth.generateRandomCodeVerifier() : undefined;
    const id = randomBytes(16).toString("base64url");
    started.set(id, { state, codeVerifier });

    const authorize = new URL(authorizationServer.authorization_endpoint ?? "");
    authorize.searchParams.set("client_id", client.client_id);
    authorize.searchParams.set("response_type", "code");
    authorize.searchParams.set("redirect_uri", redirectUri);
    authorize.searchParams.set("state", state);
    if (codeVerifier) {
      authorize.searchParams.set(
        "code_challenge",
        await oauth.calculatePKCECodeChallenge(codeVerifier),
      );
      authorize.searchParams.set("code_challenge_method", "S256");
    }
    response
      .writeHead(303, {
        location: authorize.href,
        "set-cookie": `${SIGN_IN_COOKIE}=${id}; HttpOnly; SameSite=Lax; Path=/`,
      })
      .end();
    return;
  }

  if (url.pathname === "/callback") {
    const id = new RegExp(`(?:^|;\\s*)${SIGN_IN_COOKIE}=([^;]+)`).exec(
      request.headers.cookie ?? "",
    )?.[1];
    const signIn = id === undefined ? undefined : started.get(id);
    if (id === undefined || signIn === undefined) {
      throw new Error("the callback came without a sign-in this browser started");
    }
    started.delete(id);

    const parameters = oauth.validateAuthResponse(authorizationServer, client, url, signIn.state);
    const tokenResponse = await oauth.authorizationCodeGrantRequest(
      authorizationServer,
      client,
      oauth.ClientSecretBasic(clientSecret),
      parameters,
      redirectUri,
      signIn.codeVerifier ?? oauth.nopkce,
      insecure,
    );
    const tokens = await oauth.processAuthorizationCodeResponse(
      authorizationServer,
      client,
      tokenResponse,
    );
    // The token is for this client (ADR 082 §5), so the backend is its
    // audience. The JWKS is fetched from the issuer's metadata.
    const claims = await oauth.validateJwtAccessToken(
      authorizationServer,
      new Request(url, { headers: { authorization: `Bearer ${tokens.access_token}` } }),
      client.client_id,
      insecure,
    );
    signIns.push({ pkce: signIn.codeVerifier !== undefined, claims });

    // The backend keeps the token; the browser only learns it is signed in.
    response
      .writeHead(200, { "content-type": "text/html; charset=utf-8" })
      .end("<!doctype html><title>Journey website</title><h1>Signed in</h1>");
    return;
  }

  response.writeHead(404).end();
}

/**
 * Everything the browser sends and receives on `page`, each request and
 * response as text: the URL, the headers, and the body of a request and of a
 * document or API response. Scripts and styles are left out: the backend
 * serves none, and the login app's are its build.
 */
function recordTraffic(page: Page): Promise<string>[] {
  const recorded: Promise<string>[] = [];
  page.on("request", (request) => {
    recorded.push(
      request
        .allHeaders()
        .then((headers) => [request.url(), JSON.stringify(headers), request.postData() ?? ""])
        .then((parts) => parts.join("\n")),
    );
  });
  page.on("response", (response) => {
    const withBody = ["document", "fetch", "xhr"].includes(response.request().resourceType());
    recorded.push(
      Promise.all([
        response.allHeaders(),
        // A redirect has no body to read.
        withBody ? response.text().catch(() => "") : "",
      ]).then(([headers, body]) => [response.url(), JSON.stringify(headers), body].join("\n")),
    );
  });
  return recorded;
}

/**
 * The client secret is in none of the recorded traffic and in none of the
 * browser's cookies, neither as itself nor as the Basic credential the backend
 * sends it in.
 */
async function expectSecretNeverReachedBrowser(
  page: Page,
  traffic: Promise<string>[],
): Promise<void> {
  // What `oauth.ClientSecretBasic` puts in the authorization header.
  const basicCredential = Buffer.from(
    `${encodeURIComponent(client.client_id)}:${encodeURIComponent(clientSecret)}`,
  ).toString("base64");
  const leaks = (text: string) => text.includes(clientSecret) || text.includes(basicCredential);
  const recorded = await Promise.all(traffic);
  expect(recorded.length).toBeGreaterThan(0);
  expect(recorded.filter(leaks)).toEqual([]);
  const cookies = await page.context().cookies();
  expect(cookies.filter((cookie) => leaks(cookie.value))).toEqual([]);
}
