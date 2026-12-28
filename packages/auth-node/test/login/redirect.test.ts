import { ZitadelSealer, ZitadelSecret } from "../../src/credential/credential.ts";
import {
  loginPageUrl,
  pendingSignIn,
  ZitadelAttemptCookie,
  ZitadelReturnTo,
} from "../../src/login/redirect.ts";
import { createServices } from "../../src/port/port.ts";
import { passed, vectorFile as vectors, ran } from "../__fixtures__/vectors.ts";

const callback = "https://app.example.com/auth/callback";
interface Payload {
  readonly name?: string;
  readonly sealed: string;
  readonly now: number;
}

// The reader of the attempt cookie, over http, at the time of the vector.
async function read(secret: string, { sealed, now }: Payload) {
  const sealer = new ZitadelSealer([ZitadelSecret.from(secret)]);
  const clock = { now: () => new Date(now * 1000) };
  const cookies = new ZitadelAttemptCookie(sealer, { clock }, false);
  return cookies.read(
    new Request("http://localhost/", { headers: { cookie: `zitadel-attempt=${sealed}` } }),
  );
}

describe("ParseReturnTo", () => {
  const resolve = (value: string | undefined) => ZitadelReturnTo.resolve(value, callback, "/d");

  it.each(["/orders?a=1#b", "/"])("keeps %s", (value) => {
    expect(resolve(value)).toBe(value);
  });

  it.each([
    undefined,
    "https://evil.example",
    "//evil.example",
    "/\\evil.com",
    "\\\\evil.com",
    "/%5Cevil.com",
    "/a\tb",
    "/a\nb",
    "orders",
    "http://app.example.com/a",
    "/%2F%2Fevil",
    "javascript:alert(1)",
    "/a\n",
    " /a",
    "",
    "https://u@app.example.com/a",
    "https://app.example.com//evil",
  ])("refuses %j", (value) => {
    expect(resolve(value)).toBe("/d");
  });

  it("keeps only the path of an address of its own origin", () => {
    expect(resolve("https://app.example.com/a")).toBe("/a");
  });
});

describe("AttemptCookie", () => {
  const sealer = new ZitadelSealer([ZitadelSecret.from("a".repeat(32))]);
  const attempts = new ZitadelAttemptCookie(sealer, createServices());
  const attempt = {
    state: "s",
    nonce: "n",
    verifier: "v",
    return_to: "/",
    created_at: Math.floor(Date.now() / 1000),
  };
  const requestOf = (header: string) =>
    new Request(callback, { headers: { cookie: header.split(";")[0] as string } });

  it("writes the assurance in the form that all libraries share", async () => {
    const header = await attempts.write([
      { ...attempt, assurance: { mfa: true, maxAgeSeconds: 2, acr: ["x"] } },
    ]);
    const value = header.slice(header.indexOf("=") + 1, header.indexOf(";"));
    expect(JSON.parse((await sealer.open("attempt", value)) as string)).toEqual([
      { ...attempt, assurance: { mfa: true, maxAgeSeconds: 2, acrValues: ["x"] } },
    ]);
  });

  it.each([
    [{}, undefined],
    [
      { mfa: true, maxAgeSeconds: 3, acrValues: ["x"] },
      { mfa: true, maxAgeSeconds: 3, acr: ["x"] },
    ],
  ])("reads the assurance %o", async (wire, expected) => {
    const value = await sealer.seal("attempt", JSON.stringify([{ ...attempt, assurance: wire }]));
    const [found] = await attempts.read(requestOf(`__Host-zitadel-attempt=${value}`));
    expect(found?.assurance).toEqual(expected);
  });

  it("is a protected cookie with the host prefix", async () => {
    const header = await attempts.write([attempt]);
    expect(header).toMatch(/^__Host-zitadel-attempt=/);
    expect(header).toContain("Secure");
    expect(header).toContain("HttpOnly");
  });

  it("keeps the newest five attempts", async () => {
    const many = [..."abcdefg"].map((state) => ({ ...attempt, state }));
    const found = await attempts.read(requestOf(await attempts.write(many)));
    expect(found.map((one) => one.state)).toEqual([..."cdefg"]);
  });

  it("forgets an attempt after ten minutes", async () => {
    let now = 1000;
    const clock = { now: () => new Date(now * 1000) };
    const timed = new ZitadelAttemptCookie(sealer, { clock });
    const request = requestOf(await timed.write([{ ...attempt, created_at: now }]));
    now += 11 * 60;
    expect(await timed.read(request)).toEqual([]);
  });

  it("clears the cookie for an empty list", async () => {
    expect(await attempts.write([])).toContain("Max-Age=0");
  });
});

describe("ReturnToVectors", () => {
  const file = vectors<{
    origin: string;
    safe: { value: string; path: string }[];
    refused: string[];
  }>("return_to");

  it.each(file.safe)(
    "accepts $value",
    ran(file.safe, ({ value, path }) => {
      const result = ZitadelReturnTo.resolve(value, file.origin, "/fallback");
      expect(new URL(result, file.origin).pathname).toBe(path);
    }),
  );

  it.each(file.refused)(
    "refuses %j",
    ran(file.refused, (value) => {
      expect(ZitadelReturnTo.resolve(value, file.origin, "/fallback")).toBe("/fallback");
    }),
  );
});

describe("AttemptVectors", () => {
  it("reads the attempt of another library", async () => {
    const file = vectors<{ secret: string; payloads: Payload[] }>("cookie");
    const payload = file.payloads.find((one) => one.name === "login attempts") as Payload;
    const list = await read(file.secret, payload);
    expect(list).toHaveLength(1);
    expect(list[0]).toMatchObject({
      state: "state-1",
      verifier: "verifier-1",
      assurance: { mfa: true, maxAgeSeconds: 300, acr: ["mfa"] },
    });
    passed(file.payloads, payload);
    passed(file.payloads, payload);
  });
});

describe("ResourceVectorAttempt", () => {
  it("reads the resources and projects of another library", async () => {
    const file = vectors<{ secret: string; payloads: Payload[] }>("resources");
    const list = await read(file.secret, file.payloads[1] as Payload);
    expect(list).toHaveLength(1);
    expect(list[0]?.resources).toHaveLength(2);
    expect(list[0]?.projects?.["https://payroll.example.com"]).toBe("287456");
    passed(file.payloads, file.payloads[1] as Payload);
    passed(file.payloads, file.payloads[1] as Payload);
  });
});

const hosted = vectors<{
  readonly loginRedirects: readonly {
    readonly name: string;
    readonly loginPath: string;
    readonly request: string;
    readonly options: Record<string, string>;
    readonly path: string;
    readonly query: Record<string, string>;
  }[];
  readonly pendingSignIn: { readonly pending: string[]; readonly none: string[] };
}>("hosted");

describe("LoginPageVectors", () => {
  it.each(hosted.loginRedirects)(
    "$name",
    ran(hosted.loginRedirects, (one) => {
      const request = new URL(one.request, "https://app.example.com");
      const page = loginPageUrl(one.loginPath, request, one.options);
      expect(page.startsWith("/")).toBe(true);
      const parsed = new URL(page, "https://app.example.com");
      expect(parsed.pathname).toBe(one.path);
      expect(Object.fromEntries(parsed.searchParams)).toEqual(one.query);
    }),
  );

  it("never names another host in next", () => {
    const page = loginPageUrl("/login", new URL("https://app.example.com//evil.example"));
    expect(page).toBe("/login?next=%2Fevil.example");
  });
});

describe("PendingSignInVectors", () => {
  it.each(hosted.pendingSignIn.pending)(
    "has work for %j",
    ran(hosted.pendingSignIn.pending, (query) => {
      expect(pendingSignIn(new URLSearchParams(query))).toBe(true);
    }),
  );

  it.each(hosted.pendingSignIn.none)(
    "has none for %j",
    ran(hosted.pendingSignIn.none, (query) => {
      expect(pendingSignIn(new URLSearchParams(query))).toBe(false);
    }),
  );
});
