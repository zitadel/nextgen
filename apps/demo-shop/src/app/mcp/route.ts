import { mcpRoute } from "@/lib/mcp";
import { zitadel } from "@/lib/zitadel";

const serve = mcpRoute(zitadel);

export const GET = serve;
export const POST = serve;
export const DELETE = serve;
