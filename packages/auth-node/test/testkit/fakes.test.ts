import { ZitadelAuth } from "../../src/auth.ts";
import { ZitadelRole, ZitadelScope } from "../../src/identifier/identifier.ts";
import { ZitadelJwt } from "../../src/jose/jose.ts";
import {
  fakeUser,
  ZitadelFixedClock,
  ZitadelFakeUser,
  ZitadelFixedRandom,
  ZitadelScriptedTransport,
} from "../../src/testkit/fakes.ts";
import { fakeOpaqueToken, ZitadelFakeIssuer } from "../../src/testkit/issuer.ts";
import { ZitadelV4Dialect } from "../../src/dialect/dialect.ts";

async function sessionOf(user: ZitadelFakeUser, path = "/") {
  const issuer = await ZitadelFakeIssuer.create();
  const auth = new ZitadelAuth(issuer.config(), { fetch: issuer.fetch, clock: issuer.clock });
  return auth.sessions.load(await user.request("GET", path, issuer.clock));
}

describe("ClockAndRandom", () => {
  it("moves the clock", () => {
    const clock = new ZitadelFixedClock(new Date(0));
    clock.advance(5);
    expect(clock.now().getTime()).toBe(5000);
  });

  it("breaks the next calls and repeats known bytes", async () => {
    const transport = new ZitadelScriptedTransport(async () => new Response());
    transport.failNext(1);
    await expect(transport.fetch("https://a.example")).rejects.toThrow("scripted");
    await expect(transport.fetch("https://a.example")).resolves.toBeDefined();
    const bytes = new Uint8Array(3);
    new ZitadelFixedRandom(new Uint8Array([1, 2])).getRandomValues(bytes);
    expect(bytes).toEqual(new Uint8Array([1, 2, 1]));
  });
});

describe("FakeUserIsInTheContextOfItsRequest", () => {
  it("puts the user in its request", async () => {
    const session = await sessionOf(
      ZitadelFakeUser.named("ada")
        .inTeam("acme" as never)
        .withMfa(),
    );
    expect(session?.userId).toBe("ada");
    expect(session?.team).toBe("acme");
    expect(session?.principal(new ZitadelV4Dialect()).amr).toEqual(["mfa"]);
  });
});

describe("FakeUserRequest", () => {
  it("makes a user and an opaque token", () => {
    expect(fakeUser().accessToken().reveal()).toBe("fake-access-token");
    expect(ZitadelJwt.looksLike(fakeOpaqueToken().reveal())).toBe(false);
  });

  it("gives a fake user a session and a token", async () => {
    const ada = ZitadelFakeUser.named("ada")
      .withRole(ZitadelRole.from("admin"))
      .withScope(ZitadelScope.from("s"));
    const issuer = await ZitadelFakeIssuer.create();
    const auth = new ZitadelAuth(issuer.config(), { fetch: issuer.fetch, clock: issuer.clock });
    const session = await auth.sessions.load(
      await ada.inTeam("t" as never).request("GET", "/", issuer.clock),
    );
    expect(session?.userId).toBe("ada");
    const token = await issuer.token(ada.asService(), { audience: "a" });
    expect(ZitadelJwt.peek(token)).toMatchObject({
      sub: "ada",
      client_id: "ada",
      aud: ["a"],
      scope: "s",
    });
  });

  it("gives the request of a user", async () => {
    const session = await sessionOf(ZitadelFakeUser.named("ada").withMfa(), "/x");
    expect(session?.userId).toBe("ada");
    expect(session?.claims.amr).toEqual(["mfa"]);
  });
});

describe("FixedClockMovesOnlyOnAdvance", () => {
  it("moves only on advance", () => {
    const clock = new ZitadelFixedClock(new Date(10_000));
    const first = clock.now();
    clock.advance(60);
    expect(first.getTime()).toBe(10_000);
    expect(clock.now().getTime()).toBe(70_000);
  });
});

describe("FixedRandomRepeats", () => {
  it("repeats the bytes", () => {
    const bytes = new Uint8Array(5);
    new ZitadelFixedRandom(new Uint8Array([1, 2])).getRandomValues(bytes);
    expect(bytes).toEqual(new Uint8Array([1, 2, 1, 2, 1]));
  });
});

describe("ScriptedTransportFailsAsAsked", () => {
  it("fails as asked", async () => {
    const transport = new ZitadelScriptedTransport(async () => new Response());
    transport.failNext(1);
    await expect(transport.fetch("https://a.example")).rejects.toThrow("scripted");
    await expect(transport.fetch("https://a.example")).resolves.toBeDefined();
  });
});
