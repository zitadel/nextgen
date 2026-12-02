import type { FileOp } from "@/lib/orca/patchers/rule/file-writer/types";
import type { DevelopmentServerUrl, PatchContext, PatchView } from "@/lib/orca/patchers/types";
import { AbstractRulePatcher } from "@/lib/orca/patchers/rule/base";
import { PUBLIC_PROJECT_ID_VARIABLE } from "@/lib/orca/patchers/rule/public-project-id";
import {
  assertMountsRootComponent,
  type RootMount,
  viteEntry,
} from "@/lib/orca/patchers/rule/root-component";
import {
  type ViteSupport,
  buildViteApiPrefixOp,
  buildViteProxyOp,
  buildViteServerAddressOp,
  buildViteSessionCookieOp,
} from "@/lib/orca/patchers/rule/vite-support";
import { appTemplate } from "./templates";

const SDK_DEPENDENCY = "@zitadel/sdk-qwik";

/** The managed root component, and how `main.tsx` renders it. */
const ROOT: RootMount = {
  path: "src/app.tsx",
  binding: { name: "App", named: true },
  extension: true,
  calls: ["render"],
  mounts: "jsx",
};

/**
 * Rule-based patcher for a Vite + Qwik single-page app. Inherits the shared
 * `.zitadel/` base files from {@link AbstractRulePatcher} and contributes the
 * managed `src/app.tsx` auth entry, a non-destructive `vite.config.*` merge
 * that adds the `/__nextgen` dev proxy (attaching the project secret from
 * `ZITADEL_PROJECT_SECRET` only to `POST /sessions/exchange`), the `VITE_`-prefixed
 * project id, and the SDK dep.
 *
 * The create-vite Qwik template uses a lowercase `src/app.tsx` exporting a named
 * `App` (mounted by `main.tsx`), so this patcher writes that exact entry. Unlike
 * Next.js — whose middleware runs the proxy server-side — a SPA has no server,
 * so the dev proxy provides the same-origin `/__nextgen` path locally. In
 * production that path comes from a platform rewrite or minimal worker
 * (ADR 036).
 */
export class QwikPatcher extends AbstractRulePatcher implements ViteSupport {
  canPatch(framework: string): boolean {
    return framework === "qwik";
  }

  viteProxyOp(devPort: number, server: string, previousPort?: number): FileOp {
    return buildViteProxyOp(devPort, server, previousPort);
  }

  viteSessionCookieOp(): FileOp {
    return buildViteSessionCookieOp();
  }

  viteApiPrefixOp(): FileOp {
    return buildViteApiPrefixOp();
  }

  viteServerAddressOp(override?: DevelopmentServerUrl): FileOp {
    return buildViteServerAddressOp(override);
  }

  protected override async preflight(_ctx: PatchContext, cwd: string): Promise<void> {
    await assertMountsRootComponent(cwd, await viteEntry(cwd), ROOT);
  }

  protected devPortOps(ctx: PatchContext, previousPort: number | undefined): FileOp[] {
    return [this.viteProxyOp(ctx.framework.devPort, ctx.server, previousPort)];
  }

  protected routeOps(ctx: PatchContext): FileOp[] {
    return [
      { kind: "write", path: ROOT.path, contents: appTemplate(ctx) },
      this.viteProxyOp(ctx.framework.devPort, ctx.server),
      this.viteSessionCookieOp(),
      this.viteApiPrefixOp(),
      this.viteServerAddressOp(this.developmentServerUrl(ctx)),
      // Vite only exposes VITE_-prefixed vars to client code (import.meta.env).
      {
        kind: "merge-env",
        path: ".env.example",
        entries: { [PUBLIC_PROJECT_ID_VARIABLE.qwik]: "", VITE_ZITADEL_PUBLISHABLE_KEY: "" },
      },
      {
        kind: "merge-env",
        path: ".env.local",
        entries: {
          [PUBLIC_PROJECT_ID_VARIABLE.qwik]: ctx.project.id,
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
      title: "Qwik (Vite) integration",
      detail:
        "Wrote src/app.tsx auth entry and merged the /__nextgen dev proxy into vite.config.*.",
    };
  }
}
