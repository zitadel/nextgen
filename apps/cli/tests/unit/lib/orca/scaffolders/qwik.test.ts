import { execaSync } from "execa";
import { describe, expect, vi, beforeEach } from "vitest";

import { it } from "@tests/fixtures";

import { Folder } from "@/lib/folder";
import { frameworkCli, frameworkCliVersion } from "@/lib/orca/scaffolders/framework-clis";
import { QwikScaffolder } from "@/lib/orca/scaffolders/qwik";
import {
  SUPPORTED_NODE,
  describeNodeEngines,
  projectIn,
  scaffoldingCalls,
} from "@tests/helpers/node-engines";

vi.mock("execa", () => ({ execaSync: vi.fn() }));
const mockSpawn = vi.mocked(execaSync);

/**
 * Reads a file the scaffolder wrote.
 *
 * @param cwd - The project folder.
 * @param name - A path relative to `cwd`.
 * @returns The file's text.
 */
async function written(cwd: string, name: string): Promise<string> {
  return (await Folder.of(cwd).readIfExists(name)) ?? "";
}

function spawnOk(): ReturnType<typeof execaSync> {
  return { exitCode: 0, failed: false, stderr: "", stdout: "" } as ReturnType<typeof execaSync>;
}

// What create-vite's `qwik-ts` template emits today: Qwik 1 in `dependencies`
// with Vite 8, and Qwik imports in vite.config.ts / src/main.tsx.
const TEMPLATE_FILES: Record<string, string> = {
  "package.json": JSON.stringify({
    name: "vite-qwik",
    dependencies: { "@builder.io/qwik": "^1.20.1" },
    devDependencies: { vite: "^8.3.1", typescript: "~6.0.2" },
  }),
  "vite.config.ts": `import { qwikVite } from '@builder.io/qwik/optimizer'\nimport { defineConfig } from 'vite'\n`,
  "src/main.tsx": `import '@builder.io/qwik/qwikloader.js'\nimport { render } from '@builder.io/qwik'\n`,
  "tsconfig.app.json": `{ "compilerOptions": { "jsx": "react-jsx", "jsxImportSource": "@builder.io/qwik" } }\n`,
};

/**
 * Runs the scaffolder in a folder that holds what create-vite leaves, starter demo included.
 *
 * @param dir - A fresh temporary directory.
 * @returns The project folder.
 */
async function scaffolded(dir: string): Promise<string> {
  const cwd = await projectIn(dir, {
    ...TEMPLATE_FILES,
    "src/app.tsx": "starter",
    "src/app.css": "starter",
  });
  await new QwikScaffolder(SUPPORTED_NODE).scaffold(Folder.of(cwd), "qwik");
  return cwd;
}

beforeEach(() => {
  mockSpawn.mockReset();
  mockSpawn.mockReturnValue(spawnOk());
});

describe("QwikScaffolder", () => {
  it("runs create-vite and removes the starter demo", async ({ dir }) => {
    const cwd = await scaffolded(dir);

    const [command, args, opts] = scaffoldingCalls()[0] ?? [];
    expect(command).toBe("npm");
    expect(args).toEqual([
      "create",
      `vite@${frameworkCliVersion("create-vite")}`,
      ".",
      "--",
      "--template",
      "qwik-ts",
    ]);
    expect(opts).toMatchObject({ cwd });
    expect(await Folder.of(cwd).stat("src/app.tsx")).toBeUndefined();
    expect(await Folder.of(cwd).stat("src/app.css")).toBeUndefined();
  });

  it("migrates the generated app to Qwik 2 and never pins vite to v7", async ({ dir }) => {
    const cwd = await scaffolded(dir);

    // No `npm pkg` vite pin — Qwik 2 runs on the template's Vite 8.
    for (const call of mockSpawn.mock.calls) {
      expect(call[1]).not.toContain("pkg");
    }
    const pkg = JSON.parse(await written(cwd, "package.json")) as {
      dependencies?: Record<string, string>;
      devDependencies?: Record<string, string>;
    };
    expect(pkg.dependencies?.["@builder.io/qwik"]).toBeUndefined();
    expect(pkg.dependencies?.["@qwik.dev/core"]).toBe("^2.0.0-beta.45");
    // The template's Vite 8 is left untouched (no downgrade).
    expect(pkg.devDependencies?.vite).toBe("^8.3.1");
  });

  it("repoints the generated Qwik imports at @qwik.dev/core", async ({ dir }) => {
    const cwd = await scaffolded(dir);

    const viteConfig = await written(cwd, "vite.config.ts");
    const mainTsx = await written(cwd, "src/main.tsx");
    const tsconfigApp = await written(cwd, "tsconfig.app.json");
    expect(viteConfig).toContain("@qwik.dev/core/optimizer");
    expect(viteConfig).not.toContain("@builder.io/qwik");
    expect(mainTsx).toContain("@qwik.dev/core/qwikloader.js");
    expect(mainTsx).toContain("from '@qwik.dev/core'");
    expect(mainTsx).not.toContain("@builder.io/qwik");
    // jsxImportSource must move too, or `tsc -b && vite build` breaks.
    expect(tsconfigApp).toContain('"jsxImportSource": "@qwik.dev/core"');
    expect(tsconfigApp).not.toContain("@builder.io/qwik");
  });

  describeNodeEngines({
    make: (node, platform) => new QwikScaffolder(node, platform),
    framework: "qwik",
    files: TEMPLATE_FILES,
    label: "create-vite",
    spec: frameworkCli("create-vite"),
    fallback: "^20.19.0 || >=22.12.0",
    enforcement: "warn",
    supported: ["24.15.0", "20.19.0", "22.12.0"],
    warned: ["21.0.0", "20.18.0"],
    refused: [],
  });

  it("only supports qwik", () => {
    const scaffolder = new QwikScaffolder();
    expect(scaffolder.canScaffold("qwik")).toBe(true);
    expect(scaffolder.canScaffold("react")).toBe(false);
  });
});
