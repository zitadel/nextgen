import { lstat, mkdir, mkdtemp, readFile, rm, symlink, writeFile } from "node:fs/promises";
import { tmpdir } from "node:os";
import { join } from "node:path";

import { afterEach, beforeEach, describe, expect, it } from "vitest";

import {
  copyConfiguration,
  disposableClientSecrets,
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
