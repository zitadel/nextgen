import { planetScaleMetricsFromEnv, runPlanetScaleMetrics } from "@/planetscale-metrics";
import { failure, json } from "@/request";

/** Discovery, the scrapes and the send each time out well before this. */
export const maxDuration = 60;

/**
 * Vercel Cron, every minute (repo-root vercel.json): sends PlanetScale's
 * database metrics over OTLP (`src/planetscale-metrics.ts`). Cron runs in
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
      "Set PLANETSCALE_ORG, PLANETSCALE_SERVICE_TOKEN_ID, PLANETSCALE_SERVICE_TOKEN and PLANETSCALE_METRICS_OTLP_ENDPOINT.",
    );
  }
  try {
    const result = await runPlanetScaleMetrics(config, { fetch, now: () => new Date() });
    for (const failed of result.failures) console.warn(`planetscale metrics: ${failed}`);
    return json(result, result.failures.length > 0 && result.scraped === 0 ? 502 : 200);
  } catch (error) {
    const message = error instanceof Error ? error.message : String(error);
    console.warn(`planetscale metrics: ${message}`);
    return failure(502, "cloud.planetscale_metrics_failed", message);
  }
}
