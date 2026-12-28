import {
  checkConfig,
  checkSignInOptions,
  isHosted,
  parseLocalPath,
  ZitadelAuthConfig,
  type ZitadelSignInOptions,
} from "../../src/config/config.ts";
import { ZitadelSecret } from "../../src/credential/credential.ts";

const env = {
  ZITADEL_ISSUER: "https://a.example",
  ZITADEL_CLIENT_ID: "c",
  ZITADEL_REDIRECT_URL: "https://app.example/auth/callback",
  ZITADEL_SECRET: `${"a".repeat(32)},${"b".repeat(32)}`,
  ZITADEL_SESSION_IDLE: "60",
  ZITADEL_SESSION_MAX: "120",
};

describe("FromEnv", () => {
  it("keeps the internal parts out of the public module", async () => {
    const found = Object.keys(await import("../../src/config/index.ts"));
    for (const name of ["checkConfig", "checkSignInOptions"]) {
      expect(found).not.toContain(name);
    }
  });
  it("reads every variable", () => {
    const config = ZitadelAuthConfig.fromEnv(env);
    expect(config.lifetime).toEqual({ idleSeconds: 60, maxSeconds: 120 });
    expect(config.secrets).toHaveLength(2);
    expect(config.clientSecret).toBeUndefined();
    expect(Object.isFrozen(config)).toBe(true);
  });

  it("needs no client ID to check tokens", () => {
    const config = ZitadelAuthConfig.fromEnv({ ZITADEL_ISSUER: "https://a.example" });
    expect(config.clientId).toBeUndefined();
  });

  it("needs only two variables without web login", () => {
    const config = ZitadelAuthConfig.fromEnv({
      ZITADEL_ISSUER: "https://a.example",
      ZITADEL_CLIENT_ID: "c",
    });
    expect(config.redirectUrl).toBeUndefined();
  });
});

describe("FromEnvNamesTheVariable", () => {
  it.each([
    "ZITADEL_ISSUER",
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

  it.each([
    ["ZITADEL_ISSUER", ""],
    ["ZITADEL_CLIENT_ID", ""],
    ["ZITADEL_SESSION_IDLE", "x"],
    ["ZITADEL_SESSION_MAX", "0"],
    ["ZITADEL_SECRET", "a,,b"],
  ])("names the wrong variable %s set to %j", (name, value) => {
    expect(() => ZitadelAuthConfig.fromEnv({ ...env, [name]: value })).toThrow(name);
  });
});

describe("WithDefaults", () => {
  const base = { issuer: "https://a.example" as never, clientId: "app" as never };

  it("fills the leeway and the return address", () => {
    const config = checkConfig(base);
    expect(config.leewaySeconds).toBe(60);
    expect(config.defaultReturnTo).toBe("/");
    expect(config.redirectUrl).toBeUndefined();
  });

  it("keeps a leeway of 0", () => {
    expect(checkConfig({ ...base, leewaySeconds: 0 }).leewaySeconds).toBe(0);
  });

  it("keeps a leeway of 5 minutes", () => {
    expect(checkConfig({ ...base, leewaySeconds: 300 }).leewaySeconds).toBe(300);
  });

  it("refuses web settings without a client ID", () => {
    expect(() => checkConfig({ ...ZitadelAuthConfig.fromEnv(env), clientId: undefined })).toThrow(
      "config_invalid (clientId)",
    );
  });

  it.each([
    ["issuer", { issuer: "http://id.example.com" }],
    ["clientId", { clientId: "" }],
    ["defaultReturnTo", { defaultReturnTo: "//evil.example" }],
    ["leewaySeconds", { leewaySeconds: -1 }],
    ["leewaySeconds", { leewaySeconds: 301 }],
    ["leewaySeconds", { leewaySeconds: Number.POSITIVE_INFINITY }],
  ])("refuses a wrong %s", (field, change) => {
    expect(() => checkConfig({ ...base, ...(change as object) })).toThrow(
      `config_invalid (${field})`,
    );
  });
});

describe("ValidateWebLogin", () => {
  const base = ZitadelAuthConfig.fromEnv(env);

  it("accepts complete web settings", () => {
    expect(() => checkConfig(base)).not.toThrow();
  });

  it.each([
    ["redirectUrl", { redirectUrl: "http://app.example/cb" }],
    ["redirectUrl", { redirectUrl: "https://app.example/cb#part" }],
    ["redirectUrl", { redirectUrl: "https://app.example/cb#" }],
    ["secrets", { secrets: [ZitadelSecret.from("short")] }],
    ["lifetime.max", { lifetime: { idleSeconds: 10, maxSeconds: 5 } }],
  ])("refuses a wrong %s", (field, change) => {
    expect(() => checkConfig({ ...base, ...change })).toThrow(`config_invalid (${field})`);
  });

  it.each([
    ["redirectUrl", { redirectUrl: undefined }],
    ["secrets", { secrets: undefined }],
    ["lifetime", { lifetime: undefined }],
  ])("refuses a missing %s", (field, change) => {
    expect(() => checkConfig({ ...base, ...change })).toThrow(`config_invalid (${field})`);
  });

  it("refuses an idle time of 0", () => {
    const lifetime = { idleSeconds: 0, maxSeconds: 5 };
    expect(() => checkConfig({ ...base, lifetime })).toThrow("config_invalid (lifetime.idle)");
  });
});

const vectors = {
  description:
    "Hosted mode. The project is abc and the login page is /login unless a case says otherwise. Compare the query of a redirect as parameters, not as text.",
  loginPaths: {
    valid: ["/login", "/auth/sign-in", "/login/", "/login?lang=de", "/a.b/login"],
    invalid: [
      "",
      "login",
      "//evil.example",
      "https://evil.example/login",
      "/\\evil.example",
      "/a//b",
      "/../admin",
      "/a/%2e%2e/b",
      "/./login",
      "/\tlogin",
      "/log\nin",
    ],
  },
  signInOptions: {
    valid: [
      {},
      {
        accountName: "ada@example.com",
        flowPurpose: "reauth",
        teamId: "acme",
      },
      {
        flowPurpose: "link_account",
      },
    ],
    invalid: [
      {
        flowPurpose: "other",
      },
      {
        accountName:
          "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa",
      },
      {
        accountName: "a\u0000b",
      },
      {
        accountName: "a‮b",
      },
      {
        teamId:
          "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa",
      },
      {
        teamId: "a\nb",
      },
    ],
  },
  loginRedirects: [
    {
      name: "next holds the path and the query",
      loginPath: "/login",
      request: "/reports?tab=open",
      options: {},
      path: "/login",
      query: {
        next: "/reports?tab=open",
      },
    },
    {
      name: "sign-in options go beside next",
      loginPath: "/login",
      request: "/a",
      options: {
        accountName: "ada@example.com",
        flowPurpose: "reauth",
        teamId: "acme",
      },
      path: "/login",
      query: {
        next: "/a",
        account_name: "ada@example.com",
        flow_purpose: "reauth",
        team_id: "acme",
      },
    },
    {
      name: "an earlier next is not nested",
      loginPath: "/login",
      request: "/a?next=%2Fb&x=1",
      options: {},
      path: "/login",
      query: {
        next: "/a?x=1",
      },
    },
    {
      name: "the login path keeps its query but not its next",
      loginPath: "/login?lang=de&next=%2Fz",
      request: "/a",
      options: {},
      path: "/login",
      query: {
        lang: "de",
        next: "/a",
      },
    },
  ],
  pendingSignIn: {
    pending: [
      "auth_request=1",
      "flow=abc",
      "flow=",
      "flow_purpose=profiling",
      "flow_purpose=reauth",
      "flow_purpose=link_account",
    ],
    none: ["", "flow_purpose=login", "flow_purpose=register", "flow_purpose=recovery", "next=%2Fa"],
  },
  probe: [
    {
      name: "live",
      status: 200,
      body: {
        session_id: "s",
        project_id: "abc",
        user_id: "ada",
        user: {
          identifier: "ada@example.com",
          identifier_property: "email",
          display: "Ada",
        },
      },
      verdict: "live",
    },
    {
      name: "unauthorized",
      status: 401,
      body: {
        code: "auth.unauthorized",
      },
      verdict: "refused",
    },
    {
      name: "session not found",
      status: 404,
      body: {
        code: "sess.not_found",
      },
      verdict: "refused",
    },
    {
      name: "route not found",
      status: 404,
      body: {
        code: "req.not_found",
      },
      verdict: "undecided",
    },
    {
      name: "bare not found",
      status: 404,
      body: {},
      verdict: "undecided",
    },
    {
      name: "another project",
      status: 403,
      body: {
        code: "sess.project_mismatch",
      },
      verdict: "anonymous",
    },
    {
      name: "forbidden",
      status: 403,
      body: {
        code: "auth.forbidden",
      },
      verdict: "undecided",
    },
    {
      name: "answer of another project",
      status: 200,
      body: {
        session_id: "s",
        project_id: "abcd",
        user_id: "ada",
      },
      verdict: "anonymous",
    },
    {
      name: "no user",
      status: 200,
      body: {
        session_id: "s",
        project_id: "abc",
      },
      verdict: "anonymous",
    },
    {
      name: "not JSON",
      status: 200,
      body: "<html>",
      verdict: "undecided",
    },
    {
      name: "server error",
      status: 500,
      body: {},
      verdict: "undecided",
    },
    {
      name: "rate limit",
      status: 429,
      body: {},
      verdict: "undecided",
    },
  ],
  cookieNames: [
    {
      project: "abc",
      secure: true,
      name: "__Host-zitadel_session_abc",
      shared: "__Host-zitadel_session",
    },
    {
      project: "abc",
      secure: false,
      name: "zitadel_session_abc",
      shared: "zitadel_session",
    },
    {
      project: "a b;c",
      secure: true,
      name: "__Host-zitadel_session_a%20b%3Bc",
      shared: "__Host-zitadel_session",
    },
  ],
  proxyPaths: {
    forwarded: [
      "/__nextgen/api/v1/projects/abc/sessions/me",
      "/__nextgen/idp/google/callback",
      "/__nextgen/oauth/abc",
      "/__nextgen/oauth/abc/token",
      "/__nextgen/oauth/abc/.well-known/openid-configuration",
      "/__nextgen/.well-known/oauth-authorization-server/oauth/abc",
      "/__nextgen/.well-known/openid-configuration/oauth/abc",
      "/.well-known/oauth-authorization-server/__nextgen/oauth/abc",
    ],
    refused: [
      "/__nextgen/oauth",
      "/__nextgen/oauth/abcd",
      "/__nextgen/oauth/abcd/token",
      "/__nextgen/oauth/ab",
      "/__nextgen/.well-known/oauth-authorization-server/oauth/abcd",
      "/__nextgen/.well-known/openid-configuration/oauth/abcd",
      "/__nextgen/.well-known/oauth-authorization-server/oauth",
      "/.well-known/oauth-authorization-server/__nextgen/oauth/abcd",
      "/.well-known/oauth-authorization-server/__nextgen/oauth/abc/x",
      "/.well-known/oauth-authorization-server/__nextgen/oauth",
      "/__nextgen/%6Fauth/abc/token",
      "/__nextgen/oauth/abc/../abcd/token",
      "/__nextgen/oauth/abc%2F..%2Fabcd",
      "/__nextgen/admin",
    ],
  },
  forwardedFor: [
    {
      name: "not trusted",
      trust: false,
      peer: "192.0.2.1",
      sent: "203.0.113.9",
      forwarded: "192.0.2.1",
    },
    {
      name: "trusted",
      trust: true,
      peer: "192.0.2.1",
      sent: "203.0.113.9",
      forwarded: "203.0.113.9, 192.0.2.1",
    },
    {
      name: "trusted without a chain",
      trust: true,
      peer: "192.0.2.1",
      sent: "",
      forwarded: "192.0.2.1",
    },
  ],
  meReads: {
    profile: "/api/v1/projects/abc/users/me",
    userSchema: "/api/v1/projects/abc/users/me/schema",
    sessionDetails: "/api/v1/projects/abc/sessions/me",
    sessions: "/api/v1/projects/abc/users/me/sessions",
    passkeys: "/api/v1/projects/abc/users/me/passkeys",
    identityLinks: "/api/v1/projects/abc/users/me/identity_links",
    consents: "/api/v1/projects/abc/users/me/consents",
    passwordState: "/api/v1/projects/abc/users/me/password",
    accessTokens: "/api/v1/platform/users/me/personal_access_tokens",
    teams: "/api/v1/projects/abc/users/me/teams",
  },
} as {
  readonly loginPaths: { readonly valid: string[]; readonly invalid: string[] };
  readonly signInOptions: {
    readonly valid: ZitadelSignInOptions[];
    readonly invalid: ZitadelSignInOptions[];
  };
};

const hostedEnv = {
  ZITADEL_URL: "https://id.example.com",
  ZITADEL_PROJECT_ID: "abc",
  ZITADEL_PROJECT_SECRET: "s",
};

describe("HostedSettingsFromEnv", () => {
  it("reads the three variables", () => {
    const config = ZitadelAuthConfig.fromEnv(hostedEnv);
    expect(isHosted(config)).toBe(true);
    expect([config.issuer, config.projectId]).toEqual(["https://id.example.com", "abc"]);
    expect(config.projectSecret?.reveal()).toBe("s");
  });

  it.each(["ZITADEL_URL", "ZITADEL_PROJECT_SECRET"])("names the missing variable %s", (name) => {
    expect(() => ZitadelAuthConfig.fromEnv({ ...hostedEnv, [name]: undefined })).toThrow(name);
  });
});

describe("AClientIDKeepsTheOIDCSettings", () => {
  it("stays in the OIDC mode with a project ID", () => {
    const config = ZitadelAuthConfig.fromEnv({ ...env, ZITADEL_PROJECT_ID: "abc" });
    expect(isHosted(config)).toBe(false);
    expect([config.issuer, config.clientId]).toEqual(["https://a.example", "c"]);
  });
});

describe("HostedDefaults", () => {
  const config = ZitadelAuthConfig.fromEnv(hostedEnv);

  it("fills the login page and the time limit", () => {
    expect([config.loginPath, config.proxyTimeoutMs]).toEqual(["/login", 5000]);
    expect(config.trustForwardedHeaders).toBeUndefined();
  });

  it.each([
    ["projectSecret", { projectSecret: undefined }],
    ["proxyTimeout", { proxyTimeoutMs: -1 }],
    ["flowPurpose", { signIn: { flowPurpose: "other" } }],
  ])("refuses a wrong %s", (field, change) => {
    expect(() => checkConfig({ ...config, ...change })).toThrow(`config_invalid (${field})`);
  });

  it("needs no web secret with a redirect address", () => {
    const redirectUrl = "https://app.example/auth/callback";
    expect(() => checkConfig({ ...config, redirectUrl })).not.toThrow();
  });
});

describe("LoginPathVectors", () => {
  const base = { issuer: "https://id.example.com" as never, clientId: "app" as never };

  it.each(vectors.loginPaths.valid)("accepts %j", (loginPath) => {
    expect(checkConfig({ ...base, loginPath }).loginPath).toBe(loginPath);
  });

  // Empty means the default.
  it.each(vectors.loginPaths.invalid)("refuses %j", (loginPath) => {
    // An empty setting means the default, so only a path is refused.
    if (loginPath !== "") {
      expect(() => checkConfig({ ...base, loginPath })).toThrow("config_invalid (loginPath)");
    }
    expect(parseLocalPath(loginPath)).toBeUndefined();
  });
});

describe("SignInOptionVectors", () => {
  it.each(vectors.signInOptions.valid)("accepts %j", (options) => {
    expect(() => checkSignInOptions(options)).not.toThrow();
  });

  it.each(vectors.signInOptions.invalid)("refuses %j", (options) => {
    expect(() => checkSignInOptions(options)).toThrow("config_invalid");
  });
});
