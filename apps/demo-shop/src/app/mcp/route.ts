import { mcpRoute } from "@/lib/mcp";
import { mcp, zitadel } from "@/lib/zitadel";

const serve = mcpRoute(mcp, zitadel);

export const GET = serve;
export const POST = serve;
export const DELETE = serve;
