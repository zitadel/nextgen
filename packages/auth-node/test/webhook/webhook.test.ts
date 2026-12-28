import { ZitadelAuthError } from "../../src/failure/failure.ts";
import { ZitadelReplayGuard } from "../../src/proof/replay.ts";
import { createHmac } from "node:crypto";
import { ZitadelSecret } from "../../src/credential/credential.ts";
import { ZitadelJwt } from "../../src/jose/jose.ts";
import { createServices } from "../../src/port/port.ts";
import { fakeSigner, ZitadelFixedClock } from "../../src/testkit/fakes.ts";
import { ZitadelWebhookVerifier } from "../../src/webhook/webhook.ts";

const key = "signing-key";

function setup(replay?: ZitadelReplayGuard | false) {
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

const file = {
  cases: [
    {
      name: "valid",
      header: "t=1800000000,v1=ce2f1c5f4ad44a903aaf5a13abdb0fa443ae592ddc938f60a615da213dedd1a3",
      body: '{"event":"user.created"}',
      valid: true,
    },
    {
      name: "second signature matches",
      header:
        "t=1800000000,v1=00,v1=ce2f1c5f4ad44a903aaf5a13abdb0fa443ae592ddc938f60a615da213dedd1a3",
      body: '{"event":"user.created"}',
      valid: true,
    },
    {
      name: "changed body",
      header: "t=1800000000,v1=ce2f1c5f4ad44a903aaf5a13abdb0fa443ae592ddc938f60a615da213dedd1a3",
      body: '{"event":"user.created"} ',
      valid: false,
    },
    {
      name: "old",
      header: "t=1799999699,v1=579a357686e0a21dc7339e2f8b8c90a405127fda915de0b72ef6202b51ca2aea",
      body: '{"event":"user.created"}',
      valid: false,
    },
    {
      name: "future",
      header: "t=1800000301,v1=0309d909d848bec6902b7135f2372c751e5dbecc5e3a971fc27a8f6143dbbc67",
      body: '{"event":"user.created"}',
      valid: false,
    },
    {
      name: "no time",
      header: "v1=ce2f1c5f4ad44a903aaf5a13abdb0fa443ae592ddc938f60a615da213dedd1a3",
      body: '{"event":"user.created"}',
      valid: false,
    },
    {
      name: "no signature",
      header: "t=1800000000",
      body: '{"event":"user.created"}',
      valid: false,
    },
    {
      name: "not JSON",
      header: "t=1800000000,v1=adc4ba224346f38053231b23e084113196a32df10ad1bca69b8a664b1b2aeae5",
      body: "x",
      valid: false,
    },
  ],
  headerName: "ZITADEL-Signature",
  now: 1800000000,
  secret: "0123456789abcdef0123456789abcdef",
  toleranceSeconds: 300,
} as {
  secret: string;
  now: number;
  toleranceSeconds: number;
  cases: { name: string; header: string; body: string; valid: boolean }[];
};

const services = createServices();

const settingsKey = ZitadelSecret.from("k".repeat(32));

describe("AChangedHeaderIsStillAReplay", () => {
  it("is refused when the header has one more signature", async () => {
    const { verifier, call } = setup(new ZitadelReplayGuard(createServices().cache));
    await verifier.verify(call("1"));
    const again = call("1");
    again.headers.set("zitadel-signature", `${again.headers.get("zitadel-signature")},v1=00`);
    await expect(verifier.verify(again)).rejects.toMatchObject({ code: "webhook_invalid" });
  });
});

describe("AReplayAtTheLastMomentIsRefused", () => {
  it.each([
    ["passes when one of many signatures matches", true],
    ["is refused when none of many signatures matches", false],
  ])("%s", async (_name, valid) => {
    const { verifier, call } = setup();
    const request = call("{}");
    const [time, , mac] = (request.headers.get("zitadel-signature") as string).split(",");
    const near = `v1=${mac?.slice(3, -1)}${mac?.endsWith("0") ? "1" : "0"}`;
    request.headers.set("zitadel-signature", [time, near, "v1=00", valid ? mac : near].join(","));
    const result = verifier.verify(request);
    await (valid
      ? expect(result).resolves.toBeInstanceOf(Uint8Array)
      : expect(result).rejects.toBeInstanceOf(ZitadelAuthError));
  });

  it("is refused at the last moment of its window", async () => {
    const clock = new ZitadelFixedClock();
    const start = clock.now().getTime() / 1000;
    let now = start;
    const moving = { now: () => new Date(now * 1000) };
    const verifier = new ZitadelWebhookVerifier(
      ZitadelSecret.from(key),
      createServices({ clock: moving }),
      { replay: new ZitadelReplayGuard(createServices({ clock: moving }).cache) },
    );
    const time = start + 300;
    const mac = createHmac("sha256", key).update(`${time}.1`).digest("hex");
    const call = () =>
      new Request("https://app.example.com/hook", {
        method: "POST",
        headers: { "zitadel-signature": `t=${time},v1=${mac}` },
        body: "1",
      });
    await verifier.verify(call());
    now = time + 300;
    await expect(verifier.verify(call())).rejects.toMatchObject({ code: "webhook_invalid" });
  });
});

describe("EncryptedBody", () => {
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

  it("passes on that the keys cannot be read now", async () => {
    const clock = new ZitadelFixedClock();
    const inner = await new ZitadelJwt({ clock }).sign({ a: 1 }, await fakeSigner());
    const verifier = new ZitadelWebhookVerifier(
      settingsKey,
      { clock },
      {
        decrypter: { decrypt: async () => inner },
        keys: () => Promise.reject(new ZitadelAuthError("server_unavailable", {})),
      },
    );
    const time = Math.floor(clock.now().getTime() / 1000);
    const mac = createHmac("sha256", settingsKey.reveal())
      .update(`${time}.a.b.c.d.e`)
      .digest("hex");
    const request = new Request("https://app.example.com/hook", {
      method: "POST",
      body: "a.b.c.d.e",
      headers: { "zitadel-signature": `t=${time},v1=${mac}` },
    });
    await expect(verifier.verify(request)).rejects.toMatchObject({ code: "server_unavailable" });
  });

  it("refuses a body that is not encrypted", async () => {
    const clock = new ZitadelFixedClock();
    const verifier = new ZitadelWebhookVerifier(
      ZitadelSecret.from(key),
      createServices({ clock }),
      { decrypter: { decrypt: async () => "" }, keys: () => [] },
    );
    await expect(verifier.verify(setup().call('{"a":1}'))).rejects.toMatchObject({
      code: "webhook_invalid",
    });
  });
});

describe("Verify", () => {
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

  it("refuses a repeated call without a configured guard", async () => {
    const { verifier, call } = setup();
    await verifier.verify(call("1"));
    await expect(verifier.verify(call("1"))).rejects.toMatchObject({ code: "webhook_invalid" });
  });

  it("accepts a repeated call when the guard is off", async () => {
    const { verifier, call } = setup(false);
    await verifier.verify(call("1"));
    await expect(verifier.verify(call("1"))).resolves.toBeDefined();
  });

  it("refuses a repeated call and one without a signature", async () => {
    const { verifier, call } = setup(new ZitadelReplayGuard(createServices().cache));
    await verifier.verify(call("1"));
    await expect(verifier.verify(call("1"))).rejects.toMatchObject({ code: "webhook_invalid" });
    const unsigned = new Request("https://app.example.com/hook", { method: "POST", body: "a" });
    await expect(verifier.verify(unsigned)).rejects.toMatchObject({ code: "webhook_invalid" });
  });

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

  it.each([
    ["tolerance", { toleranceSeconds: 0 }],
    ["bodyLimit", { bodyLimit: 0 }],
    ["decrypter", { decrypter: { decrypt: async () => "" } }],
    ["decrypter", { keys: () => [] }],
  ])("refuses a wrong %s", (field, options) => {
    expect(() => new ZitadelWebhookVerifier(settingsKey, services, options)).toThrow(
      expect.objectContaining({ details: { field } }),
    );
  });
});

describe("WebhookVectors", () => {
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
