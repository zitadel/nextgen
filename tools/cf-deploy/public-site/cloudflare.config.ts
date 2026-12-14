import { bindings, defineConfig, defineWorker } from "cf/config";
import * as entrypoint from "./cloudflare/worker.ts" with { type: "cf-worker" };
import release from "./release.json" with { type: "json" };

export default defineConfig({
  worker: defineWorker({
    name: release.workers.public,
    workersDev: false,
    previewUrls: false,
    observability: {
      enabled: true,
      redactQueryString: true,
      logs: { enabled: true, invocationLogs: false, persist: true },
      traces: { enabled: true, headSamplingRate: 0.1, persist: true },
    },
    entrypoint,
    compatibilityDate: "2026-12-13",
    assets: {
      htmlHandling: "none",
      notFoundHandling: "none",
      runWorkerFirst: true,
    },
    env: {
      ASSETS: bindings.assets(),
    },
  }),
});
