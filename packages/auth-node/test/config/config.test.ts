import { checkConfig, ZitadelAuthConfig } from "../../src/config/config.ts";
import { ZitadelSecret } from "../../src/credential/credential.ts";

const env = {
  ZITADEL_ISSUER: "https://a.example",
  ZITADEL_CLIENT_ID: "c",
  ZITADEL_REDIRECT_URL: "https://app.example/auth/callback",
  ZITADEL_SECRET: `${"a".repeat(32)},${"b".repeat(32)}`,
  ZITADEL_SESSION_IDLE: "60",
  ZITADEL_SESSION_MAX: "120",
};

describe("ZitadelAuthConfig.fromEnv", () => {
  it("reads every variable", () => {
    const config = ZitadelAuthConfig.fromEnv(env);
    expect(config.lifetime).toEqual({ idleSeconds: 60, maxSeconds: 120 });
    expect(config.secrets).toHaveLength(2);
    expect(Object.isFrozen(config)).toBe(true);
  });

  it("needs only two variables without web login", () => {
    const config = ZitadelAuthConfig.fromEnv({
      ZITADEL_ISSUER: "https://a.example",
      ZITADEL_CLIENT_ID: "c",
    });
    expect(config.redirectUrl).toBeUndefined();
  });

  it.each([
    "ZITADEL_ISSUER",
    "ZITADEL_CLIENT_ID",
    "ZITADEL_REDIRECT_URL",
    "ZITADEL_SECRET",
    "ZITADEL_SESSION_IDLE",
    "ZITADEL_SESSION_MAX",
  ])("names the missing variable %s", (name) => {
    expect(() => ZitadelAuthConfig.fromEnv({ ...env, [name]: undefined })).toThrow(name);
  });

  it("refuses a secret that is set but empty", () => {
    expect(() => ZitadelAuthConfig.fromEnv({ ...env, ZITADEL_CLIENT_SECRET: "" })).toThrow(
      "ZITADEL_CLIENT_SECRET",
    );
  });
});

describe("checkConfig", () => {
  const base = ZitadelAuthConfig.fromEnv(env);

  it.each([
    ["redirectUrl", { redirectUrl: "http://app.example/cb" }],
    ["secrets", { secrets: [ZitadelSecret.from("short")] }],
    ["lifetime", { lifetime: { idleSeconds: 10, maxSeconds: 5 } }],
    ["defaultReturnTo", { defaultReturnTo: "//evil.example" }],
    ["leewaySeconds", { leewaySeconds: -1 }],
  ])("refuses a wrong %s", (field, change) => {
    expect(() => checkConfig({ ...base, ...change })).toThrow(`config_invalid (${field})`);
  });
});
