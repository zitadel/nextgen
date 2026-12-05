import { relayRum, rumIntakeOrigin } from "@/rum-relay";

// The cloud console's route to Datadog RUM (src/rum-relay.ts): repo-root
// vercel.json sends /telemetry/datadog/* here. Next to Datadog's EU intake.
export const preferredRegion = "fra1";

export async function POST(request: Request, { params }: { params: Promise<{ path: string[] }> }) {
  const { path } = await params;
  return relayRum(request, path.join("/"), { intakeOrigin: rumIntakeOrigin(process.env), fetch });
}
