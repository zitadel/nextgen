import { DurableObject } from "cloudflare:workers";

// The old preview class has no application data, but Cloudflare requires it
// to remain exported while its namespace exists. No request binds to it.
export class Zitadel extends DurableObject {}
export { default } from "./gateway.ts";
