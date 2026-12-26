import { writeFile, mkdtemp } from "node:fs/promises";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { generateKeyPairSync } from "node:crypto";

import { ZitadelKeyFileSigner } from "../../src/node/key-file-signer.ts";

describe("ZitadelKeyFileSigner.open", () => {
  it("reads the subject and the key from the file", async () => {
    const { privateKey } = generateKeyPairSync("rsa", { modulusLength: 2048 });
    const key = privateKey.export({ type: "pkcs1", format: "pem" });
    const path = join(await mkdtemp(join(tmpdir(), "key-")), "key.json");
    await writeFile(path, JSON.stringify({ type: "serviceaccount", keyId: "k", userId: "u", key }));
    const signer = await ZitadelKeyFileSigner.open(path);
    expect(signer.subject).toBe("u");
    expect((await signer.sign(new Uint8Array([1]))).length).toBe(256);
  });

  it("needs a file that can be read", async () => {
    await expect(ZitadelKeyFileSigner.open("/nonexistent/key.json")).rejects.toMatchObject({
      code: "config_invalid",
    });
  });
});
