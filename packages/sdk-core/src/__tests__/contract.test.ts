import { existsSync, readdirSync, readFileSync } from "node:fs";
import { resolve } from "node:path";
import ts from "typescript";
import { beforeAll, describe, expect, it } from "vitest";

/**
 * The `packages/` directory, located from this file rather than from the process's working
 * directory, so the guards below read the same folders whichever directory vitest starts in.
 */
const PACKAGES_ROOT = resolve(import.meta.dirname, "..", "..", "..");

/**
 * The directories of the fifteen SDKs the guards below iterate over.
 */
const EXPECTED_SDK_DIRS = [
  "sdk-angular",
  "sdk-astro",
  "sdk-core",
  "sdk-next",
  "sdk-nuxt",
  "sdk-qwik",
  "sdk-qwik-router",
  "sdk-react",
  "sdk-remix",
  "sdk-solid",
  "sdk-solid-start",
  "sdk-svelte",
  "sdk-sveltekit",
  "sdk-tanstack-start",
  "sdk-vue",
];

/**
 * A published package's declaration map names its `../src` files, so it only
 * resolves when the package publishes `src` as well; otherwise it is a file in
 * every tarball that points at nothing.
 */
describe("published packages ↔ declaration maps", () => {
  const packagesDir = `${PACKAGES_ROOT}/`;
  const published = readdirSync(packagesDir).filter((dir) => {
    const path = `${packagesDir}${dir}/package.json`;
    return (
      existsSync(path) &&
      (JSON.parse(readFileSync(path, "utf8")) as { private?: boolean }).private !== true
    );
  });

  it("covers the published packages", () => {
    expect(published).toEqual(expect.arrayContaining(["api", "components", "sdk-core"]));
  });

  it.each(published)("%s emits declaration maps only beside its sources", (dir) => {
    const { files = [] } = JSON.parse(
      readFileSync(`${packagesDir}${dir}/package.json`, "utf8"),
    ) as {
      files?: string[];
    };
    const tsconfig = `${packagesDir}${dir}/tsconfig.lib.json`;
    const maps =
      existsSync(tsconfig) && /"declarationMap"\s*:\s*true/.test(readFileSync(tsconfig, "utf8"));
    expect(maps && !files.some((file) => file === "src" || file.startsWith("src/"))).toBe(false);
  });
});

/**
 * Apps go through their SDK. Each SDK that renders the widgets lists
 * `@zitadel/components` as its own dependency, so the elements load from the SDK
 * and the app never installs or imports `components` by name; no SDK's docs tell
 * a user to add it.
 */
describe("widget loading ↔ SDK packages", () => {
  const packagesDir = `${PACKAGES_ROOT}/`;
  const sdkDirs = readdirSync(packagesDir).filter((dir) => dir.startsWith("sdk-"));
  const WIDGET_SDKS = [
    "sdk-angular",
    "sdk-astro",
    "sdk-next",
    "sdk-nuxt",
    "sdk-qwik",
    "sdk-react",
    "sdk-remix",
    "sdk-solid",
    "sdk-svelte",
    "sdk-tanstack-start",
    "sdk-vue",
  ];

  const read = (path: string): string => readFileSync(path, "utf8");

  it.each(WIDGET_SDKS)("%s depends on @zitadel/components itself", (dir) => {
    const manifest = JSON.parse(read(`${packagesDir}${dir}/package.json`)) as {
      dependencies?: Record<string, string>;
      peerDependencies?: Record<string, string>;
    };
    expect(manifest.dependencies?.["@zitadel/components"]).toBeDefined();
    expect(manifest.peerDependencies?.["@zitadel/components"]).toBeUndefined();
  });

  // Apps go through their framework's SDK, which owns these packages as its own
  // dependencies, so no demo declares or imports them.
  const SDK_OWNED = ["@zitadel/components", "@zitadel/api", "@zitadel/design-tokens"];
  const appsDir = `${resolve(PACKAGES_ROOT, "..")}/apps/`;
  const demoDirs = readdirSync(appsDir).filter((dir) => dir.startsWith("demo-"));
  const SKIPPED_DIRS = /^(node_modules|dist|\.output|\.next.*|\.nuxt.*)$/;
  // Next's own file, which `next build` and `next dev` write: no test input.
  const SKIPPED_FILES = /^next-env\.d\.ts$/;
  const SOURCE_FILE = /\.(?:[cm]?[jt]sx?|vue|svelte|astro)$/;
  const SDK_OWNED_IMPORT =
    /(?:from|import|require)\s*\(?\s*["'](@zitadel\/(?:components|api|design-tokens))(?:\/[^"']*)?["']/;

  const sourceFiles = (dir: string): string[] =>
    readdirSync(dir, { withFileTypes: true }).flatMap((entry) => {
      if (entry.isDirectory()) {
        return SKIPPED_DIRS.test(entry.name) ? [] : sourceFiles(`${dir}/${entry.name}`);
      }
      return SOURCE_FILE.test(entry.name) && !SKIPPED_FILES.test(entry.name)
        ? [`${dir}/${entry.name}`]
        : [];
    });

  // The checks above read files outside this package, so turbo.json must list
  // them as test inputs; otherwise a change there neither reruns the test nor
  // invalidates its cached result.
  it("turbo.json lists the files the checks read as test inputs", () => {
    const config = read(`${packagesDir}sdk-core/turbo.json`);
    for (const input of [
      "packages/sdk-*/package.json",
      "packages/sdk-*/README.md",
      "packages/sdk-*/skills/**/SKILL.md",
      "apps/demo-*/package.json",
      "apps/demo-*/**/*.{ts,tsx,js,jsx,mjs,cjs,mts,cts,vue,svelte,astro}",
    ]) {
      expect(config, `turbo.json has no test input ${input}`).toContain(input);
    }
  });

  // Every SDK's agent skill has the same sections in the same order, so an agent
  // finds the same answer under the same heading in whichever skill it loads.
  const SKILL_HEADINGS = [
    "When to use",
    "Install",
    "Integrate",
    "Widget props and events",
    "Read these, don't guess",
    "Gotchas",
  ];

  it.each(sdkDirs.filter((dir) => existsSync(`${packagesDir}${dir}/skills`)))(
    "%s skill has the canonical sections",
    (dir) => {
      const skillsDir = `${packagesDir}${dir}/skills`;
      const [skill] = readdirSync(skillsDir);
      const outsideFences = read(`${skillsDir}/${skill}/SKILL.md`).replace(
        /^(`{3,}|~{3,})[^\n]*\n[\s\S]*?^\1[^\n]*$/gm,
        "",
      );
      const headings = [...outsideFences.matchAll(/^(#{1,6}) (.+)$/gm)];
      expect(headings.filter((match) => match[1] === "#").map((match) => match[2])).toEqual([
        `@zitadel/${dir}`,
      ]);
      expect(headings.filter((match) => match[1] === "##").map((match) => match[2])).toEqual(
        SKILL_HEADINGS,
      );
    },
  );

  it("finds the in-repo demo apps", () => {
    expect(demoDirs.length).toBeGreaterThan(0);
  });

  it.each(demoDirs)("%s does not declare the SDK-owned packages as dependencies", (dir) => {
    const manifest = JSON.parse(read(`${appsDir}${dir}/package.json`)) as {
      dependencies?: Record<string, string>;
      devDependencies?: Record<string, string>;
    };
    const declared = Object.keys({ ...manifest.dependencies, ...manifest.devDependencies });
    expect(declared.filter((name) => SDK_OWNED.includes(name))).toEqual([]);
  });

  it.each(demoDirs)("%s never imports the SDK-owned packages", (dir) => {
    const offenders = sourceFiles(`${appsDir}${dir}`).flatMap((path) => {
      const match = read(path).match(SDK_OWNED_IMPORT);
      return match ? [`${path.slice(appsDir.length)} imports ${match[1]}`] : [];
    });
    expect(offenders).toEqual([]);
  });

  it.each(sdkDirs)("%s docs never tell an app to install @zitadel/components", (dir) => {
    const skillsDir = `${packagesDir}${dir}/skills`;
    const docs = [
      `${packagesDir}${dir}/README.md`,
      ...(existsSync(skillsDir)
        ? readdirSync(skillsDir).map((skill) => `${skillsDir}/${skill}/SKILL.md`)
        : []),
    ].filter((path) => existsSync(path));
    for (const path of docs) {
      expect(read(path)).not.toMatch(
        /(?:pnpm|npm|yarn|bun)\s+(?:add|install|i)\b[^\n]*@zitadel\/components/,
      );
    }
  });
});

describe("SDK READMEs ↔ opening structure", () => {
  const packagesDir = `${PACKAGES_ROOT}/`;
  const readmeDirs = readdirSync(packagesDir).filter(
    (dir) => dir.startsWith("sdk-") && dir !== "sdk-core",
  );

  const headings = (dir: string): { title: string[]; sections: string[] } => {
    let fenced = false;
    const title: string[] = [];
    const sections: string[] = [];
    for (const line of readFileSync(`${packagesDir}${dir}/README.md`, "utf8").split("\n")) {
      if (/^\s*(```|~~~)/.test(line)) {
        fenced = !fenced;
      } else if (!fenced && line.startsWith("# ")) {
        title.push(line.slice(2).trim());
      } else if (!fenced && line.startsWith("## ")) {
        sections.push(line.slice(3).trim());
      }
    }
    return { title, sections };
  };

  it("covers all fourteen framework SDKs", () => {
    expect(readmeDirs).toHaveLength(14);
  });

  // The TypeScript floor is stated once, in packages/AGENTS.md; every README links it
  // instead of restating the reason, so six copies cannot drift.
  it.each(readmeDirs)(
    "%s README lists its peer dependencies as the manifest declares them",
    (dir) => {
      const readme = readFileSync(`${packagesDir}${dir}/README.md`, "utf8");
      const requirements = readme.slice(readme.indexOf("## Requirements"));
      const peers = JSON.parse(readFileSync(`${packagesDir}${dir}/package.json`, "utf8")) as {
        peerDependencies?: Record<string, string>;
      };
      expect(requirements).toContain("Peer dependencies:");
      for (const name of Object.keys(peers.peerDependencies ?? {})) {
        expect(requirements, `${dir} README does not mention ${name}`).toContain(name);
      }
    },
  );

  it.each(readmeDirs)("%s README links the shared TypeScript floor", (dir) => {
    const readme = readFileSync(`${packagesDir}${dir}/README.md`, "utf8");
    const requirements = readme.slice(readme.indexOf("## Requirements"));
    expect(requirements).toContain(
      "TypeScript ≥ 5.0, the floor shared by every SDK; see the [compatibility notes](https://github.com/zitadel/nextgen/blob/main/packages/AGENTS.md).",
    );
    expect(readme).not.toContain("export type *");
  });

  it.each(readmeDirs)("%s README opens with its title, Installation and Requirements", (dir) => {
    const { title, sections } = headings(dir);
    expect(title[0]).toBe(`@zitadel/${dir}`);
    expect(sections.slice(0, 2)).toEqual(["Installation", "Requirements"]);
  });
});

/**
 * What every client SDK entry holds in common about `@zitadel/components`: the
 * side-effect import that registers the elements in the browser, and the
 * `businessLocales` re-export, each with the same comment, once. Nothing else
 * of the package is re-exported: an element class (as a value or as a type)
 * would pull the elements entry into a bundle that has to load on the edge, and
 * would make one SDK export what the others do not.
 */
const IMPORT_BLOCK = [
  "/*",
  " * Registers <zitadel-login>, <zitadel-logout>, <zitadel-session> and the <zitadel-my-*> account",
  " * widgets in the browser.",
  " * The edge build of the components package has no elements, so this does nothing there.",
  " */",
  'import "@zitadel/components";',
].join("\n");

const EXPORT_BLOCK = [
  "/*",
  " * Re-exported so scaffolded apps can wire the business copy overlay without a",
  " * direct @zitadel/components dependency (strict package managers reject those).",
  " */",
  'export { businessLocales } from "@zitadel/components";',
].join("\n");

const BUSINESS_LOCALES_EXPORT = 'export { businessLocales } from "@zitadel/components"';

/** Every `export … from "@zitadel/components"` statement of a source. */
const EXPORTS_FROM_COMPONENTS = /\bexport\s[^;]*?from\s*["']@zitadel\/components["']/g;

/** A line that imports `@zitadel/components` for its side effect, however it is written. */
const REGISTERING_IMPORT_LINE = /^\s*import\s*["']@zitadel\/components["']/;

/** A line that re-exports `businessLocales`, however it is written. */
const BUSINESS_LOCALES_LINE = /^\s*export\s*\{[^}]*\bbusinessLocales\b/;

/** How often the lines of `block` follow each other in `lines`, each matching whole and exactly. */
const blocksIn = (lines: readonly string[], block: string): number => {
  const wanted = block.split("\n");
  return lines.filter((_, at) => wanted.every((line, offset) => lines[at + offset] === line))
    .length;
};

/** What is wrong with the way a client SDK entry uses `@zitadel/components`. */
const entryProblems = (source: string): string[] => {
  const found: string[] = [];
  const lines = source.split("\n");
  if (
    blocksIn(lines, IMPORT_BLOCK) !== 1 ||
    lines.filter((line) => REGISTERING_IMPORT_LINE.test(line)).length !== 1
  ) {
    found.push("does not hold the registering import, with its comment, exactly once");
  }
  if (
    blocksIn(lines, EXPORT_BLOCK) !== 1 ||
    lines.filter((line) => BUSINESS_LOCALES_LINE.test(line)).length !== 1
  ) {
    found.push("does not hold the businessLocales re-export, with its comment, exactly once");
  }
  for (const statement of source.match(EXPORTS_FROM_COMPONENTS) ?? []) {
    if (statement !== BUSINESS_LOCALES_EXPORT) {
      found.push(`re-exports more than businessLocales: ${statement.replace(/\s+/g, " ")}`);
    }
  }
  return found;
};

describe("client SDK entries ↔ @zitadel/components", () => {
  const packagesDir = `${PACKAGES_ROOT}/`;
  const ENTRIES: [string, string][] = [
    ["sdk-react", "sdk-react/src/index.tsx"],
    ["sdk-vue", "sdk-vue/src/index.ts"],
    ["sdk-angular", "sdk-angular/src/public-api.ts"],
    ["sdk-svelte", "sdk-svelte/src/lib/index.ts"],
    ["sdk-solid", "sdk-solid/src/index.tsx"],
    ["sdk-qwik", "sdk-qwik/src/index.tsx"],
    ["sdk-next", "sdk-next/src/client.ts"],
    ["sdk-nuxt", "sdk-nuxt/src/index.ts"],
    ["sdk-tanstack-start", "sdk-tanstack-start/src/components.tsx"],
    ["sdk-astro", "sdk-astro/src/components.ts"],
    ["sdk-remix", "sdk-remix/src/components.ts"],
  ];

  it.each(ENTRIES)("%s registers the elements and re-exports no element class", (_sdk, path) => {
    expect(entryProblems(readFileSync(`${packagesDir}${path}`, "utf8"))).toEqual([]);
  });

  describe("the guard", () => {
    const good = `${IMPORT_BLOCK}\n\n${EXPORT_BLOCK}\nexport const x = 1;\n`;

    it("accepts the canonical lines", () => {
      expect(entryProblems(good)).toEqual([]);
    });

    it("sees a missing import and a missing re-export", () => {
      expect(entryProblems(good.replace(IMPORT_BLOCK, ""))).toHaveLength(1);
      expect(entryProblems(good.replace(EXPORT_BLOCK, ""))).toHaveLength(1);
    });

    it("sees a repeated import", () => {
      expect(entryProblems(`${IMPORT_BLOCK}\n${good}`)).toHaveLength(1);
    });

    it("sees a reworded comment", () => {
      expect(entryProblems(good.replace("Registers", "Loads"))).toHaveLength(1);
    });

    it.each([
      ["a trailing comment", 'import "@zitadel/components";', 'import "@zitadel/components"; // x'],
      ["extra whitespace", 'import "@zitadel/components";', 'import  "@zitadel/components";'],
      ["trailing whitespace", 'import "@zitadel/components";', 'import "@zitadel/components"; '],
      ["an indent", 'import "@zitadel/components";', '  import "@zitadel/components";'],
      [
        "a trailing comment on the re-export",
        'export { businessLocales } from "@zitadel/components";',
        'export { businessLocales } from "@zitadel/components"; // x',
      ],
      [
        "extra whitespace in the re-export",
        'export { businessLocales } from "@zitadel/components";',
        'export {  businessLocales } from "@zitadel/components";',
      ],
    ])("sees %s", (_, line, changed) => {
      expect(entryProblems(good.replace(line, changed))).not.toEqual([]);
    });

    it("sees a second import or re-export beside the canonical lines", () => {
      expect(entryProblems(`${good}import "@zitadel/components"; // x\n`)).toHaveLength(1);
      expect(entryProblems(`${good}import '@zitadel/components';\n`)).toHaveLength(1);
      expect(
        entryProblems(`${good}export { businessLocales } from "@zitadel/components"; // x\n`),
      ).toHaveLength(1);
    });

    it.each([
      'export { ZitadelLogin } from "@zitadel/components";',
      'export type { ZitadelLogout, ZitadelSession } from "@zitadel/components";',
      'export { businessLocales, ZitadelSession } from "@zitadel/components";',
      'export * from "@zitadel/components";',
      'export {\n  ZitadelLogin,\n} from "@zitadel/components";',
    ])("sees %j", (statement) => {
      expect(entryProblems(`${good}${statement}\n`)).not.toEqual([]);
    });

    it("lets an entry import an element class as a type for its own use", () => {
      expect(
        entryProblems(`import type { ZitadelLogin } from "@zitadel/components";\n${good}`),
      ).toEqual([]);
    });
  });
});

/**
 * Every edge project is declared the same way: the shared `edgeProject()` from
 * `@zitadel/vitest-config`, right under one shared comment.
 */
const EDGE_COMMENT =
  "      // Runs the edge specs in the edge-runtime VM; see edgeProject in vitest.shared.mjs.";

/** What is wrong with the way a Vitest config declares its edge project. */
const edgeConfigProblems = (source: string): string[] => {
  const lines = source.split("\n");
  const at = lines.indexOf(EDGE_COMMENT);
  const found: string[] = [];
  if (
    !lines.some((line) =>
      /^import \{[^}]*\bedgeProject\b[^}]*\} from "@zitadel\/vitest-config";$/.test(line),
    )
  ) {
    found.push("does not import edgeProject from the shared module");
  }
  if (at === -1 || lines.indexOf(EDGE_COMMENT, at + 1) !== -1) {
    found.push("does not have the shared comment exactly once");
  } else if (!(lines[at + 1] ?? "").startsWith("      edgeProject(")) {
    found.push("does not declare the edge project right under the shared comment");
  }
  return found;
};

describe("edge project declarations", () => {
  const packagesDir = `${PACKAGES_ROOT}/`;
  const read = (path: string): string => readFileSync(`${packagesDir}${path}`, "utf8");

  it("declares the edge project the same way in every config", () => {
    const configs = [
      "components",
      "sdk-angular",
      "sdk-astro",
      "sdk-core",
      "sdk-next",
      "sdk-nuxt",
      "sdk-qwik",
      "sdk-qwik-router",
      "sdk-react",
      "sdk-remix",
      "sdk-solid",
      "sdk-solid-start",
      "sdk-svelte",
      "sdk-sveltekit",
      "sdk-tanstack-start",
      "sdk-vue",
    ].map((dir) => `${dir}/vitest.config.ts`);
    expect(
      configs.flatMap((path) =>
        edgeConfigProblems(read(path)).map((problem) => `${path}: ${problem}`),
      ),
    ).toEqual([]);
  });

  describe("the config guard", () => {
    const good = `import { baseTest, edgeProject } from "@zitadel/vitest-config";\n${EDGE_COMMENT}\n      edgeProject({}),\n`;

    it("accepts the shared import and comment", () => {
      expect(edgeConfigProblems(good)).toEqual([]);
    });

    it("sees a missing import, a missing, repeated or reworded comment and a detached call", () => {
      expect(edgeConfigProblems(good.replace("edgeProject }", "baseTest }"))).toHaveLength(1);
      expect(edgeConfigProblems(good.replace(EDGE_COMMENT, ""))).not.toEqual([]);
      expect(edgeConfigProblems(`${good}${EDGE_COMMENT}\n`)).not.toEqual([]);
      expect(edgeConfigProblems(good.replace("Runs", "Run"))).not.toEqual([]);
      expect(edgeConfigProblems(good.replace("      edgeProject", "      other"))).toHaveLength(1);
    });
  });
});

/**
 * Each SDK spec runs the shared cases of its contract package: one that stops
 * calling them, or moves where neither Vitest nor this check looks, would drop
 * them without a failing test. The SDKs checked are the ones whose manifests
 * depend on a contract package, so a new one cannot be left out, and each needs
 * the edge to that package's `typecheck`, without which a contract edit leaves
 * its cached test results in place.
 */
/**
 * The spec of each widget SDK that carries the early-event case: a flow that finished before the
 * framework attached its callbacks. Read by the guard below and declared as a test input.
 */
const EARLY_EVENT_SPECS = [
  "sdk-react/src/__tests__/index.test.tsx",
  "sdk-vue/src/__tests__/components.test.ts",
  "sdk-angular/src/__tests__/lib/components.test.ts",
  "sdk-svelte/src/__tests__/index.test.ts",
  "sdk-solid/src/__tests__/index.hydrate.test.tsx",
  "sdk-remix/src/__tests__/widgets.hydrate.test.tsx",
] as const;

/**
 * The SDK whose callbacks are loaded lazily, so an event that fires before they load can run late
 * or not at all. It has no early-event case: the limit is documented in its TSDoc instead.
 */
const LAZY_CALLBACK_SDKS = ["sdk-qwik"] as const;

/**
 * The early-event guard.
 *
 * A widget that resumes a finished flow emits its terminal event as soon as it upgrades. Every SDK
 * in `EARLY_EVENT_SPECS` binds its callbacks in the hydration pass that upgrades the element, so
 * each carries the case that proves it. `LAZY_CALLBACK_SDKS` is the one exception, and a new SDK
 * that implements the widgets itself must be added to one of the two lists.
 */
describe("a flow that finishes before the callbacks attach", () => {
  const packagesDir = `${PACKAGES_ROOT}/`;
  const read = (path: string): string => readFileSync(`${packagesDir}${path}`, "utf8");

  const TITLE = "runs onFlowComplete for a flow that finished before the callbacks attached";

  it.each(EARLY_EVENT_SPECS)("%s covers it", (path) => {
    const spec = read(path);

    expect(spec).toContain(TITLE);
    expect(spec).not.toMatch(
      /\b(?:x(?:it|describe)\b|(?:it|test|describe)\.(?:skip|skipIf|todo)\b)/,
    );
  });

  it("covers every SDK that implements the widgets itself", () => {
    const implementors = readdirSync(packagesDir).filter((dir) => {
      if (
        !dir.startsWith("sdk-") ||
        // sdk-core depends on the components for the session and renders no widget.
        dir === "sdk-core" ||
        // sdk-astro registers the elements and has no wrapper, so it has no callbacks to attach.
        dir === "sdk-astro" ||
        !existsSync(`${packagesDir}${dir}/package.json`)
      ) {
        return false;
      }
      const deps: Record<string, string> =
        JSON.parse(read(`${dir}/package.json`)).dependencies ?? {};
      return (
        deps["@zitadel/components"] !== undefined &&
        !Object.keys(deps).some((dep) =>
          /^@zitadel\/sdk-(react|vue|svelte|solid|qwik|angular)$/.test(dep),
        )
      );
    });
    expect(implementors.sort()).toEqual(
      [
        ...new Set([
          ...EARLY_EVENT_SPECS.map((path) => path.slice(0, path.indexOf("/"))),
          ...LAZY_CALLBACK_SDKS,
        ]),
      ].sort(),
    );
  });
});

describe("SDK specs ↔ the contract packages", () => {
  const packagesDir = `${PACKAGES_ROOT}/`;
  const read = (path: string): string => readFileSync(`${packagesDir}${path}`, "utf8");
  type Task = { dependsOn?: string[]; inputs?: string[] };
  /** A package's turbo tasks: its turbo.json, read as JSON without its comment lines. */
  const tasksOf = (dir: string): Record<string, Task> =>
    JSON.parse(read(`${dir}/turbo.json`).replace(/^\s*\/\/.*$/gm, "")).tasks;

  const CALLS: Record<string, Record<string, readonly string[]>> = {
    "@zitadel/server-sdk-contract": {
      "describeServerMiddleware(": [
        "sdk-next/src/__tests__/middleware.test.ts",
        "sdk-nuxt/src/__tests__/server/middleware.test.ts",
        "sdk-sveltekit/src/__tests__/handle.test.ts",
        "sdk-astro/src/__tests__/middleware.test.ts",
        "sdk-remix/src/__tests__/middleware.test.ts",
        "sdk-solid-start/src/__tests__/middleware.test.ts",
        "sdk-qwik-router/src/__tests__/request-handler.test.ts",
        "sdk-tanstack-start/src/__tests__/middleware.test.ts",
      ],
      "describeEdgeServer(": [
        "sdk-next/src/__tests__/middleware.edge.test.ts",
        "sdk-nuxt/src/__tests__/server/middleware.edge.test.ts",
        "sdk-sveltekit/src/__tests__/handle.edge.test.ts",
        "sdk-astro/src/__tests__/middleware.edge.test.ts",
        "sdk-remix/src/__tests__/middleware.edge.test.ts",
        "sdk-solid-start/src/__tests__/middleware.edge.test.ts",
        "sdk-qwik-router/src/__tests__/request-handler.edge.test.ts",
        "sdk-tanstack-start/src/__tests__/middleware.edge.test.ts",
      ],
      "describeClientEntry(": [
        "sdk-next/src/__tests__/client.test.ts",
        "sdk-nuxt/src/__tests__/client.test.ts",
        "sdk-sveltekit/src/__tests__/client.test.ts",
        "sdk-astro/src/__tests__/client.test.ts",
        "sdk-remix/src/__tests__/client.test.ts",
        "sdk-qwik-router/src/__tests__/client.test.ts",
        "sdk-solid-start/src/__tests__/client.test.ts",
        "sdk-tanstack-start/src/__tests__/client.test.ts",
      ],
    },
    "@zitadel/client-sdk-contract": {
      "describeEdgeEntry(": [
        "sdk-react/src/__tests__/index.edge.test.tsx",
        "sdk-vue/src/__tests__/index.edge.test.ts",
        "sdk-angular/src/__tests__/public-api.edge.test.ts",
        "sdk-svelte/src/__tests__/index.edge.test.ts",
        "sdk-solid/src/__tests__/index.edge.test.tsx",
        "sdk-qwik/src/__tests__/index.edge.test.tsx",
        "sdk-next/src/__tests__/client.edge.test.ts",
        "sdk-remix/src/__tests__/widgets.edge.test.tsx",
      ],
      // `@zitadel/sdk-next/client` renders no widget: Next renders through the
      // React SDK's components, which sdk-react's own edge spec covers.
      "describeEdgeRender(": [
        "sdk-react/src/__tests__/index.edge.test.tsx",
        "sdk-vue/src/__tests__/index.edge.test.ts",
        "sdk-angular/src/__tests__/public-api.edge.test.ts",
        "sdk-svelte/src/__tests__/index.edge.test.ts",
        "sdk-solid/src/__tests__/index.edge.test.tsx",
        "sdk-qwik/src/__tests__/index.edge.test.tsx",
        "sdk-remix/src/__tests__/widgets.edge.test.tsx",
      ],
      "describeServerRenderCases(": [
        "sdk-react/src/__tests__/index.ssr.test.tsx",
        "sdk-vue/src/__tests__/components.ssr.test.ts",
        "sdk-angular/src/__tests__/lib/components.test.ts",
        "sdk-svelte/src/__tests__/index.ssr.test.ts",
        "sdk-solid/src/__tests__/index.ssr.test.tsx",
        "sdk-qwik/src/__tests__/index.ssr.test.tsx",
        "sdk-remix/src/__tests__/widgets.ssr.test.tsx",
      ],
      // Angular's component tag already is the element that carries the standard
      // attributes, so its wrapper forwards none and runs neither of the two
      // standard-attribute cases; it runs every other shared case.
      "describeServerStandardAttributes(": [
        "sdk-react/src/__tests__/index.ssr.test.tsx",
        "sdk-vue/src/__tests__/components.ssr.test.ts",
        "sdk-svelte/src/__tests__/index.ssr.test.ts",
        "sdk-solid/src/__tests__/index.ssr.test.tsx",
        "sdk-qwik/src/__tests__/index.ssr.test.tsx",
        "sdk-remix/src/__tests__/widgets.ssr.test.tsx",
      ],
      "describeSessionComponents(": [
        "sdk-react/src/__tests__/index.test.tsx",
        "sdk-vue/src/__tests__/components.test.ts",
        "sdk-angular/src/__tests__/lib/components.test.ts",
        "sdk-svelte/src/__tests__/index.test.ts",
        "sdk-solid/src/__tests__/index.test.tsx",
        "sdk-qwik/src/__tests__/index.test.tsx",
        "sdk-remix/src/__tests__/widgets.test.tsx",
      ],
      "describeSessionComponentsServerRender(": [
        "sdk-react/src/__tests__/index.ssr.test.tsx",
        "sdk-vue/src/__tests__/components.ssr.test.ts",
        "sdk-angular/src/__tests__/lib/components.test.ts",
        "sdk-svelte/src/__tests__/index.ssr.test.ts",
        "sdk-solid/src/__tests__/index.ssr.test.tsx",
        "sdk-qwik/src/__tests__/index.ssr.test.tsx",
        "sdk-remix/src/__tests__/widgets.ssr.test.tsx",
      ],
      "describeSharedConfigHelpers(": [
        "sdk-react/src/__tests__/index.test.tsx",
        "sdk-vue/src/__tests__/components.test.ts",
        "sdk-angular/src/__tests__/lib/components.test.ts",
        "sdk-svelte/src/__tests__/index.test.ts",
        "sdk-solid/src/__tests__/index.test.tsx",
        "sdk-qwik/src/__tests__/index.test.tsx",
      ],
      "describeStandardAttributes<": [
        "sdk-react/src/__tests__/index.test.tsx",
        "sdk-vue/src/__tests__/components.test.ts",
        "sdk-svelte/src/__tests__/index.test.ts",
        "sdk-solid/src/__tests__/index.test.tsx",
        "sdk-qwik/src/__tests__/index.test.tsx",
        "sdk-remix/src/__tests__/widgets.test.tsx",
      ],
    },
  };
  const specs = Object.values(CALLS).flatMap((calls) =>
    Object.entries(calls).flatMap(([call, paths]) => paths.map((path) => [path, call] as const)),
  );

  it.each(specs)("%s calls %s", (path, call) => {
    expect(read(path)).toContain(call);
  });

  it.each(Object.keys(CALLS))(
    "%s runs in every SDK that depends on it, with its edge",
    (contract) => {
      const dependents = readdirSync(packagesDir).filter(
        (dir) =>
          existsSync(`${packagesDir}${dir}/package.json`) &&
          JSON.parse(read(`${dir}/package.json`)).devDependencies?.[contract] !== undefined,
      );
      const callers = new Set(
        Object.values(CALLS[contract] ?? {})
          .flat()
          .map((path) => path.slice(0, path.indexOf("/"))),
      );
      expect([...callers].sort()).toEqual(dependents.sort());
      for (const dir of dependents) {
        for (const task of ["test", "typecheck"]) {
          expect(tasksOf(dir)[task]?.dependsOn, `${dir}#${task}`).toContain(
            `${contract}#typecheck`,
          );
        }
      }
    },
  );

  it("turbo.json's test inputs list exactly the specs this check reads", () => {
    const inputs = (tasksOf("sdk-core").test?.inputs ?? [])
      .filter((input) => /\.(spec|test)\.tsx?$/.test(input))
      .map((input) => input.replace("$TURBO_ROOT$/packages/", ""));
    expect(inputs.sort()).toEqual(
      [...new Set([...specs.map(([path]) => path), ...EARLY_EVENT_SPECS])].sort(),
    );
  });
});

/**
 * The public API standard of every SDK (ADR 090).
 *
 * Each `sdk-*` package declares its entries in `public-api.json`. An entry has
 * a kind, and the kind decides which names it must export; `extras` lists the
 * names its framework needs beyond those. The spec reads the real exports of
 * each entry's source file with the TypeScript compiler, so a name added,
 * renamed or dropped in an SDK fails here until the standard, or the SDK's
 * declared extras, say so.
 */
describe("SDK public API ↔ the standard", () => {
  const packagesDir = `${PACKAGES_ROOT}/`;
  const sdkDirs = readdirSync(packagesDir).filter(
    (dir) => dir.startsWith("sdk-") && dir !== "sdk-core",
  );

  type Kind = "ui" | "widgets" | "client" | "server" | "other";
  /** A name an SDK chose for something that other SDKs name differently, and why. */
  interface ReasonedName {
    readonly name: string;
    readonly why: string;
  }
  interface EntryDeclaration {
    readonly source: string;
    readonly kind: Kind;
    readonly widgets?: boolean;
    readonly handler?: ReasonedName;
    readonly authReader?: ReasonedName;
    readonly session?: ReasonedName;
    readonly user?: ReasonedName;
    readonly extras?: ReadonlyArray<string>;
  }
  interface PublicApi {
    readonly entries: Readonly<Record<string, EntryDeclaration>>;
  }

  const COMPONENTS = [
    "ZitadelLogin",
    "ZitadelLogout",
    "ZitadelMyDetails",
    "ZitadelMyPassword",
    "ZitadelMyAccounts",
    "ZitadelMyApps",
    "ZitadelMyPasskeys",
    "ZitadelMyDeletion",
    "ZitadelMySessions",
    "ZitadelMyProfile",
    "ZitadelSession",
    "ZitadelSession",
    "ZitadelSignedIn",
    "ZitadelSignedOut",
  ];
  const WIDGET_TYPES = [
    "ZitadelLoginProps",
    "ZitadelLogoutProps",
    "ZitadelMyPasswordProps",
    "ZitadelMyAccountsProps",
    "ZitadelMyAppsProps",
    "ZitadelMyPasskeysProps",
    "ZitadelMyDeletionProps",
    "ZitadelMyDetailsProps",
    "ZitadelMySessionsProps",
    "ZitadelMyProfileProps",
    "ZitadelSessionProps",
    "ZitadelFlowStepDetail",
    "ZitadelFlowInputDetail",
    "ZitadelFlowCompleteDetail",
    "ZitadelFlowRedirectDetail",
    "ZitadelFlowErrorDetail",
    "ZitadelSignoutDetail",
    "ZitadelSessionErrorDetail",
    "ZitadelProfileUpdateDetail",
    "ZitadelFlowPurpose",
    "ZitadelFlowStep",
    "ZitadelFlowBehavior",
  ];
  const SETUP = [
    "configureZitadel",
    "getApi",
    "getZitadelConfig",
    "ZitadelProject",
    "ZitadelConfig",
  ];
  /**
   * The session names every UI SDK and every widget entry exports (ADR 090, "Reading the session").
   */
  const SESSION_NAMES = [
    "sessionStore",
    "ZitadelSessionResult",
    "ZitadelSessionSnapshot",
    "ZitadelSessionStatus",
    "ZitadelSessionError",
    "ZitadelSessionErrorCode",
    "ZitadelSessionStore",
    "ZitadelClientSession",
  ];
  /**
   * The session actions every UI SDK and every widget entry exports (ADR 090, "Signing in and out").
   */
  const ACTION_NAMES = ["signIn", "signOut", "ZitadelSignInOptions", "ZitadelSignOutOptions"];
  /**
   * The user names every UI SDK exports (ADR 090, "Reading the session").
   */
  const USER_NAMES = ["userStore", "ZitadelUserResult", "ZitadelUserSnapshot", "ZitadelUserStore"];
  /**
   * The names a changeset under `.changeset/` lists as no longer exported from a UI SDK. No test reads
   * the changesets, so a name added to a changeset's removal list is added here in the same change, and
   * a UI entry that still exports it fails below.
   */
  const REMOVED_FROM_UI = [
    "ZitadelUseSessionResult",
    "ZitadelClientAuthResult",
    "ZitadelClientAuthState",
    "ZitadelGetSessionOptions",
    "ZitadelSessionStoreOptions",
    "getSession",
  ];
  const SERVER_TYPES = [
    "ZitadelMiddlewareOptions",
    "ZitadelAuthSession",
    "ZitadelAuthResult",
    "ZitadelAuthState",
    "ZitadelUnauthState",
    "ZitadelClientAuthResult",
  ];
  /**
   * The server read of the signed-in user's own data, and its type, that every server entry
   * exports beside its session read.
   */
  const SERVER_READS = ["getMe", "ZitadelMe"];

  /** The names an entry must export, from its kind (ADR 090). */
  function required(entry: EntryDeclaration): string[] {
    return [
      ...requiredByKind(entry),
      ...(entry.handler ? [entry.handler.name] : []),
      ...(entry.session ? [entry.session.name] : []),
      ...(entry.user ? [entry.user.name] : []),
    ];
  }

  /** The names that the kind of an entry requires, before its declared handler. */
  function requiredByKind(entry: EntryDeclaration): string[] {
    const components = COMPONENTS;
    switch (entry.kind) {
      case "ui":
        return [
          ...components,
          ...WIDGET_TYPES,
          ...SETUP,
          "businessLocales",
          ...SESSION_NAMES,
          ...USER_NAMES,
          ...ACTION_NAMES,
        ];
      case "widgets":
        return [...components, ...WIDGET_TYPES, ...SESSION_NAMES, ...USER_NAMES, ...ACTION_NAMES];
      case "client":
        return [...SETUP, ...(entry.widgets ? ["businessLocales"] : [])];
      case "server":
        return [
          ...(entry.authReader ? [entry.authReader.name] : []),
          ...SERVER_TYPES,
          ...SERVER_READS,
        ];
      case "other":
        return [];
    }
  }

  /**
   * Check all entries with one TypeScript program per SDK. Keep only the names
   * so the compiler can release the dependency graph between SDKs.
   */
  function readExports(dir: string, entries: PublicApi["entries"]): Map<string, string[]> {
    const configPath = `${packagesDir}${dir}/tsconfig.lib.json`;
    const config = ts.readConfigFile(configPath, ts.sys.readFile);
    const options = ts.parseJsonConfigFileContent(
      config.config,
      ts.sys,
      `${packagesDir}${dir}`,
    ).options;
    const sources = Object.values(entries).map(({ source }) => source);
    const entryFile = (source: string) => `${packagesDir}${dir}/${source}`;
    const program = ts.createProgram(sources.map(entryFile), {
      ...options,
      noEmit: true,
      skipLibCheck: true,
    });
    const checker = program.getTypeChecker();
    const names = new Map<string, string[]>();
    for (const source of sources) {
      const file = program.getSourceFile(entryFile(source));
      const symbol = file ? checker.getSymbolAtLocation(file) : undefined;
      const exported = symbol ? checker.getExportsOfModule(symbol) : [];
      names.set(source, exported.map((item) => item.name).sort());
    }
    return names;
  }

  const read = (dir: string): PublicApi =>
    JSON.parse(readFileSync(`${packagesDir}${dir}/public-api.json`, "utf8")) as PublicApi;

  it.each(sdkDirs)("%s declares public-api.json", (dir) => {
    expect(existsSync(`${packagesDir}${dir}/public-api.json`)).toBe(true);
  });

  it.each(sdkDirs)("%s declares every entry its package.json exports", (dir) => {
    const exported = Object.keys(
      (
        JSON.parse(readFileSync(`${packagesDir}${dir}/package.json`, "utf8")) as {
          exports?: Record<string, unknown>;
        }
      ).exports ?? {},
    ).filter((key) => key !== "./package.json");
    expect(Object.keys(read(dir).entries).sort()).toEqual(exported.sort());
  });

  it.each(sdkDirs)("%s declares the user hook on every UI and widget entry", (dir) => {
    const undeclared = Object.entries(read(dir).entries)
      .filter(([, entry]) => entry.kind === "ui" || entry.kind === "widgets")
      .filter(([, entry]) => !entry.user)
      .map(([name]) => name);
    expect(undeclared).toEqual([]);
  });

  it.each(sdkDirs)("%s declares the session hook on every UI and widget entry", (dir) => {
    const undeclared = Object.entries(read(dir).entries)
      .filter(([, entry]) => entry.kind === "ui" || entry.kind === "widgets")
      .filter(([, entry]) => !entry.session)
      .map(([name]) => name);
    expect(undeclared).toEqual([]);
  });

  describe.each(sdkDirs)("%s", (dir) => {
    const api = existsSync(`${packagesDir}${dir}/public-api.json`) ? read(dir) : { entries: {} };
    let exportsBySource: Map<string, string[]>;
    beforeAll(() => {
      exportsBySource = readExports(dir, api.entries);
    }, 120_000);

    it.each(Object.entries(api.entries))(
      "entry %s exports the standard and its declared extras, nothing else",
      (_entry, declaration) => {
        const expected = [...required(declaration), ...(declaration.extras ?? [])].sort();
        expect(exportsBySource.get(declaration.source)).toEqual(expected);
      },
    );
    it.each(Object.entries(api.entries).filter(([, declaration]) => declaration.kind === "ui"))(
      "entry %s exports none of the names a changeset removed",
      (_entry, declaration) => {
        const exported = exportsBySource.get(declaration.source) ?? [];
        expect(REMOVED_FROM_UI.filter((name) => exported.includes(name))).toEqual([]);
      },
    );
  });
});

/**
 * The documentation standard of every SDK (ADR 090): a doc comment is always a multi-line block.
 *
 * A one-line `/** text *\/` leaves no room for the reason, the behaviour or an example, and the
 * SDKs' references are read by people and by coding agents that have nothing else to go on. The
 * check reads the source of every `sdk-*` package, specs and tests excluded.
 */
describe("SDK doc comments ↔ the documentation standard", () => {
  const packagesDir = `${PACKAGES_ROOT}/`;
  const sdkDirs = readdirSync(packagesDir).filter((dir) => dir.startsWith("sdk-"));
  const SINGLE_LINE_DOC = /\/\*\*[^\n*][^\n]*\*\//;
  const TEST_FILE = /\.(spec|test)\.[cm]?[jt]sx?$|__tests__|test-setup|\.d\.ts$/;
  const SOURCE_FILE = /\.(ts|tsx|vue|svelte)$/;

  /** Every source file below `dir`, as paths relative to the packages directory. */
  const sourcesOf = (dir: string): string[] =>
    readdirSync(`${packagesDir}${dir}/src`, { recursive: true, encoding: "utf8" })
      .filter((file) => SOURCE_FILE.test(file) && !TEST_FILE.test(file))
      .map((file) => `${dir}/src/${file}`);

  it.each(sdkDirs)("%s has no single-line doc comment", (dir) => {
    const offenders = sourcesOf(dir).flatMap((path) =>
      readFileSync(`${packagesDir}${path}`, "utf8")
        .split("\n")
        .flatMap((line, at) => (SINGLE_LINE_DOC.test(line) ? [`${path}:${at + 1}`] : [])),
    );
    expect(offenders).toEqual([]);
  });
});

/**
 * Where the SDKs meet the API package (ADR 090).
 *
 * The API package is generated from the OpenAPI document and changes with it. So `sdk-core` is the
 * only SDK that imports it, through `config.ts`, and its public type files declare the types an app
 * can see themselves. An SDK that imported the API package directly, or a public type that named a
 * generated one, would tie that SDK's public API to every API change.
 */
describe("SDK sources ↔ the API package", () => {
  const packagesDir = `${PACKAGES_ROOT}/`;
  const sdkDirs = readdirSync(packagesDir).filter(
    (dir) => dir.startsWith("sdk-") && dir !== "sdk-core",
  );
  const API_IMPORT = /(?:from|import\()\s*["']@zitadel\/api(?:\/[^"']*)?["']/;
  const TEST_FILE = /\.(spec|test)\.[cm]?[jt]sx?$|__tests__|test-setup/;
  const SOURCE_FILE = /\.(ts|tsx|vue|svelte)$/;

  it.each(sdkDirs)("%s reaches the API package only through sdk-core", (dir) => {
    const offenders = readdirSync(`${packagesDir}${dir}/src`, { recursive: true, encoding: "utf8" })
      .filter((file) => SOURCE_FILE.test(file) && !TEST_FILE.test(file))
      .filter((file) => API_IMPORT.test(readFileSync(`${packagesDir}${dir}/src/${file}`, "utf8")));
    expect(offenders).toEqual([]);
  });

  it.each(["types.ts", "config.ts"])("sdk-core's public %s names no generated type", (file) => {
    expect(readFileSync(`${packagesDir}sdk-core/src/${file}`, "utf8")).not.toMatch(
      /@zitadel\/api\/generated/,
    );
  });
});

describe("SDK directories ↔ the guards in this file", () => {
  it("finds every SDK, so no guard silently iterates over nothing", () => {
    const found = readdirSync(PACKAGES_ROOT).filter((dir) => dir.startsWith("sdk-"));
    expect(found.sort()).toEqual(EXPECTED_SDK_DIRS);
  });
});

describe("published SDK packages ↔ their contents", () => {
  const sdkDirs = readdirSync(PACKAGES_ROOT).filter(
    (dir) => dir.startsWith("sdk-") && existsSync(`${PACKAGES_ROOT}/${dir}/package.json`),
  );

  it.each(sdkDirs)("%s keeps the generated API reference out of the tarball", (dir) => {
    const manifest = JSON.parse(readFileSync(`${PACKAGES_ROOT}/${dir}/package.json`, "utf8")) as {
      files?: string[];
    };
    const files = manifest.files ?? [];
    // A negation only removes what an earlier pattern added, so it must come after `dist`.
    expect(files).toContain("dist");
    expect(files.indexOf("!dist/api-docs")).toBeGreaterThan(files.indexOf("dist"));
  });
});

/**
 * The cases every server SDK writes out in its own middleware test.
 *
 * Each block below sits in the middleware test of all eight server SDKs, and the text must be the
 * same in every one. A copy that drifts means one SDK checks something its siblings do not.
 */
describe("server SDK middleware tests ↔ the blocks they share", () => {
  const files = [
    "sdk-next/src/__tests__/middleware.test.ts",
    "sdk-nuxt/src/__tests__/server/middleware.test.ts",
    "sdk-sveltekit/src/__tests__/handle.test.ts",
    "sdk-astro/src/__tests__/middleware.test.ts",
    "sdk-remix/src/__tests__/middleware.test.ts",
    "sdk-qwik-router/src/__tests__/request-handler.test.ts",
    "sdk-solid-start/src/__tests__/middleware.test.ts",
    "sdk-tanstack-start/src/__tests__/middleware.test.ts",
  ];
  const titles = [
    "protected routes and encoded paths",
    "an empty backend URL",
    "an empty project secret",
    "a login redirect",
    "a proxied redirect",
    "a handoff exchange",
    "proxied OAuth paths of another project",
    "an unsafe login path",
    "a cleared session cookie",
    "a request with the internal auth header",
    "proxied request headers",
    "proxied requests without a body",
  ];

  /**
   * Cuts a top-level `describe` block out of a test file.
   *
   * @param path - The path of the file below `packages/`.
   * @param title - The title of the block.
   * @returns The text of the block, from `describe(` to its closing line.
   */
  const blockOf = (path: string, title: string): string => {
    const source = readFileSync(`${PACKAGES_ROOT}/${path}`, "utf8");
    const start = source.indexOf(`describe("${title}"`);
    const end = source.indexOf("\n});\n", start);
    return start === -1 || end === -1 ? "" : source.slice(start, end + 5);
  };

  it.each(titles)("%s is in every SDK, word for word", (title) => {
    const blocks = files.map((path) => blockOf(path, title));
    expect(blocks[0]).not.toBe("");
    for (const block of blocks) {
      expect(block).toBe(blocks[0]);
    }
  });
});

describe("server SDK sources ↔ the default backend URL", () => {
  const serverSdks = readdirSync(PACKAGES_ROOT).filter(
    (dir) =>
      dir.startsWith("sdk-") &&
      existsSync(`${PACKAGES_ROOT}/${dir}/package.json`) &&
      JSON.parse(readFileSync(`${PACKAGES_ROOT}/${dir}/package.json`, "utf8")).devDependencies?.[
        "@zitadel/server-sdk-contract"
      ] !== undefined,
  );

  /**
   * Lists the source files of a package that hold code, without its tests and generated output.
   *
   * @param directory - The directory to read.
   * @returns The paths of the TypeScript files below it.
   */
  const sourcesOf = (directory: string): string[] => {
    return readdirSync(directory, { withFileTypes: true }).flatMap((entry) => {
      const path = `${directory}/${entry.name}`;
      if (entry.isDirectory()) {
        return entry.name === "__tests__" ? [] : sourcesOf(path);
      }
      return /\.tsx?$/.test(entry.name) && !/\.(spec|test)\./.test(entry.name) ? [path] : [];
    });
  };

  it("finds the eight server SDKs", () => {
    expect(serverSdks).toHaveLength(8);
  });

  it.each(serverSdks)("%s falls back to http://localhost:8080 and no other address", (dir) => {
    const addresses = sourcesOf(`${PACKAGES_ROOT}/${dir}/src`).flatMap((path) => {
      const code = readFileSync(path, "utf8")
        .split("\n")
        .filter((line) => !/^\s*(\*|\/\/|\/\*)/.test(line))
        .join("\n");
      return [...code.matchAll(/["'`](http:\/\/localhost:\d+)["'`]/g)].map((match) => match[1]);
    });
    expect(addresses).not.toEqual([]);
    for (const address of addresses) {
      expect(address).toBe("http://localhost:8080");
    }
  });
});

/**
 * Next's webpack build and other bundlers that do not set the `import` condition
 * resolve a package through `default`, so an `exports` entry that lists only `import`
 * fails there with "Package path is not exported".
 */
describe("SDK exports ↔ the default condition", () => {
  it.each(EXPECTED_SDK_DIRS)("%s gives every import target a default", (dir) => {
    const manifest = JSON.parse(readFileSync(`${PACKAGES_ROOT}/${dir}/package.json`, "utf8")) as {
      exports: Record<string, string | Record<string, unknown>>;
    };
    const withoutDefault = Object.entries(manifest.exports).flatMap(([entry, conditions]) => {
      if (typeof conditions === "string") {
        return [];
      }
      return "import" in conditions && !("default" in conditions) ? [entry] : [];
    });
    expect(withoutDefault).toEqual([]);
  });
});
