import { readFileSync } from "node:fs";
import { ZitadelSealer, ZitadelSecret } from "../../src/credential/credential.ts";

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

const secrets = (letter: string) => ZitadelSecret.from(letter.repeat(32));

describe("OpenSharedVectors", () => {
  it.each(vectors.cases)("opens the value sealed for $purpose", async (one) => {
    const sealer = new ZitadelSealer([ZitadelSecret.from(vectors.secret)]);
    await expect(sealer.open(one.purpose, one.sealed)).resolves.toBe(one.plaintext);
  });
});

describe("SealerNeedsLongSecrets", () => {
  it.each([[[]], [[ZitadelSecret.from("short")]]])("refuses the secrets %s", (list) => {
    expect(() => new ZitadelSealer(list)).toThrow("config_invalid (secrets)");
  });
});

describe("SealerRotationAndPurpose", () => {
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
});
