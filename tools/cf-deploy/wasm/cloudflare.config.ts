import { bindings, defineConfig, defineContainer, exports } from "cf/config";
import * as entrypoint from "./worker.mjs" with { type: "cf-worker" };
import release from "./release.json" with { type: "json" };
const name = `${release.name}-wasm`;
if (name !== "nextgen-cf-pr-4022-wasm" || release.target !== "preview")
  throw Error("Unexpected experiment");
const hasher = defineContainer({
  name,
  schedulingPolicy: "durable-object",
  images: {
    base: { dockerfile: "./image/Dockerfile", buildContext: "./image" },
  },
  observability: { logs: { enabled: false } },
});
export default defineConfig({
  worker: {
    name,
    entrypoint,
    compatibilityDate: "2026-12-09",
    workersDev: false,
    previewUrls: false,
    placement: { region: "aws:eu-central-1" },
    env: {
      ...(process.env.PREVIEW_HYPERDRIVE_ID
        ? { HYPERDRIVE: bindings.hyperdrive({ id: process.env.PREVIEW_HYPERDRIVE_ID }) }
        : {}),
      HASH: bindings.durableObject({ worker: name, exportName: "Hasher" }),
      CLOUD_DATABASE_URL: bindings.secret(),
      MASTER_KEY_PEM_B64: bindings.secret(),
      CRON_SECRET: bindings.secret(),
    },
    exports: {
      Hasher: exports.durableObject({ storage: "sqlite", container: hasher }),
    },
  },
  containers: [hasher],
});
