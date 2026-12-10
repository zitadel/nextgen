import { MIXPANEL_EU_ORIGIN, relayMixpanel } from "@/telemetry";

// The product analytics relay (src/telemetry.ts): repo-root vercel.json sends
// /telemetry/mixpanel/* here. Next to Mixpanel's EU API.
export const preferredRegion = "fra1";

async function handle(request: Request, { params }: { params: Promise<{ path: string[] }> }) {
  const { path } = await params;
  return relayMixpanel(request, path.join("/"), { mixpanelOrigin: MIXPANEL_EU_ORIGIN, fetch });
}

export const GET = handle;
export const POST = handle;
