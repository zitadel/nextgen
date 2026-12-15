import { mkdtemp, rm, stat } from "node:fs/promises";
import { get } from "node:http";
import { tmpdir } from "node:os";
import { join } from "node:path";

import { HttpResponse, http } from "msw";
import { setupServer } from "msw/node";
import { afterAll, afterEach, beforeAll, describe, expect, it, onTestFinished } from "vitest";

import { ZitadelError } from "@/lib/errors";
import { cliClientId, SignIn } from "@/lib/sign-in";

/** The server the CLI signs in to. */
const SERVER = "https://api.zitadel.example";

/** Its platform issuer, as the MCP endpoint's metadata names it. */
const ISSUER = `${SERVER}/oauth`;

/** The access token the mock's token endpoint answers, with `sub` user_1. */
const ACCESS_TOKEN = `x.${Buffer.from(JSON.stringify({ sub: "user_1" })).toString("base64url")}.y`;

/** What the token endpoint received, in order. */
const tokenRequests: URLSearchParams[] = [];

/** What the revocation endpoint received, in order. */
const revocations: URLSearchParams[] = [];

/** How the mock's issuer behaves; each test sets what it needs. */
const issuer = {
  revocationEndpoint: false,
  refused: undefined as string | undefined,
  answeredIss: ISSUER as string | undefined,
  expiresIn: 300,
};

const server = setupServer(
  http.get(`${SERVER}/.well-known/oauth-protected-resource/api/v1/mcp`, () => {
    return HttpResponse.json({
      resource: `${SERVER}/api/v1/mcp`,
      authorization_servers: [ISSUER],
      scopes_supported: ["project.read", "personal_access_token.create"],
    });
  }),
  http.get(`${SERVER}/.well-known/oauth-authorization-server/oauth`, () => {
    return HttpResponse.json({
      issuer: ISSUER,
      authorization_endpoint: `${ISSUER}/authorize`,
      token_endpoint: `${ISSUER}/token`,
      ...(issuer.revocationEndpoint ? { revocation_endpoint: `${ISSUER}/revoke` } : {}),
      code_challenge_methods_supported: ["S256"],
      authorization_response_iss_parameter_supported: true,
    });
  }),
  http.post(`${ISSUER}/token`, async ({ request }) => {
    const form = new URLSearchParams(await request.text());
    tokenRequests.push(form);
    if (issuer.refused !== undefined) {
      return HttpResponse.json({ error: issuer.refused }, { status: 400 });
    }
    return HttpResponse.json({
      access_token: ACCESS_TOKEN,
      token_type: "Bearer",
      expires_in: issuer.expiresIn,
      refresh_token: `refresh_${tokenRequests.length}`,
      scope: "project.read personal_access_token.create offline_access",
    });
  }),
  http.post(`${ISSUER}/revoke`, async ({ request }) => {
    revocations.push(new URLSearchParams(await request.text()));
    return new HttpResponse(null, { status: 200 });
  }),
);

beforeAll(() => {
  server.listen({ onUnhandledRequest: "bypass" });
});
afterEach(() => {
  tokenRequests.splice(0);
  revocations.splice(0);
  Object.assign(issuer, {
    revocationEndpoint: false,
    refused: undefined,
    answeredIss: ISSUER,
    expiresIn: 300,
  });
});
afterAll(() => {
  server.close();
});

/**
 * A run of the CLI with its own config directory, removed after the test.
 *
 * @returns The run's environment and signal.
 */
async function aRun(): Promise<{ env: NodeJS.ProcessEnv; signal: AbortSignal; dir: string }> {
  const dir = await mkdtemp(join(tmpdir(), "zitadel-sign-in-"));
  onTestFinished(() => rm(dir, { recursive: true, force: true }));
  return { env: { XDG_CONFIG_HOME: dir }, signal: new AbortController().signal, dir };
}

/**
 * The person's browser: it reads the authorization URL and returns to the
 * loopback as the server would after the person consented, keeping what it
 * was sent for the test to read.
 */
function aBrowser(): { present: (url: string) => Promise<void>; sent: URL[] } {
  const sent: URL[] = [];
  return {
    sent,
    present: async (url) => {
      const authorization = new URL(url);
      sent.push(authorization);
      const back = new URL(authorization.searchParams.get("redirect_uri") ?? "");
      back.searchParams.set("code", "code_1");
      back.searchParams.set("state", authorization.searchParams.get("state") ?? "");
      if (issuer.answeredIss !== undefined) {
        back.searchParams.set("iss", issuer.answeredIss);
      }
      await new Promise<void>((resolve, reject) => {
        get(back, (response) => {
          response.resume();
          response.on("end", resolve);
        }).on("error", reject);
      });
    },
  };
}

describe("cliClientId", () => {
  it.each([
    [ISSUER, `${ISSUER}/cli-client.json`],
    [`${ISSUER}/`, `${ISSUER}/cli-client.json`],
    ["http://localhost:8080/oauth", "http://localhost:8080/oauth/cli-client.json"],
  ])("names the document the issuer %s serves", (given, expected) => {
    expect(cliClientId(given)).toBe(expected);
  });
});

describe("SignIn.start", () => {
  it("asks the platform issuer as the CLI's client, with PKCE and the API as the resource", async () => {
    const run = await aRun();
    const browser = aBrowser();

    await SignIn.at(SERVER, run).start(browser.present, 5_000);

    expect(Object.fromEntries(browser.sent[0]?.searchParams ?? [])).toMatchObject({
      client_id: `${ISSUER}/cli-client.json`,
      response_type: "code",
      code_challenge_method: "S256",
      resource: `${SERVER}/api/v1`,
      scope: "project.read personal_access_token.create offline_access",
    });
  });

  it("redeems the code with the verifier its challenge was made from", async () => {
    const run = await aRun();
    const browser = aBrowser();

    await SignIn.at(SERVER, run).start(browser.present, 5_000);

    const challenge = browser.sent[0]?.searchParams.get("code_challenge");
    const verifier = tokenRequests[0]?.get("code_verifier") ?? "";
    const digest = Buffer.from(
      await crypto.subtle.digest("SHA-256", new TextEncoder().encode(verifier)),
    );
    expect(digest.toString("base64url")).toBe(challenge);
  });

  it("keeps the sign-in where only its owner reads it", async () => {
    const run = await aRun();
    const signIn = SignIn.at(SERVER, run);

    await signIn.start(aBrowser().present, 5_000);

    expect((await stat(signIn.location)).mode & 0o777).toBe(0o600);
  });

  it("keeps who signed in and what they granted", async () => {
    const run = await aRun();

    const stored = await SignIn.at(SERVER, run).start(aBrowser().present, 5_000);

    expect(stored).toMatchObject({
      issuer: ISSUER,
      client_id: `${ISSUER}/cli-client.json`,
      user_id: "user_1",
      refresh_token: "refresh_1",
      scopes: ["project.read", "personal_access_token.create", "offline_access"],
    });
  });

  it.each([
    ["from another issuer", "https://elsewhere.example/oauth"],
    ["without naming its issuer", undefined],
  ])("refuses an answer %s, and redeems nothing", async (_, answeredIss) => {
    const run = await aRun();
    issuer.answeredIss = answeredIss;

    const failed = SignIn.at(SERVER, run).start(aBrowser().present, 5_000);

    await expect(failed).rejects.toBeInstanceOf(ZitadelError);
    expect(tokenRequests).toEqual([]);
  });

  it("stops waiting for a browser that never answers", async () => {
    const run = await aRun();

    const failed = SignIn.at(SERVER, run).start(async () => {}, 50);

    await expect(failed).rejects.toMatchObject({ code: "E_AUTH" });
  });
});

describe("SignIn.accessToken", () => {
  it("answers nothing where nobody signed in", async () => {
    const run = await aRun();

    const token = await SignIn.at(SERVER, run).accessToken();

    expect(token).toBeUndefined();
  });

  it("answers the stored token while it lives, without asking the server", async () => {
    const run = await aRun();
    await SignIn.at(SERVER, run).start(aBrowser().present, 5_000);
    tokenRequests.splice(0);

    const token = await SignIn.at(SERVER, run).accessToken();

    expect([token, tokenRequests]).toEqual([ACCESS_TOKEN, []]);
  });
});

describe("SignIn.accessToken with an expired token", () => {
  it("refreshes it, and keeps the rotated refresh token", async () => {
    const run = await aRun();
    issuer.expiresIn = 0;
    await SignIn.at(SERVER, run).start(aBrowser().present, 5_000);
    issuer.expiresIn = 300;

    await SignIn.at(SERVER, run).accessToken();

    expect([
      tokenRequests[1]?.get("refresh_token"),
      (await SignIn.at(SERVER, run).stored())?.refresh_token,
    ]).toEqual(["refresh_1", "refresh_2"]);
  });

  it("forgets a sign-in whose grant the server ended", async () => {
    const run = await aRun();
    issuer.expiresIn = 0;
    await SignIn.at(SERVER, run).start(aBrowser().present, 5_000);
    issuer.refused = "invalid_grant";

    const failed = SignIn.at(SERVER, run).accessToken();

    await expect(failed).rejects.toMatchObject({ code: "E_AUTH" });
    expect(await SignIn.at(SERVER, run).stored()).toBeUndefined();
  });
});

describe("SignIn.forget", () => {
  it("forgets the sign-in", async () => {
    const run = await aRun();
    const signIn = SignIn.at(SERVER, run);
    await signIn.start(aBrowser().present, 5_000);

    await signIn.forget();

    expect(await signIn.stored()).toBeUndefined();
  });

  it("revokes the refresh token where the server publishes a revocation endpoint", async () => {
    const run = await aRun();
    issuer.revocationEndpoint = true;
    const signIn = SignIn.at(SERVER, run);
    await signIn.start(aBrowser().present, 5_000);

    const { revoked } = await signIn.forget();

    expect([revoked, revocations[0]?.get("token")]).toEqual([true, "refresh_1"]);
  });

  it("revokes nothing where the server publishes no revocation endpoint", async () => {
    const run = await aRun();
    const signIn = SignIn.at(SERVER, run);
    await signIn.start(aBrowser().present, 5_000);

    const { revoked } = await signIn.forget();

    expect([revoked, revocations]).toEqual([false, []]);
  });
});
