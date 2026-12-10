import { createZitadelResource } from "@zitadel/sdk-resource";
import { zitadelMcp } from "@zitadel/sdk-resource/mcp";

import { config } from "../config";
import { createDecisions } from "./decisions";
import { READ_SCOPE, REFUND_SCOPE } from "./scopes";

/**
 * Shop's API as Zitadel protects it. Verification also accepts the project's
 * back-channel issuer, which a client credentials token names (contracts, section 2).
 */
export const zitadel = createZitadelResource({
  issuer: config.issuer,
  resource: config.resource,
  clientId: config.api.clientId,
  clientSecret: config.api.clientSecret,
  scopes: [READ_SCOPE, REFUND_SCOPE],
  name: "Shop",
});

export const mcp = zitadelMcp(zitadel);

/** Decisions, asked as Shop's API client. */
export const decisions = createDecisions({
  apiUrl: config.zitadelApiUrl,
  clientId: config.api.clientId,
  clientSecret: config.api.clientSecret,
  resource: config.resource,
});
