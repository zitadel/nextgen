/**
 * How the SolidStart middleware writes session cookies, beyond the contract
 * every server SDK shares: SolidStart 2's response is h3 v2's, which sends
 * `errHeaders` instead of `headers` when the page answers with status 400 or
 * above, or throws, so the cookies go into both.
 */

import { applySession } from "@zitadel/api-mock";
import { it as mockIt } from "@zitadel/api-mock/vitest";
import { describe, expect } from "vitest";

import { clearSessionCheckCache } from "@zitadel/sdk-core/middleware";

import type { ZitadelSolidFetchEvent } from "../middleware";

import { createZitadelMiddleware } from "../middleware";

const PROJECT = "proj_app";
const SESSION = `zitadel_session_${PROJECT}`;
const UPSTREAM = "http://zitadel.test";

const it = mockIt.extend<{ sessionCheckCache: undefined }>({
  sessionCheckCache: [
    // biome-ignore lint/correctness/noEmptyPattern: Vitest fixture signature requires the destructuring pattern
    async ({}, use) => {
      clearSessionCheckCache();
      await use(undefined);
    },
    { auto: true },
  ],
});

describe("session cookies on h3 v2's error headers", () => {
  it("writes a copied session cookie to the headers of an error answer as well", async () => {
    applySession({ project_id: PROJECT, user_id: "u1" });
    const event: ZitadelSolidFetchEvent = {
      request: new Request("http://localhost:3000/missing", {
        headers: { cookie: "zitadel_session=tok" },
      }),
      locals: {},
      response: { headers: new Headers(), errHeaders: new Headers() },
    };

    const answer = await createZitadelMiddleware({
      url: UPSTREAM,
      projectId: PROJECT,
    }).onRequest[0]!(event);

    expect(answer).toBeUndefined();
    for (const headers of [event.response?.headers, event.response?.errHeaders]) {
      expect(headers?.getSetCookie()).toEqual([
        expect.stringMatching(new RegExp(`^${SESSION}=tok;`)),
      ]);
      expect(headers?.get("cache-control")).toBe("private, no-store");
    }
  });
});
