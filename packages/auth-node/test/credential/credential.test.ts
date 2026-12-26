import { ZitadelClientId } from "../../src/identifier/identifiers.ts";
import { readFileSync } from "node:fs";
import { inspect } from "node:util";

import {
  ZitadelAccessToken,
  ZitadelPublicCredential,
  ZitadelSealer,
  ZitadelSecret,
  ZitadelSecretCredential,
  ZitadelSignedCredential,
} from "../../src/credential/credential.ts";
import { ZitadelJwt } from "../../src/jose/jose.ts";
import { fakeSigner } from "../../src/testkit/testkit.ts";

const vectors = JSON.parse(
  readFileSync(new URL("../../../auth-testdata/vectors/cookie.json", import.meta.url), "utf8"),
) as {
  readonly secret: string;
  readonly cases: readonly {
    readonly purpose: string;
    readonly sealed: string;
    readonly plaintext: string;
  }[];
};
const clientId = "my client" as never;
const request = {
  url: "https://a.example/token",
  headers: {},
  body: new URLSearchParams({ a: "1" }),
};
const secrets = (letter: string) => ZitadelSecret.from(letter.repeat(32));

describe("ZitadelSecret", () => {
  it.each([ZitadelSecret, ZitadelAccessToken])("hides the value of %s on every path", (type) => {
    const secret = type.from("s3cret");
    expect(`${secret} ${JSON.stringify({ secret })} ${inspect(secret)}`).not.toContain("s3cret");
    expect(secret.reveal()).toBe("s3cret");
  });

  it("refuses an empty value", () => {
    expect(() => ZitadelSecret.from("")).toThrow("config_invalid (secret)");
  });
});

describe("credentials", () => {
  it("adds only the client ID without a secret", async () => {
    const out = await new ZitadelPublicCredential(clientId).authenticate(request);
    expect(out.body.toString()).toBe("a=1&client_id=my+client");
    expect(request.body.toString()).toBe("a=1");
  });

  it("form encodes the Basic header", async () => {
    const out = await new ZitadelSecretCredential(clientId, ZitadelSecret.from("p:w")).authenticate(
      request,
    );
    expect(atob((out.headers.authorization as string).slice(6))).toBe("my+client:p%3Aw");
  });

  it("puts the secret into the body on request", async () => {
    const credential = new ZitadelSecretCredential(clientId, ZitadelSecret.from("pw"), "body");
    expect((await credential.authenticate(request)).body.get("client_secret")).toBe("pw");
  });

  it("signs an assertion for the server", async () => {
    const signer = await fakeSigner();
    const out = await new ZitadelSignedCredential(signer, { clientId }).authenticate(request);
    const claims = ZitadelJwt.peek(out.body.get("client_assertion") as string);
    expect(claims).toMatchObject({ iss: clientId, sub: clientId, aud: "https://a.example" });
  });
});

describe("ZitadelSealer", () => {
  it("opens what it sealed, also after a new first secret", async () => {
    const value = await new ZitadelSealer([secrets("a")]).seal("session", "text");
    const rotated = new ZitadelSealer([secrets("b"), secrets("a")]);
    await expect(rotated.open("session", value)).resolves.toBe("text");
  });

  it("refuses a change, another purpose, another secret and junk", async () => {
    const sealer = new ZitadelSealer([secrets("a")]);
    const value = await sealer.seal("session", "text");
    const changed = `${value.slice(0, -2)}${value.endsWith("AA") ? "BB" : "AA"}`;
    await expect(sealer.open("session", changed)).resolves.toBeUndefined();
    await expect(sealer.open("attempt", value)).resolves.toBeUndefined();
    await expect(new ZitadelSealer([secrets("c")]).open("session", value)).resolves.toBeUndefined();
    await expect(sealer.open("session", "%%")).resolves.toBeUndefined();
  });

  it.each([[[]], [[ZitadelSecret.from("short")]]])("refuses the secrets %s", (list) => {
    expect(() => new ZitadelSealer(list)).toThrow("config_invalid (secrets)");
  });
});

describe("the sealed form that all libraries share", () => {
  it.each(vectors.cases)("opens the value sealed for $purpose", async (one) => {
    const sealer = new ZitadelSealer([ZitadelSecret.from(vectors.secret)]);
    await expect(sealer.open(one.purpose, one.sealed)).resolves.toBe(one.plaintext);
  });
});

describe("a signed credential without its own client ID", () => {
  it("uses the client ID and the issuer of the request", async () => {
    const credential = new ZitadelSignedCredential(await fakeSigner());
    const out = await credential.authenticate({
      url: "https://issuer.example.com/oauth/token",
      headers: {},
      body: new URLSearchParams(),
      issuer: "https://issuer.example.com/tenant",
      clientId: ZitadelClientId.from("app"),
    });
    const [header, claims] = (out.body.get("client_assertion") as string)
      .split(".")
      .slice(0, 2)
      .map((part) => JSON.parse(atob(part.replace(/-/g, "+").replace(/_/g, "/"))));
    expect([header.typ, claims.sub, claims.aud]).toEqual([
      "client-authentication+jwt",
      "app",
      "https://issuer.example.com/tenant",
    ]);
  });

  it("is refused without any client ID", async () => {
    const credential = new ZitadelSignedCredential(await fakeSigner());
    await expect(
      credential.authenticate({
        url: "https://a.example",
        headers: {},
        body: new URLSearchParams(),
      }),
    ).rejects.toMatchObject({ code: "config_invalid" });
  });
});
