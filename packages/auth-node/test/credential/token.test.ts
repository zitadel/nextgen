import { inspect } from "node:util";
import { ZitadelAccessToken, ZitadelSecret } from "../../src/credential/credential.ts";
import { ZitadelIdToken, ZitadelRefreshToken } from "../../src/credential/token.ts";

describe("EmptyValuesAreRefused", () => {
  it("refuses an empty value", () => {
    expect(() => ZitadelSecret.from("")).toThrow("config_invalid (secret)");
  });

  it("refuses empty tokens", () => {
    for (const type of [ZitadelAccessToken, ZitadelRefreshToken, ZitadelIdToken]) {
      expect(() => type.from("")).toThrow("config_invalid");
    }
  });
});

describe("SecretsNeverPrint", () => {
  it.each([ZitadelSecret, ZitadelAccessToken])("hides the value of %s on every path", (type) => {
    const secret = type.from("s3cret");
    expect(`${secret} ${JSON.stringify({ secret })} ${inspect(secret)}`).not.toContain("s3cret");
    expect(secret.reveal()).toBe("s3cret");
  });
});
