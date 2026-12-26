import { ZitadelFakeIssuer } from "@zitadel/auth/node";

// A login server for local tries. It logs a test user in at once. Do not deploy it.
const issuer = await ZitadelFakeIssuer.listen();

console.log(`ZITADEL_ISSUER=${issuer.issuer}`);
console.log(`ZITADEL_CLIENT_ID=${issuer.clientId}`);
console.log(`Token: ${await issuer.token()}`);
