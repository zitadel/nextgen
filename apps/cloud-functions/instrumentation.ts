/**
 * OpenTelemetry for a container deployment (NEXTGEN_ENV set, as on the
 * Cloud Run previews), where a collector sidecar listens on
 * OTEL_EXPORTER_OTLP_ENDPOINT (deploy/cloud/otel). Next.js' own spans and
 * the outgoing fetches join the trace the request brought, so a span here
 * sits under the router's caller and above the server's spans. On Vercel
 * nothing changes: neither variable is set there.
 */
export async function register(): Promise<void> {
  if (!process.env.NEXTGEN_ENV || !process.env.OTEL_EXPORTER_OTLP_ENDPOINT) return;
  const { registerOTel } = await import("@vercel/otel");
  registerOTel({ serviceName: "zitadel.cloud-functions" });
}
