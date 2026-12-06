import { checkBotId } from "botid/server";

import { forwardSignIn } from "@/sign-in";

// The sign-in widget's calls, forwarded to the server after BotID's check
// (src/sign-in.ts). checkBotId reads the Vercel Function's request, so it
// needs no argument here.
// TEST BRANCH ONLY (Vercel + Spanner latency test): NEXTGEN_SKIP_BOTID=1
// skips the check so sign-in timings show the database, not BotID.
const skipBotId = process.env.NEXTGEN_SKIP_BOTID === "1";
const notABot = async () => ({ isBot: false, isVerifiedBot: false });
const forward = (request: Request) =>
  forwardSignIn(request, skipBotId ? notABot : () => checkBotId());

// In the server's region (fra1, repo-root vercel.json): every call here
// reads from it or forwards to it.
export const preferredRegion = "fra1";

export const GET = forward;
export const POST = forward;
export const PUT = forward;
export const PATCH = forward;
export const DELETE = forward;
