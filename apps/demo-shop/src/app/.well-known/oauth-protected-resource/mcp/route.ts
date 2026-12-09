import { zitadel } from "@/lib/zitadel";

/** RFC 9728 metadata of Shop's MCP server: an MCP client learns here which issuer to sign in with. */
export function GET() {
  return Response.json(zitadel.metadata(), { headers: { "cache-control": "public, max-age=300" } });
}
