import { existsSync } from "node:fs";
import { mkdir, readFile, writeFile } from "node:fs/promises";
import { join } from "node:path";

import { HttpResponse, http } from "msw";
import { describe, expect, it, vi } from "vitest";

import Pull, { fileList } from "@/cli/commands/pull";
import {
  aProjectReadyToDeploy,
  PLATFORM_URL,
  servingConfiguration,
  usePlatformServer,
} from "@tests/helpers/platform-project";
import { aLiveConfiguration } from "@tests/helpers/records";
import { runCliForTest } from "@tests/helpers/run-cli";
import { rejectionOf } from "@tests/helpers/thrown-value";
import { runCommand } from "@tests/helpers/run-cli";

describe("fileList", () => {
  it("says what the paths under it are", () => {
    expect(fileList([".zitadel/schemas/human-user.json"], false)).toEqual([
      "Files written:",
      "  .zitadel/schemas/human-user.json",
    ]);
  });

  it("says a dry run would write them, rather than that it did", () => {
    expect(fileList([".zitadel/schemas/human-user.json"], true)).toEqual([
      "Files it would write:",
      "  .zitadel/schemas/human-user.json",
    ]);
  });

  it("lists nothing, and leads nothing, when no file was written", () => {
    expect(fileList([], false)).toEqual([]);
  });
});

/**
 * The version the project serves.
 */
const LIVE_VERSION = "dep_live";

const { server } = usePlatformServer();

describe("pull", () => {
  it("pulls what the project serves", async () => {
    const project = await aProjectReadyToDeploy("zitadel-pull-");
    server.use(servingConfiguration([], LIVE_VERSION));

    const result = await runCliForTest([
      "pull",
      "--cwd",
      project.cwd,
      "--server",
      PLATFORM_URL,
      "--json",
    ]);

    expect(JSON.parse(result.stdout)).toMatchObject({ data: { version: LIVE_VERSION } });
  });

  it("is not stopped by a branding file it cannot read", async () => {
    const project = await aProjectReadyToDeploy("zitadel-pull-");
    await mkdir(join(project.cwd, ".zitadel/branding/unreadable.json"), { recursive: true });
    server.use(servingConfiguration([], LIVE_VERSION));

    const envelope = await runCommand(Pull, "pull", [
      "--cwd",
      project.cwd,
      "--server",
      PLATFORM_URL,
      "--json",
    ]);

    expect(JSON.parse(JSON.stringify(envelope))).toMatchObject({
      data: { version: LIVE_VERSION },
    });
  });

  it("refuses when nothing is deployed, saying to deploy first", async () => {
    const project = await aProjectReadyToDeploy("zitadel-pull-");
    server.use(
      http.get(`${PLATFORM_URL}/api/v1/projects/:projectId/configuration`, () => {
        return HttpResponse.json(aLiveConfiguration({ version: null, applied_at: null }));
      }),
    );

    const result = await runCliForTest([
      "pull",
      "--cwd",
      project.cwd,
      "--server",
      PLATFORM_URL,
      "--json",
    ]);

    expect(JSON.parse(result.stdout)).toMatchObject({
      code: "E_NOT_FOUND",
      message: "Nothing is deployed to the project yet",
    });
  });
});

describe("pull of a configuration serving a handle that has no file", () => {
  /**
   * Answers a configuration serving a good schema and then one by an unsafe handle.
   *
   * @returns The handlers.
   */
  function servingAGoodSchemaThenABadHandle() {
    return [
      servingConfiguration([
        { kind: "schema", handle: "good", revision_id: "sch_good" },
        { kind: "schema", handle: "../x", revision_id: "sch_bad" },
      ]),
      http.get(`${PLATFORM_URL}/api/v1/projects/:projectId/schemas/:id`, ({ params }) => {
        return HttpResponse.json({ id: params.id, schema: { objectType: "human-user" } });
      }),
    ];
  }

  it.each([[[]], [["--dry-run"]]])("writes no file, with flags %j", async (flags) => {
    const project = await aProjectReadyToDeploy("zitadel-pull-");
    server.use(...servingAGoodSchemaThenABadHandle());

    await runCliForTest([
      "pull",
      "--cwd",
      project.cwd,
      "--server",
      PLATFORM_URL,
      "--json",
      ...flags,
    ]);

    expect(existsSync(join(project.cwd, ".zitadel/schemas/good.json"))).toBe(false);
  });
});

describe("pull of a configuration serving two handles that resolve to one file", () => {
  /**
   * Answers a configuration serving the given schema handles, in order.
   *
   * @param handles - The handles the project serves.
   * @returns The handlers.
   */
  function serving(handles: readonly string[]) {
    return [
      servingConfiguration(
        handles.map((handle) => {
          return { kind: "schema" as const, handle, revision_id: `sch_${handle}` };
        }),
      ),
      http.get(`${PLATFORM_URL}/api/v1/projects/:projectId/schemas/:id`, ({ params }) => {
        return HttpResponse.json({ id: params.id, schema: { objectType: "human-user" } });
      }),
    ];
  }

  it.each([[["signup", "register"]], [["register", "signup"]]])(
    "refuses it, naming both handles and the file, served as %j",
    async (handles) => {
      const project = await aProjectReadyToDeploy("zitadel-pull-");
      const file = join(project.cwd, ".zitadel/schemas/signup.json");
      await mkdir(join(project.cwd, ".zitadel/schemas"), { recursive: true });
      await writeFile(file, JSON.stringify({ objectType: "register" }));
      const before = await readFile(file, "utf8");
      server.use(...serving(handles));

      const printed = vi.spyOn(console, "log").mockImplementation(() => {
        return undefined;
      });
      await rejectionOf(() => {
        return runCommand(Pull, "pull", ["--cwd", project.cwd, "--server", PLATFORM_URL, "--json"]);
      });
      const said = printed.mock.calls.flat().join("\n");
      printed.mockRestore();

      const envelope = JSON.parse(said);
      expect(envelope).toMatchObject({ status: "error", code: "E_CONFLICT" });
      expect(envelope.message).toContain('"signup"');
      expect(envelope.message).toContain('"register"');
      expect(envelope.message).toContain(".zitadel/schemas/signup.json");
      expect(await readFile(file, "utf8")).toBe(before);
    },
  );
});

describe("pull's --json envelope", () => {
  it.each([
    [[], ["title", "version", "pulled", "skipped", "next_commands"]],
    [
      ["--dry-run"],
      [
        "dry_run",
        "title",
        "verb",
        "topic",
        "id",
        "body",
        "version",
        "pulled",
        "skipped",
        "next_commands",
      ],
    ],
  ])("holds exactly the keys of a run with flags %j", async (flags, keys) => {
    const project = await aProjectReadyToDeploy("zitadel-pull-");
    server.use(servingConfiguration([]));

    const envelope = await runCommand(Pull, "pull", [
      "--cwd",
      project.cwd,
      "--server",
      PLATFORM_URL,
      "--json",
      ...flags,
    ]);

    expect(envelope.status).toBe("ok");
    if (envelope.status !== "ok") {
      return;
    }
    expect(Object.keys(Object(envelope.data))).toEqual(keys);
  });
});

describe("pull of a configuration whose revisions cannot be fetched", () => {
  it("raises the first failure in the order the project serves them", async () => {
    const project = await aProjectReadyToDeploy("zitadel-pull-");
    server.use(
      servingConfiguration([
        { kind: "schema", handle: "first", revision_id: "sch_first" },
        { kind: "schema", handle: "second", revision_id: "sch_second" },
      ]),
      http.get(`${PLATFORM_URL}/api/v1/projects/:projectId/schemas/:id`, async ({ params }) => {
        if (params.id === "sch_first") {
          await new Promise((resolve) => {
            setTimeout(resolve, 100);
          });
        }
        return HttpResponse.json(
          { code: "internal", message: `${String(params.id)} failed` },
          { status: 400 },
        );
      }),
    );

    const printed = vi.spyOn(console, "log").mockImplementation(() => {
      return undefined;
    });
    await rejectionOf(() => {
      return runCommand(Pull, "pull", ["--cwd", project.cwd, "--server", PLATFORM_URL, "--json"]);
    });
    const said = printed.mock.calls.flat().join("\n");
    printed.mockRestore();

    expect(JSON.parse(said)).toMatchObject({
      status: "error",
      message: "sch_first failed",
    });
  });
});
