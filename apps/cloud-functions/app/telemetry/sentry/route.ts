import { relaySentry, sentryProjectFromEnv } from "@/sentry-relay";

// The console's Sentry tunnel (src/sentry-relay.ts): repo-root vercel.json
// sends /telemetry/sentry here.
export async function POST(request: Request) {
  return relaySentry(request, { project: sentryProjectFromEnv(process.env), fetch });
}
