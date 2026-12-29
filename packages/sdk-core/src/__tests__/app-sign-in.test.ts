import { it as mockIt } from "@zitadel/api-mock/vitest";
import { HttpResponse, http } from "msw";
import { describe, expect } from "vitest";

import { createZitadel } from "../zitadel.js";

const SIGN_INS = "http://zitadel.test/api/v1/projects/proj_1/sign_ins";
const zitadel = createZitadel({ url: "http://zitadel.test", token: "secret" });
const project = { id: "proj_1" };
const origin = "https://shop.example.com";

describe("signIn", () => {
  mockIt("signs in with a password, then the second factor", async ({ server }) => {
    const sent: unknown[] = [];
    const options = { challenge: "abc" };
    server.use(
      http.post(SIGN_INS, async ({ request }) => {
        sent.push(await request.json());
        expect(request.headers.get("authorization")).toBe("Bearer secret");
        return HttpResponse.json({
          state: "in_progress",
          attempt_id: "att_1",
          actions: [{ type: "passkey", options }],
        });
      }),
      http.post(`${SIGN_INS}/att_1/verify`, async ({ request }) => {
        sent.push(await request.json());
        return HttpResponse.json({ state: "done", actions: [], session_token: "session" });
      }),
    );

    const identifier = "ada@example.com";
    const first = await zitadel.signIn(project, { origin, identifier, password: "pw" });
    expect(first).toEqual({
      done: false,
      attempt: "att_1",
      actions: [{ type: "passkey", options }],
    });

    const passkey = { id: "cred_1" };
    const next = await zitadel.signIn(project, { origin, attempt: "att_1", passkey });
    expect(next).toEqual({ done: true, sessionToken: "session" });
    expect(sent).toEqual([
      { origin, identifier, password: "pw" },
      { origin, passkey },
    ]);
  });

  mockIt("rejects a wrong password with the server's code", async ({ server }) => {
    server.use(
      http.post(SIGN_INS, () =>
        HttpResponse.json({ code: "sign_in.refused", message: "refused" }, { status: 403 }),
      ),
    );
    await expect(
      zitadel.signIn(project, { origin, identifier: "ada", password: "no" }),
    ).rejects.toMatchObject({ code: "sign_in.refused" });
  });
});
