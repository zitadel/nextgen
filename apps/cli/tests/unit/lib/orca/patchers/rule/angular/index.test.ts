import { runInNewContext } from "node:vm";

import { readFile } from "node:fs/promises";
import { join } from "node:path";

import { describe, expect } from "vitest";

import { ZitadelError } from "@/lib/errors";
import { ManagedFile } from "@/lib/orca/managed-file";
import { AngularPatcher } from "@/lib/orca/patchers/rule/angular";
import type { FileOp, ScaffoldPlan } from "@/lib/orca/patchers/rule/file-writer/types";
import { proxyConfEdit, proxyConfTemplate } from "@/lib/orca/patchers/rule/angular/templates";
import type { PatchContext } from "@/lib/orca/patchers/types";
import { it } from "@tests/fixtures";
import { write } from "@tests/helpers/git-repo";
import { thrownBy } from "@tests/helpers/thrown-value";
import { CliPackage } from "@/lib/upgrade";
import { Folder } from "@/lib/folder";

function ctx(projectId = "proj-1"): PatchContext {
  return {
    framework: { id: "angular", appDir: "src/app", devPort: 4200, url: "http://localhost:4200" },
    rendererId: "react",
    project: {
      id: projectId,
      project_secret: "sk_full",
      preview_secret: "pk_preview",
      origins: [],
      created_at: "2026-01-01T00:00:00.000Z",
    },
    issuer: "http://localhost:4200",
    server: "https://zitadel.example.com",
    defaultServer: "https://zitadel.example.com",
    cliVersion: "0.1.0-alpha.0",
    sdkVersion: CliPackage.at("0.1.0-alpha.0").selector(),
  };
}

function proxyOp(plan: ScaffoldPlan): Extract<FileOp, { kind: "edit" }> {
  const op = plan.ops.find(
    (candidate): candidate is Extract<FileOp, { kind: "edit" }> =>
      candidate.kind === "edit" && candidate.path === "proxy.conf.cjs",
  );
  if (!op) {
    throw new Error("expected a proxy.conf.cjs edit in the Angular plan");
  }
  return op;
}

/** Runs a `proxy.conf.cjs` as Node would, with `.env.local` as the only file it reads. */
function loadProxyConf(source: string, envLocal: string): Record<string, unknown> {
  const module = { exports: {} as Record<string, unknown> };
  const fs = {
    existsSync: (path: string) => path === ".env.local",
    readFileSync: (path: string) => {
      if (path !== ".env.local") throw new Error(`ENOENT: ${path}`);
      return envLocal;
    },
  };
  runInNewContext(source, {
    module,
    exports: module.exports,
    require: (id: string) => (id === "node:fs" ? fs : undefined),
    process: { env: {} },
    URL,
  });
  return module.exports;
}

describe("AngularPatcher.plan", () => {
  it("writes the proxy as a plain rewrite that adds no credential", () => {
    const op = proxyOp(new AngularPatcher().plan(ctx()));
    const proxy = op.edit(undefined);

    expect(proxy).toContain('"/__nextgen"');
    expect(proxy).toContain("pathRewrite: stripPrefix");
    expect(proxy).not.toContain("ZITADEL_PROJECT_SECRET");
    expect(proxy).not.toContain('"authorization"');
  });

  it("hands the app the publishable key through the project module", () => {
    const plan = new AngularPatcher().plan(ctx());
    const app = plan.ops.find(
      (candidate): candidate is Extract<FileOp, { kind: "write" }> =>
        candidate.kind === "write" && candidate.path === "src/app/app.ts",
    );

    expect(app?.contents).toContain("publishableKey: ZITADEL_PUBLISHABLE_KEY");
    expect(app?.contents).not.toContain("proxyPath: undefined");
  });
});

describe("the generated proxy.conf.cjs, loaded as Node loads it", () => {
  it("forwards /__nextgen to the server ZITADEL_URL names, with the prefix stripped", () => {
    const conf = loadProxyConf(
      proxyConfTemplate(),
      "ZITADEL_URL=https://zitadel.example.com\n",
    ) as Record<string, { target: string; rewrite: (path: string) => string }>;

    expect(conf["/__nextgen"]?.target).toBe("https://zitadel.example.com");
    expect(conf["/__nextgen"]?.rewrite("/__nextgen/api/v1/sessions/exchange")).toBe(
      "/api/v1/sessions/exchange",
    );
  });

  it("forwards the OAuth metadata path with the prefix taken out of its middle", () => {
    const conf = loadProxyConf(
      proxyConfTemplate(),
      "ZITADEL_URL=https://zitadel.example.com\n",
    ) as Record<string, { rewrite: (path: string) => string; headers: Record<string, string> }>;
    const metadata = conf["/.well-known/oauth-authorization-server/__nextgen"];

    expect(metadata?.rewrite("/.well-known/oauth-authorization-server/__nextgen/oauth/p1")).toBe(
      "/.well-known/oauth-authorization-server/oauth/p1",
    );
    expect(metadata?.headers["X-Forwarded-Prefix"]).toBe("/__nextgen");
  });

  it("merges the developer's entries from proxy.conf.local.cjs beside the managed one", () => {
    const module = { exports: {} as Record<string, unknown> };
    const localPath = "./proxy.conf.local.cjs";
    const fs = {
      existsSync: (path: string) => path === ".env.local" || path === localPath,
      readFileSync: () => "ZITADEL_URL=https://zitadel.example.com\n",
    };
    runInNewContext(proxyConfTemplate(), {
      module,
      exports: module.exports,
      require: (id: string) => {
        if (id === "node:fs") return fs;
        return id === localPath ? { "/api": { target: "http://localhost:4000" } } : undefined;
      },
      process: { env: {} },
      URL,
    });

    expect(module.exports["/api"]).toEqual({ target: "http://localhost:4000" });
    expect(module.exports["/__nextgen"]).toMatchObject({ target: "https://zitadel.example.com" });
  });

  it("refuses to load without a server to forward to", () => {
    const thrown = thrownBy(() => loadProxyConf(proxyConfTemplate(), ""));

    expect(thrown).toMatchObject({ message: expect.stringMatching(/ZITADEL_URL is not set/) });
  });
});

const ANGULAR_JSON = JSON.stringify({
  version: 1,
  projects: {
    app: {
      projectType: "application",
      architect: { serve: { builder: "@angular-devkit/build-angular:dev-server", options: {} } },
    },
  },
});

const ROUTES_TS =
  'import { Routes } from "@angular/router";\n\nexport const routes: Routes = [];\n';

describe("AngularPatcher.repair", () => {
  const repairOpts = (cwd: string) => {
    return { folder: Folder.of(cwd), dryRun: false, force: false, missingOnly: true };
  };
  const legacyProxy = `${ManagedFile.MARKER}\nconst bearer = \`Bearer \${secret}\`;\n`;

  it("keeps the proxy an earlier CLI wrote while the root component predates the publishable key", async ({
    dir,
  }) => {
    await write(dir, {
      "src/app/app.ts": "export class App {}\n",
      "package.json": '{ "name": "app", "dependencies": {} }\n',
      "angular.json": ANGULAR_JSON,
      "src/app/app.routes.ts": ROUTES_TS,
      "proxy.conf.cjs": legacyProxy,
    });

    await new AngularPatcher().repair(ctx(), repairOpts(dir));

    expect(await readFile(join(dir, "proxy.conf.cjs"), "utf8")).toBe(legacyProxy);
  });

  it("does not restore a deleted proxy while the root component predates the publishable key", async ({
    dir,
  }) => {
    await write(dir, {
      "package.json": '{ "name": "app", "dependencies": {} }\n',
      "angular.json": ANGULAR_JSON,
      "src/app/app.routes.ts": ROUTES_TS,
      "src/app/app.ts": "export class App {}\n",
    });

    await new AngularPatcher().repair(ctx(), repairOpts(dir));

    expect(
      await readFile(join(dir, "proxy.conf.cjs"), "utf8").catch(() => undefined),
    ).toBeUndefined();
  });

  it("migrates the proxy once the root component passes the publishable key", async ({ dir }) => {
    await write(dir, {
      "src/app/app.ts": "configureZitadel({ publishableKey: ZITADEL_PUBLISHABLE_KEY });\n",
      "package.json": '{ "name": "app", "dependencies": {} }\n',
      "angular.json": ANGULAR_JSON,
      "src/app/app.routes.ts": ROUTES_TS,
      "proxy.conf.cjs": legacyProxy,
    });

    await new AngularPatcher().repair(ctx(), repairOpts(dir));

    expect(await readFile(join(dir, "proxy.conf.cjs"), "utf8")).toBe(proxyConfTemplate());
  });
});

describe("proxyConfEdit", () => {
  it("writes the managed proxy when the file is absent", () => {
    expect(proxyConfEdit()(undefined)).toBe(proxyConfTemplate());
  });

  it("replaces a managed proxy", () => {
    expect(proxyConfEdit()(`${ManagedFile.MARKER}\nold\n`)).toBe(proxyConfTemplate());
  });

  it("refuses a proxy.conf.cjs the developer wrote, pointing at proxy.conf.local.cjs", () => {
    const thrown = thrownBy(() => proxyConfEdit()("module.exports = {};\n"));

    expect(thrown).toBeInstanceOf(ZitadelError);
    expect(thrown).toMatchObject({ hint: expect.stringContaining("proxy.conf.local.cjs") });
  });
});
