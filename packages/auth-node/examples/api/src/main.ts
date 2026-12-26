import { createServer } from "node:http";

import { ZitadelAuth, ZitadelAuthConfig } from "@zitadel/auth";
import { wrap } from "@zitadel/auth/guard";
import { ZitadelAudience, ZitadelResourceUrl } from "@zitadel/auth/identifier";
import { toNodeHandler } from "@zitadel/auth/node";

const auth = new ZitadelAuth(ZitadelAuthConfig.fromEnv(process.env));
const orders = auth.resource(ZitadelResourceUrl.from("http://localhost:3000"), {
  audiences: [ZitadelAudience.from(process.env.ZITADEL_AUDIENCE ?? "")],
});

createServer(
  toNodeHandler(wrap(orders.guard(), async (_request, { principal }) => Response.json(principal))),
).listen(3000);
