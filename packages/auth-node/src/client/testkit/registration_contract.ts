import type { ZitadelContractCase } from "../../testkit/contracts.ts";
import type { ZitadelServerMetadata } from "../../metadata/metadata.ts";
import type { ZitadelRegistration } from "../registration.ts";
import { expectEqual } from "./token_store_contract.ts";

/**
 * The rules of a registration, for a login server that it applies to.
 *
 * @example
 * ```ts
 * for (const { name, run } of registrationContract(() => new MyRegistration(), server)) {
 *   it(name, run);
 * }
 * ```
 */
export function registrationContract(
  create: () => ZitadelRegistration | Promise<ZitadelRegistration>,
  server: ZitadelServerMetadata,
): readonly ZitadelContractCase[] {
  return [
    {
      name: "gives the same client each time",
      async run() {
        const registration = await create();
        const first = await registration.client(server);
        const second = await registration.client(server);
        if (first === undefined || !first.clientId) {
          throw new Error("no client for the server of the contract");
        }
        expectEqual(second?.clientId, first.clientId, "client ID");
      },
    },
    {
      name: "gives a credential that signs a token request",
      async run() {
        const found = await (await create()).client(server);
        const request = await found?.credential.authenticate({
          url: server.tokenEndpoint,
          headers: {},
          body: new URLSearchParams(),
        });
        // A public client names itself in the body, a secret one in a header.
        if (request?.body.size === 0 && Object.keys(request.headers).length === 0) {
          throw new Error("the credential did not identify the client");
        }
      },
    },
  ];
}
