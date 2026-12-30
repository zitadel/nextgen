import { robotsTxt } from "../crawlers";

// Built with the site: Vercel sets VERCEL_ENV while it builds, the images of
// deploy/cloud NEXTGEN_ENV, and only production's build lets crawlers in
// (crawlers.ts).
export const dynamic = "force-static";

export function GET() {
  const { NEXTGEN_ENV, VERCEL_ENV } = process.env;
  return new Response(robotsTxt((NEXTGEN_ENV || VERCEL_ENV) === "production"), {
    headers: { "content-type": "text/plain; charset=utf-8" },
  });
}
