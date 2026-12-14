import { bindings, defineConfig, defineContainer, exports } from "cf/config";
import * as entrypoint from "./worker.ts" with { type: "cf-worker" };
import release from "./release.json" with { type: "json" };

const { workers, unit } = release;
const shared = {
  entrypoint,
  compatibilityDate: "2026-12-09",
  workersDev: false,
  previewUrls: false,
  observability: {
    enabled: true,
    redactQueryString: true,
    logs: { enabled: true, invocationLogs: false, persist: true },
    traces: {
      enabled: true,
      headSamplingRate: release.experiment && (unit === "gateway" || unit === "api") ? 1 : 0.1,
      persist: true,
    },
  },
} as const;

function project() {
  if (unit === "gateway")
    return defineConfig({
      worker: {
        ...shared,
        name: workers.gateway,
        workersDev: true,
        env: {
          PUBLIC: bindings.worker({ worker: workers.public }),
          CONSOLE: bindings.worker({ worker: workers.console }),
          API: bindings.worker({ worker: workers.api }),
        },
      },
    });
  if (unit === "console")
    return defineConfig({
      worker: {
        ...shared,
        name: workers.console,
        assets: {
          runWorkerFirst: true,
          htmlHandling: "none",
          notFoundHandling: "none",
        },
        env: { ASSETS: bindings.assets() },
      },
    });
  if (unit !== "api") throw new Error("Unexpected Worker");
  const api = defineContainer({
    name: workers.api,
    schedulingPolicy: "durable-object",
    images: {
      base: { dockerfile: "./image/Dockerfile", buildContext: "./image" },
    },
    observability: { logs: { enabled: true } },
  });
  return defineConfig({
    worker: {
      ...shared,
      name: workers.api,
      placement: { region: "aws:eu-central-1" },
      env: {
        ...(release.benchmarkHash
          ? { WASM: bindings.worker({ worker: `${release.name}-wasm` }) }
          : {}),
        API: bindings.durableObject({
          worker: workers.api,
          exportName: "Zitadel",
        }),
        CLOUD_DATABASE_URL: bindings.secret(),
        MASTER_KEY_PEM_B64: bindings.secret(),
        CRON_SECRET: bindings.secret(),
      },
      exports: {
        Zitadel: exports.durableObject({ storage: "sqlite", container: api }),
      },
    },
    containers: [api],
  });
}

export default project();
