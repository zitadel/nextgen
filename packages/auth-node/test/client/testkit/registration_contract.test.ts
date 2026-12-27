import { ZitadelFixedRegistration } from "../../../src/client/registration.ts";
import { registrationContract } from "../../../src/client/testkit/index.ts";
import { parseServerMetadata } from "../../../src/metadata/metadata.ts";

const issuer = "https://issuer.example.com";
const server = parseServerMetadata({ issuer, token_endpoint: `${issuer}/token` }, issuer);
const gtestkitTestkitRegistrationContract = (() => {
  const create = () =>
    new ZitadelFixedRegistration({ issuer: server.issuer as never, clientId: "c" as never });
  return { create };
})();

describe("FixedRegistration", () => {
  it.each(registrationContract(gtestkitTestkitRegistrationContract.create, server))(
    "$name",
    async ({ run }) => {
      await expect(run()).resolves.toBeUndefined();
    },
  );
});
