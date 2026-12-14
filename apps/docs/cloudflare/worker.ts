import vinext from "vinext/server/fetch-handler";

// The Cloudflare release build stages the manifest, shared handler and
// release metadata next to this entry point in a disposable docs copy.
import manifest from "./sites.json" with { type: "json" };
import { site } from "./sites.mjs";
import release from "../release.json" with { type: "json" };

export default {
  async fetch(request: Request, env: { ASSETS: Fetcher }, ctx: ExecutionContext) {
    const response = await site(request, env, manifest, (req: Request) =>
      vinext.fetch(req, env, ctx),
    );
    const result = new Response(response.body, response);
    result.headers.set("X-Nextgen-Service", "public");
    result.headers.set("X-Nextgen-Service-Release", release.slot);
    return result;
  },
};
