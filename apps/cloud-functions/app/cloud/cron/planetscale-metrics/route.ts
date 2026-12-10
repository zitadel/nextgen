import { getCache } from "@vercel/functions";

import {
  type CounterStore,
  type CounterValues,
  planetScaleMetricsFromEnv,
  runPlanetScaleMetrics,
} from "@/planetscale-metrics";
import { failure, json } from "@/request";

/** Discovery, the scrapes and the sends each time out well before this. */
export const maxDuration = 60;

/** A branch's counters outlive a missed run or two, not more. */
const COUNTER_TTL_SECONDS = 300;

/**
 * Vercel Cron, every minute (repo-root vercel.json): sends PlanetScale's
 * database metrics to Sentry (`src/planetscale-metrics.ts`). Cron runs in
 * production only, and one run covers every database of the organization.
 */
export async function GET(request: Request): Promise<Response> {
  const secret = process.env.CRON_SECRET;
  if (!secret || request.headers.get("authorization") !== `Bearer ${secret}`) {
    return failure(401, "cloud.cron_unauthorized", "Only Vercel Cron starts this.");
  }
  const config = planetScaleMetricsFromEnv(process.env);
  if (!config) {
    return failure(
      503,
      "cloud.planetscale_metrics_off",
      "Set PLANETSCALE_ORG, PLANETSCALE_SERVICE_TOKEN_ID, PLANETSCALE_SERVICE_TOKEN and SENTRY_DSN.",
    );
  }
  let result: Awaited<ReturnType<typeof runPlanetScaleMetrics>>;
  try {
    result = await runPlanetScaleMetrics(config, {
      fetch,
      store: runtimeCacheStore(),
      now: () => new Date(),
    });
  } catch (error) {
    const message = error instanceof Error ? error.message : String(error);
    console.warn(`planetscale metrics: ${message}`);
    return failure(502, "cloud.planetscale_discovery_failed", message);
  }
  for (const failed of result.failures) console.warn(`planetscale metrics: ${failed}`);
  return json(result, result.failures.length > 0 && result.scraped === 0 ? 502 : 200);
}

/** Each branch's counters in Vercel's runtime cache, for the next run. */
function runtimeCacheStore(): CounterStore {
  const cache = getCache({ namespace: "planetscale-metrics" });
  return {
    get: async (branch) => (await cache.get(branch)) as CounterValues | null,
    set: (branch, values) => cache.set(branch, values, { ttl: COUNTER_TTL_SECONDS, name: "" }),
  };
}
