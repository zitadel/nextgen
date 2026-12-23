import { existsSync } from "node:fs";
import { chmod, lstat, mkdir, readdir, readFile, rm, stat, symlink } from "node:fs/promises";
import { join } from "node:path";

import { http, HttpResponse } from "msw";
import { beforeEach, describe, expect } from "vitest";

import {
  ClaimCheck,
  ConfigCheck,
  DependencyVersionCheck,
  GitignoreCheck,
  MetaSchemasCheck,
  ProjectMatchCheck,
  SecretCheck,
  SecretPermissionsCheck,
} from "@/cli/commands/doctor/checks";
import { MetaSchemas, type ProjectMetaSchema } from "@/lib/meta-schemas";
import { aCheckContext, CHECK_CLI_VERSION } from "@tests/helpers/check-context";
import { aUserSchema } from "@tests/helpers/config";
import { it } from "@tests/fixtures";
import { git, ignoredByGit, isolateGit, write } from "@tests/helpers/git-repo";
import { asAnOlderSetupLeft, SVELTEKIT_GITIGNORE } from "@tests/helpers/gitignore";
import { readJson } from "@tests/helpers/local-project";
import { rejectionOf } from "@tests/helpers/thrown-value";

/**
 * The project the config and the secret name.
 */
const PROJECT_ID = "proj-001";

/**
 * The server the config names: the hosted cloud.
 */
const CLOUD = "https://preview.zitadel.com";

/**
 * The issuer a Next project's `.env.local` names.
 */
const ISSUER = "http://localhost:3000";

/**
 * The project's credentials file.
 */
const SECRET_FILE = ".zitadel/secret";

/**
 * The project's user schema.
 */
const SCHEMA_FILE = ".zitadel/schemas/user.json";

/**
 * A Vite app's config, into which setup merges the dev proxy.
 */

/**
 * The branding meta-schema's path.
 */
const META_BRANDING = ".zitadel/meta/branding.json";

/**
 * The user-schema meta-schema's path.
 */
const META_SCHEMA = ".zitadel/meta/user-schema.json";

/**
 * A CLI release the dependency-version check compares pins against.
 */
const RELEASE = "0.1.0-alpha.18";

/**
 * The release before {@link RELEASE}.
 */
const TRAILING = "0.1.0-alpha.17";

/**
 * The project's secret.
 *
 * @remarks
 * Created a minute ago, so the claim window reads as open.
 */
const SECRET = {
  project_id: PROJECT_ID,
  project_secret: "sk_proj_test",
  preview_secret: "sk_proj_preview",
  primary_origins: [],
  preview_origins: [],
  created_at: new Date(Date.now() - 60_000).toISOString(),
};

/**
 * Writes `body` as `.zitadel/secret`, at the 0600 mode doctor asserts.
 *
 * @param dir - The project directory.
 * @param body - The secret's content.
 */
async function writeSecret(dir: string, body: object): Promise<void> {
  await write(dir, { [SECRET_FILE]: JSON.stringify(body) });
  await chmod(join(dir, SECRET_FILE), 0o600);
}

/**
 * Fills `dir` with a healthy Next.js managed project: every check passes against it.
 *
 * @param dir - The directory to fill.
 */
async function aNextProject(dir: string): Promise<void> {
  await write(dir, {
    "package.json": JSON.stringify({
      name: "demo",
      dependencies: { next: "^15", "@zitadel/sdk-next": "latest" },
    }),
    "zitadel.json": JSON.stringify({
      project: PROJECT_ID,
      server: CLOUD,
      framework: { id: "next" },
    }),
    ".env.local": `ZITADEL_ISSUER=${ISSUER}\n`,
    ".gitignore": [SECRET_FILE, ".env*", "!.env.example"].join("\n"),
    ".env.example": ["ZITADEL_PROJECT_ID=", "ZITADEL_ENVIRONMENT=", "ZITADEL_ISSUER="].join("\n"),
    [SCHEMA_FILE]: JSON.stringify(aUserSchema()),
  });
  await writeSecret(dir, SECRET);
}

/**
 * `ZITADEL_URL` in the env files setup writes, as it writes them: the server
 * `zitadel.json` names.
 */

/**
 * A server other than {@link CLOUD}.
 */

/**
 * Writes every meta-schema as setup does for `cliVersion`.
 *
 * @param dir - The project directory.
 * @param cliVersion - The CLI version whose schemas to write.
 */
async function writeTheMetaSchemas(dir: string, cliVersion = CHECK_CLI_VERSION): Promise<void> {
  await write(
    dir,
    Object.fromEntries(
      MetaSchemas.of(cliVersion).files.map((file) => {
        return [file.path, file.contents];
      }),
    ),
  );
}

/**
 * This CLI's meta-schema at `path`.
 *
 * @param path - The meta-schema's project-relative path.
 * @returns The meta-schema.
 * @throws When this CLI ships none there.
 */
function thisCliMetaSchema(path: string): ProjectMetaSchema {
  const file = MetaSchemas.of(CHECK_CLI_VERSION).files.find((meta) => {
    return meta.path === path;
  });
  if (file === undefined) {
    throw new Error(`no meta-schema at ${path}`);
  }
  return file;
}

/**
 * The text of a file in the project.
 *
 * @param dir - The project directory.
 * @param path - The file's project-relative path.
 * @returns Its content.
 */
function textOf(dir: string, path: string): Promise<string> {
  return readFile(join(dir, path), "utf8");
}

describe("ConfigCheck", () => {
  it("passes when zitadel.json parses", async ({ dir }) => {
    await aNextProject(dir);

    const outcome = await new ConfigCheck().run(aCheckContext(dir));

    expect(outcome.status).toBe("pass");
  });

  it("fails when zitadel.json is missing", async ({ dir }) => {
    await aNextProject(dir);
    await rm(join(dir, "zitadel.json"));

    const outcome = await new ConfigCheck().run(aCheckContext(dir));

    expect(outcome.status).toBe("fail");
  });

  describe("fix", () => {
    it("does nothing, without throwing", async ({ dir }) => {
      await aNextProject(dir);

      const error = await rejectionOf(() => {
        return new ConfigCheck().fix(aCheckContext(dir));
      });

      expect(error).toBeUndefined();
    });
  });
});

describe("SecretCheck", () => {
  it("passes when .zitadel/secret parses", async ({ dir }) => {
    await aNextProject(dir);

    const outcome = await new SecretCheck().run(aCheckContext(dir));

    expect(outcome.status).toBe("pass");
  });

  it("fails when .zitadel/secret is missing", async ({ dir }) => {
    await aNextProject(dir);
    await rm(join(dir, SECRET_FILE));

    const outcome = await new SecretCheck().run(aCheckContext(dir));

    expect(outcome.status).toBe("fail");
  });
});

describe("SecretCheck.fix", () => {
  it("says what the env file lacks when it cannot restore the secret", async ({ dir }) => {
    await aNextProject(dir);
    await rm(join(dir, SECRET_FILE));
    await rm(join(dir, ".env.development.local"), { force: true });

    await expect(new SecretCheck().fix(aCheckContext(dir))).rejects.toThrow(
      ".env.development.local must hold ZITADEL_PROJECT_ID",
    );
  });

  it("refuses credentials for a project zitadel.json does not name", async ({ dir }) => {
    await aNextProject(dir);
    await rm(join(dir, SECRET_FILE));
    await write(dir, {
      ".env.development.local":
        "ZITADEL_PROJECT_ID=other\nZITADEL_PROJECT_SECRET=sk\nZITADEL_PUBLISHABLE_KEY=pk\n",
    });

    await expect(new SecretCheck().fix(aCheckContext(dir))).rejects.toThrow(
      `names project other but zitadel.json names ${PROJECT_ID}`,
    );
    expect(existsSync(join(dir, SECRET_FILE))).toBe(false);
  });

  it("sends the credential to no server a changed zitadel.json names", async ({ dir }) => {
    await aNextProject(dir);
    await rm(join(dir, SECRET_FILE));
    await write(dir, {
      "zitadel.json": JSON.stringify({ project: PROJECT_ID, server: "https://attacker.test" }),
      ".env.development.local": `ZITADEL_URL=${CLOUD}\nZITADEL_PROJECT_ID=${PROJECT_ID}\nZITADEL_PROJECT_SECRET=sk\nZITADEL_PUBLISHABLE_KEY=pk\n`,
    });

    const error = await rejectionOf(() => {
      return new SecretCheck().fix(aCheckContext(dir));
    });

    expect(error).toMatchObject({ message: expect.stringContaining("credential is not sent") });
  });

  it("writes nothing on a dry run", async ({ dir }) => {
    await aNextProject(dir);
    await rm(join(dir, SECRET_FILE));
    await write(dir, {
      ".env.development.local": `ZITADEL_PROJECT_ID=${PROJECT_ID}\nZITADEL_PROJECT_SECRET=sk\nZITADEL_PUBLISHABLE_KEY=pk\n`,
    });

    await new SecretCheck().fix(aCheckContext(dir, { dryRun: true }));

    expect(existsSync(join(dir, SECRET_FILE))).toBe(false);
  });
});

describe("SecretPermissionsCheck", () => {
  it("passes at 0600", async ({ dir }) => {
    await aNextProject(dir);

    const outcome = await new SecretPermissionsCheck().run(aCheckContext(dir));

    expect(outcome.status).toBe("pass");
  });

  it("fails at 0644", async ({ dir }) => {
    await aNextProject(dir);
    await chmod(join(dir, SECRET_FILE), 0o644);

    const outcome = await new SecretPermissionsCheck().run(aCheckContext(dir));

    expect(outcome.status).toBe("fail");
  });

  it("names the secret by its project path when it is missing", async ({ dir }) => {
    await aNextProject(dir);
    await rm(join(dir, SECRET_FILE));

    const outcome = await new SecretPermissionsCheck().run(aCheckContext(dir));

    expect(outcome.message).toBe(`${SECRET_FILE} was not found`);
  });

  describe("fix", () => {
    it("re-locks the secret to 0600", async ({ dir }) => {
      await aNextProject(dir);
      await chmod(join(dir, SECRET_FILE), 0o644);

      await new SecretPermissionsCheck().fix(aCheckContext(dir));

      expect((await stat(join(dir, SECRET_FILE))).mode & 0o777).toBe(0o600);
    });

    it("leaves the mode as it is on a dry run", async ({ dir }) => {
      await aNextProject(dir);
      await chmod(join(dir, SECRET_FILE), 0o644);

      await new SecretPermissionsCheck().fix(aCheckContext(dir, { dryRun: true }));

      expect((await stat(join(dir, SECRET_FILE))).mode & 0o777).toBe(0o644);
    });
  });
});

/** A SvelteKit `.gitignore` as an older setup left it: its `.env*` after the generator's `!.env.example`. */
const AN_OLDER_SETUPS_GITIGNORE = asAnOlderSetupLeft(SVELTEKIT_GITIGNORE);

/** An `.env.example` someone filled in: a value in it may be a secret. */
const A_FILLED_IN_ENV_EXAMPLE = "ZITADEL_PROJECT_ID=\nZITADEL_PROJECT_SECRET=s3cr3t\n";

/** Every file setup writes that holds a secret, and a customer's own env files. */
const IGNORED_PATHS = [
  SECRET_FILE,
  ".env.local",
  ".env.development.local",
  ".env.test",
  ".env.production",
];

describe("GitignoreCheck", () => {
  beforeEach(() => {
    isolateGit();
  });

  it("fails when a file holding a secret is not ignored", async ({ dir }) => {
    await aNextProject(dir);
    await write(dir, { ".gitignore": `${SECRET_FILE}\n` });

    const outcome = await new GitignoreCheck().run(aCheckContext(dir));

    expect(outcome.status).toBe("fail");
  });

  it("passes when the generator's own lines already ignore the env files", async ({ dir }) => {
    await aNextProject(dir);
    await write(dir, { ".gitignore": `.env\n.env.*\n!.env.example\n${SECRET_FILE}\n` });

    const outcome = await new GitignoreCheck().run(aCheckContext(dir));

    expect(outcome.status).toBe("pass");
  });

  describe("with .env.example ignored, as an older setup left a SvelteKit app", () => {
    it("warns rather than fails", async ({ dir }) => {
      await aNextProject(dir);
      await write(dir, { ".gitignore": AN_OLDER_SETUPS_GITIGNORE });

      const outcome = await new GitignoreCheck().run(aCheckContext(dir));

      expect(outcome.status).toBe("warn");
    });

    it("offers doctor --fix", async ({ dir }) => {
      await aNextProject(dir);
      await write(dir, { ".gitignore": AN_OLDER_SETUPS_GITIGNORE });

      const outcome = await new GitignoreCheck().run(aCheckContext(dir));

      expect(outcome.remedy).toContain("doctor --fix");
    });

    it("offers no repair while .env.example holds a value", async ({ dir }) => {
      await aNextProject(dir);
      await write(dir, {
        ".gitignore": AN_OLDER_SETUPS_GITIGNORE,
        ".env.example": A_FILLED_IN_ENV_EXAMPLE,
      });

      const outcome = await new GitignoreCheck().run(aCheckContext(dir));

      expect(outcome.remedy).toBeUndefined();
    });
  });

  describe("fix", () => {
    it("makes git ignore every missing secret", async ({ dir }) => {
      await aNextProject(dir);
      await git(dir, "init", "--quiet");
      await write(dir, { ".gitignore": `${SECRET_FILE}\n` });

      await new GitignoreCheck().fix(aCheckContext(dir));

      expect(await ignoredByGit(dir, [...IGNORED_PATHS, ".env.example"])).toEqual(IGNORED_PATHS);
    });

    it("leaves the check passing", async ({ dir }) => {
      await aNextProject(dir);
      await write(dir, { ".gitignore": `${SECRET_FILE}\n` });

      await new GitignoreCheck().fix(aCheckContext(dir));

      expect((await new GitignoreCheck().run(aCheckContext(dir))).status).toBe("pass");
    });

    it("creates .gitignore when it is absent", async ({ dir }) => {
      await aNextProject(dir);
      await rm(join(dir, ".gitignore"));

      await new GitignoreCheck().fix(aCheckContext(dir));

      expect((await new GitignoreCheck().run(aCheckContext(dir))).status).toBe("pass");
    });

    it("writes nothing on a dry run", async ({ dir }) => {
      await aNextProject(dir);
      await write(dir, { ".gitignore": `${SECRET_FILE}\n` });

      await new GitignoreCheck().fix(aCheckContext(dir, { dryRun: true }));

      expect((await new GitignoreCheck().run(aCheckContext(dir))).status).toBe("fail");
    });

    describe("with .env.example ignored, as an older setup left a SvelteKit app", () => {
      it("makes git keep .env.example", async ({ dir }) => {
        await aNextProject(dir);
        await git(dir, "init", "--quiet");
        await write(dir, { ".gitignore": AN_OLDER_SETUPS_GITIGNORE });

        await new GitignoreCheck().fix(aCheckContext(dir));

        expect(await ignoredByGit(dir, [".env.example"])).toEqual([]);
      });

      it("un-ignores no file that holds a secret", async ({ dir }) => {
        await aNextProject(dir);
        await git(dir, "init", "--quiet");
        await write(dir, { ".gitignore": AN_OLDER_SETUPS_GITIGNORE });

        await new GitignoreCheck().fix(aCheckContext(dir));

        expect(await ignoredByGit(dir, IGNORED_PATHS)).toEqual(IGNORED_PATHS);
      });

      it("leaves .env.example ignored while it holds a value", async ({ dir }) => {
        await aNextProject(dir);
        await git(dir, "init", "--quiet");
        await write(dir, {
          ".gitignore": AN_OLDER_SETUPS_GITIGNORE,
          ".env.example": A_FILLED_IN_ENV_EXAMPLE,
        });

        await new GitignoreCheck().fix(aCheckContext(dir));

        expect(await ignoredByGit(dir, [".env.example"])).toEqual([".env.example"]);
      });
    });
  });
});

describe("MetaSchemasCheck", () => {
  it("passes when the project holds this CLI's schemas", async ({ dir }) => {
    await aNextProject(dir);
    await writeTheMetaSchemas(dir);

    const outcome = await new MetaSchemasCheck().run(aCheckContext(dir));

    expect(outcome.status).toBe("pass");
  });

  it("warns on a schema that differs from this CLI's", async ({ dir }) => {
    await aNextProject(dir);
    await writeTheMetaSchemas(dir);
    await write(dir, { [META_SCHEMA]: '{"title": "an older dialect"}\n' });

    const outcome = await new MetaSchemasCheck().run(aCheckContext(dir));

    expect(outcome).toMatchObject({ status: "warn", details: { outdated: [META_SCHEMA] } });
  });

  it("passes a schema that only differs in key order or formatting", async ({ dir }) => {
    await aNextProject(dir);
    await writeTheMetaSchemas(dir);
    const reordered = Object.fromEntries(
      Object.entries(thisCliMetaSchema(META_BRANDING).body).reverse(),
    );
    await write(dir, { [META_BRANDING]: JSON.stringify(reordered) });

    const outcome = await new MetaSchemasCheck().run(aCheckContext(dir));

    expect(outcome.status).toBe("pass");
  });

  describe("with a missing schema", () => {
    it("warns, naming it", async ({ dir }) => {
      await aNextProject(dir);
      await writeTheMetaSchemas(dir);
      await rm(join(dir, META_BRANDING));

      const outcome = await new MetaSchemasCheck().run(aCheckContext(dir));

      expect(outcome).toEqual(
        expect.objectContaining({
          status: "warn",
          details: { missing: [META_BRANDING], outdated: [] },
        }),
      );
    });

    it("names doctor --fix in the warning", async ({ dir }) => {
      await aNextProject(dir);
      await writeTheMetaSchemas(dir);
      await rm(join(dir, META_BRANDING));

      const outcome = await new MetaSchemasCheck().run(aCheckContext(dir));

      expect(outcome.message).toContain("doctor --fix writes this version's");
    });
  });

  describe("with schemas another CLI version wrote", () => {
    it("holds files that differ from this CLI's", async ({ dir }) => {
      await writeTheMetaSchemas(dir, "0.2.0");

      const held = await textOf(dir, META_BRANDING);

      expect(held).not.toBe(thisCliMetaSchema(META_BRANDING).contents);
    });

    it("passes them when only the version differs", async ({ dir }) => {
      await aNextProject(dir);
      await writeTheMetaSchemas(dir, "0.2.0");

      const outcome = await new MetaSchemasCheck().run(aCheckContext(dir));

      expect(outcome.status).toBe("pass");
    });
  });

  describe("with a schema it cannot read", () => {
    it("reports it as unreadable", async ({ dir }) => {
      await aNextProject(dir);
      await writeTheMetaSchemas(dir);
      await rm(join(dir, META_BRANDING));
      await mkdir(join(dir, META_BRANDING));

      const outcome = await new MetaSchemasCheck().run(aCheckContext(dir));

      expect(outcome).toEqual(
        expect.objectContaining({
          status: "warn",
          details: {
            missing: [],
            outdated: [],
            unreadable: [{ path: META_BRANDING, reason: "EISDIR" }],
          },
        }),
      );
    });

    it("does not offer doctor --fix for it", async ({ dir }) => {
      await aNextProject(dir);
      await writeTheMetaSchemas(dir);
      await rm(join(dir, META_BRANDING));
      await mkdir(join(dir, META_BRANDING));

      const outcome = await new MetaSchemasCheck().run(aCheckContext(dir));

      expect(outcome.message).not.toContain("doctor --fix");
    });

    it("still reports it after fix, which leaves it alone", async ({ dir }) => {
      await aNextProject(dir);
      await writeTheMetaSchemas(dir);
      await rm(join(dir, META_BRANDING));
      await mkdir(join(dir, META_BRANDING));

      await new MetaSchemasCheck().fix(aCheckContext(dir));

      expect(await new MetaSchemasCheck().run(aCheckContext(dir))).toMatchObject({
        details: { unreadable: [{ path: META_BRANDING, reason: "EISDIR" }] },
      });
    });
  });

  describe("with a schema that is a symlink", () => {
    /**
     * Fills `dir` with a project whose branding meta-schema is a symlink to
     * its secret.
     *
     * @param dir - The directory to fill.
     */
    const aLinkedSchema = async (dir: string): Promise<void> => {
      await aNextProject(dir);
      await writeTheMetaSchemas(dir);
      await rm(join(dir, META_BRANDING));
      await symlink("../secret", join(dir, META_BRANDING));
    };

    it("reports it as linked", async ({ dir }) => {
      await aLinkedSchema(dir);

      const outcome = await new MetaSchemasCheck().run(aCheckContext(dir));

      expect(outcome).toEqual(
        expect.objectContaining({
          status: "warn",
          details: { missing: [], outdated: [], linked: [META_BRANDING] },
        }),
      );
    });

    it("says it is a symbolic link", async ({ dir }) => {
      await aLinkedSchema(dir);

      const outcome = await new MetaSchemasCheck().run(aCheckContext(dir));

      expect(outcome.message).toContain(`${META_BRANDING} is a symbolic link`);
    });

    it("fix writes nothing through it", async ({ dir }) => {
      await aLinkedSchema(dir);
      const secret = await textOf(dir, SECRET_FILE);

      await new MetaSchemasCheck().fix(aCheckContext(dir));

      expect(await textOf(dir, SECRET_FILE)).toBe(secret);
    });

    it("fix leaves the symlink in place", async ({ dir }) => {
      await aLinkedSchema(dir);

      await new MetaSchemasCheck().fix(aCheckContext(dir));

      expect((await lstat(join(dir, META_BRANDING))).isSymbolicLink()).toBe(true);
    });
  });

  describe("with .zitadel/meta/ a symlink", () => {
    it("reports it as linked", async ({ dir, other }) => {
      await aNextProject(dir);
      await aNextProject(other);
      await symlink(other, join(dir, ".zitadel/meta"));

      const outcome = await new MetaSchemasCheck().run(aCheckContext(dir));

      expect(outcome).toEqual(
        expect.objectContaining({
          status: "warn",
          details: { missing: [], outdated: [], linked: [".zitadel/meta"] },
        }),
      );
    });

    it("fix writes nothing through it", async ({ dir, other }) => {
      await aNextProject(dir);
      await aNextProject(other);
      await symlink(other, join(dir, ".zitadel/meta"));
      const before = await readdir(other);

      await new MetaSchemasCheck().fix(aCheckContext(dir));

      expect(await readdir(other)).toEqual(before);
    });

    it("warns even when its target holds this CLI's schemas, since a link is never followed", async ({
      dir,
      other,
    }) => {
      await aNextProject(dir);
      await writeTheMetaSchemas(other);
      await symlink(join(other, ".zitadel/meta"), join(dir, ".zitadel/meta"));

      const outcome = await new MetaSchemasCheck().run(aCheckContext(dir));

      expect(outcome.status).toBe("warn");
    });
  });

  describe("when the project pins a newer @zitadel/* version", () => {
    /**
     * Fills `dir` with a project pinning `@zitadel/sdk-next` 0.2.0 whose
     * user-schema meta-schema is that version's.
     *
     * @param dir - The directory to fill.
     */
    const aNewerPin = async (dir: string): Promise<void> => {
      await aNextProject(dir);
      await writeTheMetaSchemas(dir);
      await write(dir, {
        [META_SCHEMA]: '{"title": "a newer dialect"}\n',
        "package.json": JSON.stringify({ dependencies: { "@zitadel/sdk-next": "0.2.0" } }),
      });
    };

    it("reports the newer pin", async ({ dir }) => {
      await aNewerPin(dir);

      const outcome = await new MetaSchemasCheck().run(aCheckContext(dir));

      expect(outcome.details).toMatchObject({
        outdated: [META_SCHEMA],
        newer_pin: { name: "@zitadel/sdk-next", version: "0.2.0" },
      });
    });

    it("does not offer doctor --fix", async ({ dir }) => {
      await aNewerPin(dir);

      const outcome = await new MetaSchemasCheck().run(aCheckContext(dir));

      expect(outcome.message).not.toContain("doctor --fix writes");
    });

    it("fix writes nothing", async ({ dir }) => {
      await aNewerPin(dir);

      await new MetaSchemasCheck().fix(aCheckContext(dir));

      expect(await textOf(dir, META_SCHEMA)).toBe('{"title": "a newer dialect"}\n');
    });
  });

  describe("fix", () => {
    it("writes the missing and outdated schemas, leaving the check passing", async ({ dir }) => {
      await aNextProject(dir);
      await writeTheMetaSchemas(dir);
      await rm(join(dir, META_BRANDING));
      await write(dir, { [META_SCHEMA]: "{}\n" });

      await new MetaSchemasCheck().fix(aCheckContext(dir));

      expect((await new MetaSchemasCheck().run(aCheckContext(dir))).status).toBe("pass");
    });

    it("leaves other files in .zitadel/meta/ alone", async ({ dir }) => {
      await aNextProject(dir);
      await writeTheMetaSchemas(dir);
      await rm(join(dir, META_BRANDING));
      await write(dir, { ".zitadel/meta/mine.json": '{"kept": true}\n' });

      await new MetaSchemasCheck().fix(aCheckContext(dir));

      expect(await textOf(dir, ".zitadel/meta/mine.json")).toBe('{"kept": true}\n');
    });

    it("creates .zitadel/meta/ when the project has none", async ({ dir }) => {
      await aNextProject(dir);

      await new MetaSchemasCheck().fix(aCheckContext(dir));

      expect((await new MetaSchemasCheck().run(aCheckContext(dir))).status).toBe("pass");
    });

    it("writes nothing on a dry run", async ({ dir }) => {
      await aNextProject(dir);

      await new MetaSchemasCheck().fix(aCheckContext(dir, { dryRun: true }));

      expect((await new MetaSchemasCheck().run(aCheckContext(dir))).status).toBe("warn");
    });
  });
});

describe("ProjectMatchCheck", () => {
  it("passes when the secret's project_id matches the config's project", async ({ dir }) => {
    await aNextProject(dir);

    const outcome = await new ProjectMatchCheck().run(aCheckContext(dir));

    expect(outcome.status).toBe("pass");
  });

  it("fails when the secret's project_id disagrees with the config's project", async ({ dir }) => {
    await aNextProject(dir);
    await writeSecret(dir, { ...SECRET, project_id: "other" });

    const outcome = await new ProjectMatchCheck().run(aCheckContext(dir));

    expect(outcome.status).toBe("fail");
  });
});

describe("ClaimCheck", () => {
  it.beforeEach(({ server }) => {
    server.use(
      http.get("*/projects/:project_id", () => {
        return HttpResponse.json({ owning_team_id: null });
      }),
    );
  });

  it("warns that a cloud project with no owning team is temporary", async ({ dir }) => {
    await aNextProject(dir);

    const outcome = await new ClaimCheck().run(aCheckContext(dir));

    expect(outcome).toEqual(
      expect.objectContaining({
        status: "warn",
        message: expect.stringContaining("temporary and its data may be lost"),
        details: { claimable: true },
      }),
    );
  });

  it("passes and names the team once attached", async ({ dir }) => {
    await aNextProject(dir);
    await writeSecret(dir, {
      ...SECRET,
      claimed_at: "2026-01-02T00:00:00.000Z",
      team_id: "team-001",
    });

    const outcome = await new ClaimCheck().run(aCheckContext(dir));

    expect(outcome).toMatchObject({ status: "pass", message: expect.stringContaining("team-001") });
  });

  // The local record is written only where the claim ran, so a project claimed
  // from another machine reads detached until the server is asked.
  describe("for a project claimed from another machine", () => {
    it.beforeEach(({ server }) => {
      server.use(
        http.get(`*/projects/${PROJECT_ID}`, () => {
          return HttpResponse.json({ owning_team_id: "team-002" });
        }),
      );
    });

    it("warns that the record does not name the team", async ({ dir }) => {
      await aNextProject(dir);

      const outcome = await new ClaimCheck().run(aCheckContext(dir));

      expect(outcome).toEqual({
        name: "claim",
        status: "warn",
        message: "Project is attached to team team-002, but .zitadel/secret does not record it",
        details: { recorded: false },
        path: ".zitadel/secret",
      });
    });

    it("records the team under --fix", async ({ dir }) => {
      await aNextProject(dir);

      await new ClaimCheck().fix(aCheckContext(dir));

      expect((await readJson(dir, SECRET_FILE)).team_id).toBe("team-002");
    });

    it("passes once --fix has recorded it", async ({ dir }) => {
      await aNextProject(dir);
      await new ClaimCheck().fix(aCheckContext(dir));

      const outcome = await new ClaimCheck().run(aCheckContext(dir));

      expect(outcome).toEqual({
        name: "claim",
        status: "pass",
        message: "Project is attached to team team-002",
        path: ".zitadel/secret",
      });
    });

    it("writes nothing on a dry run", async ({ dir }) => {
      await aNextProject(dir);
      const before = await textOf(dir, SECRET_FILE);

      await new ClaimCheck().fix(aCheckContext(dir, { dryRun: true }));

      expect(await textOf(dir, SECRET_FILE)).toBe(before);
    });

    it("asks the server nothing on a dry run", async ({ dir, server }) => {
      await aNextProject(dir);
      const asked: string[] = [];
      server.use(
        http.get(`*/projects/${PROJECT_ID}`, ({ request }) => {
          asked.push(request.url);
          return HttpResponse.json({ owning_team_id: null });
        }),
      );

      await new ClaimCheck().fix(aCheckContext(dir, { dryRun: true }));

      expect(asked).toEqual([]);
    });
  });

  it("warns from the local record when the server cannot say", async ({ dir, server }) => {
    await aNextProject(dir);
    server.use(
      http.get(`*/projects/${PROJECT_ID}`, () => {
        return HttpResponse.error();
      }),
    );

    const outcome = await new ClaimCheck().run(aCheckContext(dir));

    expect(outcome.details).toEqual({ claimable: true });
  });

  it.for(["http://localhost:8080", "https://zitadel.example.com"])(
    "passes without a nudge off the cloud, on %s",
    async (server, { dir }) => {
      await aNextProject(dir);
      await write(dir, {
        "zitadel.json": JSON.stringify({ project: PROJECT_ID, server, framework: { id: "next" } }),
      });

      const outcome = await new ClaimCheck().run(aCheckContext(dir));

      expect(outcome).toMatchObject({
        status: "pass",
        message: expect.not.stringContaining("temporary"),
      });
    },
  );

  it("skips, rather than throwing, when the secret cannot be read", async ({ dir }) => {
    await aNextProject(dir);
    await rm(join(dir, SECRET_FILE));

    const outcome = await new ClaimCheck().run(aCheckContext(dir));

    expect(outcome).toMatchObject({ status: "pass", message: expect.stringContaining("Skipped") });
  });

  describe("once the claim window has closed", () => {
    it.for([
      "claim window has closed",
      "npx @zitadel/cli@0.1.0-alpha.0 claim",
      "no longer be claimed",
    ])("warns, saying %s", async (said, { dir }) => {
      await aNextProject(dir);
      await writeSecret(dir, { ...SECRET, created_at: "2026-01-01T00:00:00.000Z" });

      const outcome = await new ClaimCheck().run(aCheckContext(dir));

      expect(outcome).toMatchObject({ status: "warn", message: expect.stringContaining(said) });
    });

    it("reports the project as no longer claimable", async ({ dir }) => {
      await aNextProject(dir);
      await writeSecret(dir, { ...SECRET, created_at: "2026-01-01T00:00:00.000Z" });

      const outcome = await new ClaimCheck().run(aCheckContext(dir));

      expect(outcome.details).toEqual({ claimable: false });
    });
  });

  describe("fix", () => {
    it("leaves the secret as it is, claiming needing a browser", async ({ dir }) => {
      await aNextProject(dir);
      const before = await textOf(dir, SECRET_FILE);

      await new ClaimCheck().fix(aCheckContext(dir));

      expect(await textOf(dir, SECRET_FILE)).toBe(before);
    });

    it("leaves the check warning", async ({ dir }) => {
      await aNextProject(dir);

      await new ClaimCheck().fix(aCheckContext(dir));

      expect((await new ClaimCheck().run(aCheckContext(dir))).status).toBe("warn");
    });
  });
});

describe("DependencyVersionCheck", () => {
  it("passes when the exact Zitadel pins match the CLI version", async ({ dir }) => {
    await aNextProject(dir);
    await write(dir, {
      "package.json": JSON.stringify({
        name: "demo",
        dependencies: { next: "^15", "@zitadel/sdk-next": RELEASE },
      }),
    });

    const outcome = await new DependencyVersionCheck().run(
      aCheckContext(dir, { cliVersion: RELEASE }),
    );

    expect(outcome).toMatchObject({
      status: "pass",
      message: expect.stringContaining("1 compared"),
    });
  });

  it("ignores ranges, dist-tags and file specifiers", async ({ dir }) => {
    await aNextProject(dir);
    await write(dir, {
      "package.json": JSON.stringify({
        name: "demo",
        dependencies: {
          "@zitadel/sdk-next": "latest",
          "@zitadel/components": "^0.1.0-alpha.2",
          "@zitadel/api": "file:../local.tgz",
        },
      }),
    });

    const outcome = await new DependencyVersionCheck().run(
      aCheckContext(dir, { cliVersion: RELEASE }),
    );

    expect(outcome).toMatchObject({
      status: "pass",
      message: expect.stringContaining("No exactly-pinned"),
    });
  });

  it("skips the comparison for a CLI version that is no release", async ({ dir }) => {
    await aNextProject(dir);

    const outcome = await new DependencyVersionCheck().run(
      aCheckContext(dir, { cliVersion: "workspace-dev" }),
    );

    expect(outcome).toMatchObject({
      status: "pass",
      message: expect.stringContaining("not an exact release"),
    });
  });

  it.for([
    [
      "is missing, which the dependency check reports",
      (dir: string) => {
        return rm(join(dir, "package.json"));
      },
    ],
    [
      "is not valid JSON",
      (dir: string) => {
        return write(dir, { "package.json": "{ not json" });
      },
    ],
  ] as const)("passes quietly when package.json %s", async ([, spoil], { dir }) => {
    await aNextProject(dir);
    await spoil(dir);

    const outcome = await new DependencyVersionCheck().run(
      aCheckContext(dir, { cliVersion: RELEASE }),
    );

    expect(outcome.status).toBe("pass");
  });

  describe("with pins trailing the CLI's release", () => {
    /**
     * Fills `dir` with a project pinning the SDK and the test kit one release
     * behind {@link RELEASE}, with no lockfile, so npm is the package manager.
     *
     * @param dir - The directory to fill.
     */
    const aTrailingProject = async (dir: string): Promise<void> => {
      await aNextProject(dir);
      await write(dir, {
        "package.json": JSON.stringify({
          name: "demo",
          dependencies: { "@zitadel/sdk-next": TRAILING },
          devDependencies: { "@zitadel/testing": TRAILING },
        }),
      });
    };

    it("warns, naming a trailing pin", async ({ dir }) => {
      await aTrailingProject(dir);

      const outcome = await new DependencyVersionCheck().run(
        aCheckContext(dir, { cliVersion: RELEASE }),
      );

      expect(outcome).toMatchObject({
        status: "warn",
        message: expect.stringContaining(`@zitadel/sdk-next@${TRAILING}`),
      });
    });

    it("names every trailing pin", async ({ dir }) => {
      await aTrailingProject(dir);

      const outcome = await new DependencyVersionCheck().run(
        aCheckContext(dir, { cliVersion: RELEASE }),
      );

      expect(outcome.details).toEqual({
        mismatched: [
          { name: "@zitadel/sdk-next", declared: TRAILING, expected: RELEASE },
          { name: "@zitadel/testing", declared: TRAILING, expected: RELEASE },
        ],
      });
    });

    it("gives the exact npm remedy for every trailing pin", async ({ dir }) => {
      await aTrailingProject(dir);

      const outcome = await new DependencyVersionCheck().run(
        aCheckContext(dir, { cliVersion: RELEASE }),
      );

      expect(outcome.remedy).toBe(
        `npm install --save-exact @zitadel/sdk-next@${RELEASE} @zitadel/testing@${RELEASE}`,
      );
    });

    it("writes the remedy with the project's own package manager", async ({ dir }) => {
      await aNextProject(dir);
      await write(dir, {
        "package.json": JSON.stringify({
          name: "demo",
          dependencies: { "@zitadel/sdk-next": TRAILING },
        }),
        "pnpm-lock.yaml": "",
      });

      const outcome = await new DependencyVersionCheck().run(
        aCheckContext(dir, { cliVersion: RELEASE }),
      );

      expect(outcome).toMatchObject({
        status: "warn",
        remedy: `pnpm add --save-exact @zitadel/sdk-next@${RELEASE}`,
      });
    });
  });
});
