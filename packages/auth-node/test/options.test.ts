import { ZitadelAuth } from "../src/auth.ts";
import { ZitadelFakeIssuer } from "../src/testkit/issuer.ts";

const receiver = { receive: async () => new Response() };

describe("MissingPartsAreRefused", () => {
  it.each([
    ["a logout receiver without a handler", { "logout-messages": undefined }],
    ["a receiver path that no request can match", { "/logout": receiver }],
  ])("refuses %s", async (_name, logoutReceivers) => {
    const issuer = await ZitadelFakeIssuer.create();
    expect(
      () => new ZitadelAuth(issuer.config(), { logoutReceivers: logoutReceivers as never }),
    ).toThrow("config_invalid (logoutReceivers)");
  });
});
