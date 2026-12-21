import { createAssetServer, type ScriptEntry } from "remix/assets";
import { componentHmr } from "remix/component-hmr/assets";
import { getContext } from "remix/middleware/async-context";
import { createContextKey, type Middleware } from "remix/router";

const rootDir = process.cwd();
const nodeEnv = process.env.NODE_ENV ?? "development";
const isDevelopment = nodeEnv === "development";
const isProduction = nodeEnv === "production";
const isHmr = Boolean(isDevelopment && process.env.REMIX_NODE_HMR);

export const assets = createAssetServer({
  basePath: "/assets",
  rootDir,

  allowFiles: ["app/routes.ts", "app/**/public/**"],
  mounts: {
    app: "app",
    npm: "node_modules",
    packages: "../../../packages",
    store: "../../../node_modules",
  },
  allowPackages: ["remix", "@zitadel/sdk-remix"],
  denyFiles: ["app/**/*.test.*"],
  sourceMaps: isDevelopment ? "external" : undefined,
  minify: !isDevelopment,
  fingerprint: isProduction,
  watch: isDevelopment,
  hmr: isHmr
    ? {
        channel: async () => (await import("remix/node-hmr/runtime")).createBrowserHmrChannel(),
        moduleImporter: "remix/multiple-import-maps-polyfill",
      }
    : undefined,
  scripts: {
    loaders: isHmr ? [componentHmr()] : undefined,
    define: {
      "process.env.PUBLIC_ZITADEL_PROJECT_ID": JSON.stringify(
        process.env.PUBLIC_ZITADEL_PROJECT_ID ?? "",
      ),
      "process.env.NODE_ENV": JSON.stringify(nodeEnv),
    },
  },
});

const entry = "app/actions/public/entry.ts";
const scriptEntryKey = createContextKey<ScriptEntry>();

export function loadScriptEntry(): Middleware<{ key: typeof scriptEntryKey; value: ScriptEntry }> {
  return async (context, next) => {
    context.set(scriptEntryKey, await assets.getScriptEntry(entry));
    return next();
  };
}

export function getScriptEntry(): ScriptEntry {
  return getContext().get(scriptEntryKey);
}
