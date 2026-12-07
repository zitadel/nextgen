import { join } from "node:path";

import { readIfReadable } from "@/lib/fs";
import { configCandidates } from "@/lib/orca/patchers/rule/config-paths";
import type { FileOp, ScaffoldPlan } from "@/lib/orca/patchers/rule/file-writer/types";
import type { PatchContext, PatchExecOptions, PatchView } from "@/lib/orca/patchers/types";
import { AbstractRulePatcher } from "@/lib/orca/patchers/rule/base";
import { devScriptPortOp } from "@/lib/orca/patchers/rule/dev-script-port";
import { PUBLIC_PROJECT_ID_VARIABLE } from "@/lib/orca/patchers/rule/public-project-id";
import { warnings } from "@/lib/ui";
import { isNuxtStarterAppVue, rendersNuxtPage } from "./app-vue";
import { nuxtConfigEdit } from "./nuxt-config";
import {
  appVueTemplate,
  indexPageTemplate,
  loginPageTemplate,
  profilePageTemplate,
  registerPageTemplate,
} from "./templates";

const SDK_DEPENDENCY = "@zitadel/sdk-nuxt";

/**
 * Written by older setups, before `@zitadel/sdk-nuxt`'s module seeded the auth
 * state and loaded the elements itself. No longer written; still listed so
 * eject removes them and doctor does not fail on their absence.
 */
const RETIRED_AUTH_PLUGIN = "plugins/auth.server.ts";
const RETIRED_COMPONENTS_PLUGIN = "plugins/zitadel-components.client.ts";

const NUXT_CONFIG_PATHS = configCandidates("nuxt.config");

/**
 * Rule-based patcher for a Nuxt app. Like Next.js, Nuxt proxies the backend and
 * verifies the session through server middleware — here the `@zitadel/sdk-nuxt`
 * module, registered via a non-destructive `nuxt.config.*` edit. Contributes
 * the login/register/profile pages (the raw `<zitadel-login>`/`<zitadel-session>`
 * elements), the `app.vue` router, and the SDK dep. The SDK module itself loads the elements
 * and seeds the auth state, so no plugin is scaffolded.
 */
export class NuxtPatcher extends AbstractRulePatcher {
  canPatch(framework: string): boolean {
    return framework === "nuxt";
  }

  protected devPortOps(ctx: PatchContext): FileOp[] {
    return [devScriptPortOp(ctx.issuer)];
  }

  /**
   * Decides `app.vue` of a pre-existing app against the file on disk (ADR 044). Nuxt's own
   * starter is replaced with the CLI's shell, as a fresh scaffold would have it, since the
   * starter renders no `pages/` at all. Any other `app.vue` is left as the user wrote it. One
   * that does not render `<NuxtPage />` gets a warning, because the pages setup wrote will not
   * render until it does. A missing `app.vue` stays missing: Nuxt renders `pages/` by itself
   * then. A dry run reports nothing, since the real run that follows it does.
   *
   * @param ctx - What the integration is applied with.
   * @param opts - Where the run applies, and whether it only reports.
   * @returns The plan, with the shell replacement added when the starter is found.
   */
  protected override async planOn(
    ctx: PatchContext,
    opts: PatchExecOptions,
  ): Promise<ScaffoldPlan> {
    const plan = this.plan(ctx);
    if (ctx.scaffoldedFramework) {
      return plan;
    }
    const path = join(ctx.framework.appDir, "app.vue");
    const current = await readIfReadable(join(opts.cwd, path));
    if (current === undefined) {
      return plan;
    }
    if (isNuxtStarterAppVue(current)) {
      return {
        ...plan,
        ops: [
          ...plan.ops,
          {
            kind: "edit",
            path,
            edit: () => {
              return appVueTemplate();
            },
            overwrites: true,
          },
        ],
      };
    }
    if (!rendersNuxtPage(current) && !opts.dryRun) {
      warnings.report(
        `${path} does not render <NuxtPage />, so the pages setup wrote will not render until it does. Setup left ${path} unchanged; add <NuxtPage /> to it.`,
      );
    }
    return plan;
  }

  protected routeOps(ctx: PatchContext): FileOp[] {
    const src = (rel: string) => {
      return join(ctx.framework.appDir, rel);
    };
    return [
      // app.vue/pages/plugins live under the Nuxt srcDir (`app/`, or the root for a root-layout app); nuxt.config,
      // env, and the dep stay at the project root.
      // The app shell and homepage redirect are written only when setup created
      // the skeleton itself — a pre-existing app keeps its own shell, theme,
      // and landing page (ADR 044), same as the Next homepage.
      ...(ctx.scaffoldedFramework
        ? ([
            { kind: "write", path: src("app.vue"), contents: appVueTemplate() },
            { kind: "write", path: src("pages/index.vue"), contents: indexPageTemplate() },
          ] satisfies FileOp[])
        : []),
      { kind: "write", path: src("pages/login.vue"), contents: loginPageTemplate(ctx) },
      { kind: "write", path: src("pages/register.vue"), contents: registerPageTemplate(ctx) },
      { kind: "write", path: src("pages/profile.vue"), contents: profilePageTemplate(ctx) },
      {
        kind: "edit",
        path: [...NUXT_CONFIG_PATHS],
        edit: nuxtConfigEdit(),
        // Module registration + proxy wiring: auth breaks without it.
        wiring: "infrastructure",
      },
      {
        kind: "merge-env",
        path: ".env.example",
        entries: { [PUBLIC_PROJECT_ID_VARIABLE.nuxt]: "" },
      },
      {
        kind: "merge-env",
        path: ".env.local",
        entries: { [PUBLIC_PROJECT_ID_VARIABLE.nuxt]: ctx.project.id },
      },
      {
        kind: "add-dep",
        name: SDK_DEPENDENCY,
        version: ctx.sdkVersion,
      },
      // `nuxt dev` takes its port from the command line only, so without this
      // the app can serve a port the project does not allow as an origin.
      devScriptPortOp(ctx.issuer),
    ];
  }

  protected routeFiles(view: PatchView): ReadonlyArray<string> {
    const src = (rel: string) => {
      return join(view.framework.appDir, rel);
    };
    return [
      src("app.vue"),
      src("pages/index.vue"),
      src("pages/login.vue"),
      src("pages/register.vue"),
      src("pages/profile.vue"),
      src(RETIRED_COMPONENTS_PLUGIN),
      src(RETIRED_AUTH_PLUGIN),
    ];
  }

  protected override conditionallyScaffoldedFiles(view: PatchView): ReadonlyArray<string> {
    // Written only when setup created the app skeleton itself; on a
    // pre-existing app the shell and homepage stay user-owned (see routeOps).
    const src = (rel: string) => {
      return join(view.framework.appDir, rel);
    };
    // The retired plugins exist only in apps an older setup wrote.
    return [
      src("app.vue"),
      src("pages/index.vue"),
      src(RETIRED_COMPONENTS_PLUGIN),
      src(RETIRED_AUTH_PLUGIN),
    ];
  }

  protected routeDeps(_view: PatchView): ReadonlyArray<string> {
    return [SDK_DEPENDENCY];
  }

  protected override routeConfigEdits(_view: PatchView): ReadonlyArray<string> {
    // package.json: the `dev` script gets the project's dev-server port
    // pinned into it, another in-place edit eject can't auto-revert.
    return ["nuxt.config.*", "package.json"];
  }

  protected summary(_ctx: PatchContext): { title: string; detail: string } {
    return {
      title: "Nuxt integration",
      detail:
        "Wrote login/register/profile pages and registered @zitadel/sdk-nuxt in nuxt.config.*.",
    };
  }
}
