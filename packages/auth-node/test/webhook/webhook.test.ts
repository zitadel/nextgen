import { ZitadelAuthError } from "../../src/failure/failure.ts";
import { ZitadelReplayGuard } from "../../src/proof/replay.ts";
import { readFileSync } from "node:fs";
import { createHmac } from "node:crypto";

import { ZitadelSecret } from "../../src/credential/credential.ts";
import { ZitadelJwt } from "../../src/jose/jose.ts";
import { createServices } from "../../src/port/port.ts";
import { fakeSigner, ZitadelFixedClock } from "../../src/testkit/testkit.ts";
import { ZitadelWebhookVerifier } from "../../src/webhook/webhook.ts";

const key = "signing-key";

function setup(replay?: ZitadelReplayGuard) {
  const clock = new ZitadelFixedClock();
  const verifier = new ZitadelWebhookVerifier(ZitadelSecret.from(key), createServices({ clock }), {
    bodyLimit: 100,
    replay,
  });
  const call = (body: string, signed = body, age = 0) => {
    const time = Math.floor(clock.now().getTime() / 1000) - age;
    const mac = createHmac("sha256", key).update(`${time}.${signed}`).digest("hex");
    const headers = { "zitadel-signature": `t=${time},v1=${"0".repeat(64)},v1=${mac}` };
    return new Request("https://app.example.com/hook", { method: "POST", headers, body });
  };
  return { verifier, call };
}

describe("ZitadelWebhookVerifier", () => {
  it("returns the signed body", async () => {
    const { verifier, call } = setup();
    const body = await verifier.verify(call('{"a":1}'));
    expect(new TextDecoder().decode(body)).toBe('{"a":1}');
  });

  it.each([
    ["changed", "b", "a", 0],
    ["old", "a", "a", 301],
    ["from the future", "a", "a", -301],
    ["too large", "a".repeat(101), "a".repeat(101), 0],
    ["encrypted without a decrypter", "a.b.c.d.e", "a.b.c.d.e", 0],
  ])("refuses a %s call", async (_name, body, signed, age) => {
    const { verifier, call } = setup();
    await expect(verifier.verify(call(body, signed, age))).rejects.toMatchObject({
      code: "webhook_invalid",
    });
  });

  it("opens an encrypted body only with a good signature inside", async () => {
    const clock = new ZitadelFixedClock();
    const signer = await fakeSigner();
    const inner = await new ZitadelJwt({ clock }).sign({ a: 1 }, signer);
    const other = await new ZitadelJwt({ clock }).sign({ a: 1 }, await fakeSigner());
    const verify = async (token: string) => {
      const verifier = new ZitadelWebhookVerifier(
        ZitadelSecret.from(key),
        createServices({ clock }),
        {
          decrypter: { decrypt: async () => token },
          keys: () => [signer.publicKey()],
        },
      );
      return verifier.verify(setup().call("a.b.c.d.e"));
    };
    await expect(verify(inner).then((body) => new TextDecoder().decode(body))).resolves.toBe(
      '{"a":1}',
    );
    await expect(verify(other)).rejects.toMatchObject({ code: "webhook_invalid" });
  });

  it("refuses a repeated call and one without a signature", async () => {
    const { verifier, call } = setup(new ZitadelReplayGuard(createServices().cache));
    await verifier.verify(call("1"));
    await expect(verifier.verify(call("1"))).rejects.toMatchObject({ code: "webhook_invalid" });
    const unsigned = new Request("https://app.example.com/hook", { method: "POST", body: "a" });
    await expect(verifier.verify(unsigned)).rejects.toMatchObject({ code: "webhook_invalid" });
  });
});

describe("a signed body that is not JSON", () => {
  it("is refused", async () => {
    const key = "k".repeat(32);
    const clock = { now: () => new Date(1_000_000) };
    const verifier = new ZitadelWebhookVerifier(ZitadelSecret.from(key), {
      clock,
    });
    const algorithm = { name: "HMAC", hash: "SHA-256" };
    const imported = await crypto.subtle.importKey(
      "raw",
      new TextEncoder().encode(key),
      algorithm,
      false,
      ["sign"],
    );
    const mac = await crypto.subtle.sign("HMAC", imported, new TextEncoder().encode("1000.plain"));
    const hex = Array.from(new Uint8Array(mac), (byte) => byte.toString(16).padStart(2, "0"));
    const request = new Request("https://app.example.com/hook", {
      method: "POST",
      body: "plain",
      headers: { "zitadel-signature": `t=1000,v1=${hex.join("")}` },
    });
    await expect(verifier.verify(request)).rejects.toMatchObject({ code: "webhook_invalid" });
  });
});

const vectors = <T>(name: string): T =>
  JSON.parse(
    readFileSync(new URL(`../../../auth-testdata/vectors/${name}.json`, import.meta.url), "utf8"),
  ) as T;

describe("the shared webhook vectors", () => {
  const file = vectors<{
    secret: string;
    now: number;
    toleranceSeconds: number;
    cases: { name: string; header: string; body: string; valid: boolean }[];
  }>("webhook");

  it.each(file.cases)("$name", async ({ header, body, valid }) => {
    const verifier = new ZitadelWebhookVerifier(
      ZitadelSecret.from(file.secret),
      createServices({ clock: { now: () => new Date(file.now * 1000) } }),
      { toleranceSeconds: file.toleranceSeconds },
    );
    const request = new Request("https://app.example.com/hook", {
      method: "POST",
      body,
      headers: { "zitadel-signature": header },
    });
    const passed = await verifier.verify(request).then(
      () => true,
      () => false,
    );
    expect(passed).toBe(valid);
  });
});

describe("the settings of a verifier", () => {
  const services = createServices();
  const key = ZitadelSecret.from("k".repeat(32));

  it.each([
    ["tolerance", { toleranceSeconds: 0 }],
    ["bodyLimit", { bodyLimit: 0 }],
    ["decrypter", { decrypter: { decrypt: async () => "" } }],
    ["decrypter", { keys: () => [] }],
  ])("refuses a wrong %s", (field, options) => {
    expect(() => new ZitadelWebhookVerifier(key, services, options)).toThrow(
      expect.objectContaining({ details: { field } }),
    );
  });

  it("passes on that the keys cannot be read now", async () => {
    const clock = new ZitadelFixedClock();
    const inner = await new ZitadelJwt({ clock }).sign({ a: 1 }, await fakeSigner());
    const verifier = new ZitadelWebhookVerifier(
      key,
      { clock },
      {
        decrypter: { decrypt: async () => inner },
        keys: () => Promise.reject(new ZitadelAuthError("server_unavailable", {})),
      },
    );
    const time = Math.floor(clock.now().getTime() / 1000);
    const mac = createHmac("sha256", key.reveal()).update(`${time}.a.b.c.d.e`).digest("hex");
    const request = new Request("https://app.example.com/hook", {
      method: "POST",
      body: "a.b.c.d.e",
      headers: { "zitadel-signature": `t=${time},v1=${mac}` },
    });
    await expect(verifier.verify(request)).rejects.toMatchObject({ code: "server_unavailable" });
  });
});

describe("a repeated delivery", () => {
  it("is refused when the header has one more signature", async () => {
    const { verifier, call } = setup(new ZitadelReplayGuard(createServices().cache));
    await verifier.verify(call("1"));
    const again = call("1");
    again.headers.set("zitadel-signature", `${again.headers.get("zitadel-signature")},v1=00`);
    await expect(verifier.verify(again)).rejects.toMatchObject({ code: "webhook_invalid" });
  });
});
