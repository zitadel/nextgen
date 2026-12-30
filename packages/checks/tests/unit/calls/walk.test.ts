import { createServer, type IncomingMessage, type Server } from "node:http";
import type { AddressInfo } from "node:net";

import { afterEach, describe, expect, it } from "vitest";

import { SignInCalls } from "../../../src/calls/driver";
import { walkCalls } from "../../../src/calls/walk";
import type { IdpDouble } from "../../../src/idp";
import { Person, type JourneyIntent, type UserFacts } from "../../../src/login";

const origin = "http://localhost:3000";

const facts: UserFacts = {
  properties: new Map([
    ["email", { type: "string", format: "email" }],
    ["address.city", { type: "string" }],
  ]),
  required: new Set(["email"]),
  identifier: "email",
  userType: "human-user",
  passwordLength: { min: 12, max: 16 },
  connections: [],
};

const session = {
  user_id: "user_1",
  factors: [{ method: "password" }, { method: "passkey", payload: { user_verified: true } }],
};
const done = { attempt_id: "att_1", state: "done", actions: [], session };
const asks = (...actions: object[]) => ({ attempt_id: "att_1", state: "in_progress", actions });
/** A password from somebody the server does not know yet: it asks for any login name. */
const password = { type: "password", identifier: { name: "identifier", type: "text" } };

interface Asked {
  path: string;
  body: Record<string, unknown>;
  headers: IncomingMessage["headers"];
}
/** What the server says to one request: an answer, or a refusal with its status. */
type Said = object | { status: number; code?: string; message?: string; location?: string };

/** What a browser needs to create a passkey. */
const created = {
  challenge: "Y2hhbGxlbmdl",
  rp: { id: "localhost", name: "Shop" },
  user: { id: "dXNlcg", name: "someone", displayName: "Someone" },
  pubKeyCredParams: [{ type: "public-key", alg: -7 }],
};

const running: Server[] = [];

afterEach(async () => {
  await Promise.all(
    running.splice(0).map((server) => new Promise((closed) => server.close(closed))),
  );
});

/** A server that answers the calls with what `script` says, and remembers what it was asked. */
async function serve(script: (asked: Asked, count: number) => Said) {
  const requests: Asked[] = [];
  const server = createServer(async (request, response) => {
    let text = "";
    for await (const chunk of request) {
      text += chunk;
    }
    const asked = {
      path: request.url ?? "",
      body: text ? JSON.parse(text) : {},
      headers: request.headers,
    };
    requests.push(asked);
    const said = script(asked, requests.length) as { status?: number; location?: string };
    response.writeHead(said.status ?? 200, {
      "content-type": "application/json",
      ...(said.location ? { location: said.location } : {}),
    });
    response.end(JSON.stringify(said));
  });
  await new Promise<void>((listening) => server.listen(0, "127.0.0.1", listening));
  running.push(server);
  const baseUrl = `http://127.0.0.1:${(server.address() as AddressInfo).port}`;
  const calls = new SignInCalls({ baseUrl, projectId: "proj_1", projectSecret: "sec_1", origin });
  const queued: unknown[][] = [];
  const idp = { enqueue: (...queue: unknown[]) => queued.push(queue) } as unknown as IdpDouble;
  return {
    requests,
    queued,
    walk: (person: Person, intent: JourneyIntent) => walkCalls(calls, person, intent, facts, idp),
  };
}

const passwordOf = (person: Person, autocomplete = "current-password") =>
  person.valueFor({ name: "password", type: "password", autocomplete });

/** Somebody who chose a password when they signed up. */
function withPassword(): Person {
  const person = new Person("someone", origin);
  passwordOf(person, "new-password");
  return person;
}

const wrong = { status: 403, code: "sign_in.refused", message: "Wrong credentials" };

describe("walkCalls", () => {
  it("signs somebody in with what they hold, with the project secret and for the app's origin", async () => {
    const server = await serve(({ path }) =>
      path.endsWith("/verify") ? done : asks(password, { type: "passkey" }),
    );
    const person = withPassword();

    const result = await server.walk(person, { purpose: "login" });

    expect(result).toMatchObject({
      ok: true,
      signedIn: true,
      userId: "user_1",
      trail: ["sign-in → password"],
      factors: [{ method: "password" }, { method: "passkey", userVerified: true }],
    });
    expect(server.requests.map(({ path }) => path)).toEqual([
      "/api/v1/projects/proj_1/sign_ins",
      "/api/v1/projects/proj_1/sign_ins/att_1/verify",
    ]);
    // The server offers what a page says it can show, and the walk shows it all.
    expect(server.requests[0]?.body).toEqual({
      origin,
      can: ["password", "passkey", "passkey_register", "redirect", "collect"],
    });
    expect(server.requests[1]).toMatchObject({
      headers: { authorization: "Bearer sec_1" },
      body: { origin, identifier: person.email, password: passwordOf(person) },
    });
  });

  it("types the login name only where the server asks for it", async () => {
    const server = await serve(({ path, body }) =>
      body.password && !body.identifier
        ? done
        : path.endsWith("/verify")
          ? asks({ type: "password" })
          : asks({ type: "passkey", options: { challenge: "Y2hhbGxlbmdl", rpId: "localhost" } }),
    );
    const person = withPassword();
    person.authenticator.create(created);

    const result = await server.walk(person, { purpose: "login" });

    expect(result).toMatchObject({
      ok: true,
      trail: ["sign-in → use passkey", "second factor → password"],
    });
  });

  it("asks a new person for what the answer lists, and sends a dotted name as a level", async () => {
    const server = await serve(({ body }) =>
      body.password
        ? done
        : {
            ...asks({ type: "password", password_length: { min: 20, max: 72 } }),
            fields: [
              { name: "email", type: "email", required: true },
              { name: "address.city", type: "text" },
            ],
          },
    );
    const person = new Person("someone", origin);

    const result = await server.walk(person, { purpose: "register" });

    expect(result).toMatchObject({ ok: true, enrolled: ["password"] });
    expect([...result.asked.keys()]).toEqual(["email", "address.city", "password"]);
    const { schema, attempt_id, attributes, password } = server.requests[1]?.body ?? {};
    expect({ schema, attempt_id }).toEqual({ schema: "human-user", attempt_id: "att_1" });
    expect(attributes).toEqual({ email: person.email, address: { city: expect.any(String) } });
    expect(String(password).length).toBeGreaterThanOrEqual(20);
  });

  it("signs somebody up with the passkey they came for, and types no password", async () => {
    const server = await serve(({ body }) =>
      body.attributes
        ? asks({ type: "passkey_register", options: created })
        : body.passkey
          ? done
          : asks({ type: "password" }, { type: "passkey_register" }),
    );
    const person = new Person("someone", origin);

    const result = await server.walk(person, { purpose: "register", by: "passkey" });

    expect(result).toMatchObject({
      ok: true,
      enrolled: ["passkey"],
      trail: ["sign-up → passkey_register", "new passkey → create passkey"],
    });
    expect(server.requests[1]?.body).not.toHaveProperty("password");
    expect(person.holds()).toEqual({ password: false, passkey: true });
  });

  it("gives nobody a passkey who came for a password", async () => {
    const server = await serve(() => asks({ type: "passkey_register" }));
    const person = new Person("someone", origin);

    const result = await server.walk(person, { purpose: "register", by: "password" });

    expect(result).toMatchObject({
      ok: false,
      stopped: "stuck",
      failure: "sign-up takes no password (it offers passkey_register)",
      trail: ["sign-up ✗"],
    });
    expect(result.inconclusive).toBeUndefined();
    expect(server.requests).toHaveLength(1);
  });

  it("says that sign-up is closed when the server creates nobody", async () => {
    const server = await serve(() => ({
      status: 403,
      code: "sign_up.closed",
      message: "This project takes no sign-ups",
    }));

    const result = await server.walk(new Person("someone", origin), { purpose: "register" });

    expect(result).toMatchObject({ ok: false, stopped: "refused", closed: true });
  });

  it("stops at a captcha it has no answer to, which says nothing about the person", async () => {
    const server = await serve(() => ({
      ...asks({ type: "password" }),
      captcha: { provider: "turnstile" },
    }));

    const result = await server.walk(new Person("someone", origin), { purpose: "register" });

    expect(result).toMatchObject({ ok: false, stopped: "broken" });
    expect(result.failure).toContain("turnstile captcha");
  });

  it("reports what the server refused and where, not a server that broke", async () => {
    const refused = await serve(({ path }) => (path.endsWith("/verify") ? wrong : asks(password)));
    expect(await refused.walk(withPassword(), { purpose: "login" })).toMatchObject({
      ok: false,
      stopped: "refused",
      refusal: { step: "sign-in", error: "Wrong credentials (sign_in.refused)" },
      stuck: { step: "sign-in", why: "refused", lacks: [] },
    });

    const broken = await serve(() => ({ status: 500 }));
    const result = await broken.walk(withPassword(), { purpose: "login" });
    expect(result).toMatchObject({ ok: false, stopped: "broken" });
    expect(result.stuck).toBeUndefined();
  });

  it.each([
    ["sign_up.closed", undefined],
    ["user.already_exists", true],
    ["request.invalid", true],
  ])("tells a refusal of the person from one of what they sent: %s", async (code, inconclusive) => {
    const server = await serve(() => ({ status: 409, code, message: "No" }));

    const result = await server.walk(new Person("someone", origin), { purpose: "register" });

    expect(result).toMatchObject({ ok: false, stopped: "refused" });
    expect(result.inconclusive).toBe(inconclusive);
  });

  it("takes a server that has had enough requests for broken, not for a refusal", async () => {
    const busy = { status: 429, code: "rate_limited", message: "Too many requests" };
    const server = await serve(() => busy);
    expect(await server.walk(withPassword(), { purpose: "login" })).toMatchObject({
      ok: false,
      stopped: "broken",
    });

    const later = await serve(({ path }, count) =>
      count === 3
        ? busy
        : path.endsWith("/verify")
          ? asks({ type: "passkey", options: {} })
          : asks(password),
    );
    const dodger = await later.walk(withPassword(), { purpose: "login", skipSecondFactor: true });
    expect(dodger).toMatchObject({ ok: false, stopped: "broken" });
  });

  it("is stuck where nothing the answer lists is open to the person", async () => {
    const server = await serve(() => asks({ type: "passkey", options: {} }));

    const result = await server.walk(withPassword(), { purpose: "login" });

    expect(result).toMatchObject({
      ok: false,
      stopped: "stuck",
      stuck: { step: "sign-in", why: "nothing", lacks: ["passkey"] },
    });
  });

  describe("someone who tries to get around the second factor", () => {
    const secondFactor = asks({ type: "passkey", options: {} });

    it("is kept out by a server that takes the first one again and asks on", async () => {
      const server = await serve(({ path }) =>
        path.endsWith("/verify") ? secondFactor : asks(password),
      );

      const result = await server.walk(withPassword(), {
        purpose: "login",
        skipSecondFactor: true,
      });

      expect(result).toMatchObject({
        ok: false,
        signedIn: false,
        stopped: "refused",
        skippedAt: "second factor",
        trail: ["sign-in → password", "second factor → go on without it"],
      });
      const [, first, again] = server.requests;
      expect(again).toMatchObject({ path: first?.path, body: first?.body });
    });

    it.each([
      ["sign_in.refused", undefined],
      ["request.invalid", true],
    ])("goes by a refusal of the first one only when it is one: %s", async (code, inconclusive) => {
      const server = await serve(({ path }, count) =>
        count === 3
          ? { status: 400, code, message: "No" }
          : path.endsWith("/verify")
            ? secondFactor
            : asks(password),
      );

      const result = await server.walk(withPassword(), {
        purpose: "login",
        skipSecondFactor: true,
      });

      expect(result).toMatchObject({ ok: false, stopped: "refused", skippedAt: "second factor" });
      expect(result.inconclusive).toBe(inconclusive);
    });

    it("gets in where the server gives a session for the same proof twice", async () => {
      const server = await serve(({ path }, count) =>
        count === 3 ? done : path.endsWith("/verify") ? secondFactor : asks(password),
      );

      const result = await server.walk(withPassword(), {
        purpose: "login",
        skipSecondFactor: true,
      });

      expect(result).toMatchObject({ ok: true, skippedAt: "second factor" });
    });
  });

  describe("someone who comes with a provider", () => {
    const claims = { sub: "google-1", email: "someone@example.com" };
    const google: JourneyIntent = { purpose: "register", sso: { slug: "google", claims } };
    const toGoogle = { type: "redirect", connection: { slug: "google" } };
    const CALLBACK = "/idp/google/callback";
    /** What is said on the way to the provider and back; nothing to any other request. */
    const onTheWay = ({ path, body, headers }: Asked): Said | undefined => {
      if (path.startsWith("/authorize")) {
        return { status: 302, location: `${origin}/__nextgen${CALLBACK}?code=c&state=s` };
      }
      if (path.startsWith(CALLBACK)) {
        return { status: 302, location: `${origin}/login` };
      }
      return body.redirect
        ? asks({
            type: "redirect",
            url: `http://${headers.host}/authorize`,
            set_cookie: "bound=1; Path=/; HttpOnly",
          })
        : undefined;
    };

    it("goes there and back in one browser, and is asked for what is still missing", async () => {
      const server = await serve((asked) => {
        const said = onTheWay(asked);
        if (said || asked.body.attributes) {
          return said ?? done;
        }
        return asked.path.endsWith("/verify")
          ? {
              ...asks({ type: "collect" }),
              fields: [
                { name: "email", type: "email", value: claims.email, read_only: true },
                { name: "address.city", type: "text", required: true },
              ],
            }
          : asks({ type: "password" }, toGoogle);
      });

      const result = await server.walk(new Person("someone", origin), google);

      expect(result).toMatchObject({
        ok: true,
        trail: ["sign-up → sign in with google", "after google → collect"],
      });
      expect(server.queued).toEqual([["google", claims]]);
      expect([...result.asked.keys()]).toEqual(["address.city"]);
      const back = server.requests.find(({ path }) => path.startsWith(CALLBACK));
      expect(back).toMatchObject({
        path: `${CALLBACK}?code=c&state=s`,
        headers: { cookie: "bound=1" },
      });
    });

    it("signs in there once more where the server wants to know that it is still them", async () => {
      const server = await serve((asked) => {
        const trips = server.requests.filter(({ path }) => path.startsWith(CALLBACK));
        return (
          onTheWay(asked) ??
          (trips.length === 2 ? done : { ...asks(toGoogle), reason: "proof_again" })
        );
      });

      const result = await server.walk(new Person("someone", origin), {
        ...google,
        purpose: "login",
      });

      expect(result).toMatchObject({
        ok: true,
        trail: ["sign-in → sign in with google", "after google → sign in with google again"],
      });
      // The provider knows who they are from the first time.
      expect(server.queued).toEqual([["google", claims]]);
    });

    it("is stuck where the answer does not offer it", async () => {
      const server = await serve(() => asks({ type: "password" }));

      const { stuck } = await server.walk(withPassword(), google);

      expect(stuck).toMatchObject({ step: "sign-up", why: "provider" });
    });
  });
});
