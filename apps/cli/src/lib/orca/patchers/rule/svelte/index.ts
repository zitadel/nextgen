import type { Folder } from "@/lib/folder";
import type { FileOp } from "@/lib/orca/patchers/rule/file-writer/types";
import type { PatchContext, PatchView } from "@/lib/orca/patchers/types";
import { AbstractRulePatcher } from "@/lib/orca/patchers/rule/base";
import { PUBLIC_PROJECT_ID_VARIABLE } from "@/lib/orca/patchers/rule/public-project-id";
import {
  assertMountsRootComponent,
  type RootMount,
  viteEntry,
} from "@/lib/orca/patchers/rule/root-component";
import {
  type ViteSupport,
  buildViteProxyOp,
  keepLegacyEntry,
  viteConfigPaths,
} from "@/lib/orca/patchers/rule/vite-support";
import { appTemplate } from "./templates";

const SDK_DEPENDENCY = "@zitadel/sdk-svelte";

/**
 * The managed root component, and how `main.ts` mounts it: `mount(App, …)`,
 * or `new App(…)` before Svelte 5.
 */
const ROOT: RootMount = {
  path: "src/App.svelte",
  binding: { name: "App", named: false },
  extension: true,
  calls: ["mount", "hydrate"],
  mounts: "argument",
  constructs: ".svelte",
};

/**
 * Rule-based patcher for a Vite + Svelte single-page app. Inherits the shared
 * `.zitadel/` base files from {@link AbstractRulePatcher} and contributes the
 * managed `src/App.svelte` auth entry, a non-destructive `vite.config.*` merge
 * that adds the `/__nextgen` dev proxy (attaching the project secret from
 * `ZITADEL_PROJECT_SECRET` only to `POST /sessions/exchange`), the `VITE_`-prefixed
 * project id, and the SDK dep.
 *
 * Unlike Next.js — whose middleware runs the proxy and token exchange
 * server-side — a SPA has no server, so the dev proxy provides the same-origin
 * `/__nextgen` path locally. In production that path comes from a platform
 * rewrite or minimal worker (ADR 036).
 */
export class SveltePatcher extends AbstractRulePatcher implements ViteSupport {
  canPatch(framework: string): boolean {
    return framework === "svelte";
  }

  /** The root component passes the publishable key, so a repair migrates the proxy only once it does. */
  protected override publishableKeyClient(): string {
    return ROOT.path;
  }

  protected override proxyWiringPaths(): ReadonlyArray<string> {
    return viteConfigPaths();
  }

  protected override keepLegacyProxy(source: string, out: string): string {
    return keepLegacyEntry(source, out);
  }

  viteProxyOp(devPort: number, server: string, previousPort?: number): FileOp {
    return buildViteProxyOp(devPort, server, previousPort);
  }

  protected override async preflight(_ctx: PatchContext, folder: Folder): Promise<void> {
    await assertMountsRootComponent(folder, await viteEntry(folder), ROOT);
  }

  protected devPortOps(ctx: PatchContext, previousPort: number | undefined): FileOp[] {
    return [this.viteProxyOp(ctx.framework.devPort, ctx.server, previousPort)];
  }

  protected routeOps(ctx: PatchContext): FileOp[] {
    return [
      { kind: "write", path: ROOT.path, contents: appTemplate(ctx) },
      this.viteProxyOp(ctx.framework.devPort, ctx.server),
      // Vite only exposes VITE_-prefixed vars to client code (import.meta.env).
      {
        kind: "merge-env",
        path: ".env.example",
        entries: { [PUBLIC_PROJECT_ID_VARIABLE.svelte]: "", VITE_ZITADEL_PUBLISHABLE_KEY: "" },
      },
      {
        kind: "merge-env",
        path: ".env.local",
        entries: {
          [PUBLIC_PROJECT_ID_VARIABLE.svelte]: ctx.project.id,
          VITE_ZITADEL_PUBLISHABLE_KEY: ctx.project.preview_secret,
        },
      },
      {
        kind: "add-dep",
        name: SDK_DEPENDENCY,
        version: ctx.sdkVersion,
      },
    ];
  }

  protected routeFiles(_view: PatchView): ReadonlyArray<string> {
    return [ROOT.path];
  }

  protected routeDeps(_view: PatchView): ReadonlyArray<string> {
    return [SDK_DEPENDENCY];
  }

  protected override routeConfigEdits(_view: PatchView): ReadonlyArray<string> {
    return ["vite.config.*"];
  }

  protected summary(_ctx: PatchContext): { title: string; detail: string } {
    return {
      title: "Svelte (Vite) integration",
      detail:
        "Wrote src/App.svelte auth entry and merged the /__nextgen dev proxy into vite.config.*.",
    };
  }
}
