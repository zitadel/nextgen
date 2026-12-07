import { existsSync } from "node:fs";
import { mkdir, readFile, writeFile } from "node:fs/promises";
import { join } from "node:path";

import { describe, expect } from "vitest";

import { it } from "@tests/fixtures";
import { FRAMEWORK_IDS } from "@tests/helpers/framework-ids";
import type { FileOp, ScaffoldPlan } from "@/lib/orca/patchers/rule/file-writer/types";
import { NuxtPatcher } from "@/lib/orca/patchers/rule/nuxt";
import { appVueTemplate } from "@/lib/orca/patchers/rule/nuxt/templates";
import type { PatchContext, PatchExecOptions } from "@/lib/orca/patchers/types";
import { ManagedFile } from "@/lib/orca/managed-file";
import { warnings } from "@/lib/ui";
import { CliPackage } from "@/lib/upgrade";

/** The `app.vue` that `nuxt/starter` writes, verbatim. */
const NUXT_STARTER = `<template>
  <div>
    <NuxtRouteAnnouncer />
    <NuxtWelcome />
  </div>
</template>
`;

/** The warning setup gives when `app.vue` does not render `<NuxtPage />`. */
const NO_PAGE_WARNING =
  "app/app.vue does not render <NuxtPage />, so the pages setup wrote will not render until it does. Setup left app/app.vue unchanged; add <NuxtPage /> to it.";

/** A Nuxt project with the files a pre-existing app has, and `app.vue` as `appVue` says. */
async function nuxtProject(cwd: string, appVue: string | undefined): Promise<void> {
  await mkdir(join(cwd, "app"), { recursive: true });
  await writeFile(join(cwd, "package.json"), '{ "name": "app", "dependencies": {} }\n');
  await writeFile(join(cwd, "nuxt.config.ts"), "export default defineNuxtConfig({});\n");
  if (appVue !== undefined) {
    await writeFile(join(cwd, "app", "app.vue"), appVue);
  }
}

function patchOptions(cwd: string, dryRun = false): PatchExecOptions {
  return { cwd, dryRun, force: false };
}

function ctx(appDir = "app", scaffoldedFramework = true): PatchContext {
  return {
    framework: { id: "nuxt", appDir, devPort: 3000, url: "http://localhost:3000" },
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
    scaffoldedFramework,
  };
}

function writeContents(plan: ScaffoldPlan, path: string): string | undefined {
  const op = plan.ops.find(
    (candidate): candidate is Extract<FileOp, { kind: "write" }> =>
      candidate.kind === "write" && candidate.path === path,
  );
  return op?.contents;
}

describe("NuxtPatcher.plan", () => {
  it("writes the managed app + pages under the Nuxt 4 app/ srcDir", () => {
    const plan = new NuxtPatcher().plan(ctx("app"));
    expect(writeContents(plan, "app/app.vue")).toContain(ManagedFile.MARKER);
    expect(writeContents(plan, "app/pages/login.vue")).toContain(ManagedFile.MARKER);
    // Page chrome comes from the widget itself now — the wrapper only pins
    // the color scheme, and no token hex is duplicated into generated code.
    expect(writeContents(plan, "app/pages/login.vue")).toContain('variant="page"');
    expect(writeContents(plan, "app/pages/login.vue")).not.toContain("background: #0f0f11");
    expect(writeContents(plan, "app/pages/login.vue")).toContain("color-scheme: dark");
    expect(writeContents(plan, "app/pages/login.vue")).not.toContain("background: #f3f4f6");
    expect(writeContents(plan, "app/pages/login.vue")).not.toContain("align-items: center");
    // The embedding alternative is named where a developer will see it.
    expect(writeContents(plan, "app/pages/login.vue")).toContain('variant="widget"');
    // The SDK module loads the elements and seeds the auth state itself.
    expect(writeContents(plan, "app/plugins/auth.server.ts")).toBeUndefined();
    expect(writeContents(plan, "app/plugins/zitadel-components.client.ts")).toBeUndefined();
    const edit = plan.ops.find(
      (op): op is Extract<FileOp, { kind: "edit" }> =>
        op.kind === "edit" && String(op.path).includes("nuxt.config"),
    );
    // nuxt.config stays at the project root, not under app/.
    expect(edit?.path).toContain("nuxt.config.ts");
  });

  it("wires the business copy overlay for business-use-case projects", () => {
    // Minimal scaffolds keep the widget's neutral built-in copy.
    expect(writeContents(new NuxtPatcher().plan(ctx()), "app/pages/login.vue")).not.toContain(
      "businessLocales",
    );
    const business = new NuxtPatcher().plan({ ...ctx(), useCase: "business" });
    for (const path of ["app/pages/login.vue", "app/pages/register.vue"]) {
      const page = writeContents(business, path);
      // The overlay ships with the SDK: the page pulls it from the entry it
      // already imports, and a plain :locales binding suffices even on the
      // raw custom element — Vue sets bindings whose key exists on the
      // element as DOM properties (no React-18 ref detour as in Next).
      expect(page).toContain("const { $zitadelBusinessLocales: businessLocales } = useNuxtApp();");
      expect(page).toContain(':locales="businessLocales"');
    }
    // Consumer scaffolds keep the neutral built-ins, like minimal ones.
    const consumer = new NuxtPatcher().plan({ ...ctx(), useCase: "consumer" });
    expect(writeContents(consumer, "app/pages/login.vue")).not.toContain("businessLocales");
  });

  it("imports nothing from @zitadel/* in any generated page", () => {
    for (const useCase of ["business", "consumer", undefined] as const) {
      const plan = new NuxtPatcher().plan({ ...ctx(), useCase });
      for (const path of ["login", "register", "profile"]) {
        expect(writeContents(plan, `app/pages/${path}.vue`)).not.toContain("@zitadel/");
      }
    }
  });

  it("leaves profile page chrome to the session card's page surface", () => {
    const plan = new NuxtPatcher().plan(ctx("app"));
    const profile = writeContents(plan, "app/pages/profile.vue");
    expect(profile).toContain('variant="page"');
    // The card paints its own full-page chrome from design tokens — no
    // duplicated token hex or forced viewport height in generated markup.
    expect(profile).not.toContain("#0f0f11");
    expect(profile).not.toContain("min-height: 100vh");
    expect(profile).toContain("color-scheme: dark");
    expect(profile).toContain('variant="widget"');
  });

  it("writes at the root for a Nuxt 4 root-layout project (appDir '.')", () => {
    const plan = new NuxtPatcher().plan(ctx("."));
    expect(writeContents(plan, "app.vue")).toContain(ManagedFile.MARKER);
    expect(writeContents(plan, "pages/login.vue")).toContain(ManagedFile.MARKER);
  });

  it("gives the redirecting home page a template so Vue does not warn in dev", () => {
    const page = writeContents(new NuxtPatcher().plan(ctx("app")), "app/pages/index.vue");
    expect(page).toContain(ManagedFile.MARKER);
    expect(page).toContain('await navigateTo("/login", { replace: true });');
    expect(page).toMatch(/<template>[\s\S]*<\/template>/);
  });

  it("keeps a pre-existing app's shell and homepage (ADR 044)", () => {
    // Only fresh scaffolds get the CLI's app.vue and the /login redirect —
    // writing them into an existing app would stomp (or conflict with) the
    // user's own shell, theme, and landing page.
    const plan = new NuxtPatcher().plan(ctx("app", false));
    expect(writeContents(plan, "app/app.vue")).toBeUndefined();
    expect(writeContents(plan, "app/pages/index.vue")).toBeUndefined();
    expect(writeContents(plan, "app/pages/login.vue")).toContain(ManagedFile.MARKER);
  });

  it("embeds widget cards with theme=auto for the widget posture (ADR 044)", () => {
    const plan = new NuxtPatcher().plan({ ...ctx("app", false), posture: "widget" });
    for (const path of ["app/pages/login.vue", "app/pages/register.vue", "app/pages/profile.vue"]) {
      const page = writeContents(plan, path);
      expect(page).toContain('variant="widget"\n        theme="auto"');
      // Layout-neutral wrapper: no forced color scheme, the host app's own
      // shell provides the chrome.
      expect(page).not.toContain("color-scheme: dark");
      expect(page).toContain("justify-content: center");
      // The full-page alternative stays named for discoverability.
      expect(page).toContain('variant="page"');
    }
  });

  it("treats absent posture as the page posture (legacy restores)", () => {
    const dflt = new NuxtPatcher().plan(ctx("app", false));
    const paged = new NuxtPatcher().plan({ ...ctx("app", false), posture: "page" });
    for (const path of ["app/pages/login.vue", "app/pages/register.vue", "app/pages/profile.vue"]) {
      expect(writeContents(paged, path)).toBe(writeContents(dflt, path));
    }
  });

  it("adds the SDK as the only @zitadel dependency, at the CLI's prerelease tag", () => {
    const deps = new NuxtPatcher()
      .plan(ctx())
      .ops.filter((op): op is Extract<FileOp, { kind: "add-dep" }> => op.kind === "add-dep");
    expect(deps).toEqual([
      expect.objectContaining({ name: "@zitadel/sdk-nuxt", version: "0.1.0-alpha.0" }),
    ]);
  });
});

describe("NuxtPatcher.artifacts", () => {
  it("lists the srcDir pages as managed and the Nuxt config as a manual config edit", () => {
    const artifacts = new NuxtPatcher().artifacts({
      framework: { id: "nuxt", appDir: "app", devPort: 3000, url: "http://localhost:3000" },
      rendererId: "react",
    });
    expect(artifacts.markedFiles).toContain("app/pages/login.vue");
    expect(artifacts.dependencies).toEqual(["@zitadel/sdk-nuxt"]);
    // package.json is listed too: the `dev` script gets the registered
    // dev-server port pinned into it, and eject can't auto-revert that.
    expect(artifacts.configEdits).toEqual(["nuxt.config.*", "package.json"]);
  });

  it("declares the app shell and homepage as conditionally scaffolded", () => {
    // Written only on fresh scaffolds, so the managed-files check must not
    // expect them on a manifest-less pre-existing app.
    const artifacts = new NuxtPatcher().artifacts({
      framework: { id: "nuxt", appDir: "app", devPort: 3000, url: "http://localhost:3000" },
      rendererId: "react",
    });
    expect(artifacts.conditionalFiles).toEqual(
      expect.arrayContaining(["app/app.vue", "app/pages/index.vue"]),
    );
  });

  it("keeps the plugins older setups wrote as retired, conditionally present files", () => {
    // Not written any more, but eject still removes them from older apps and
    // doctor must not fail on their absence.
    const artifacts = new NuxtPatcher().artifacts({
      framework: { id: "nuxt", appDir: "app", devPort: 3000, url: "http://localhost:3000" },
      rendererId: "react",
    });
    for (const path of ["app/plugins/auth.server.ts", "app/plugins/zitadel-components.client.ts"]) {
      expect(artifacts.markedFiles).toContain(path);
      expect(artifacts.conditionalFiles).toContain(path);
    }
  });
});

describe("NuxtPatcher.patch on an existing app's app.vue", () => {
  it("replaces Nuxt's starter app.vue with the CLI's shell", async ({ dir }) => {
    await nuxtProject(dir, NUXT_STARTER);

    await new NuxtPatcher().patch(ctx("app", false), patchOptions(dir));

    expect(await readFile(join(dir, "app", "app.vue"), "utf8")).toBe(appVueTemplate());
  });

  it("leaves an edited app.vue that renders <NuxtPage /> untouched, without a warning", async ({
    dir,
  }) => {
    const edited = "<template>\n  <main><NuxtPage /></main>\n</template>\n";
    await nuxtProject(dir, edited);

    await new NuxtPatcher().patch(ctx("app", false), patchOptions(dir));

    expect(await readFile(join(dir, "app", "app.vue"), "utf8")).toBe(edited);
    expect(warnings.take()).toEqual([]);
  });

  it("leaves an edited app.vue without <NuxtPage /> untouched and warns", async ({ dir }) => {
    const edited = "<template>\n  <header>Acme</header>\n</template>\n";
    await nuxtProject(dir, edited);

    await new NuxtPatcher().patch(ctx("app", false), patchOptions(dir));

    expect(await readFile(join(dir, "app", "app.vue"), "utf8")).toBe(edited);
    expect(warnings.take()).toEqual([NO_PAGE_WARNING]);
  });

  it("reports nothing on a dry run of an app.vue without <NuxtPage />", async ({ dir }) => {
    await nuxtProject(dir, "<template><header>Acme</header></template>\n");

    await new NuxtPatcher().patch(ctx("app", false), patchOptions(dir, true));

    expect(warnings.take()).toEqual([]);
  });

  it("does not create an app.vue the app does not have", async ({ dir }) => {
    await nuxtProject(dir, undefined);

    await new NuxtPatcher().patch(ctx("app", false), patchOptions(dir));

    expect(existsSync(join(dir, "app", "app.vue"))).toBe(false);
    expect(warnings.take()).toEqual([]);
  });

  it("writes the shell of a fresh scaffold over the app.vue it creates", async ({ dir }) => {
    await nuxtProject(dir, undefined);

    await new NuxtPatcher().patch(ctx("app", true), patchOptions(dir));

    expect(await readFile(join(dir, "app", "app.vue"), "utf8")).toBe(appVueTemplate());
  });

  it("writes the same starter replacement again on a second run, as a no-op", async ({ dir }) => {
    await nuxtProject(dir, NUXT_STARTER);
    await new NuxtPatcher().patch(ctx("app", false), patchOptions(dir));
    const first = await readFile(join(dir, "app", "app.vue"), "utf8");

    const second = await new NuxtPatcher().patch(ctx("app", false), patchOptions(dir));

    expect(await readFile(join(dir, "app", "app.vue"), "utf8")).toBe(first);
    expect(second.filesWritten).not.toContain(join(dir, "app", "app.vue"));
    expect(warnings.take()).toEqual([]);
  });
});

describe("NuxtPatcher.canPatch", () => {
  it.each(FRAMEWORK_IDS)("matches %s only when it is its own framework", (id) => {
    expect(new NuxtPatcher().canPatch(id)).toBe(id === "nuxt");
  });
});
