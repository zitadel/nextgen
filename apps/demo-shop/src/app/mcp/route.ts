import { mcpRoute } from "@/lib/mcp";
import { decisions, mcp } from "@/lib/zitadel";

const serve = mcpRoute(mcp, decisions);

export const GET = serve;
export const POST = serve;
export const DELETE = serve;
