/**
 * OpenTelemetry for a container deployment (NEXTGEN_ENV set, as on Cloud
 * Run). Next.js' own spans and the outgoing fetches join the trace the
 * request brought. Spans go to the OTLP endpoint the environment names
 * (OTEL_EXPORTER_OTLP_ENDPOINT). Without one they go straight to Google's
 * Telemetry API, filed under GOOGLE_CLOUD_PROJECT, with the service's own
 * identity: Google wants a fresh OAuth token on every export, which a static
 * OTLP header can't carry. On Vercel nothing changes: NEXTGEN_ENV is not set
 * there.
 */
export async function register(): Promise<void> {
  if (!process.env.NEXTGEN_ENV || process.env.NEXT_RUNTIME !== "nodejs") return;
  const serviceName = "zitadel.cloud-functions";
  const projectId = process.env.GOOGLE_CLOUD_PROJECT;
  const endpoint = process.env.OTEL_EXPORTER_OTLP_ENDPOINT;
  if (!endpoint && !projectId) return;
  const { registerOTel } = await import("@vercel/otel");
  if (endpoint) {
    // @vercel/otel exports to it by itself; an exporter named here would
    // send every span a second time.
    registerOTel({ serviceName });
    return;
  }
  const { OTLPTraceExporter } = await import("@opentelemetry/exporter-trace-otlp-proto");
  const { GoogleAuth } = await import("google-auth-library");
  const auth = new GoogleAuth({ scopes: "https://www.googleapis.com/auth/cloud-platform" });
  registerOTel({
    serviceName,
    // The Telemetry API files spans under this project.
    attributes: { "gcp.project_id": projectId },
    traceExporter: new OTLPTraceExporter({
      url: "https://telemetry.googleapis.com/v1/traces",
      headers: async () => Object.fromEntries(new Headers(await auth.getRequestHeaders())),
    }),
  });
}
