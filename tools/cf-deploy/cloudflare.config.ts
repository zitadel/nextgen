import { bindings, defineConfig, defineContainer, exports } from "cf/config";
import * as entrypoint from "./worker.ts" with { type: "cf-worker" };
import release from "./release.json" with { type: "json" };

const api = defineContainer({
  name: release.name,
  schedulingPolicy: "durable-object",
  images: { base: { dockerfile: "./image/Dockerfile", buildContext: "./image" } },
  observability: { logs: { enabled: true } },
});

export default defineConfig({
  worker: {
    name: release.name,
    entrypoint,
    compatibilityDate: "2026-12-09",
    placement: { region: "aws:eu-central-1" },
    workersDev: true,
    previewUrls: false,
    assets: { runWorkerFirst: true, htmlHandling: "none", notFoundHandling: "none" },
    observability: {
      enabled: true,
      redactQueryString: true,
      logs: { enabled: true, invocationLogs: false, persist: true },
      traces: { enabled: true, headSamplingRate: 0.1, persist: true },
    },
    env: {
      ASSETS: bindings.assets(),
      ...(release.docsWorker ? { DOCS: bindings.worker({ worker: release.docsWorker }) } : {}),
      API: bindings.durableObject({ worker: release.name, exportName: "Zitadel" }),
      CLOUD_DATABASE_URL: bindings.secret(),
      MASTER_KEY_PEM_B64: bindings.secret(),
      CRON_SECRET: bindings.secret(),
    },
    exports: { Zitadel: exports.durableObject({ storage: "sqlite", container: api }) },
  },
  containers: [api],
});
