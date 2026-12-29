import { createServer, type Server } from "node:http";
import type { AddressInfo } from "node:net";

import { afterEach, describe, expect, it } from "vitest";

import { walkFlow } from "../../../src/flow/walk";
import type { IdpDouble } from "../../../src/idp";
import { Person, type JourneyIntent } from "../../../src/login";

const origin = "http://localhost:3000";
const running: Server[] = [];

afterEach(async () => {
  await Promise.all(
    running.splice(0).map((server) => new Promise((closed) => server.close(closed))),
  );
});

interface Asked {
  path: string;
  method: string;
  body: Record<string, unknown>;
}

const step = (name: string, more: object = {}) => ({
  id: "flow_1",
  step: { name, fields: [], actions: [], gates: {}, ...more },
});

/** A server that answers a flow with what `script` says. */
async function serve(script: (asked: Asked) => object) {
  const requests: Asked[] = [];
  const server = createServer(async (request, response) => {
    let text = "";
    for await (const chunk of request) {
      text += chunk;
    }
    const asked = {
      path: request.url ?? "",
      method: request.method ?? "",
      body: text ? JSON.parse(text) : {},
    };
    requests.push(asked);
    const said = script(asked) as { status?: number; location?: string };
    response.writeHead(said.status ?? 200, {
      "content-type": "application/json",
      ...(said.location ? { location: said.location } : {}),
    });
    response.end(JSON.stringify(said));
  });
  await new Promise<void>((listening) => server.listen(0, "127.0.0.1", listening));
  running.push(server);
  const baseUrl = `http://127.0.0.1:${(server.address() as AddressInfo).port}`;
  const target = { baseUrl, projectId: "proj_1", projectSecret: "sec_1", origin };
  const idp = { enqueue: () => undefined } as unknown as IdpDouble;
  return {
    baseUrl,
    requests,
    walk: (intent: JourneyIntent) =>
      walkFlow(target, new Person("someone", origin), intent, { properties: new Map() }, idp),
  };
}

describe("walkFlow", () => {
  it.each([
    ["error.user_not_found", undefined],
    ["error.sso_creation_disabled", undefined],
    ["error.unmet_authentication_requirements", undefined],
    ["error.user_already_exists", true],
    ["error.unique_violation", true],
  ])("tells a refusal of the person from one of what they typed: %s", async (error, unsaid) => {
    const server = await serve(() => step("register", { error }));

    const result = await server.walk({ purpose: "register" });

    expect(result).toMatchObject({ ok: false, stopped: "refused" });
    expect(result.inconclusive).toBe(unsaid);
  });

  it("takes a server that has had enough requests for broken, not for a refusal", async () => {
    const server = await serve(() => ({ status: 429, code: "rate_limited" }));

    expect(await server.walk({ purpose: "register" })).toMatchObject({
      ok: false,
      stopped: "broken",
    });
  });

  it("signs in at the provider once more when a new passkey needs that first", async () => {
    let trips = 0;
    const server = await serve(({ path, method, body }) => {
      const redirect = step("sso-redirect", { redirect_url: `${server.baseUrl}/authorize` });
      if (path.startsWith("/authorize")) {
        return { status: 302, location: `${origin}/__nextgen/idp/google/callback?code=c&state=s` };
      }
      if (path.startsWith("/idp/google/callback")) {
        trips += 1;
        return { status: 302, location: `${origin}/login` };
      }
      if (body.action === "sso") {
        return redirect;
      }
      if (body.action === "add") {
        // The first trip was too long ago for the server's taste.
        return trips < 2 && body.return_target
          ? redirect
          : step(
              "passkey",
              trips < 2
                ? { error: "error.unmet_authentication_requirements" }
                : { complete: "done" },
            );
      }
      return method === "GET"
        ? step("passkey", { actions: [{ name: "add", kind: "passkey_register" }] })
        : step("login", { sso_providers: [{ id: "google", name: "Google" }] });
    });

    const result = await server.walk({
      purpose: "login",
      sso: { slug: "google", claims: { sub: "ada" } },
    });

    expect(trips).toBe(2);
    expect(result.trail).toEqual([
      "login → sign in with google",
      "passkey → add",
      "passkey → sign in with google again",
      "passkey → add",
    ]);
    const target = server.requests.find(({ body }) => body.action === "add")?.body.return_target;
    expect(target).toBe(`${origin}/login?flow=flow_1`);
  });
});
