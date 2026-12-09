import { config } from "../config";
// Switch to `@zitadel/sdk-resource` when the Attach lane publishes it; the
// stand-in has its shape (contracts, section 8).
import { createZitadelResource } from "./sdk-resource";

/** Shop's API as Zitadel protects it: verifies tokens and asks for decisions as the `mcp` client. */
export const zitadel = createZitadelResource({
  issuer: config.issuer,
  resource: config.resource,
  clientId: config.api.clientId,
  clientSecret: config.api.clientSecret,
  apiUrl: config.zitadelApiUrl,
  otherIssuers: [`${config.zitadelUrl}/oauth/${config.projectId}`],
});
