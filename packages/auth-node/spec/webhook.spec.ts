import { createHmac } from "node:crypto";

import { ZitadelSecret } from "../src/credential/credential.ts";
import { ZitadelReplayGuard } from "../src/proof/replay.ts";
import { ZitadelWebhookVerifier } from "../src/webhook/webhook.ts";
import { application } from "./fixture.ts";

describe("a webhook", () => {
  it("accepts a signed call once", async () => {
    await using app = await application("zitadel");
    const key = "k".repeat(32);
    const verifier = new ZitadelWebhookVerifier(ZitadelSecret.from(key), app.auth.services, {
      replay: new ZitadelReplayGuard(app.auth.services.cache),
    });
    const time = Math.floor(Date.now() / 1000);
    const mac = createHmac("sha256", key).update(`${time}.{}`).digest("hex");
    const call = () =>
      new Request(`${app.url}/hook`, {
        method: "POST",
        body: "{}",
        headers: { "zitadel-signature": `t=${time},v1=${mac}` },
      });
    await expect(verifier.verify(call())).resolves.toBeDefined();
    await expect(verifier.verify(call())).rejects.toMatchObject({ code: "webhook_invalid" });
  });
});

describe("a webhook that is refused", () => {
  const key = "k".repeat(32);

  async function refusal(body: string, age = 0, header = true) {
    await using app = await application("zitadel");
    const verifier = new ZitadelWebhookVerifier(ZitadelSecret.from(key), app.auth.services);
    const time = Math.floor(Date.now() / 1000) - age;
    const mac = createHmac("sha256", key).update(`${time}.{}`).digest("hex");
    const headers: Record<string, string> = header
      ? { "zitadel-signature": `t=${time},v1=${mac}` }
      : {};
    return verifier.verify(new Request(`${app.url}/hook`, { method: "POST", body, headers }));
  }

  it("refuses a body that was changed", async () => {
    await expect(refusal("[]")).rejects.toMatchObject({ code: "webhook_invalid" });
  });

  it("refuses an old call", async () => {
    await expect(refusal("{}", 3600)).rejects.toMatchObject({ code: "webhook_invalid" });
  });

  it("refuses a call without a signature", async () => {
    await expect(refusal("{}", 0, false)).rejects.toMatchObject({ code: "webhook_invalid" });
  });
});
