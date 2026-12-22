/** The instance's port. Fixed, as the console lanes' are; their neighbors are 8092 to 8097. */
export const zitadelPort = Number(process.env.OAUTH_ZITADEL_PORT ?? 8098);

/** The port of the host that serves the clients' metadata documents. */
export const clientsPort = zitadelPort + 1;

const clientsOrigin = `https://127.0.0.1:${clientsPort}`;

/** Where a client with a metadata document returns to. */
export const redirectUri = `${clientsOrigin}/callback`;

/**
 * The client ID of a client named `name`: the URL of its metadata document,
 * which `scripts/client-documents.mjs` serves for any name.
 */
export function clientId(name: string): string {
  return `${clientsOrigin}/clients/${name}.json`;
}
