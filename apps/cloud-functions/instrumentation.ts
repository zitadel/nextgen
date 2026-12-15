/**
 * OpenTelemetry for a container deployment (NEXTGEN_ENV set, as on Cloud
 * Run). Next.js' own spans and the outgoing fetches join the trace the
 * request brought. Spans go to a collector when OTEL_EXPORTER_OTLP_ENDPOINT
 * names one (the previews' sidecar, deploy/cloud/otel), and otherwise, when
 * GOOGLE_CLOUD_PROJECT is set (staging and production, which run no
 * collector), straight to Google's Telemetry API over OTLP with the
 * service's own identity: Google wants a fresh OAuth token on every export,
 * which a static OTLP header can't carry. On Vercel nothing changes:
 * NEXTGEN_ENV is not set there.
 */
export async function register(): Promise<void> {
  if (!process.env.NEXTGEN_ENV || process.env.NEXT_RUNTIME !== "nodejs") return;
  const serviceName = "zitadel.cloud-functions";
  const { registerOTel } = await import("@vercel/otel");
  if (process.env.OTEL_EXPORTER_OTLP_ENDPOINT) {
    registerOTel({ serviceName });
    return;
  }
  const projectId = process.env.GOOGLE_CLOUD_PROJECT;
  if (!projectId) return;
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
