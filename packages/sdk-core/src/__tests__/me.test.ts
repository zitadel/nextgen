import type { GetMyUser200 } from "@zitadel/api/generated/model";
import { it as mockIt } from "@zitadel/api-mock/vitest";
import { HttpResponse, http } from "msw";
import { describe, expect, expectTypeOf, it } from "vitest";

import type {
  ZitadelResourceOptions,
  ZitadelResourceSnapshots,
} from "../hooks/resource-binding.js";
import type { ZitadelAuthResult } from "../middleware.js";

import { createMe, type ZitadelMe } from "../me.js";

const BACKEND = "http://zitadel.test";

const PROJECT = "proj_me";

const OPAQUE_TOKEN = "header.key.iv.ciphertext.tag";

const JWT_TOKEN = [
  Buffer.from(JSON.stringify({ alg: "RS256", typ: "JWT" })).toString("base64url"),
  Buffer.from(JSON.stringify({ sub: "user_ada" })).toString("base64url"),
  "signature",
].join(".");

const PROFILE: GetMyUser200 = {
  id: "user_ada",
  schema: "schema_person",
  attributes: { name: "Ada Lovelace" },
  metadata: {
    created_at: "2026-01-01T00:00:00Z",
    updated_at: "2026-01-01T00:00:00Z",
    status: "active",
  },
  display: "Ada Lovelace",
};

const CONNECTION = { url: BACKEND, projectId: PROJECT };

const SIGNED_OUT: ZitadelAuthResult = { isAuthenticated: false, session: null };

const METHODS: readonly (readonly [keyof ZitadelMe, string])[] = [
  ["profile", `/api/v1/projects/${PROJECT}/users/me`],
  ["userSchema", `/api/v1/projects/${PROJECT}/users/me/schema`],
  ["sessionDetails", `/api/v1/projects/${PROJECT}/sessions/me`],
  ["sessions", `/api/v1/projects/${PROJECT}/users/me/sessions`],
  ["passkeys", `/api/v1/projects/${PROJECT}/users/me/passkeys`],
  ["identityLinks", `/api/v1/projects/${PROJECT}/users/me/identity_links`],
  ["consents", `/api/v1/projects/${PROJECT}/users/me/consents`],
  ["passwordState", `/api/v1/projects/${PROJECT}/users/me/password`],
  ["accessTokens", "/api/v1/platform/me/personal_access_tokens"],
  ["teams", `/api/v1/projects/${PROJECT}/users/me/teams`],
  ["projects", "/api/v1/platform/me/projects"],
];

/**
 * Returns the auth result of a request signed in with `token`.
 *
 * @param token - The session token of the request.
 * @returns The signed-in auth result.
 */
function signedIn(token: string): ZitadelAuthResult {
  return {
    isAuthenticated: true,
    session: {
      userId: "user_ada",
      identifier: null,
      identifierProperty: null,
      display: null,
      token,
    },
  };
}

/**
 * `it` with the backend answering every self read with a body that names its path, the profile
 * read with {@link PROFILE}, and every request the backend saw.
 */
/**
 * Returns the project a request's path names.
 *
 * @param request - The request the backend saw.
 * @returns The project ID in its path, or `null` for a platform path.
 */
function projectIn(request: Request): string | null {
  return /^\/api\/v1\/projects\/([^/]+)\//.exec(new URL(request.url).pathname)?.[1] ?? null;
}

const withBackend = mockIt.extend<{ requests: Request[] }>({
  requests: [
    async ({ server }, use) => {
      const requests: Request[] = [];
      server.use(
        http.get(`${BACKEND}/api/v1/projects/:project/users/me`, ({ request }) => {
          requests.push(request);
          return HttpResponse.json(PROFILE);
        }),
        http.get(`${BACKEND}/api/v1/*`, ({ request }) => {
          requests.push(request);
          return HttpResponse.json({ path: new URL(request.url).pathname });
        }),
      );
      await use(requests);
    },
    { auto: true },
  ],
});

describe("createMe()", () => {
  it("answers null when nobody is signed in", () => {
    expect(createMe(SIGNED_OUT, CONNECTION)).toBeNull();
  });

  it("answers null when the middleware left no connection", () => {
    expect(createMe(signedIn(OPAQUE_TOKEN), undefined)).toBeNull();
  });

  it("answers null when no project is configured", () => {
    expect(createMe(signedIn(OPAQUE_TOKEN), { url: BACKEND, projectId: undefined })).toBeNull();
  });

  withBackend("resolves a read with the data the backend answers", async () => {
    const me = createMe(signedIn(OPAQUE_TOKEN), CONNECTION);

    await expect(me?.profile()).resolves.toEqual(PROFILE);
  });

  withBackend.for(METHODS)("reads %s from %s", async ([method, path], { requests }) => {
    const me = createMe(signedIn(OPAQUE_TOKEN), CONNECTION);

    await me?.[method]();

    expect(requests.map((request) => new URL(request.url).pathname)).toEqual([path]);
  });

  withBackend("sends an opaque token as the server's session cookie", async ({ requests }) => {
    const me = createMe(signedIn(OPAQUE_TOKEN), CONNECTION);

    await me?.profile();

    expect(requests.map((request) => request.headers.get("cookie"))).toEqual([
      `__Host-zitadel_session=${OPAQUE_TOKEN}`,
    ]);
  });

  withBackend("sends a JWT as the bearer token", async ({ requests }) => {
    const me = createMe(signedIn(JWT_TOKEN), CONNECTION);

    await me?.profile();

    expect(requests.map((request) => request.headers.get("authorization"))).toEqual([
      `Bearer ${JWT_TOKEN}`,
    ]);
  });

  withBackend("names the project on a read that takes one", async ({ requests }) => {
    const me = createMe(signedIn(OPAQUE_TOKEN), CONNECTION);

    await me?.profile();

    expect(requests.map((request) => projectIn(request))).toEqual([PROJECT]);
  });

  withBackend("sends a project the options name as given", async ({ requests }) => {
    const me = createMe(signedIn(OPAQUE_TOKEN), CONNECTION);

    await me?.profile({ project_id: "proj_named" });

    expect(requests.map((request) => projectIn(request))).toEqual(["proj_named"]);
  });

  withBackend(
    "names the project when the options set project_id to undefined",
    async ({ requests }) => {
      const me = createMe(signedIn(OPAQUE_TOKEN), CONNECTION);

      await me?.profile({ project_id: undefined });

      expect(requests.map((request) => projectIn(request))).toEqual([PROJECT]);
    },
  );

  withBackend("rejects when the backend refuses the session", async ({ server }) => {
    server.use(
      http.get(`${BACKEND}/api/v1/projects/:project/users/me`, () => {
        return HttpResponse.json({ code: "auth.unauthorized" }, { status: 401 });
      }),
    );
    const me = createMe(signedIn(OPAQUE_TOKEN), CONNECTION);

    await expect(me?.profile()).rejects.toMatchObject({ status: 401 });
  });

  it("takes the options of each browser hook", () => {
    expectTypeOf<Parameters<ZitadelMe["profile"]>[0]>().toEqualTypeOf<
      ZitadelResourceOptions["myProfile"]
    >();
    expectTypeOf<Parameters<ZitadelMe["userSchema"]>[0]>().toEqualTypeOf<
      ZitadelResourceOptions["myUserSchema"]
    >();
    expectTypeOf<Parameters<ZitadelMe["sessionDetails"]>[0]>().toEqualTypeOf<
      ZitadelResourceOptions["mySessionDetails"]
    >();
    expectTypeOf<Parameters<ZitadelMe["sessions"]>[0]>().toEqualTypeOf<
      ZitadelResourceOptions["mySessions"]
    >();
    expectTypeOf<Parameters<ZitadelMe["passkeys"]>[0]>().toEqualTypeOf<
      ZitadelResourceOptions["myPasskeys"]
    >();
    expectTypeOf<Parameters<ZitadelMe["identityLinks"]>[0]>().toEqualTypeOf<
      ZitadelResourceOptions["myIdentityLinks"]
    >();
    expectTypeOf<Parameters<ZitadelMe["consents"]>[0]>().toEqualTypeOf<
      ZitadelResourceOptions["myConsents"]
    >();
    expectTypeOf<Parameters<ZitadelMe["passwordState"]>[0]>().toEqualTypeOf<
      ZitadelResourceOptions["myPasswordState"]
    >();
    expectTypeOf<Parameters<ZitadelMe["accessTokens"]>[0]>().toEqualTypeOf<
      ZitadelResourceOptions["myAccessTokens"]
    >();
    expectTypeOf<Parameters<ZitadelMe["teams"]>[0]>().toEqualTypeOf<
      ZitadelResourceOptions["myTeams"]
    >();
    expectTypeOf<Parameters<ZitadelMe["projects"]>[0]>().toEqualTypeOf<
      ZitadelResourceOptions["myProjects"]
    >();
  });

  it("resolves with the data of each browser hook", () => {
    expectTypeOf<Awaited<ReturnType<ZitadelMe["profile"]>>>().toEqualTypeOf<
      NonNullable<ZitadelResourceSnapshots["myProfile"]["data"]>
    >();
    expectTypeOf<Awaited<ReturnType<ZitadelMe["userSchema"]>>>().toEqualTypeOf<
      NonNullable<ZitadelResourceSnapshots["myUserSchema"]["data"]>
    >();
    expectTypeOf<Awaited<ReturnType<ZitadelMe["sessionDetails"]>>>().toEqualTypeOf<
      NonNullable<ZitadelResourceSnapshots["mySessionDetails"]["data"]>
    >();
    expectTypeOf<Awaited<ReturnType<ZitadelMe["sessions"]>>>().toEqualTypeOf<
      NonNullable<ZitadelResourceSnapshots["mySessions"]["data"]>
    >();
    expectTypeOf<Awaited<ReturnType<ZitadelMe["passkeys"]>>>().toEqualTypeOf<
      NonNullable<ZitadelResourceSnapshots["myPasskeys"]["data"]>
    >();
    expectTypeOf<Awaited<ReturnType<ZitadelMe["identityLinks"]>>>().toEqualTypeOf<
      NonNullable<ZitadelResourceSnapshots["myIdentityLinks"]["data"]>
    >();
    expectTypeOf<Awaited<ReturnType<ZitadelMe["consents"]>>>().toEqualTypeOf<
      NonNullable<ZitadelResourceSnapshots["myConsents"]["data"]>
    >();
    expectTypeOf<Awaited<ReturnType<ZitadelMe["passwordState"]>>>().toEqualTypeOf<
      NonNullable<ZitadelResourceSnapshots["myPasswordState"]["data"]>
    >();
    expectTypeOf<Awaited<ReturnType<ZitadelMe["accessTokens"]>>>().toEqualTypeOf<
      NonNullable<ZitadelResourceSnapshots["myAccessTokens"]["data"]>
    >();
    expectTypeOf<Awaited<ReturnType<ZitadelMe["teams"]>>>().toEqualTypeOf<
      NonNullable<ZitadelResourceSnapshots["myTeams"]["data"]>
    >();
    expectTypeOf<Awaited<ReturnType<ZitadelMe["projects"]>>>().toEqualTypeOf<
      NonNullable<ZitadelResourceSnapshots["myProjects"]["data"]>
    >();
  });
});
