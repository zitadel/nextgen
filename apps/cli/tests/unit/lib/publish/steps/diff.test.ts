import type { SetupServer } from "msw/node";
import { describe, expect } from "vitest";

import type { StepContext, StepResult } from "@/lib/publish/pipeline";
import { diffStep } from "@/lib/publish/steps/diff";
import { DiskStore } from "@/lib/zitadel";
import { answering, projectOf } from "@tests/helpers/api-answers";
import { aConfig } from "@tests/helpers/config";
import { it } from "@tests/fixtures";
import { commitAll, git, write } from "@tests/helpers/git-repo";
import { aLiveConfiguration, PROJECT_ID } from "@tests/helpers/records";
import { aStepContext } from "@tests/helpers/step-context";

/**
 * The configuration the project serves, as far as the diff reads it.
 */
type Live = Readonly<{
  /**
   * The commit it was applied from.
   */
  sha?: string;
  /**
   * Whether it was applied from an uncommitted tree.
   */
  dirty?: boolean;
}>;

/**
 * An OSC 52 sequence, which writes the reader's clipboard when a terminal prints it.
 */
const CLIPBOARD_WRITE = "\u001b]52;c;cHduZWQ=\u0007";

/**
 * An SGR sequence that conceals the text after it, so a line of a diff prints invisible.
 */
const CONCEAL = "\u001b[8m";

/**
 * A commit that is in no repository.
 */
const FOREIGN_SHA = "0123456789abcdef";

/**
 * The user schema the live commit holds.
 */
const SCHEMA = ".zitadel/schemas/user.json";

/**
 * The context of a run in `cwd` against a project that serves `live`.
 *
 * @param server - The test's MSW server, which answers the configuration read.
 * @param cwd - The project directory, whose disk is the store.
 * @param live - What the project serves, or undefined for nothing.
 * @param overrides - Fields to set in place of the defaults.
 * @returns The context.
 */
function aRunIn(
  server: SetupServer,
  cwd: string,
  live: Live | undefined,
  overrides: Partial<StepContext> = {},
): StepContext {
  answering(
    server,
    "getConfiguration",
    live === undefined
      ? aLiveConfiguration({ revision: null, applied_at: null })
      : aLiveConfiguration({ git_sha: live.sha ?? null, git_dirty: live.dirty ?? false }),
  );
  return aStepContext({
    cwd,
    store: new DiskStore(cwd),
    json: false,
    ...overrides,
  });
}

/**
 * Makes `cwd` a repository whose one commit holds a user schema, as the live
 * configuration was applied from.
 *
 * @param cwd - The project directory.
 * @returns The commit.
 */
async function aLiveCommit(cwd: string): Promise<string> {
  await git(cwd, "init", "--quiet");
  await write(cwd, { [SCHEMA]: '{ "type": "object" }\n' });
  await commitAll(cwd, "initial");
  return (await git(cwd, "rev-parse", "HEAD")).trim();
}

/**
 * What the step told the person, as the pipeline would print it.
 *
 * @param result - What the step reported.
 * @returns Its notices, joined.
 */
function shown(result: StepResult | undefined): string {
  return result?.notices?.join("") ?? "";
}

describe("diffStep", () => {
  it("reads what the project serves", async ({ dir, server }) => {
    const read = answering(server, "getConfiguration", aLiveConfiguration({ revision: null }));
    const context = aStepContext({
      cwd: dir,
      store: new DiskStore(dir),
    });

    await diffStep.run(context);

    expect(
      read.map(({ url }) => {
        return projectOf(url);
      }),
    ).toEqual([PROJECT_ID]);
  });

  describe("rendered for a terminal", () => {
    it("says there is nothing to diff against before the first deploy", async ({ dir, server }) => {
      const result = await diffStep.run(aRunIn(server, dir, undefined));

      expect(shown(result)).toContain("No diff available: nothing is deployed yet");
    });

    it("says so when the live commit is not in this repository", async ({ dir, server }) => {
      const result = await diffStep.run(aRunIn(server, dir, { sha: FOREIGN_SHA }));

      expect(shown(result)).toContain("0123456789ab is not in this repository's history");
    });

    it("refuses to diff against a configuration applied from an uncommitted tree", async ({
      dir,
      server,
    }) => {
      const result = await diffStep.run(aRunIn(server, dir, { sha: FOREIGN_SHA, dirty: true }));

      expect(shown(result)).toContain("No reliable diff available");
    });

    it("names the uncommitted baseline's commit, so the reader can check it", async ({
      dir,
      server,
    }) => {
      const result = await diffStep.run(aRunIn(server, dir, { sha: FOREIGN_SHA, dirty: true }));

      expect(shown(result)).toContain("0123456789ab");
    });

    it("shows an added application, with its redirect URIs", async ({ dir, server }) => {
      const sha = await aLiveCommit(dir);
      await write(dir, {
        ".zitadel/applications/shop.json": '{ "redirect_uris": ["https://shop.test/cb"] }\n',
      });

      const result = await diffStep.run(aRunIn(server, dir, { sha }));

      expect(shown(result)).toContain('+{ "redirect_uris": ["https://shop.test/cb"] }');
    });

    it("prints the diff against the live commit", async ({ dir, server }) => {
      const sha = await aLiveCommit(dir);
      await write(dir, { [SCHEMA]: '{ "type": "string" }\n' });

      const result = await diffStep.run(aRunIn(server, dir, { sha }));

      expect(shown(result)).toContain('+{ "type": "string" }');
    });

    it.for([CLIPBOARD_WRITE, CONCEAL])(
      "never prints an escape sequence a changed file carries: %j",
      async (sequence, { dir, server }) => {
        const sha = await aLiveCommit(dir);
        await write(dir, { [SCHEMA]: `{ "title": "${sequence}" }\n` });

        const result = await diffStep.run(aRunIn(server, dir, { sha }));

        expect(shown(result)).not.toContain(sequence);
      },
    );

    it("shows a file with CRLF line endings without escaping its carriage returns", async ({
      dir,
      server,
    }) => {
      const sha = await aLiveCommit(dir);
      await git(dir, "config", "core.autocrlf", "false");
      await write(dir, { [SCHEMA]: '{ "type": "string" }\r\n' });

      const result = await diffStep.run(aRunIn(server, dir, { sha }));

      expect(shown(result)).not.toContain("\\x0d");
    });

    it("says when nothing changed since the live commit", async ({ dir, server }) => {
      const sha = await aLiveCommit(dir);

      const result = await diffStep.run(aRunIn(server, dir, { sha }));

      expect(shown(result)).toContain(`No changes to .zitadel/ since ${sha.slice(0, 12)}`);
    });
  });

  describe("what it records for the later steps", () => {
    it("records that a schema changed since the live commit", async ({ dir, server }) => {
      const sha = await aLiveCommit(dir);
      await write(dir, { [SCHEMA]: '{ "type": "string" }\n' });

      const result = await diffStep.run(aRunIn(server, dir, { sha }));

      expect(result?.learned?.schemasOrFlowsChanged).toBe(true);
    });

    it("records that no schema or flow changed when only branding did", async ({ dir, server }) => {
      const sha = await aLiveCommit(dir);
      await write(dir, { ".zitadel/branding/brand.json": "{}\n" });

      const result = await diffStep.run(aRunIn(server, dir, { sha }));

      expect(result?.learned?.schemasOrFlowsChanged).toBe(false);
    });

    it("records which kinds of configuration changed, and only those", async ({ dir, server }) => {
      const sha = await aLiveCommit(dir);
      await write(dir, {
        [SCHEMA]: '{ "type": "string" }\n',
        ".zitadel/branding/brand.json": "{}\n",
      });

      const result = await diffStep.run(aRunIn(server, dir, { sha }));

      expect(result?.learned?.changedConfiguration).toEqual(["user_schema", "branding"]);
    });

    it("records a changed application, which changes no schema or flow", async ({
      dir,
      server,
    }) => {
      const sha = await aLiveCommit(dir);
      await write(dir, { ".zitadel/applications/shop.json": "{}\n" });

      const result = await diffStep.run(aRunIn(server, dir, { sha }));

      expect(result?.learned?.changedConfiguration).toEqual(["application"]);
      expect(result?.learned?.schemasOrFlowsChanged).toBe(false);
    });

    it("counts the OAuth settings as their own kind of configuration", async ({ dir, server }) => {
      const sha = await aLiveCommit(dir);
      await write(dir, { ".zitadel/oauth/oauth.json": '{ "enabled": true }\n' });

      const result = await diffStep.run(aRunIn(server, dir, { sha }));

      expect(result?.learned?.changedConfiguration).toEqual(["oauth"]);
    });

    it("records application and OAuth changes together without triggering lockout checks", async ({
      dir,
      server,
    }) => {
      const sha = await aLiveCommit(dir);
      await write(dir, {
        ".zitadel/applications/shop.json": "{}\n",
        ".zitadel/oauth/oauth.json": '{ "enabled": true }\n',
      });

      const result = await diffStep.run(aRunIn(server, dir, { sha }));

      expect(result?.learned?.changedConfiguration).toEqual(["application", "oauth"]);
      expect(result?.learned?.schemasOrFlowsChanged).toBe(false);
    });

    it("does not count a README or a policy's test file as a changed policy", async ({
      dir,
      server,
    }) => {
      const sha = await aLiveCommit(dir);
      await write(dir, {
        ".zitadel/policies/README.md": "notes\n",
        ".zitadel/policies/password.test.json": "{}\n",
      });

      const result = await diffStep.run(aRunIn(server, dir, { sha }));

      expect(result?.learned?.changedConfiguration).toEqual([]);
    });

    it("records nothing when there is no diff to read", async ({ dir, server }) => {
      const result = await diffStep.run(aRunIn(server, dir, undefined));

      expect(result?.learned?.schemasOrFlowsChanged).toBeUndefined();
    });
  });

  describe("--json", () => {
    it("writes nothing to stdout", async ({ dir, server, terminal }) => {
      await diffStep.run(aRunIn(server, dir, undefined, { json: true }));

      expect(terminal.shown()).toBe("");
    });

    it("reports each changed file against the live commit", async ({ dir, server }) => {
      const sha = await aLiveCommit(dir);
      await write(dir, { [SCHEMA]: '{ "type": "string" }\n' });

      const report = await diffStep.run(aRunIn(server, dir, { sha }, { json: true }));

      expect(report?.data).toEqual({
        diff: {
          against: sha,
          files: [
            {
              path: SCHEMA,
              status: "modified",
              patch: expect.stringContaining('+{ "type": "string" }'),
            },
          ],
        },
      });
    });

    it("reports no files when nothing changed since the live commit", async ({ dir, server }) => {
      const sha = await aLiveCommit(dir);

      const report = await diffStep.run(aRunIn(server, dir, { sha }, { json: true }));

      expect(report?.data).toEqual({ diff: { against: sha, files: [] } });
    });

    it("shows a variable reference as written", async ({ dir, server }) => {
      const sha = await aLiveCommit(dir);
      await write(dir, {
        ".zitadel/connections/google.json": '{ "client_secret": "${{ GOOGLE_CLIENT_SECRET }}" }\n',
      });

      const report = await diffStep.run(
        aRunIn(
          server,
          dir,
          { sha },
          {
            json: true,
            env: { GOOGLE_CLIENT_SECRET: "the-client-secret" },
          },
        ),
      );

      expect(JSON.stringify(report)).toContain("${{ GOOGLE_CLIENT_SECRET }}");
    });

    it("never shows the value a variable reference resolves to", async ({ dir, server }) => {
      const sha = await aLiveCommit(dir);
      await write(dir, {
        ".zitadel/connections/google.json": '{ "client_secret": "${{ GOOGLE_CLIENT_SECRET }}" }\n',
      });

      const report = await diffStep.run(
        aRunIn(
          server,
          dir,
          { sha },
          {
            json: true,
            env: { GOOGLE_CLIENT_SECRET: "the-client-secret" },
          },
        ),
      );

      expect(JSON.stringify(report)).not.toContain("the-client-secret");
    });

    it("reports a branding template edited outside .zitadel/", async ({ dir, server }) => {
      await write(dir, { "templates/login.liquid": "<main></main>\n" });
      const sha = await aLiveCommit(dir);
      await write(dir, { "templates/login.liquid": "<main>edited</main>\n" });
      const config = aConfig({
        branding: { "brand.json": { liquid_template: { $file: "../../templates/login.liquid" } } },
      });

      const report = await diffStep.run(aRunIn(server, dir, { sha }, { json: true, config }));

      expect(report?.data).toEqual({
        diff: {
          against: sha,
          files: [
            {
              path: "templates/login.liquid",
              status: "modified",
              patch: expect.stringContaining("+<main>edited</main>"),
            },
          ],
        },
      });
    });

    it("reports why there is no diff before the first deploy", async ({ dir, server }) => {
      const report = await diffStep.run(aRunIn(server, dir, undefined, { json: true }));

      expect(report?.data).toEqual({
        diff: {
          against: null,
          files: null,
          note: expect.stringContaining("nothing is deployed yet"),
        },
      });
    });

    it("reports the live commit it cannot find in this repository", async ({ dir, server }) => {
      const report = await diffStep.run(aRunIn(server, dir, { sha: FOREIGN_SHA }, { json: true }));

      expect(report?.data).toEqual({
        diff: {
          against: FOREIGN_SHA,
          files: null,
          note: expect.stringContaining("is not in this repository's history"),
        },
      });
    });

    it("reports no diff against a configuration applied from an uncommitted tree", async ({
      dir,
      server,
    }) => {
      const report = await diffStep.run(
        aRunIn(
          server,
          dir,
          { sha: FOREIGN_SHA, dirty: true },
          {
            json: true,
          },
        ),
      );

      expect(report?.data).toEqual({
        diff: {
          against: FOREIGN_SHA,
          files: null,
          note: expect.stringContaining("No reliable diff available"),
        },
      });
    });
  });
});
