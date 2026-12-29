import { lstat, mkdir, mkdtemp, readFile, rm, symlink, writeFile } from "node:fs/promises";
import { tmpdir } from "node:os";
import { join } from "node:path";

import {
  publishConnectionBodyConnectionOidcAuthorizationEndpointRegExp,
  publishConnectionBodyConnectionOidcIssuerRegExp,
  publishConnectionBodyConnectionOidcJwksUriRegExp,
  publishConnectionBodyConnectionOidcTokenEndpointRegExp,
  publishConnectionBodyConnectionOidcUserinfoEndpointRegExp,
} from "@zitadel/api/generated/endpoints/zitadelNextGen.zod";
import { afterEach, beforeEach, describe, expect, it } from "vitest";

import { IdpDouble } from "../../src/idp";
import {
  copyConfiguration,
  disposableClientSecrets,
  ENDPOINT,
  ISSUER,
  pointConnectionsAtDouble,
} from "../../src/workspace";

const double = { issuer: (slug: string) => `http://127.0.0.1:9999/${slug}` };

const google = {
  slug: "google",
  oidc: {
    issuer: "https://accounts.google.com",
    client_id: "${{ GOOGLE_CLIENT_ID }}",
    client_secret: "${{ GOOGLE_CLIENT_SECRET }}",
    scopes: ["openid", "email"],
  },
};

describe("copyConfiguration", () => {
  let root: string;
  let developer: string;
  let copy: string;

  beforeEach(async () => {
    root = await mkdtemp(join(tmpdir(), "checks-workspace-"));
    developer = join(root, "developer");
    copy = join(root, "copy");
    await mkdir(join(developer, ".zitadel"), { recursive: true });
    await mkdir(copy);
  });

  afterEach(async () => {
    await rm(root, { recursive: true, force: true });
  });

  it("copies a linked connection as a file, so rewriting the copy leaves the developer's file alone", async () => {
    const shared = join(root, "shared-google.json");
    await writeFile(shared, JSON.stringify(google));
    await mkdir(join(developer, ".zitadel", "connections"));
    await symlink(shared, join(developer, ".zitadel", "connections", "google.json"));

    await copyConfiguration(developer, copy);
    await pointConnectionsAtDouble(join(copy, ".zitadel"), double);

    const copied = join(copy, ".zitadel", "connections", "google.json");
    expect(JSON.parse(await readFile(copied, "utf8")).oidc.issuer).toBe(
      "http://127.0.0.1:9999/google",
    );
    expect(JSON.parse(await readFile(shared, "utf8"))).toEqual(google);
    expect((await lstat(copied)).isSymbolicLink()).toBe(false);
  });

  it("copies a linked folder as a folder of files", async () => {
    const shared = join(root, "shared-connections");
    await mkdir(shared);
    await writeFile(join(shared, "google.json"), JSON.stringify(google));
    await symlink(shared, join(developer, ".zitadel", "connections"));

    await copyConfiguration(developer, copy);
    await pointConnectionsAtDouble(join(copy, ".zitadel"), double);

    expect((await lstat(join(copy, ".zitadel", "connections"))).isSymbolicLink()).toBe(false);
    expect(JSON.parse(await readFile(join(shared, "google.json"), "utf8"))).toEqual(google);
  });

  it("leaves out what is not configuration", async () => {
    await writeFile(join(developer, ".zitadel", "secret"), "theirs");
    await writeFile(join(developer, ".zitadel", "checks.json"), '{"promises":[]}');
    await mkdir(join(developer, ".zitadel", "policies"));
    await writeFile(join(developer, ".zitadel", "policies", "password.json"), "{}");

    await copyConfiguration(developer, copy);

    await expect(lstat(join(copy, ".zitadel", "secret"))).rejects.toThrow();
    await expect(lstat(join(copy, ".zitadel", "checks.json"))).rejects.toThrow();
    await expect(
      readFile(join(copy, ".zitadel", "policies", "password.json"), "utf8"),
    ).resolves.toBe("{}");
  });
});

describe("pointConnectionsAtDouble", () => {
  let dir: string;

  beforeEach(async () => {
    dir = await mkdtemp(join(tmpdir(), "checks-connections-"));
    await mkdir(join(dir, "connections"));
  });

  afterEach(async () => {
    await rm(dir, { recursive: true, force: true });
  });

  const at = "http://127.0.0.1:9999/google";

  /** What the copy says once a connection with these `oidc` settings was pointed at the double. */
  async function pointed(oidc: unknown) {
    const path = join(dir, "connections", "google.json");
    await writeFile(path, JSON.stringify({ ...google, oidc }));
    const variables = await pointConnectionsAtDouble(dir, double);
    return { oidc: JSON.parse(await readFile(path, "utf8")).oidc, variables };
  }

  it("sets the variables a connection names, and keeps the rest as it is written", async () => {
    const written = {
      ...google.oidc,
      pkce_enabled: false,
      token_endpoint_auth_method: "client_secret_post",
      a_typo: true,
    };

    await expect(pointed(written)).resolves.toEqual({
      oidc: { ...written, issuer: at },
      variables: {
        GOOGLE_CLIENT_ID: { value: IdpDouble.clientId, secret: false },
        GOOGLE_CLIENT_SECRET: { value: IdpDouble.clientSecret, secret: true },
      },
    });
  });

  it("takes the place of a client id written out", async () => {
    const { oidc, variables } = await pointed({ ...google.oidc, client_id: "123.apps.example" });

    expect(oidc.client_id).toBe(IdpDouble.clientId);
    expect(Object.keys(variables)).toEqual(["GOOGLE_CLIENT_SECRET"]);
  });

  it("answers at every endpoint a connection names, and adds none", async () => {
    const { oidc } = await pointed({
      ...google.oidc,
      authorization_endpoint: "https://accounts.google.com/o/oauth2/v2/auth",
      jwks_uri: "https://www.googleapis.com/oauth2/v3/certs?v=1",
    });

    expect(oidc).toMatchObject({
      authorization_endpoint: `${at}/authorize`,
      jwks_uri: `${at}/jwks`,
    });
    expect(oidc).not.toHaveProperty("token_endpoint");
    expect(oidc).not.toHaveProperty("userinfo_endpoint");
  });

  it.each([
    ["client_secret", undefined],
    ["client_secret", "written-out"],
    ["client_secret", "Bearer ${{ GOOGLE_CLIENT_SECRET }}"],
    ["client_id", undefined],
    ["client_id", ""],
    ["client_id", "x".repeat(513)],
    ["client_id", "app-${{ GOOGLE_CLIENT_ID }}"],
    ["issuer", undefined],
    ["issuer", "accounts.google.com"],
    ["issuer", "http://accounts.google.com"],
    ["token_endpoint", "/token"],
    ["scopes", "openid"],
  ])("leaves what a deploy refuses for the apply to refuse: %s %s", async (name, value) => {
    const { oidc } = await pointed({ ...google.oidc, [name]: value });

    expect(oidc[name]).toBe(value);
  });

  it("goes by the addresses the contract takes", () => {
    expect(ISSUER.source).toBe(publishConnectionBodyConnectionOidcIssuerRegExp.source);
    for (const { source } of [
      publishConnectionBodyConnectionOidcAuthorizationEndpointRegExp,
      publishConnectionBodyConnectionOidcTokenEndpointRegExp,
      publishConnectionBodyConnectionOidcUserinfoEndpointRegExp,
      publishConnectionBodyConnectionOidcJwksUriRegExp,
    ]) {
      expect(ENDPOINT.source).toBe(source);
    }
  });
});

describe("disposableClientSecrets", () => {
  let dir: string;

  beforeEach(async () => {
    dir = await mkdtemp(join(tmpdir(), "checks-secrets-"));
    await mkdir(join(dir, "applications"), { recursive: true });
  });

  afterEach(async () => {
    await rm(dir, { recursive: true, force: true });
  });

  it("gives each secret a confidential client names a value of its own", async () => {
    await writeFile(
      join(dir, "applications", "web.json"),
      JSON.stringify({
        name: "Web",
        clients: [
          { client_id: "web", type: "confidential", secret: "${{ WEB_CLIENT_SECRET }}" },
          { client_id: "admin", secret: "${{  ADMIN_SECRET }}" },
          { client_id: "no-secret" },
        ],
      }),
    );

    const variables = await disposableClientSecrets(dir);

    expect(Object.keys(variables).sort()).toEqual(["ADMIN_SECRET", "WEB_CLIENT_SECRET"]);
    expect(variables.WEB_CLIENT_SECRET?.secret).toBe(true);
    expect(variables.WEB_CLIENT_SECRET?.value).toHaveLength(43);
    expect(variables.WEB_CLIENT_SECRET?.value).not.toBe(variables.ADMIN_SECRET?.value);
  });

  it("sets nothing where the configuration declares no applications", async () => {
    await rm(join(dir, "applications"), { recursive: true });

    await expect(disposableClientSecrets(dir)).resolves.toEqual({});
  });
});
