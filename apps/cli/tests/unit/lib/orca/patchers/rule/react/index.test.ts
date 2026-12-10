import { readFile } from "node:fs/promises";
import { join } from "node:path";

import { describe, expect } from "vitest";

import { it } from "@tests/fixtures";
import { write } from "@tests/helpers/git-repo";
import { FRAMEWORK_IDS } from "@tests/helpers/framework-ids";
import type { FileOp, ScaffoldPlan } from "@/lib/orca/patchers/rule/file-writer/types";
import { ReactPatcher } from "@/lib/orca/patchers/rule/react";
import type { PatchContext } from "@/lib/orca/patchers/types";
import { ManagedFile } from "@/lib/orca/managed-file";
import { CliPackage } from "@/lib/upgrade";
import { Folder } from "@/lib/folder";

function ctx(): PatchContext {
  return {
    framework: { id: "react", appDir: "src", devPort: 3000, url: "http://localhost:3000" },
    rendererId: "react",
    project: {
      id: "proj-1",
      project_secret: "sk_full",
      preview_secret: "sk_preview",
      origins: [],
      created_at: "2026-01-01T00:00:00.000Z",
    },
    issuer: "http://localhost:3000",
    server: "https://preview.zitadel.com",
    defaultServer: "https://preview.zitadel.com",
    cliVersion: "0.1.0-alpha.0",
    sdkVersion: CliPackage.at("0.1.0-alpha.0").selector(),
  };
}

function writeContents(plan: ScaffoldPlan, path: string): string | undefined {
  const op = plan.ops.find(
    (candidate): candidate is Extract<FileOp, { kind: "write" }> =>
      candidate.kind === "write" && candidate.path === path,
  );
  return op?.contents;
}

describe("ReactPatcher.plan", () => {
  it("writes the managed App.tsx and merges the Vite config", () => {
    const plan = new ReactPatcher().plan(ctx());
    expect(writeContents(plan, "src/App.tsx")).toContain(ManagedFile.MARKER);
    const edit = plan.ops.find(
      (op): op is Extract<FileOp, { kind: "edit" }> =>
        op.kind === "edit" && String(op.path).includes("vite.config"),
    );
    expect(edit?.path).toContain("vite.config.ts");
  });

  it("wires the business copy overlay for business-use-case projects", () => {
    // Minimal scaffolds keep the widget's neutral built-in copy.
    expect(writeContents(new ReactPatcher().plan(ctx()), "src/App.tsx")).not.toContain(
      "businessLocales",
    );
    const business = writeContents(
      new ReactPatcher().plan({ ...ctx(), useCase: "business" }),
      "src/App.tsx",
    );
    // The overlay ships with the SDK, and the wrapper component assigns the
    // locales prop as a DOM property internally — no React-18 ref detour as
    // in the Next template, which renders the raw custom element.
    expect(business).toContain("businessLocales, configureZitadel");
    expect(business).toContain("locales={businessLocales}");
    // Consumer scaffolds keep the neutral built-ins, like minimal ones.
    const consumer = new ReactPatcher().plan({ ...ctx(), useCase: "consumer" });
    expect(writeContents(consumer, "src/App.tsx")).not.toContain("businessLocales");
  });

  it("adds the SDK dependency at the CLI's prerelease tag", () => {
    const dep = new ReactPatcher()
      .plan(ctx())
      .ops.find((op): op is Extract<FileOp, { kind: "add-dep" }> => op.kind === "add-dep");
    expect(dep).toMatchObject({ name: "@zitadel/sdk-react", version: "0.1.0-alpha.0" });
  });

  it("exposes the project id through a VITE_-prefixed env var", () => {
    const env = new ReactPatcher()
      .plan(ctx())
      .ops.filter((op): op is Extract<FileOp, { kind: "merge-env" }> => op.kind === "merge-env");
    expect(env.some((op) => "VITE_ZITADEL_PROJECT_ID" in op.entries)).toBe(true);
  });
});

describe("ReactPatcher.artifacts", () => {
  it("lists App.tsx as managed and the Vite config as a manual config edit", () => {
    const artifacts = new ReactPatcher().artifacts({
      framework: { id: "react", appDir: "src", devPort: 3000, url: "http://localhost:3000" },
      rendererId: "react",
    });
    expect(artifacts.markedFiles).toContain("src/App.tsx");
    expect(artifacts.dependencies).toEqual(["@zitadel/sdk-react"]);
    expect(artifacts.configEdits).toEqual(["vite.config.*"]);
  });
});

const LEGACY_VITE_CONFIG = `import { defineConfig, loadEnv } from "vite";

export default defineConfig({
  server: {
    proxy: {
      "/__nextgen": /* zitadel:proxy:v4 */ {
        target: "https://zitadel.example.com",
        configure: (proxy) => {
          const secret = loadEnv("development", process.cwd(), "ZITADEL_").ZITADEL_PROJECT_SECRET;
          proxy.on("proxyReq", (proxyReq) => proxyReq.setHeader("authorization", \`Bearer \${secret}\`));
        },
      },
    },
  },
});
`;

describe("ReactPatcher.repair", () => {
  const repairOpts = (cwd: string) => {
    return { folder: Folder.of(cwd), dryRun: false, force: false, missingOnly: true };
  };

  it("keeps the proxy an earlier CLI wrote while the client predates the publishable key", async ({
    dir,
  }) => {
    await write(dir, {
      "package.json": '{ "name": "app", "dependencies": {} }\n',
      "src/App.tsx": "export default function App() { return null; }\n",
      "vite.config.ts": LEGACY_VITE_CONFIG,
    });

    await new ReactPatcher().repair(ctx(), repairOpts(dir));

    expect(await readFile(join(dir, "vite.config.ts"), "utf8")).toContain("zitadel:proxy:v4");
  });

  it("migrates the proxy an earlier CLI wrote once the client passes the publishable key", async ({
    dir,
  }) => {
    await write(dir, {
      "package.json": '{ "name": "app", "dependencies": {} }\n',
      "src/App.tsx":
        "const project = configureZitadel({ publishableKey: import.meta.env.VITE_ZITADEL_PUBLISHABLE_KEY });\n",
      "vite.config.ts": LEGACY_VITE_CONFIG,
    });

    await new ReactPatcher().repair(ctx(), repairOpts(dir));

    expect(await readFile(join(dir, "vite.config.ts"), "utf8")).toContain("zitadel:proxy:v5");
  });
});

describe("ReactPatcher.repair for a client that predates the publishable key", () => {
  const LEGACY_CLIENT = "src/App.tsx";
  const repairOpts = (cwd: string) => {
    return { folder: Folder.of(cwd), dryRun: false, force: false, missingOnly: true };
  };

  it("restores a missing strict port and keeps the legacy proxy entry", async ({ dir }) => {
    await write(dir, {
      "package.json": '{ "name": "app", "dependencies": {} }\n',
      [LEGACY_CLIENT]: "export default function App() { return null; }\n",
      "vite.config.ts": LEGACY_VITE_CONFIG.replace(
        "defineConfig({",
        "defineConfig({ server: { port: 3000 },",
      ),
    });

    await new ReactPatcher().repair(ctx(), repairOpts(dir));

    const config = await readFile(join(dir, "vite.config.ts"), "utf8");
    expect(config).toContain("strictPort: true");
    expect(config).toContain("zitadel:proxy:v4");
    expect(config).not.toContain("zitadel:proxy:v5");
  });

  it("does not write the credential-free proxy into a config that lost its entry", async ({
    dir,
  }) => {
    await write(dir, {
      "package.json": '{ "name": "app", "dependencies": {} }\n',
      [LEGACY_CLIENT]: "export default function App() { return null; }\n",
      "vite.config.ts":
        'import { defineConfig } from "vite";\n\nexport default defineConfig({});\n',
    });

    await new ReactPatcher().repair(ctx(), repairOpts(dir));

    expect(await readFile(join(dir, "vite.config.ts"), "utf8")).not.toContain("zitadel:proxy:v5");
  });

  it("treats a publishableKey in a comment as no wiring", async ({ dir }) => {
    await write(dir, {
      "package.json": '{ "name": "app", "dependencies": {} }\n',
      [LEGACY_CLIENT]:
        "// TODO: wire publishableKey\nconst project = configureZitadel({ projectId: ID });\n",
      "vite.config.ts": LEGACY_VITE_CONFIG,
    });

    await new ReactPatcher().repair(ctx(), repairOpts(dir));

    expect(await readFile(join(dir, "vite.config.ts"), "utf8")).toContain("zitadel:proxy:v4");
  });

  it("reports the kept proxy as unknown with the reason, not as a failure", async ({ dir }) => {
    await write(dir, {
      [LEGACY_CLIENT]: "export default function App() { return null; }\n",
      "vite.config.ts": LEGACY_VITE_CONFIG,
    });

    const statuses = await new ReactPatcher().verify(ctx(), { folder: Folder.of(dir) });

    expect(statuses).toContainEqual(
      expect.objectContaining({
        path: "vite.config.ts",
        state: "unknown",
        reason: expect.stringContaining("publishableKey"),
      }),
    );
  });
});

describe("ReactPatcher.canPatch", () => {
  it.each(FRAMEWORK_IDS)("matches %s only when it is its own framework", (id) => {
    expect(new ReactPatcher().canPatch(id)).toBe(id === "react");
  });
});
