import { createServer } from "node:http";

import { ZitadelAuth, ZitadelAuthConfig } from "@zitadel/auth";
import { wrap } from "@zitadel/auth/guard";
import { ZitadelAudience, ZitadelResourceUrl } from "@zitadel/auth/identifier";
import { toNodeHandler } from "@zitadel/auth/node";

const auth = new ZitadelAuth(ZitadelAuthConfig.fromEnv(process.env));
const orders = auth.resource(ZitadelResourceUrl.from("http://localhost:3000"), {
  audiences: [ZitadelAudience.from(process.env.ZITADEL_AUDIENCE ?? "")],
});

const guarded = wrap(orders.guard(), async (_request, { principal }) => Response.json(principal));
const metadata = new URL(orders.document.url).pathname;

createServer(
  toNodeHandler(async (request) => {
    if (new URL(request.url).pathname === metadata) {
      return orders.document.toResponse();
    }
    return guarded(request);
  }),
).listen(3000);
