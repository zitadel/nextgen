/**
 * The `getMe` contract: the cases every meta-framework SDK's server read of the signed-in user's own
 * data runs, written once against {@link GetMeAdapter}. Each SDK's `me.test.ts` supplies the
 * adapter, the glue between a case and its framework, and calls {@link describeGetMe}.
 */

import type { ZitadelMe } from "@zitadel/sdk-core/me";

import { applySession } from "@zitadel/api-mock";
import { it as mockIt } from "@zitadel/api-mock/vitest";
import { HttpResponse, http } from "msw";
import { describe, expect } from "vitest";

/**
 * The backend every case's middleware and reads talk to.
 */
const BACKEND = "http://zitadel.test";

/**
 * The project the app under test signs its users in to.
 */
const PROJECT = "proj_me";

/**
 * The profile the backend answers for the signed-in user.
 */
const PROFILE: Awaited<ReturnType<ZitadelMe["profile"]>> = {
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

/**
 * One request a case asks the SDK to serve.
 */
export interface GetMeRequest {
  /**
   * The backend URL to pass to the SDK's middleware.
   */
  readonly url: string;
  /**
   * The project to pass to the SDK's middleware.
   */
  readonly projectId: string;
  /**
   * The opaque session token the request carries in this project's session cookie, or `null` for
   * a request without a session.
   */
  readonly token: string | null;
}

/**
 * The glue between the cases and one SDK.
 */
export interface GetMeAdapter {
  /**
   * Serves one request through the SDK's middleware, as the framework does, and returns what the
   * SDK's `getMe` answers inside it.
   *
   * @param request - The backend, the project and the session of the request.
   * @returns What `getMe` resolved with.
   */
  readonly readMe: (request: GetMeRequest) => Promise<ZitadelMe | null>;
}

/**
 * `it` with the backend answering the session check for a signed-in user of {@link PROJECT}, the
 * profile read with {@link PROFILE}, a fresh session token, and every profile read the backend saw.
 */
const signedIn = mockIt.extend<{ token: string; reads: Request[] }>({
  token: [
    // biome-ignore lint/correctness/noEmptyPattern: Vitest fixture signature requires the destructuring pattern
    async ({}, use) => {
      applySession({ project_id: PROJECT, user_id: "user_ada" });
      await use(`header.key.iv.${crypto.randomUUID()}.tag`);
    },
    { auto: true },
  ],
  reads: [
    async ({ server }, use) => {
      const reads: Request[] = [];
      server.use(
        http.get(`${BACKEND}/api/v1/projects/${PROJECT}/users/me`, ({ request }) => {
          reads.push(request);
          return HttpResponse.json(PROFILE);
        }),
      );
      await use(reads);
    },
    { auto: true },
  ],
});

/**
 * Runs the `getMe` contract against one SDK.
 *
 * @param adapter - The SDK's glue.
 */
export function describeGetMe(adapter: GetMeAdapter): void {
  describe("getMe()", () => {
    signedIn("resolves null when the request has no session", async () => {
      const me = await adapter.readMe({ url: BACKEND, projectId: PROJECT, token: null });

      expect(me).toBeNull();
    });

    signedIn("reads the signed-in user's data", async ({ token }) => {
      const me = await adapter.readMe({ url: BACKEND, projectId: PROJECT, token });

      await expect(me?.profile()).resolves.toEqual(PROFILE);
    });

    signedIn("sends the session of the request", async ({ token, reads }) => {
      const me = await adapter.readMe({ url: BACKEND, projectId: PROJECT, token });

      await me?.profile();

      expect(reads.map((read) => read.headers.get("cookie"))).toEqual([
        `__Host-zitadel_session=${token}`,
      ]);
    });

    signedIn("rejects when the backend refuses the read", async ({ server, token }) => {
      server.use(
        http.get(`${BACKEND}/api/v1/projects/${PROJECT}/users/me`, () => {
          return HttpResponse.json({ code: "auth.unauthorized" }, { status: 401 });
        }),
      );
      const me = await adapter.readMe({ url: BACKEND, projectId: PROJECT, token });

      await expect(me?.profile()).rejects.toMatchObject({ status: 401 });
    });
  });
}
