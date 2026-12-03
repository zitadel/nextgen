import { posix } from "node:path";

import { ZitadelError } from "@/lib/errors";
import { isObject, parseJsonObject, setTopLevelJsonKey } from "@/lib/json";
import { ManagedFile } from "@/lib/orca/managed-file";
import type { PatchContext } from "@/lib/orca/patchers/types";
import { PROXY_PATH } from "@/lib/orca/patchers/rule/proxy";
import type { GitignoreRule } from "@/lib/project";

/** The managed launcher the app's serve, build and test scripts run through. */
export const LAUNCHER_PATH = "zitadel-ng.cjs";

/**
 * The module the launcher writes the app's project id into, beside the root
 * component that imports it. It holds a per-project value, so it is
 * git-ignored, like the env files.
 */
export const PROJECT_ID_MODULE_PATH = "src/app/zitadel-project.ts";

/** The `.gitignore` rule that keeps {@link PROJECT_ID_MODULE_PATH} out of the repository. */
export const PROJECT_ID_MODULE_GITIGNORE: GitignoreRule = {
  path: PROJECT_ID_MODULE_PATH,
  ignored: true,
  entry: `/${PROJECT_ID_MODULE_PATH}`,
};

/** How `src/app/app.ts` imports {@link PROJECT_ID_MODULE_PATH}. */
const PROJECT_ID_IMPORT = `./${posix.basename(PROJECT_ID_MODULE_PATH, ".ts")}`;

/**
 * The text of {@link PROJECT_ID_MODULE_PATH} for `projectId`, as setup writes
 * it and as the launcher does, which builds the same text at run time.
 */
export function projectIdModule(projectId: string, publishableKey: string): string {
  return `// Written by ${LAUNCHER_PATH} from ZITADEL_PROJECT_ID and ZITADEL_PUBLISHABLE_KEY. Not committed.\nexport const ZITADEL_PROJECT_ID = ${JSON.stringify(projectId)};\nexport const ZITADEL_PUBLISHABLE_KEY = ${JSON.stringify(publishableKey)};\n`;
}

/**
 * The managed root component `src/app/app.ts`: a standalone component that
 * renders the `@zitadel/sdk-angular` widgets based on the current path. The
 * project id (public, not secret) comes from {@link PROJECT_ID_MODULE_PATH},
 * which the launcher writes, so the file names no project; the dev proxy in `proxy.conf.cjs`
 * attaches the project service-key secret as the bearer server-side only to
 * `POST /sessions/exchange` (read from `.env.local`), and no secret reaches
 * the browser.
 *
 * Projects set up with the business use case additionally expose the SDK's
 * `businessLocales` overlay as a class property, which `app.html` binds to the
 * login widgets via `[locales]` — restoring work-email copy on top of the
 * widget's neutral built-in dictionaries.
 */
export function appComponentTemplate(ctx: PatchContext): string {
  const business = ctx.useCase === "business";
  const importNames = business
    ? `
  ZitadelLogin,
  ZitadelSession,
  businessLocales,
  configureZitadel,
`
    : `
  ZitadelLogin,
  ZitadelSession,
  configureZitadel,
`;
  // The overlay ships with the SDK, so the generated app only wires it up
  // (and stays plain otherwise).
  const localesProperty = business
    ? `
  // Set up for a business audience: businessLocales overlays work-email copy
  // on the login widget's neutral built-in dictionaries. Remove it (and the
  // [locales] binding in app.html) to fall back to the neutral wording.
  protected readonly locales = businessLocales;`
    : "";
  return `${ManagedFile.MARKER}
import { Component, OnInit } from "@angular/core";
import {${importNames}} from "@zitadel/sdk-angular";
// ${LAUNCHER_PATH} writes this module from ZITADEL_PROJECT_ID: npm run dev, build and test run it.
import { ZITADEL_PROJECT_ID, ZITADEL_PUBLISHABLE_KEY } from "${PROJECT_ID_IMPORT}";

@Component({
  selector: "app-root",
  standalone: true,
  imports: [ZitadelLogin, ZitadelSession],
  templateUrl: "./app.html",
})
export class App implements OnInit {
  protected readonly project = configureZitadel({
    projectId: ZITADEL_PROJECT_ID,
    publishableKey: ZITADEL_PUBLISHABLE_KEY,
    proxyPath: "${PROXY_PATH}",
  });
  protected readonly path = window.location.pathname;${localesProperty}

  ngOnInit(): void {
    if (this.path === "/") {
      window.location.replace("/login");
    }
  }
}
`;
}

/**
 * The managed launcher `zitadel-ng.cjs`, which the app's serve, build and test
 * scripts run instead of `ng`. Angular's CLI reads no environment into client
 * code, so this file takes `ZITADEL_PROJECT_ID` from the environment, else from
 * `.env.local` (which `zitadel setup` writes), parsed with Node's
 * `util.parseEnv` for that one variable, so the rest of the file, the project
 * secret included, stays out of the Angular CLI's environment. It writes the
 * id into {@link PROJECT_ID_MODULE_PATH} when that file does not already hold
 * it, so a running watcher is not woken, and runs the Angular CLI in this
 * process with the arguments it was given. Both paths are the app's, from
 * `__dirname`, wherever it is run from. Only reading `.env.local` needs
 * Node.js 20.12 or newer; an id from the environment needs nothing more. It
 * reads each file once and never checks a path before it uses it, which a
 * file-system-race scan (CodeQL's `js/file-system-race`) reports in the app.
 */
export function launcherTemplate(): string {
  return `${ManagedFile.MARKER}
// Writes the project id and the publishable key into ${PROJECT_ID_MODULE_PATH}, which .gitignore
// excludes, then runs the Angular CLI with the arguments it was given. Both come from the
// environment, else from .env.local, which zitadel setup writes.
const { readFileSync, writeFileSync } = require("node:fs");
const { join } = require("node:path");
const util = require("node:util");

// The text of file, or undefined when there is none to read: one read, so
// nothing can change the file between a check and its use.
function read(file) {
  try {
    return readFileSync(file, "utf8");
  } catch {
    return undefined;
  }
}

function fromEnvLocal(name) {
  const text = read(join(__dirname, ".env.local"));
  if (text === undefined) return undefined;
  if (typeof util.parseEnv !== "function") {
    throw new Error("Reading .env.local needs Node.js 20.12 or newer; or set the variable in the environment.");
  }
  return util.parseEnv(text)[name];
}

const projectId = process.env.ZITADEL_PROJECT_ID || fromEnvLocal("ZITADEL_PROJECT_ID");
if (!projectId) {
  throw new Error("ZITADEL_PROJECT_ID is not set: add it to .env.local (zitadel setup writes it) or to the environment.");
}
const publishableKey = process.env.ZITADEL_PUBLISHABLE_KEY || fromEnvLocal("ZITADEL_PUBLISHABLE_KEY");
if (!publishableKey) {
  throw new Error("ZITADEL_PUBLISHABLE_KEY is not set: add it to .env.local (zitadel setup writes it) or to the environment.");
}
const path = join(__dirname, "${PROJECT_ID_MODULE_PATH}");
const contents = \`// Written by ${LAUNCHER_PATH} from ZITADEL_PROJECT_ID and ZITADEL_PUBLISHABLE_KEY. Not committed.\\nexport const ZITADEL_PROJECT_ID = \${JSON.stringify(projectId)};\\nexport const ZITADEL_PUBLISHABLE_KEY = \${JSON.stringify(publishableKey)};\\n\`;
if (read(path) !== contents) {
  writeFileSync(path, contents);
}
require("@angular/cli/bin/ng.js");
`;
}

/** Writes {@link PROJECT_ID_MODULE_PATH} for the project and its publishable key when it is absent; the launcher keeps it current. */
export function projectIdModuleEdit(
  projectId: string,
  publishableKey: string,
): (source: string | undefined) => string {
  return (source) => {
    return source ?? projectIdModule(projectId, publishableKey);
  };
}

/** `source`, a `package.json`, and its scripts; throws when there is none to edit. */
function packageJson(source: string | undefined): {
  source: string;
  scripts: Record<string, unknown>;
} {
  if (source === undefined) {
    throw new ZitadelError("E_VALIDATION", "package.json is required to add the dev script", {
      hint: "Run setup from a project that has a package.json.",
    });
  }
  const pkg = parseJsonObject(source, "package.json");
  return { source, scripts: isObject(pkg.scripts) ? pkg.scripts : {} };
}

/**
 * `pkg` with its scripts replaced by `scripts`, or its source itself when they
 * are the same: the edit op then skips the file instead of reformatting the
 * developer's `package.json`, which is theirs. Only the scripts value is
 * spliced; every byte outside it stays.
 */
function withScripts(
  pkg: ReturnType<typeof packageJson>,
  scripts: Record<string, unknown>,
): string {
  return JSON.stringify(scripts) === JSON.stringify(pkg.scripts)
    ? pkg.source
    : setTopLevelJsonKey(pkg.source, "package.json", "scripts", scripts);
}

/**
 * A script setup moves onto the launcher: `ng serve …`, `ng build …` or
 * `ng test …` with no shell operators, where replacing `ng` with
 * `node zitadel-ng.cjs` changes nothing the Angular CLI receives.
 */
const PLAIN_NG = /^ng (?:serve|build|test)(?: [^&|;<>`$()\n]*)?$/;

/**
 * Runs the app's plain serve, build and test scripts through the launcher, so
 * the module it imports holds the project id: each `ng serve …`, `ng build …`
 * or `ng test …` without shell operators. The launcher passes the arguments
 * on unchanged, so a script moved in an app that does not import the module
 * runs as before. A script in another form stays on `ng`: it works while the
 * module exists, and fails to compile at the import on a clean checkout.
 */
export function launcherScriptsEdit(source: string | undefined): string {
  const pkg = packageJson(source);
  return withScripts(
    pkg,
    Object.fromEntries(
      Object.entries(pkg.scripts).map(([name, command]) => {
        return [
          name,
          typeof command === "string" && PLAIN_NG.test(command)
            ? `node ${LAUNCHER_PATH} ${command.slice("ng ".length)}`
            : command,
        ];
      }),
    ),
  );
}

/**
 * Adds a `dev` script that serves through the launcher when the project
 * defines none. `ng new` ships only a `start` script, but the CLI tells every
 * framework to run `npm run dev` (and `ng serve` reads the proxy + port from
 * `angular.json`). An existing `dev` script is left as it is.
 */
export function devScriptEdit(source: string | undefined): string {
  const pkg = packageJson(source);
  return pkg.scripts.dev === undefined
    ? withScripts(pkg, { ...pkg.scripts, dev: `node ${LAUNCHER_PATH} serve` })
    : pkg.source;
}

/**
 * The managed `src/app/app.html`. The marker lives in an HTML comment that still
 * contains the literal managed-marker text, so eject/doctor stay marker-aware.
 * Business-use-case scaffolds bind the component's `locales` overlay property
 * onto the login widgets.
 */
export function appTemplateHtml(ctx: PatchContext): string {
  const localesBinding = ctx.useCase === "business" ? `\n      [locales]="locales"` : "";
  return `<!-- ${ManagedFile.MARKER} -->
@if (path.startsWith('/profile')) {
  <div style="position:fixed;inset:0;overflow:auto;display:flex;align-items:center;justify-content:center;padding:48px;box-sizing:border-box;background:#0f0f11;color-scheme:dark">
    <zitadel-auth-session
      style="display:block;width:100%"
      [project]="project"
      [postSignOutUrl]="'/login'"
    ></zitadel-auth-session>
  </div>
} @else if (path.startsWith('/register')) {
  <div style="position:fixed;inset:0;overflow:auto;display:flex;align-items:center;justify-content:center;padding:48px;box-sizing:border-box;background:#0f0f11;color-scheme:dark">
    <zitadel-auth-login
      style="display:block;width:100%"
      [project]="project"${localesBinding}
      purpose="register"
      [postSignInUrl]="'/profile'"
    ></zitadel-auth-login>
  </div>
} @else {
  <div style="position:fixed;inset:0;overflow:auto;display:flex;align-items:center;justify-content:center;padding:48px;box-sizing:border-box;background:#0f0f11;color-scheme:dark">
    <zitadel-auth-login
      style="display:block;width:100%"
      [project]="project"${localesBinding}
      purpose="login"
      [postSignInUrl]="'/profile'"
    ></zitadel-auth-login>
  </div>
}
`;
}

/**
 * The Angular dev proxy: forwards `/__nextgen/*` to the backend, prefix stripped, and adds
 * nothing to the request. The browser sends the publishable key on its own calls. The backend
 * URL (`ZITADEL_URL`) is read from `.env.local`, which `zitadel setup` writes.
 */
export function proxyConfTemplate(): string {
  return `${ManagedFile.MARKER}
const { readFileSync, existsSync } = require("node:fs");

function loadEnvLocal() {
  if (!existsSync(".env.local")) return {};
  const out = {};
  for (const line of readFileSync(".env.local", "utf8").split(/\\r?\\n/)) {
    const m = line.match(/^\\s*(?:export\\s+)?([A-Z_][A-Z0-9_]*)\\s*=\\s*(.*)$/);
    if (m) {
      const raw = m[2].trim();
      const quoted = raw.match(/^(['"])(.*)\\1\\s*(?:#.*)?$/);
      out[m[1]] = quoted ? quoted[2] : raw.replace(/\\s+#.*$/, "").trim();
    }
  }
  return out;
}

const env = loadEnvLocal();
const server = process.env.ZITADEL_URL ?? env.ZITADEL_URL;
if (!server) {
  throw new Error("ZITADEL_URL is not set; add it to .env.local (zitadel setup writes it).");
}

function stripPrefix(path) {
  return path.replace(/^\\${PROXY_PATH}/, "").replace(/^(?!\\/)/, "/");
}

// The developer's own entries, from proxy.conf.local.cjs when it exists; the managed entry wins.
const localPath = "./proxy.conf.local.cjs";
const local = existsSync(localPath) ? require(localPath) : {};

// The OAuth metadata path holds the prefix in the middle (RFC 8414), so only that segment goes.
function stripMetadataPrefix(path) {
  return path.replace("${PROXY_PATH}", "");
}

// X-Forwarded-Prefix names the prefix, so the server builds its issuer under it.
const headers = { "X-Forwarded-Prefix": "${PROXY_PATH}" };

module.exports = {
  ...local,
  "${PROXY_PATH}": {
    target: server,
    changeOrigin: true,
    xfwd: true,
    headers,
    pathRewrite: stripPrefix,
    rewrite: stripPrefix,
  },
  "/.well-known/oauth-authorization-server${PROXY_PATH}": {
    target: server,
    changeOrigin: true,
    xfwd: true,
    headers,
    pathRewrite: stripMetadataPrefix,
    rewrite: stripMetadataPrefix,
  },
};
`;
}

/** Writes the managed proxy, replacing whatever a previous setup wrote. */
export function proxyConfEdit(): (source: string | undefined) => string {
  return (source) => {
    if (source === undefined || source.includes(ManagedFile.MARKER)) {
      return proxyConfTemplate();
    }
    throw new ZitadelError(
      "E_CONFLICT",
      "proxy.conf.cjs was written by the developer, so zitadel cannot add its proxy to it",
      {
        hint: "Move its entries into proxy.conf.local.cjs, then delete proxy.conf.cjs and run `zitadel setup` again.",
        details: { path: "proxy.conf.cjs" },
      },
    );
  };
}
